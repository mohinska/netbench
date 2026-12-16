// Command netbench runs data center traffic profiles on a black-box network
// and reports whether the network is the bottleneck.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"text/tabwriter"
	"time"

	"netbench/internal/analyze"
	"netbench/internal/collect"
	"netbench/internal/runner"
	"netbench/internal/scenario"
)

const usage = `usage: netbench <command>

commands:
  run <scenario.yaml>     run a scenario (controller)
  agent                   collect host metrics (started by run)
  compare <alone-dir>... <together-dir>
                          isolation ratio of each workload run alone vs in the mixed run
  analyze [--baseline <results/dir>] <results/dir>
                          analyze saved results (--baseline: take the no-load baseline from another run)
`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "run":
		return runCmd(args[1:], stdout, stderr)
	case "agent":
		return agentCmd(args[1:], stderr)
	case "analyze":
		return analyzeCmd(args[1:], stdout, stderr)
	case "compare":
		return compareCmd(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "netbench: unknown command %q\n\n%s", args[0], usage)
	return 2
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// runCmd loads a scenario, runs its steps on the testbed and prints what each host got.
// ponytail: no preflight, no analysis yet (T6); the netbench binary must already be on the hosts (make testbed-push).
func runCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	key := fs.String("key", "testbed/.ssh/id_ed25519", "SSH key for the testbed hosts")
	out := fs.String("out", "results", "directory for run results")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: netbench run [--key file] [--out dir] <scenario.yaml>")
		return 2
	}
	sc, err := scenario.Load(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, "netbench:", err)
		return 1
	}
	dir := filepath.Join(*out, time.Now().Format("2006-01-02_150405"))
	raw, _ := os.ReadFile(fs.Arg(0))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(stderr, "netbench:", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(dir, scenario.ScenarioFile), raw, 0o644); err != nil {
		fmt.Fprintln(stderr, "netbench:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Fprintf(stdout, "%s: %d steps, results in %s\n", sc.Name, len(sc.Steps), dir)
	warn := func(m string) { fmt.Fprintln(stderr, "netbench: warning:", m) }
	infra := collect.NewInfra(ctx, "clab-netbench-", warn)
	if err := runner.Run(ctx, runner.SSH{Key: *key}.Exec, sc, dir, infra); err != nil {
		fmt.Fprintln(stderr, "netbench:", err)
		return 1
	}
	if err := analyzeDir(dir, "", stdout); err != nil {
		fmt.Fprintln(stderr, "netbench:", err)
		return 1
	}
	return 0
}

// agentCmd samples this host once per interval and writes JSON lines until it gets SIGINT/SIGTERM.
// It is started on the testbed hosts by `netbench run`.
func agentCmd(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("agent", flag.ContinueOnError)
	fs.SetOutput(stderr)
	hostname, _ := os.Hostname()
	host := fs.String("host", hostname, "host label written into every sample")
	peer := fs.String("peer", "", "data IP to ping every interval (empty = no probe)")
	outPath := fs.String("out", "", "output file (JSON lines)")
	interval := fs.Duration("interval", time.Second, "sampling interval")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *outPath == "" {
		fmt.Fprintln(stderr, "usage: netbench agent --out file [--host name] [--peer ip] [--interval 1s]")
		return 2
	}
	f, err := os.Create(*outPath)
	if err != nil {
		fmt.Fprintln(stderr, "netbench:", err)
		return 1
	}
	defer f.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a := &collect.Agent{Host: *host, Peer: *peer, FS: os.DirFS("/"),
		Warn: func(m string) { fmt.Fprintln(stderr, "netbench agent: warning:", m) }}
	if err := a.Run(ctx, f, *interval); err != nil {
		fmt.Fprintln(stderr, "netbench:", err)
		return 1
	}
	return 0
}

// compareCmd prints, for each workload of a mixed run, how it did alone and together.
func compareCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "usage: netbench compare <alone-dir>... <together-dir>")
		return 2
	}
	var runs []*scenario.Run
	for _, d := range args {
		r, err := scenario.LoadRun(d)
		if err != nil {
			fmt.Fprintf(stderr, "netbench compare: %v\n", err)
			return 1
		}
		runs = append(runs, r)
	}
	cs := analyze.Compare(runs[:len(runs)-1], runs[len(runs)-1])
	if len(cs) == 0 {
		fmt.Fprintln(stderr, "netbench compare: no sending host appears in both an alone run and the mixed run")
		return 1
	}
	analyze.WriteChanges(stdout, cs)
	return 0
}

// analyzeCmd runs stages 6-7 on a saved run directory and writes the report next to the data.
func analyzeCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)
	base := fs.String("baseline", "", "run whose no-load baseline replaces this run's (a constant fault, e.g. netem delay, is already in the run's own baseline)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: netbench analyze [--baseline <results/run-id>] <results/run-id>")
		return 2
	}
	if err := analyzeDir(fs.Arg(0), *base, stdout); err != nil {
		fmt.Fprintf(stderr, "netbench analyze: %v\n", err)
		return 1
	}
	return 0
}

// analyzeDir loads a run, writes verdict.json, report.md and charts, and prints the table and the answer.
// `run` and `analyze` share it, so a fresh run and a saved one give the same output.
// A non-empty baseline is another run whose no-load baseline replaces the run's own.
func analyzeDir(dir, baseline string, stdout io.Writer) error {
	r, err := scenario.LoadRun(dir)
	if err != nil {
		return err
	}
	if baseline != "" {
		b, err := scenario.LoadRun(baseline)
		if err != nil {
			return fmt.Errorf("baseline run: %w", err)
		}
		r.Baseline = b.Baseline
	}
	v := analyze.Analyze(r)
	v.BaselineFrom = baseline
	if err := analyze.Write(dir, r, v); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "step\tstreams\tGbit/s\tRTT p99\tHTTP p99\tretrans/s\tCPU max\tverdict")
	for _, s := range v.Steps {
		http := "-"
		if s.HTTP != nil {
			http = fmt.Sprintf("%.2f ms", s.HTTP.P99Ms)
		}
		fmt.Fprintf(tw, "%s\t%d\t%.2f\t%.2f ms\t%s\t%.0f\t%.0f %%\t%s\n", s.Name, s.Streams, s.ThroughputBps/1e9,
			s.Stats["rtt_ms"].P99, http, s.Stats["RetransSegs"].Mean, s.Stats["cpu_busy_pct_max"].P99, s.Verdict)
	}
	tw.Flush()
	fmt.Fprintf(stdout, "\nRESULT  %s\nreport: %s\n", analyze.Summary(v), filepath.Join(dir, "report.md"))
	return nil
}
