package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"netbench/internal/collect"
	"netbench/internal/scenario"
)

const basePort = 5201

// retryDelay separates connection attempts while the iperf3 server starts (a var so tests can shorten it).
var retryDelay = 300 * time.Millisecond

// RunSteps runs every step of the scenario one after another, without collecting metrics.
func RunSteps(ctx context.Context, ex Exec, sc *scenario.Scenario, runDir string) error {
	if err := checkWholeSeconds(sc); err != nil {
		return err
	}
	for i, st := range sc.Steps {
		if err := runStep(ctx, ex, sc, scenario.StepName(i, st), st, runDir); err != nil {
			return err
		}
	}
	return nil
}

// Run records a baseline with no load, then runs every step with metric agents running on all hosts.
// Metrics land in baseline/metrics/ and steps/<step>/metrics/; infra may be nil.
func Run(ctx context.Context, ex Exec, sc *scenario.Scenario, runDir string, infra *collect.Agent) error {
	if err := checkWholeSeconds(sc); err != nil {
		return err
	}
	wait := func(ctx context.Context) error {
		select {
		case <-time.After(sc.BaselineDuration):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	err := Collect(ctx, ex, sc, infra, func(h string) string { return scenario.BaselineMetricsPath(runDir, h) }, wait)
	if err != nil {
		return fmt.Errorf("baseline: %w", err)
	}
	for i, st := range sc.Steps {
		step := scenario.StepName(i, st)
		err := Collect(ctx, ex, sc, infra, func(h string) string { return scenario.MetricsPath(runDir, step, h) },
			func(ctx context.Context) error { return runStep(ctx, ex, sc, step, st, runDir) })
		if err != nil {
			return err
		}
	}
	return nil
}

func checkWholeSeconds(sc *scenario.Scenario) error {
	if sc.Duration%time.Second != 0 || sc.Warmup%time.Second != 0 {
		return errors.New("iperf3 takes whole seconds: duration and warmup must be a whole number of seconds")
	}
	return nil
}

// runStep runs the flows of one step in parallel and fails if any of them fails.
// For each flow it writes steps/<step>/tool/<sender>.json (ToolResult) and steps/<step>/raw/<sender>.json
// (the generator's own output) under runDir.
func runStep(ctx context.Context, ex Exec, sc *scenario.Scenario, step string, st scenario.Step, runDir string) error {
	sctx, cancel := context.WithTimeout(ctx, sc.Duration+20*time.Second)
	defer cancel()
	flows := sc.Flows
	if st.Nodes > 0 {
		flows = flows[:st.Nodes]
	}
	errs := make([]error, len(flows)+1)
	var wg sync.WaitGroup
	if sc.Stress != nil { // CPU load on one host for as long as the step runs
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := fmt.Sprintf("stress-ng --cpu %d --timeout %ds", sc.Stress.CPU, int(sc.Duration/time.Second))
			if _, err := ex(sctx, sc.Hosts[sc.Stress.Host].SSH, cmd); err != nil {
				errs[len(flows)] = fmt.Errorf("stress-ng on %s: %w", sc.Stress.Host, err)
			}
		}()
	}
	for k, f := range flows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[k] = runFlow(sctx, ex, sc, k, f, st, runDir, step)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("step %s: %w", step, err)
	}
	return nil
}

// runFlow runs one flow with its generator and stores the result under steps/<step>/.
func runFlow(ctx context.Context, ex Exec, sc *scenario.Scenario, k int, f scenario.Flow, st scenario.Step, runDir, step string) error {
	switch g := sc.GeneratorOf(f); g {
	case "iperf3":
		return runIperf3(ctx, ex, sc, k, f, st.Streams, runDir, step)
	case "wrk2":
		return runWrk2(ctx, ex, sc, f, st, runDir, step)
	case "osu":
		return runOSU(ctx, ex, sc, f, st, runDir, step)
	default:
		return fmt.Errorf("%s -> %s: generator %q has no runner", f.From, f.To, g)
	}
}

// runWrk2 makes sure nginx runs on the receiver, then drives it from the sender at the step's request rate.
func runWrk2(ctx context.Context, ex Exec, sc *scenario.Scenario, f scenario.Flow, st scenario.Step, runDir, step string) error {
	from, to := sc.Hosts[f.From], sc.Hosts[f.To]
	if out, err := ex(ctx, to.SSH, nginxUp); err != nil {
		return fmt.Errorf("%s -> %s: start nginx on %s: %w: %s", f.From, f.To, f.To, err, bytes.TrimSpace(out))
	}
	out, err := ex(ctx, from.SSH, wrk2Cmd(to.IP, st.Streams, st.RPS, int(sc.Duration/time.Second)))
	if err != nil {
		return fmt.Errorf("%s -> %s: wrk2: %w: %s", f.From, f.To, err, bytes.TrimSpace(out))
	}
	res, err := ParseWrk2(out)
	if err != nil {
		return fmt.Errorf("%s -> %s: %w", f.From, f.To, err)
	}
	return saveResult(runDir, step, f.From, out, res)
}

// runOSU runs one OSU benchmark between the two hosts of the flow, started from the sender.
func runOSU(ctx context.Context, ex Exec, sc *scenario.Scenario, f scenario.Flow, st scenario.Step, runDir, step string) error {
	from, to := sc.Hosts[f.From], sc.Hosts[f.To]
	out, err := ex(ctx, from.SSH, osuCmd(st.Bench, st.Size, st.Iterations, from.IP, to.IP))
	if err != nil {
		return fmt.Errorf("%s -> %s: %s: %w: %s", f.From, f.To, st.Bench, err, bytes.TrimSpace(out))
	}
	res, err := ParseOSU(out, st.Bench)
	if err != nil {
		return fmt.Errorf("%s -> %s: %w", f.From, f.To, err)
	}
	return saveResult(runDir, step, f.From, out, res)
}

// saveResult writes the generator's own output (raw/) and the parsed result (tool/) of the sending host.
func saveResult(runDir, step, host string, raw []byte, res scenario.ToolResult) error {
	path := filepath.Join(runDir, "steps", step, "raw", host+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return err
	}
	return scenario.WriteJSON(scenario.ToolPath(runDir, step, host), res)
}

// runIperf3 starts an iperf3 server on the receiver, runs the client on the sender and stores the result.
// Each flow has its own port, so several senders can target one receiver (incast).
func runIperf3(ctx context.Context, ex Exec, sc *scenario.Scenario, k int, f scenario.Flow, streams int, runDir, step string) error {
	from, to := sc.Hosts[f.From], sc.Hosts[f.To]
	port := basePort + k

	srvDone := make(chan error, 1)
	go func() { _, err := ex(ctx, to.SSH, fmt.Sprintf("iperf3 -s -1 -p %d", port)); srvDone <- err }()
	defer func() { // the one-off server stays up if the client never connected; [i] keeps pkill from matching itself
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ex(cctx, to.SSH, fmt.Sprintf("pkill -f '[i]perf3 -s -1 -p %d'", port))
	}()

	cmd := fmt.Sprintf("iperf3 -c %s -p %d -P %d -t %d -O %d -J",
		to.IP, port, streams, int((sc.Duration-sc.Warmup)/time.Second), int(sc.Warmup/time.Second))
	if sc.Rate != "" {
		cmd += " -b " + sc.Rate
	}
	var out []byte
	var err error
	for try := 0; try < 10; try++ {
		out, err = ex(ctx, from.SSH, cmd)
		if err == nil || !bytes.Contains(out, []byte("Connection refused")) { // server not listening yet
			break
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s -> %s: %w", f.From, f.To, ctx.Err())
		case <-time.After(retryDelay):
		}
	}
	if err != nil {
		if msg := iperf3Error(out); msg != "" {
			err = fmt.Errorf("iperf3: %s (%w)", msg, err)
		}
		select {
		case serr := <-srvDone:
			if serr != nil {
				err = errors.Join(err, fmt.Errorf("server on %s: %w", f.To, serr))
			}
		default:
		}
		return fmt.Errorf("%s -> %s: %w", f.From, f.To, err)
	}
	res, err := ParseIperf3(out)
	if err != nil {
		return fmt.Errorf("%s -> %s: %w", f.From, f.To, err)
	}
	return saveResult(runDir, step, f.From, out, res)
}
