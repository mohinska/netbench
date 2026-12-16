package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gonum.org/v1/plot"
	"gonum.org/v1/plot/plotter"
	"gonum.org/v1/plot/plotutil"
	"gonum.org/v1/plot/vg"

	"netbench/internal/scenario"
)

// chartKeys are drawn over time in report.md, one PNG each.
var chartKeys = []string{"rtt_ms", "RetransSegs", "cpu_busy_pct_max"}

const stepsChart = "throughput_by_step" // charts/throughput_by_step.png: total throughput of every step

// Write saves verdict.json, report.md and charts/*.png into dir.
func Write(dir string, r *scenario.Run, v Verdict) error {
	if err := scenario.WriteJSON(filepath.Join(dir, "verdict.json"), v); err != nil {
		return err
	}
	for _, key := range chartKeys {
		if err := chart(filepath.Join(dir, "charts", key+".png"), key, r); err != nil {
			return fmt.Errorf("chart %s: %w", key, err)
		}
	}
	if err := chartSteps(filepath.Join(dir, "charts", stepsChart+".png"), v); err != nil {
		return fmt.Errorf("chart %s: %w", stepsChart, err)
	}
	return os.WriteFile(filepath.Join(dir, "report.md"), []byte(report(r, v)), 0o644)
}

// Summary is the one-line answer for the terminal and the report.
func Summary(v Verdict) string {
	switch v.Answer {
	case AnswerNetwork:
		return fmt.Sprintf("network is the bottleneck from step %s", v.FromStep)
	case AnswerBandwidth:
		return fmt.Sprintf("the link is saturated from step %s", v.FromStep)
	case AnswerCPU:
		return fmt.Sprintf("host CPU is saturated from step %s: a possible CPU limit (hosts and routers share one CPU on the testbed)", v.FromStep)
	case AnswerScaling:
		return fmt.Sprintf("more load stops adding throughput from step %s, the cause is not identified", v.FromStep)
	case AnswerNone:
		return "no bottleneck found"
	}
	return "not checked: the metrics the rules need were not collected"
}

func report(r *scenario.Run, v Verdict) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# netbench report: %s\n\n", v.Scenario)
	fmt.Fprintf(&b, "## Answer\n\n**%s.**\n\n", strings.ToUpper(Summary(v)[:1])+Summary(v)[1:])
	for _, s := range v.Steps {
		if s.Name != v.FromStep {
			continue
		}
		for _, c := range s.Checks {
			if c.Rule != ruleOf[s.Verdict] {
				continue
			}
			fmt.Fprintf(&b, "Symptom: %s.\n\n", c.Evidence)
			if len(c.Requirements) > 0 {
				fmt.Fprintf(&b, "Requirements this points at (docs/traffic-profiles.md): %s. A host sees only the symptom, not the cause inside the network.\n\n",
					strings.Join(c.Requirements, ", "))
			}
		}
	}

	b.WriteString("## Evidence\n\nEvery rule on every step, compared with the baseline. *Not checked* means the data was missing.\n\n")
	if v.BaselineFrom != "" {
		fmt.Fprintf(&b, "Baseline taken from another run: `%s`.\n\n", v.BaselineFrom)
	}
	b.WriteString("| Step | Streams | Throughput, Gbit/s | Rule | Status | Numbers |\n|---|---:|---:|---|---|---|\n")
	for _, s := range v.Steps {
		for _, c := range s.Checks {
			fmt.Fprintf(&b, "| %s | %d | %.2f | %s | %s | %s |\n", s.Name, s.Streams, s.ThroughputBps/1e9, c.Rule, c.Status, c.Evidence)
		}
	}

	b.WriteString(httpTable(v))
	b.WriteString(mpiTable(v))
	b.WriteString("\n## Throughput by step\n\n")
	fmt.Fprintf(&b, "![%s](charts/%s.png)\n", stepsChart, stepsChart)
	b.WriteString("\n## Metrics over time\n\nAll hosts, baseline and every step on one time axis.\n\n")
	for _, key := range chartKeys {
		fmt.Fprintf(&b, "![%s](charts/%s.png)\n\n", key, key)
	}

	fmt.Fprintf(&b, "## Data\n\nRaw files: `%s` (`baseline/`, `steps/<step>/tool/`, `steps/<step>/metrics/`).\n", r.Dir)
	return b.String()
}

// httpTable lists the request latency of every step that ran wrk2; empty when none did.
func httpTable(v Verdict) string {
	var b strings.Builder
	for _, s := range v.Steps {
		if s.HTTP == nil {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("\n## Request latency by step\n\nwrk2, slowest client. p99/p50 is the scale-free tail measure.\n\n| Step | Requests/s | p50, ms | p95, ms | p99, ms | p99/p50 |\n|---|---:|---:|---:|---:|---:|\n")
		}
		fmt.Fprintf(&b, "| %s | %.0f | %.2f | %.2f | %.2f | %.1f |\n", s.Name, s.HTTP.RPS, s.HTTP.P50Ms, s.HTTP.P95Ms, s.HTTP.P99Ms, s.HTTP.Ratio)
	}
	return b.String()
}

// mpiTable lists the OSU result of every step that ran an OSU benchmark; empty when none did.
func mpiTable(v Verdict) string {
	var b strings.Builder
	for _, s := range v.Steps {
		if s.Bench == "" {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("\n## MPI benchmarks by step\n\nOSU Micro-Benchmarks over MPICH/TCP, two ranks. OSU prints an average only, so there is no tail here.\n\n| Step | Benchmark | Latency, µs | Bandwidth, MB/s |\n|---|---|---:|---:|\n")
		}
		lat, bw := "-", "-"
		if s.LatMeanMs > 0 {
			lat = fmt.Sprintf("%.2f", s.LatMeanMs*1000)
		}
		if s.Bench == "osu_bw" {
			bw = fmt.Sprintf("%.1f", s.ThroughputBps/8e6)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", s.Name, s.Bench, lat, bw)
	}
	return b.String()
}

// chartSteps draws the total throughput of each step, in Gbit/s.
func chartSteps(path string, v Verdict) error {
	names := make([]string, len(v.Steps))
	pts := make(plotter.XYs, len(v.Steps))
	for i, s := range v.Steps {
		names[i], pts[i].X, pts[i].Y = s.Name, float64(i), s.ThroughputBps/1e9
	}
	p := plot.New()
	p.Title.Text = "throughput by step"
	p.Y.Label.Text = "Gbit/s"
	p.Y.Min = 0
	p.NominalX(names...)
	if err := plotutil.AddLinePoints(p, "total", pts); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return p.Save(7*vg.Inch, 3*vg.Inch, path)
}

// chart draws key over time, one line per host.
// ponytail: no vertical lines at step boundaries yet; add when reading long runs gets hard.
func chart(path, key string, r *scenario.Run) error {
	byHost := map[string][]scenario.Sample{}
	add := func(m map[string][]scenario.Sample) {
		for h, ss := range m {
			for _, s := range ss {
				if s.Key == key && h != "_infra" {
					byHost[h] = append(byHost[h], s)
				}
			}
		}
	}
	add(r.Baseline)
	for _, s := range r.Steps {
		add(s.Metrics)
	}

	var t0 time.Time
	for _, ss := range byHost {
		for _, s := range ss {
			if t0.IsZero() || s.TS.Before(t0) {
				t0 = s.TS
			}
		}
	}
	p := plot.New()
	p.Title.Text = key
	p.X.Label.Text = "time, s"
	hosts := make([]string, 0, len(byHost))
	for h := range byHost {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	var lines []any
	for _, h := range hosts {
		ss := byHost[h]
		sort.Slice(ss, func(i, j int) bool { return ss[i].TS.Before(ss[j].TS) })
		xy := make(plotter.XYs, len(ss))
		for i, s := range ss {
			xy[i].X, xy[i].Y = s.TS.Sub(t0).Seconds(), s.Value
		}
		lines = append(lines, h, xy)
	}
	if err := plotutil.AddLines(p, lines...); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return p.Save(7*vg.Inch, 3*vg.Inch, path)
}
