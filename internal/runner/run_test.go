package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"netbench/internal/collect"
	"netbench/internal/scenario"
)

func TestParseIperf3(t *testing.T) {
	data, err := os.ReadFile("testdata/iperf3_p8.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseIperf3(data)
	if err != nil {
		t.Fatal(err)
	}
	if r.ThroughputBps < 9.9e8 || r.ThroughputBps > 9.95e8 || r.Retransmits != 0 {
		t.Errorf("throughput/retransmits: %+v", r)
	}
	if r.LatMeanMs == nil || *r.LatMeanMs < 7.3 || *r.LatMeanMs > 7.4 {
		t.Errorf("mean rtt: %v", r.LatMeanMs)
	}
	if r.LatP99Ms != nil {
		t.Error("iperf3 does not measure p99")
	}
}

func TestParseIperf3Errors(t *testing.T) {
	e, _ := os.ReadFile("testdata/iperf3_error.json")
	if _, err := ParseIperf3(e); err == nil || !strings.Contains(err.Error(), "Connection refused") {
		t.Errorf("error output: %v", err)
	}
	for name, in := range map[string]string{"empty": "", "no sum_received": `{"end":{}}`} {
		if _, err := ParseIperf3([]byte(in)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// fake records every command; the iperf3 client returns the fixture after `refuse` refused attempts.
type fake struct {
	mu          sync.Mutex
	calls       []string // "target: cmd"
	refuse      int
	fixture     []byte
	errOut      []byte
	metrics     []byte // what a stopped agent hands back
	failAgentOn string // ssh target whose agent start fails
	wrk2        []byte // what wrk2 prints
	osu         []byte // what mpirun prints
}

func (f *fake) exec(_ context.Context, target, cmd string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, target+": "+cmd)
	switch {
	case strings.Contains(cmd, "netbench agent --out"):
		if target == f.failAgentOn {
			return nil, errors.New("netbench is not installed on this host")
		}
		return []byte("4242\n"), nil
	case strings.Contains(cmd, "kill -TERM 4242"):
		return f.metrics, nil
	case strings.HasPrefix(cmd, "mpirun "):
		return f.osu, nil
	case strings.HasPrefix(cmd, "wrk2 "):
		return f.wrk2, nil
	case strings.Contains(cmd, "nginx -c"):
		return nil, nil
	case !strings.Contains(cmd, "iperf3 -c"):
		return nil, nil
	}
	if f.refuse > 0 {
		f.refuse--
		return f.errOut, errors.New("exit status 1")
	}
	return f.fixture, nil
}

func (f *fake) count(sub string) (n int) {
	for _, c := range f.calls {
		if strings.Contains(c, sub) {
			n++
		}
	}
	return
}

func newFake(t *testing.T) *fake {
	fx, _ := os.ReadFile("testdata/iperf3_p8.json")
	eo, _ := os.ReadFile("testdata/iperf3_error.json")
	return &fake{fixture: fx, errOut: eo, metrics: []byte(`{"ts":"2026-11-26T18:00:00Z","host":"x","src":"probe","key":"rtt_ms","value":0.5}` + "\n")}
}

const twoFlows = `
name: t
generator: iperf3
hosts:
  h1: {ssh: ssh-h1, ip: 10.0.1.2}
  h2: {ssh: ssh-h2, ip: 10.0.2.2}
  h4: {ssh: ssh-h4, ip: 10.0.4.2}
flows:
  - {from: h1, to: h4}
  - {from: h2, to: h4}
steps:
  - {streams: 2}
  - {streams: 4}
duration: 10s
warmup: 3s
baseline_duration: 5s
`

func TestRunSteps(t *testing.T) {
	retryDelay = time.Millisecond
	sc, err := scenario.Parse([]byte(twoFlows))
	if err != nil {
		t.Fatal(err)
	}
	f, dir := newFake(t), t.TempDir()
	if err := RunSteps(context.Background(), f.exec, sc, dir); err != nil {
		t.Fatal(err)
	}
	for want, n := range map[string]int{
		"ssh-h1: iperf3 -c 10.0.4.2 -p 5201 -P 2 -t 7 -O 3 -J": 1, // load goes to the data IP, over the sender's ssh name
		"ssh-h2: iperf3 -c 10.0.4.2 -p 5202 -P 4 -t 7 -O 3 -J": 1, // second flow: own port, even into the same receiver
		"ssh-h4: iperf3 -s -1 -p 5201":                         2, // one server per flow per step
		"ssh-h4: iperf3 -s -1 -p 5202":                         2,
	} {
		if got := f.count(want); got != n {
			t.Errorf("%q called %d times, want %d: %q", want, got, n, f.calls)
		}
	}
	if n := f.count("pkill"); n != 4 {
		t.Errorf("pkill calls = %d, want 4 (2 flows x 2 steps)", n)
	}
	for _, p := range []string{
		scenario.ToolPath(dir, "01-streams-2", "h1"), scenario.ToolPath(dir, "02-streams-4", "h2"),
		filepath.Join(dir, "steps", "01-streams-2", "raw", "h1.json"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
}

func TestRunStepsRetriesWhileServerStarts(t *testing.T) {
	retryDelay = time.Millisecond
	sc, _ := scenario.Parse([]byte(twoFlows))
	sc.Flows, sc.Steps = sc.Flows[:1], sc.Steps[:1]
	f := newFake(t)
	f.refuse = 2
	if err := RunSteps(context.Background(), f.exec, sc, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if n := f.count("iperf3 -c"); n != 3 {
		t.Errorf("client attempts = %d, want 3", n)
	}
}

func TestRunStepsClientFailure(t *testing.T) {
	retryDelay = time.Millisecond
	sc, _ := scenario.Parse([]byte(twoFlows))
	sc.Flows, sc.Steps = sc.Flows[:1], sc.Steps[:1]
	f := newFake(t)
	f.refuse = 100
	dir := t.TempDir()
	err := RunSteps(context.Background(), f.exec, sc, dir)
	if err == nil || !strings.Contains(err.Error(), "Connection refused") || !strings.Contains(err.Error(), "h1 -> h4") {
		t.Fatalf("error = %v", err)
	}
	if f.count("pkill") != 1 {
		t.Error("server must be cleaned up after a failed client")
	}
	if _, statErr := os.Stat(scenario.ToolPath(dir, "01-streams-2", "h1")); statErr == nil {
		t.Error("a failed step must not leave a tool result")
	}
}

func TestRunStepsWholeSeconds(t *testing.T) {
	sc, _ := scenario.Parse([]byte(twoFlows))
	sc.Duration = 1500 * time.Millisecond
	if err := RunSteps(context.Background(), newFake(t).exec, sc, t.TempDir()); err == nil {
		t.Error("fractional seconds must be rejected")
	}
}

func destIn(dir string) func(string) string {
	return func(h string) string { return filepath.Join(dir, h+".jsonl") }
}

func TestCollectStoresMetrics(t *testing.T) {
	sc, _ := scenario.Parse([]byte(twoFlows))
	f, dir := newFake(t), t.TempDir()
	infra := &collect.Agent{Host: "_infra", FS: fstest.MapFS{}, Only: []string{"cpu"}}
	if err := Collect(context.Background(), f.exec, sc, infra, destIn(dir), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"h1", "h2", "h4", "_infra"} {
		if _, err := os.Stat(filepath.Join(dir, h+".jsonl")); err != nil {
			t.Error(err)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dir, "h1.jsonl"))
	if string(got) != string(f.metrics) {
		t.Errorf("h1 metrics = %q", got)
	}
	// each host probes the other end of its flow; h4 receives from h1 and h2 and probes the first
	for _, want := range []string{"ssh-h1: ", "--peer 10.0.4.2"} {
		if f.count(want) == 0 {
			t.Errorf("no call with %q in %q", want, f.calls)
		}
	}
	if f.count("--host h4 --peer 10.0.1.2") != 1 || f.count("--host h2 --peer 10.0.4.2") != 1 {
		t.Errorf("peers wrong: %q", f.calls)
	}
}

func TestCollectStopsAgentsWhenLoadFails(t *testing.T) {
	sc, _ := scenario.Parse([]byte(twoFlows))
	f, dir := newFake(t), t.TempDir()
	boom := errors.New("load failed")
	err := Collect(context.Background(), f.exec, sc, nil, destIn(dir), func(context.Context) error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v", err)
	}
	if f.count("kill -TERM 4242") != 3 {
		t.Errorf("all 3 agents must be stopped: %q", f.calls)
	}
	if _, err := os.Stat(filepath.Join(dir, "h1.jsonl")); err != nil {
		t.Error("metrics of a failed step are still kept:", err)
	}
}

func TestCollectAgentStartFailure(t *testing.T) {
	sc, _ := scenario.Parse([]byte(twoFlows))
	f := newFake(t)
	f.failAgentOn = "ssh-h4"
	called := false
	err := Collect(context.Background(), f.exec, sc, nil, destIn(t.TempDir()), func(context.Context) error { called = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "start agent on h4") || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("error = %v", err)
	}
	if called {
		t.Error("no load must run without all agents")
	}
}

func TestRunWritesBaselineAndStepMetrics(t *testing.T) {
	retryDelay = time.Millisecond
	sc, _ := scenario.Parse([]byte(twoFlows))
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, scenario.ScenarioFile), []byte(twoFlows), 0o644); err != nil {
		t.Fatal(err)
	}
	sc.BaselineDuration = 10 * time.Millisecond
	if err := Run(context.Background(), newFake(t).exec, sc, dir, nil); err != nil {
		t.Fatal(err)
	}
	r, err := scenario.LoadRun(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Baseline["h1"]) == 0 || len(r.Steps[1].Metrics["h4"]) == 0 || r.Steps[0].Tool["h2"].ThroughputBps == 0 {
		t.Errorf("run incomplete: baseline %v, step2 metrics %v", r.Baseline, r.Steps[1].Metrics)
	}
}

func TestRateCapsEachStream(t *testing.T) {
	sc, err := scenario.Parse([]byte(strings.Replace(twoFlows, "duration:", "rate: 300M\nduration:", 1)))
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	if err := RunSteps(context.Background(), f.exec, sc, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if f.count("-J -b 300M") == 0 {
		t.Errorf("no client got -b 300M: %q", f.calls)
	}
}

func TestNodesRunsOnlyTheFirstFlows(t *testing.T) {
	retryDelay = time.Millisecond
	sc, err := scenario.Parse([]byte(strings.Replace(twoFlows, "- {streams: 2}", "- {streams: 2, nodes: 1}", 1)))
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	if err := RunSteps(context.Background(), f.exec, sc, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got := f.count("ssh-h1: iperf3 -c"); got != 2 { // both steps: step 1 nodes=1, step 2 all flows
		t.Errorf("h1 client ran %d times, want 2: %q", got, f.calls)
	}
	if got := f.count("ssh-h2: iperf3 -c"); got != 1 { // only in step 2
		t.Errorf("h2 client ran %d times, want 1: %q", got, f.calls)
	}
}

func TestStressRunsAlongsideTheFlows(t *testing.T) {
	retryDelay = time.Millisecond
	sc, err := scenario.Parse([]byte(strings.Replace(twoFlows, "duration:", "stress: {host: h1, cpu: 4}\nduration:", 1)))
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	if err := RunSteps(context.Background(), f.exec, sc, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got := f.count("ssh-h1: stress-ng --cpu 4 --timeout 10s"); got != 2 { // once per step
		t.Errorf("stress-ng ran %d times, want 2: %q", got, f.calls)
	}
}

func TestParseWrk2(t *testing.T) {
	data, err := os.ReadFile("testdata/wrk2.txt")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseWrk2(data)
	if err != nil {
		t.Fatal(err)
	}
	if r.LatP50Ms == nil || *r.LatP50Ms != 1.02 || r.LatP99Ms == nil || *r.LatP99Ms != 2.27 {
		t.Errorf("p50/p99: %+v", r)
	}
	if r.LatP95Ms == nil || *r.LatP95Ms != 1.935 {
		t.Errorf("p95 = %v, want the spectrum row at 0.95 (1.935)", r.LatP95Ms)
	}
	if r.RequestsPerSec != 996.08 || r.ThroughputBps < 1.8e7 || r.ThroughputBps > 1.85e7 { // 2.17 MB/s × 1024² × 8
		t.Errorf("rate/throughput: %+v", r)
	}
}

func TestParseWrk2Errors(t *testing.T) {
	for _, c := range []struct{ name, out string }{
		{"refused", "unable to connect to 10.0.4.2:8080 Connection refused\n"},
		{"non-2xx", "Running 5s test\n  Latency Distribution\n 50.000%  1ms\n 99.000%  2ms\nRequests/sec: 10\nNon-2xx or 3xx responses: 12\n"},
		{"empty", ""},
	} {
		if _, err := ParseWrk2([]byte(c.out)); err == nil {
			t.Errorf("%s: no error", c.name)
		}
	}
}

func TestWrk2FlowStartsNginxAndRunsTheClient(t *testing.T) {
	sc, err := scenario.Parse([]byte(`
name: http
generator: wrk2
hosts:
  h1: {ssh: ssh-h1, ip: 10.0.1.2}
  h4: {ssh: ssh-h4, ip: 10.0.4.2}
flows:
  - {from: h1, to: h4}
steps:
  - {streams: 10, rps: 1000}
  - {streams: 10, rps: 2000}
duration: 10s
warmup: 3s
baseline_duration: 5s
`))
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	f.wrk2, _ = os.ReadFile("testdata/wrk2.txt")
	dir := t.TempDir()
	if err := RunSteps(context.Background(), f.exec, sc, dir); err != nil {
		t.Fatal(err)
	}
	if got := f.count("ssh-h4: sh -c 'kill -0"); got != 2 {
		t.Errorf("nginx started %d times, want 2 (once per step): %q", got, f.calls)
	}
	for _, want := range []string{"ssh-h1: wrk2 -t1 -c10 -d10s -R1000 --latency http://10.0.4.2:8080/", "ssh-h1: wrk2 -t1 -c10 -d10s -R2000 --latency http://10.0.4.2:8080/"} {
		if f.count(want) != 1 {
			t.Errorf("%q not run once: %q", want, f.calls)
		}
	}
	if _, err := os.Stat(scenario.ToolPath(dir, "02-streams-10-rps-2000", "h1")); err != nil {
		t.Error(err)
	}
}

func TestParseOSU(t *testing.T) {
	for _, c := range []struct {
		file, bench string
		lat, bps    float64 // expected latency in ms (0 = none) and throughput in bit/s (0 = none)
	}{
		{"osu_latency.txt", "osu_latency", 0.00632, 0},
		{"osu_alltoall.txt", "osu_alltoall", 0.52103, 0},
		{"osu_bw.txt", "osu_bw", 0, 124.09 * 8e6},
	} {
		data, err := os.ReadFile("testdata/" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		r, err := ParseOSU(data, c.bench)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if c.lat > 0 && (r.LatMeanMs == nil || *r.LatMeanMs != c.lat) {
			t.Errorf("%s: latency %v, want %v ms", c.file, r.LatMeanMs, c.lat)
		}
		if r.ThroughputBps != c.bps {
			t.Errorf("%s: throughput %v, want %v", c.file, r.ThroughputBps, c.bps)
		}
	}
	if _, err := ParseOSU([]byte("# OSU MPI Latency Test\n"), "osu_latency"); err == nil {
		t.Error("output with no result row parsed without an error")
	}
	if _, err := ParseOSU(nil, "osu_nope"); err == nil {
		t.Error("unknown benchmark accepted")
	}
}

func TestOSUFlowRunsMPIOnTheDataNetwork(t *testing.T) {
	sc, err := scenario.Parse([]byte(`
name: sync
generator: osu
hosts:
  h1: {ssh: ssh-h1, ip: 10.0.1.2}
  h4: {ssh: ssh-h4, ip: 10.0.4.2}
flows:
  - {from: h1, to: h4}
steps:
  - {streams: 1, bench: osu_latency}
  - {streams: 1, bench: osu_bw, size: 65536}
duration: 10s
warmup: 3s
baseline_duration: 5s
`))
	if err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	f.osu, _ = os.ReadFile("testdata/osu_latency.txt")
	dir := t.TempDir()
	if err := RunSteps(context.Background(), f.exec, sc, dir); err != nil {
		t.Fatal(err)
	}
	// both steps ran over the data IPs, pinned to the fabric interface
	for _, want := range []string{
		"ssh-h1: mpirun -launcher ssh -genv UCX_NET_DEVICES=eth1 -genv UCX_TLS=tcp,self,sm -n 2 -ppn 1 -hosts 10.0.1.2,10.0.4.2 /opt/osu/libexec/osu-micro-benchmarks/mpi/pt2pt/osu_latency -m 8:8 -i 1000 -x 100",
		"ssh-h1: mpirun -launcher ssh -genv UCX_NET_DEVICES=eth1 -genv UCX_TLS=tcp,self,sm -n 2 -ppn 1 -hosts 10.0.1.2,10.0.4.2 /opt/osu/libexec/osu-micro-benchmarks/mpi/pt2pt/osu_bw -m 65536:65536 -i 20 -x 2",
	} {
		if f.count(want) != 1 {
			t.Errorf("%q not run once: %q", want, f.calls)
		}
	}
	if _, err := os.Stat(scenario.ToolPath(dir, "01-streams-1-osu_latency", "h1")); err != nil {
		t.Error(err)
	}
}
