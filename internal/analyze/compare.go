package analyze

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"

	"netbench/internal/scenario"
)

// Change is one metric of one sending host in one step, alone and together with the other workloads.
type Change struct {
	Step, Host, Metric string
	Alone, Together    float64
	// Ratio is the isolation ratio: 1.0 = no interference, 0.2 = five times worse.
	// For a time (latency) it is alone/together, for a rate (throughput) it is together/alone.
	Ratio float64
}

// Compare lines up the tool results of a mixed run (together) with runs where its workloads ran separately (alone).
// Steps are matched by position and sending host; a host that appears in no alone run is skipped.
func Compare(alone []*scenario.Run, together *scenario.Run) []Change {
	var out []Change
	gen := map[string]string{} // sending host -> its generator
	for _, f := range together.Scenario.Flows {
		gen[f.From] = together.Scenario.GeneratorOf(f)
	}
	for i, st := range together.Steps {
		hosts := make([]string, 0, len(st.Tool))
		for h := range st.Tool {
			hosts = append(hosts, h)
		}
		sort.Strings(hosts)
		for _, h := range hosts {
			t := st.Tool[h]
			a, ok := findAlone(alone, i, h)
			if !ok {
				continue
			}
			add := func(metric string, alone, together float64, isTime bool) {
				if alone <= 0 || together <= 0 {
					return
				}
				r := together / alone
				if isTime {
					r = alone / together
				}
				out = append(out, Change{st.Name, h, metric, alone, together, r})
			}
			// each generator reports different things: iperf3 a TCP RTT, wrk2 request latency, OSU an MPI latency or bandwidth
			switch gen[h] {
			case "iperf3":
				add("throughput, Gbit/s", a.ThroughputBps/1e9, t.ThroughputBps/1e9, false)
				if a.LatMeanMs != nil && t.LatMeanMs != nil {
					add("TCP RTT mean, ms", *a.LatMeanMs, *t.LatMeanMs, true)
				}
			case "wrk2":
				add("requests/s", a.RequestsPerSec, t.RequestsPerSec, false)
				if a.LatP50Ms != nil && t.LatP50Ms != nil {
					add("request p50, ms", *a.LatP50Ms, *t.LatP50Ms, true)
				}
				if a.LatP99Ms != nil && t.LatP99Ms != nil {
					add("request p99, ms", *a.LatP99Ms, *t.LatP99Ms, true)
				}
			case "osu":
				if st.Bench == "osu_bw" {
					add("MPI bandwidth, MB/s", a.ThroughputBps/8e6, t.ThroughputBps/8e6, false)
				} else if a.LatMeanMs != nil && t.LatMeanMs != nil {
					add("MPI latency, µs", *a.LatMeanMs*1000, *t.LatMeanMs*1000, true)
				}
			}
		}
	}
	return out
}

func findAlone(alone []*scenario.Run, step int, host string) (scenario.ToolResult, bool) {
	for _, r := range alone {
		if step < len(r.Steps) {
			if t, ok := r.Steps[step].Tool[host]; ok {
				return t, true
			}
		}
	}
	return scenario.ToolResult{}, false
}

// WriteChanges prints the comparison as a table.
func WriteChanges(w io.Writer, cs []Change) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "step\thost\tmetric\talone\ttogether\tisolation ratio")
	for _, c := range cs {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%.3g\t%.3g\t%.2f\n", c.Step, c.Host, c.Metric, c.Alone, c.Together, c.Ratio)
	}
	tw.Flush()
}
