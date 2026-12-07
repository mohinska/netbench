package analyze

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"netbench/internal/scenario"
)

func load(t *testing.T, name string) *scenario.Run {
	t.Helper()
	r, err := scenario.LoadRun(filepath.Join("..", "..", "testdata", "runs", name))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAnalyzeFixtures(t *testing.T) {
	for _, c := range []struct {
		run, answer, from string
	}{
		{"network", AnswerNetwork, "02-streams-4"},
		{"clean", AnswerNone, ""},
	} {
		v := Analyze(load(t, c.run))
		if v.Answer != c.answer || v.FromStep != c.from {
			t.Errorf("%s: answer %q from %q, want %q from %q", c.run, v.Answer, v.FromStep, c.answer, c.from)
		}
		if len(v.Steps) != 2 {
			t.Fatalf("%s: %d steps, want 2", c.run, len(v.Steps))
		}
		if got := v.Steps[0].Checks[0].Status; got != NotFired {
			t.Errorf("%s step 1: network rule %q, want %q", c.run, got, NotFired)
		}
	}
}

func TestNetworkEvidenceHasNumbers(t *testing.T) {
	c := Analyze(load(t, "network")).Steps[1].Checks[0]
	if c.Status != Fired {
		t.Fatalf("status %q, want fired", c.Status)
	}
	for _, want := range []string{"RTT", "retrans", "baseline"} {
		if !strings.Contains(c.Evidence, want) {
			t.Errorf("evidence %q lacks %q", c.Evidence, want)
		}
	}
}

// Real runs of scenarios/demo-loss.yaml on the testbed (T6): the clean profile and the lossy profile (1 %).
func TestDemoRuns(t *testing.T) {
	clean := Analyze(load(t, "demo-clean"))
	if clean.Answer != AnswerNone {
		t.Errorf("demo-clean: answer %q, want %q", clean.Answer, AnswerNone)
	}
	lossy := Analyze(load(t, "demo-loss"))
	if lossy.Answer != AnswerNetwork {
		t.Fatalf("demo-loss: answer %q, want %q", lossy.Answer, AnswerNetwork)
	}
	if got := lossy.Steps[0].Checks[0].Requirements; !slices.Contains(got, ReqLoss) {
		t.Errorf("demo-loss: requirements %v lack %q", got, ReqLoss)
	}
}

// A fired rule names the requirement(s) of docs/traffic-profiles.md; a quiet one names none.
func TestFiredRuleNamesRequirements(t *testing.T) {
	if got := Analyze(load(t, "network")).Steps[1].Checks[0].Requirements; len(got) == 0 {
		t.Error("fired rule has no requirements")
	}
	for _, s := range Analyze(load(t, "clean")).Steps {
		if got := s.Checks[0].Requirements; len(got) != 0 {
			t.Errorf("%s: quiet rule names %v", s.Name, got)
		}
	}
}

// Missing metrics must read as "not checked", never as "no bottleneck".
func TestNoMetricsIsNotChecked(t *testing.T) {
	r := load(t, "clean")
	for i := range r.Steps {
		r.Steps[i].Metrics = nil
	}
	v := Analyze(r)
	if v.Answer != AnswerNotChecked {
		t.Errorf("answer %q, want %q", v.Answer, AnswerNotChecked)
	}
	if got := v.Steps[1].Checks[0].Status; got != NotChecked {
		t.Errorf("rule %q, want %q", got, NotChecked)
	}
}

func TestCPUSaturatedIsNotNetwork(t *testing.T) {
	r := load(t, "network")
	for h, ss := range r.Steps[1].Metrics {
		for i := range ss {
			if ss[i].Key == "cpu_busy_pct_max" {
				ss[i].Value = 99
			}
		}
		r.Steps[1].Metrics[h] = ss
	}
	if v := Analyze(r); v.Answer == AnswerNetwork {
		t.Errorf("answer %q with CPU at 99 %%, want not network", v.Answer)
	}
}

func TestWrite(t *testing.T) {
	r := load(t, "network")
	out := t.TempDir()
	if err := Write(out, r, Analyze(r)); err != nil {
		t.Fatal(err)
	}
	var v Verdict
	data, err := os.ReadFile(filepath.Join(out, "verdict.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &v); err != nil || v.Answer != AnswerNetwork {
		t.Errorf("verdict.json: answer %q, err %v", v.Answer, err)
	}
	report, err := os.ReadFile(filepath.Join(out, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Answer", "## Evidence", "## Metrics over time", "fired", "not fired", "charts/rtt_ms.png", "docs/traffic-profiles.md"} {
		if !strings.Contains(string(report), want) {
			t.Errorf("report.md lacks %q", want)
		}
	}
	for _, key := range chartKeys {
		if fi, err := os.Stat(filepath.Join(out, "charts", key+".png")); err != nil || fi.Size() == 0 {
			t.Errorf("chart %s: %v", key, err)
		}
	}
}

// Real run of scenarios/iperf3-incast.yaml on the clean profile: steps are named by fan-in and the report draws throughput by step.
func TestIncastRunHasNodesAndStepChart(t *testing.T) {
	r := load(t, "incast-clean")
	v := Analyze(r)
	var nodes []int
	for _, s := range v.Steps {
		nodes = append(nodes, s.Nodes)
	}
	if !slices.Equal(nodes, []int{1, 2, 3, 5}) {
		t.Fatalf("nodes per step %v, want [1 2 3 5]", nodes)
	}
	out := t.TempDir()
	if err := Write(out, r, v); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(out, "charts", stepsChart+".png")); err != nil || fi.Size() == 0 {
		t.Errorf("throughput chart: %v", err)
	}
}

func TestBandwidthRule(t *testing.T) {
	for _, c := range []struct {
		throughput, capacity float64
		want                 Status
	}{
		{0.95e9, 1e9, Fired},
		{0.30e9, 1e9, NotFired},
		{0.19e9, 200e6, Fired},
		{5e9, 0, NotChecked},
	} {
		if got := bandwidthRule(c.throughput, c.capacity).Status; got != c.want {
			t.Errorf("bandwidthRule(%.2g, %.2g) = %q, want %q", c.throughput, c.capacity, got, c.want)
		}
	}
}

func TestScalingRule(t *testing.T) {
	for _, c := range []struct {
		prev, cur         float64
		prevLoad, curLoad int
		want              Status
	}{
		{0.3e9, 0.6e9, 1, 2, NotFired},     // throughput doubled with the load
		{0.94e9, 0.95e9, 1, 4, Fired},      // four times the load, +1 %
		{0.94e9, 0.95e9, 4, 4, NotChecked}, // same load: nothing to compare
	} {
		if got := scalingRule(c.prev, c.cur, c.prevLoad, c.curLoad).Status; got != c.want {
			t.Errorf("scalingRule(%.2g→%.2g, load %d→%d) = %q, want %q", c.prev, c.cur, c.prevLoad, c.curLoad, got, c.want)
		}
	}
}

func TestCapacityBps(t *testing.T) {
	for in, want := range map[string]float64{"": 0, "1G": 1e9, "200M": 200e6, "64K": 64e3, "500": 500} {
		if got := (&scenario.Scenario{Capacity: in}).CapacityBps(); got != want {
			t.Errorf("CapacityBps(%q) = %g, want %g", in, got, want)
		}
	}
}

// A saturated link explains its own queueing: the verdict is bandwidth, not network.
func TestSaturationIsNotNetwork(t *testing.T) {
	r := load(t, "network") // RTT and retransmits grow, throughput 0.95 Gbit/s
	r.Scenario.Capacity = "1G"
	if got := Analyze(r).Steps[1].Verdict; got != AnswerBandwidth {
		t.Errorf("verdict %q, want %q", got, AnswerBandwidth)
	}
}

// Real runs on the testbed (T9): a saturated link reads as bandwidth, whether it is 1 Gbit/s or a 200 Mbit/s tbf profile.
func TestSaturatedRunsAreBandwidth(t *testing.T) {
	for _, name := range []string{"streams-clean", "bandwidth-limit", "incast-clean"} {
		v := Analyze(load(t, name))
		if v.Answer != AnswerBandwidth {
			t.Errorf("%s: answer %q, want %q", name, v.Answer, AnswerBandwidth)
		}
		for _, s := range v.Steps {
			if s.Verdict != AnswerBandwidth {
				t.Errorf("%s step %s: verdict %q, want %q", name, s.Name, s.Verdict, AnswerBandwidth)
			}
		}
	}
}

// A constant delay (netem) is already in the run's own baseline, so only a baseline from a clean run shows it.
func TestConstantDelayNeedsACleanBaseline(t *testing.T) {
	r := load(t, "demo-delay")
	if got := Analyze(r).Answer; got != AnswerNone {
		t.Errorf("own baseline: answer %q, want %q", got, AnswerNone)
	}
	r.Baseline = load(t, "demo-clean").Baseline
	if got := Analyze(r).Answer; got != AnswerNetwork {
		t.Errorf("clean baseline: answer %q, want %q", got, AnswerNetwork)
	}
}

// Real run of scenarios/cpu-saturation.yaml (stress-ng on the sender, flow capped at 300 Mbit/s).
func TestCPUSaturationRun(t *testing.T) {
	v := Analyze(load(t, "cpu-saturation"))
	if v.Answer != AnswerCPU {
		t.Errorf("answer %q, want %q", v.Answer, AnswerCPU)
	}
	if got := v.Steps[0].Checks[1].Status; got == Fired {
		t.Errorf("bandwidth rule fired at %.2f Gbit/s of 1", v.Steps[0].ThroughputBps/1e9)
	}
}

func TestBusyCPUWhileThroughputGrowsIsNotTheLimit(t *testing.T) {
	r := load(t, "cpu-saturation")
	// a second step with twice the load and twice the throughput, same busy CPU
	st := r.Steps[0]
	st.Name, st.Streams = "02-streams-2", 2
	st.Tool = map[string]scenario.ToolResult{}
	for h, tr := range r.Steps[0].Tool {
		tr.ThroughputBps *= 2
		st.Tool[h] = tr
	}
	r.Steps = append(r.Steps, st)
	r.Scenario.Steps = append(r.Scenario.Steps, scenario.Step{Streams: 2})
	if got := Analyze(r).Steps[1].Verdict; got == AnswerCPU {
		t.Errorf("verdict %q although throughput doubled", got)
	}
}

// Real runs of scenarios/http-tail.yaml (wrk2, 2 KB answers): clean vs 1 % loss on the uplinks.
// One lost packet costs a retransmission timeout, so the tail detaches from the median.
func TestHTTPTailUnderLoss(t *testing.T) {
	clean, lossy := Analyze(load(t, "http-clean")), Analyze(load(t, "http-lossy"))
	for _, s := range clean.Steps {
		if s.HTTP == nil || s.HTTP.Ratio > 5 {
			t.Errorf("clean %s: p99/p50 %+v, want a ratio of a few", s.Name, s.HTTP)
		}
	}
	first := lossy.Steps[0]
	if first.HTTP == nil || first.HTTP.Ratio < 100 {
		t.Errorf("lossy %s: p99/p50 %+v, want > 100", first.Name, first.HTTP)
	}
	if lossy.Answer != AnswerNetwork {
		t.Errorf("lossy answer %q, want %q", lossy.Answer, AnswerNetwork)
	}
	out := t.TempDir()
	r := load(t, "http-lossy")
	if err := Write(out, r, lossy); err != nil {
		t.Fatal(err)
	}
	report, _ := os.ReadFile(filepath.Join(out, "report.md"))
	if !strings.Contains(string(report), "## Request latency by step") {
		t.Error("report lacks the request latency table")
	}
}

// Real runs of scenarios/osu-sync.yaml: clean, and under a 5 ms delay on the uplinks (one-way latency +10 ms).
// MPI busy-polls, so a core at 100 % is neither a CPU verdict nor an excuse for a network symptom.
func TestOSUDelayNeedsACleanBaseline(t *testing.T) {
	clean, delayed := load(t, "osu-clean"), load(t, "osu-delay")
	lat := func(r *scenario.Run, i int) float64 { return Analyze(r).Steps[i].LatMeanMs * 1000 } // µs
	if c, d := lat(clean, 0), lat(delayed, 0); c > 50 || d < 9000 || d > 11000 {
		t.Errorf("osu_latency: clean %.1f µs, delayed %.1f µs; want a few µs and about 10000", c, d)
	}
	for _, s := range Analyze(delayed).Steps[:2] {
		if s.Verdict != AnswerNone { // delay is in the run's own baseline
			t.Errorf("own baseline, %s: %q, want %q", s.Name, s.Verdict, AnswerNone)
		}
	}
	delayed.Baseline = clean.Baseline
	for _, s := range Analyze(delayed).Steps[:2] {
		if s.Verdict != AnswerNetwork {
			t.Errorf("clean baseline, %s: %q, want %q (MPI polling must not hide it)", s.Name, s.Verdict, AnswerNetwork)
		}
	}
	if got := Analyze(delayed).Steps[2].Verdict; got != AnswerBandwidth {
		t.Errorf("osu_bw: %q, want %q", got, AnswerBandwidth)
	}
	out := t.TempDir()
	if err := Write(out, delayed, Analyze(delayed)); err != nil {
		t.Fatal(err)
	}
	if rep, _ := os.ReadFile(filepath.Join(out, "report.md")); !strings.Contains(string(rep), "## MPI benchmarks by step") {
		t.Error("report lacks the MPI table")
	}
}

// Real mixed runs: each workload is compared with its alone run, with the metrics its own generator reports.
func TestCompareMixedRuns(t *testing.T) {
	ai, fe, st := load(t, "mixed-ai-alone"), load(t, "mixed-frontend-alone"), load(t, "mixed-storage-alone")
	metrics := func(cs []Change) map[string]bool {
		m := map[string]bool{}
		for _, c := range cs {
			m[c.Host+" "+c.Metric] = true
			if c.Ratio <= 0 {
				t.Errorf("%s %s: ratio %v", c.Host, c.Metric, c.Ratio)
			}
		}
		return m
	}
	got := metrics(Compare([]*scenario.Run{ai, fe}, load(t, "mixed-ai-frontend")))
	for _, want := range []string{"h1 MPI latency, µs", "h2 requests/s", "h2 request p50, ms", "h2 request p99, ms"} {
		if !got[want] {
			t.Errorf("AI + frontend: no row %q in %v", want, got)
		}
	}
	got = metrics(Compare([]*scenario.Run{ai, st}, load(t, "mixed-ai-storage")))
	for _, want := range []string{"h1 MPI latency, µs", "h3 throughput, Gbit/s", "h3 TCP RTT mean, ms"} {
		if !got[want] {
			t.Errorf("AI + storage: no row %q in %v", want, got)
		}
	}
	if got["h3 MPI latency, µs"] { // iperf3's mean RTT is a TCP RTT, not an MPI latency
		t.Error("iperf3 RTT reported as MPI latency")
	}
	if len(Compare(nil, load(t, "mixed-ai-frontend"))) != 0 {
		t.Error("rows without any alone run")
	}
}
