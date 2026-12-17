// Package analyze compares each step of a run with its baseline, applies the
// diagnosis rules and writes verdict.json, report.md and charts.
package analyze

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"gonum.org/v1/gonum/stat"

	"netbench/internal/scenario"
)

// Status of one rule on one step.
type Status string

const (
	Fired      Status = "fired"
	NotFired   Status = "not fired"
	NotChecked Status = "not checked" // the metrics the rule needs were not collected
)

// Answer of the whole run and verdict of one step.
const (
	AnswerNetwork    = "network"
	AnswerBandwidth  = "bandwidth"
	AnswerCPU        = "host cpu"
	AnswerScaling    = "scaling stops" // more load adds no throughput, and no rule says why
	AnswerNone       = "no bottleneck"
	AnswerNotChecked = "not checked"
)

// Thresholds of all rules, relative to the baseline where possible. Starting values, not tuned: docs/results/validation.md documents the spread.
var Thresholds = struct {
	RTTRatio      float64 // step RTT p99 / baseline RTT p99
	RetransPerSec float64 // step minus baseline, segments per second per host
	ProbeLoss     float64 // step minus baseline, fraction of lost probes
	CPUSaturated  float64 // busiest core p99, percent
	CapacityShare float64 // throughput / link capacity at which the link counts as saturated
	ScalingGain   float64 // smaller throughput gain than this after more load = scaling stopped
}{RTTRatio: 2, RetransPerSec: 10, ProbeLoss: 0.05, CPUSaturated: 90, CapacityShare: 0.9, ScalingGain: 0.05}

// Stat summarizes one metric key over all hosts of a step (or of the baseline).
type Stat struct {
	Mean float64 `json:"mean"`
	P99  float64 `json:"p99"`
	N    int     `json:"n"`
}

// HTTPLatency is the request latency of the slowest wrk2 client of a step.
type HTTPLatency struct {
	P50Ms float64 `json:"p50_ms"`
	P95Ms float64 `json:"p95_ms,omitempty"`
	P99Ms float64 `json:"p99_ms"`
	Ratio float64 `json:"p99_over_p50"` // the scale-free tail measure of docs/traffic-profiles.md
	RPS   float64 `json:"requests_per_sec"`
}

type Check struct {
	Rule     string `json:"rule"`
	Status   Status `json:"status"`
	Evidence string `json:"evidence"`
	// Requirements are the entries of docs/traffic-profiles.md whose violation this symptom shows (when fired).
	Requirements []string `json:"requirements,omitempty"`
}

type Step struct {
	Name          string          `json:"name"`
	Streams       int             `json:"streams"`
	Nodes         int             `json:"nodes,omitempty"`       // 0 = all flows
	ThroughputBps float64         `json:"throughput_bps"`        // sum over sending hosts
	HTTP          *HTTPLatency    `json:"http,omitempty"`        // only when a wrk2 flow ran
	Bench         string          `json:"bench,omitempty"`       // OSU benchmark of the step
	LatMeanMs     float64         `json:"lat_mean_ms,omitempty"` // slowest host, for OSU latency benchmarks
	Stats         map[string]Stat `json:"stats"`
	Checks        []Check         `json:"checks"`
	Verdict       string          `json:"verdict"`
}

type Verdict struct {
	Scenario string          `json:"scenario"`
	Answer   string          `json:"answer"`
	FromStep string          `json:"from_step,omitempty"` // first step where the bottleneck shows
	Baseline map[string]Stat `json:"baseline"`
	// BaselineFrom is the run the baseline was taken from, empty when it is the run's own.
	BaselineFrom string `json:"baseline_from,omitempty"`
	Steps        []Step `json:"steps"`
}

const (
	ruleNetwork   = "network: latency / loss"
	ruleBandwidth = "bandwidth: link saturated"
	ruleCPU       = "host cpu: saturated"
	ruleScaling   = "scaling: more load, no more throughput"
)

// ruleOf maps a step verdict to the rule that produced it.
var ruleOf = map[string]string{AnswerNetwork: ruleNetwork, AnswerBandwidth: ruleBandwidth, AnswerCPU: ruleCPU, AnswerScaling: ruleScaling}

// Names of the requirements in docs/traffic-profiles.md that the symptoms of ruleNetwork point at.
const (
	ReqLoss      = "Loss and reordering"
	ReqTail      = "Tail latency and jitter"
	ReqBandwidth = "Bandwidth"
)

func dedup(in []string) []string {
	var out []string
	for _, x := range in {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// Analyze applies the rules to every step of r. In one step the verdict is the first rule that fired, in the order
// bandwidth, host cpu, network, scaling: a saturated link explains its own queueing, and a saturated CPU explains
// a slow stack, so neither is reported as a network problem.
func Analyze(r *scenario.Run) Verdict {
	v := Verdict{Scenario: r.Scenario.Name, Answer: AnswerNotChecked, Baseline: summarize(r.Baseline)}
	capacity := r.Scenario.CapacityBps()
	checked := false
	for i, s := range r.Steps {
		st := Step{Name: s.Name, Streams: s.Streams, Nodes: s.Nodes, Bench: s.Bench, Stats: summarize(s.Metrics)}
		for _, t := range s.Tool {
			st.ThroughputBps += t.ThroughputBps
			if t.LatMeanMs != nil && s.Bench != "" && *t.LatMeanMs > st.LatMeanMs {
				st.LatMeanMs = *t.LatMeanMs
			}
			if t.LatP50Ms != nil && t.LatP99Ms != nil && (st.HTTP == nil || *t.LatP99Ms > st.HTTP.P99Ms) {
				st.HTTP = &HTTPLatency{P50Ms: *t.LatP50Ms, P99Ms: *t.LatP99Ms, RPS: t.RequestsPerSec}
				if *t.LatP50Ms > 0 {
					st.HTTP.Ratio = *t.LatP99Ms / *t.LatP50Ms
				}
				if t.LatP95Ms != nil {
					st.HTTP.P95Ms = *t.LatP95Ms
				}
			}
		}
		netStats := st.Stats
		if s.Bench != "" { // MPI polls for messages: its busy core must not excuse a network symptom
			netStats = maps.Clone(st.Stats)
			delete(netStats, "cpu_busy_pct_max")
		}
		net := networkRule(netStats, v.Baseline)
		bw := bandwidthRule(st.ThroughputBps, capacity)
		cpu := cpuRule(st.Stats)
		if s.Bench != "" { // MPI polls for messages, so a core at 100 % says nothing about a CPU limit
			cpu = Check{Rule: ruleCPU, Status: NotChecked, Evidence: "MPI busy-polls: a busy core is not a CPU limit"}
		}
		var scale Check
		if i == 0 {
			scale = Check{Rule: ruleScaling, Status: NotChecked, Evidence: "first step: nothing to compare with"}
		} else {
			prev := v.Steps[i-1]
			scale = scalingRule(prev.ThroughputBps, st.ThroughputBps, stepLoad(prev, r.Scenario), stepLoad(st, r.Scenario))
		}
		st.Checks = []Check{net, bw, cpu, scale}
		st.Verdict = AnswerNotChecked
		switch {
		case bw.Status == Fired:
			st.Verdict = AnswerBandwidth
		case cpu.Status == Fired && scale.Status != NotFired: // a CPU that is busy while throughput still grows is not the limit yet
			st.Verdict = AnswerCPU
		case net.Status == Fired:
			st.Verdict = AnswerNetwork
		case scale.Status == Fired:
			st.Verdict = AnswerScaling
		case net.Status == NotFired:
			st.Verdict = AnswerNone
		}
		if st.Verdict == AnswerNone {
			checked = true
		} else if st.Verdict != AnswerNotChecked && v.FromStep == "" {
			v.FromStep, v.Answer = s.Name, st.Verdict
		}
		v.Steps = append(v.Steps, st)
	}
	if v.FromStep == "" && checked {
		v.Answer = AnswerNone
	}
	return v
}

// stepLoad is the amount of generated traffic of a step: parallel streams times the senders running.
func stepLoad(st Step, sc *scenario.Scenario) int {
	n := st.Nodes
	if n == 0 {
		n = len(sc.Flows)
	}
	return st.Streams * n
}

// bandwidthRule: throughput reaches CapacityShare of the link capacity given in the scenario.
func bandwidthRule(throughput, capacity float64) Check {
	c := Check{Rule: ruleBandwidth, Status: NotChecked, Evidence: "scenario has no capacity"}
	if capacity <= 0 {
		return c
	}
	share := throughput / capacity
	c.Evidence = fmt.Sprintf("throughput %.2f Gbit/s = %.0f %% of capacity %.2f Gbit/s", throughput/1e9, 100*share, capacity/1e9)
	c.Status = NotFired
	if share >= Thresholds.CapacityShare {
		c.Status, c.Requirements = Fired, []string{ReqBandwidth}
	}
	return c
}

// cpuRule: the busiest core of some host is saturated. On the testbed hosts and routers share one CPU, so this
// can also be the cost of forwarding, not only of the generator.
func cpuRule(s map[string]Stat) Check {
	c := Check{Rule: ruleCPU, Status: NotChecked, Evidence: "no CPU samples"}
	cpu, ok := s["cpu_busy_pct_max"]
	if !ok {
		return c
	}
	c.Evidence = fmt.Sprintf("busiest core p99 %.0f %%", cpu.P99)
	c.Status = NotFired
	if cpu.P99 >= Thresholds.CPUSaturated {
		c.Status = Fired
	}
	return c
}

// scalingRule: the load went up against the previous step but throughput gained less than ScalingGain.
func scalingRule(prevT, t float64, prevLoad, curLoad int) Check {
	c := Check{Rule: ruleScaling, Status: NotFired}
	if curLoad <= prevLoad {
		c.Status, c.Evidence = NotChecked, fmt.Sprintf("load did not grow (%d → %d flows × streams)", prevLoad, curLoad)
		return c
	}
	gain := 0.0
	if prevT > 0 {
		gain = t/prevT - 1
	}
	c.Evidence = fmt.Sprintf("load %d → %d, throughput %.2f → %.2f Gbit/s (%+.0f %%)", prevLoad, curLoad, prevT/1e9, t/1e9, 100*gain)
	if gain < Thresholds.ScalingGain {
		c.Status = Fired
	}
	return c
}

// networkRule: RTT, retransmits or probe loss grow against the baseline while the CPU is not saturated.
func networkRule(s, base map[string]Stat) Check {
	c := Check{Rule: ruleNetwork, Status: NotFired}
	rtt, hasRTT := s["rtt_ms"]
	retr, hasRetr := s["RetransSegs"]
	loss, hasLoss := s["probe_loss"]
	if !hasRTT && !hasRetr && !hasLoss {
		c.Status, c.Evidence = NotChecked, "no RTT, retransmit or probe loss samples"
		return c
	}
	var ev []string
	grew := false
	var reqs []string // requirements the grown symptoms point at
	if hasRTT {
		if b, ok := base["rtt_ms"]; ok && b.P99 > 0 {
			ratio := rtt.P99 / b.P99
			if ratio >= Thresholds.RTTRatio {
				grew, reqs = true, append(reqs, ReqTail)
			}
			ev = append(ev, fmt.Sprintf("RTT p99 %.2f ms vs baseline %.2f ms (×%.1f)", rtt.P99, b.P99, ratio))
		} else {
			ev = append(ev, fmt.Sprintf("RTT p99 %.2f ms, no baseline", rtt.P99))
		}
	}
	if hasRetr {
		b := base["RetransSegs"].Mean
		if retr.Mean-b >= Thresholds.RetransPerSec {
			grew, reqs = true, append(reqs, ReqLoss)
		}
		ev = append(ev, fmt.Sprintf("retrans %.0f/s vs baseline %.0f/s", retr.Mean, b))
	}
	if hasLoss {
		b := base["probe_loss"].Mean
		if loss.Mean-b >= Thresholds.ProbeLoss {
			grew, reqs = true, append(reqs, ReqLoss)
		}
		ev = append(ev, fmt.Sprintf("probe loss %.0f %% vs baseline %.0f %%", 100*loss.Mean, 100*b))
	}
	cpu, hasCPU := s["cpu_busy_pct_max"]
	switch {
	case !hasCPU:
		ev = append(ev, "CPU not checked")
	case cpu.P99 >= Thresholds.CPUSaturated:
		ev = append(ev, fmt.Sprintf("busiest core p99 %.0f %%: CPU saturated, not counted as network", cpu.P99))
		grew = false
	default:
		ev = append(ev, fmt.Sprintf("busiest core p99 %.0f %%", cpu.P99))
	}
	if grew {
		c.Status, c.Requirements = Fired, dedup(reqs)
	}
	c.Evidence = strings.Join(ev, "; ")
	return c
}

// summarize pools the samples of all hosts except _infra, per metric key.
func summarize(byHost map[string][]scenario.Sample) map[string]Stat {
	vals := map[string][]float64{}
	for host, ss := range byHost {
		if host == "_infra" {
			continue
		}
		for _, s := range ss {
			vals[s.Key] = append(vals[s.Key], s.Value)
		}
	}
	out := map[string]Stat{}
	for k, xs := range vals {
		sort.Float64s(xs)
		out[k] = Stat{Mean: stat.Mean(xs, nil), P99: stat.Quantile(0.99, stat.Empirical, xs, nil), N: len(xs)}
	}
	return out
}
