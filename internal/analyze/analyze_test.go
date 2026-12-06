package analyze

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	for _, want := range []string{"## Answer", "## Evidence", "## Metrics over time", "fired", "not fired", "charts/rtt_ms.png"} {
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
