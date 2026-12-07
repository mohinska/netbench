package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		out  string // substring expected in stdout+stderr
	}{
		{nil, 2, "usage"},
		{[]string{"--help"}, 0, "analyze"},
		{[]string{"run"}, 2, "usage: netbench run"},
		{[]string{"agent"}, 2, "usage: netbench agent"},
		{[]string{"analyze"}, 2, "usage: netbench analyze"},
		{[]string{"bogus"}, 2, "unknown command"},
	} {
		var out, errb bytes.Buffer
		if got := run(c.args, &out, &errb); got != c.code {
			t.Errorf("run(%v) = %d, want %d", c.args, got, c.code)
		}
		if !strings.Contains(out.String()+errb.String(), c.out) {
			t.Errorf("run(%v) output lacks %q: %q", c.args, c.out, out.String()+errb.String())
		}
	}
}

func TestAnalyzeCmd(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/runs/network")); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"analyze", dir}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, want := range []string{"02-streams-4", "network is the bottleneck", "report.md"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if _, err := os.Stat(dir + "/report.md"); err != nil {
		t.Error(err)
	}
}

func TestAnalyzeBaselineFlag(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/runs/demo-delay")); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"analyze", "--baseline", "../../testdata/runs/demo-clean", dir}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "network is the bottleneck") {
		t.Errorf("output lacks the network verdict:\n%s", out.String())
	}
	if code := run([]string{"analyze", "--baseline", "no-such-dir", dir}, &out, &errb); code != 1 {
		t.Errorf("missing baseline run: exit %d, want 1", code)
	}
}

func TestCompareCmd(t *testing.T) {
	var out, errb bytes.Buffer
	base := "../../testdata/runs/"
	if code := run([]string{"compare", base + "mixed-ai-alone", base + "mixed-frontend-alone", base + "mixed-ai-frontend"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, want := range []string{"isolation ratio", "MPI latency", "request p99"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if code := run([]string{"compare", base + "mixed-ai-frontend"}, &out, &errb); code != 2 {
		t.Errorf("one directory: exit %d, want 2", code)
	}
}
