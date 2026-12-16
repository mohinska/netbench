package runner

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"netbench/internal/scenario"
)

// osuBenchmarks: what each OSU benchmark prints and how long a measurement runs. Sizes are in bytes.
// Iterations are chosen so one step takes seconds on 1 Gbit/s, not minutes (osu_bw moves size × window × iterations).
var osuBenchmarks = map[string]struct {
	Dir              string // under osuRoot
	Bandwidth        bool   // prints MB/s instead of µs
	Size             int    // default message size
	Iterations, Warm int
}{
	"osu_latency":  {"pt2pt", false, 8, 1000, 100},
	"osu_bw":       {"pt2pt", true, 1 << 20, 20, 2},
	"osu_alltoall": {"collective", false, 64 << 10, 200, 20},
}

// osuRoot is where the host image installs the benchmarks. Full paths: the ssh session mpirun starts has no image PATH.
const osuRoot = "/opt/osu/libexec/osu-micro-benchmarks/mpi"

var osuRow = regexp.MustCompile(`(?m)^(\d+)\s+([\d.]+)`)

// ParseOSU reads the one table row an OSU benchmark prints for a single message size.
// OSU gives an average only (no percentiles), so for latency benchmarks LatMeanMs is set and LatP99Ms stays nil;
// osu_bw reports MB/s (10^6 bytes), stored as throughput in bit/s.
func ParseOSU(data []byte, bench string) (scenario.ToolResult, error) {
	b, ok := osuBenchmarks[bench]
	if !ok {
		return scenario.ToolResult{}, fmt.Errorf("unknown OSU benchmark %q", bench)
	}
	m := osuRow.FindSubmatch(data)
	if m == nil {
		return scenario.ToolResult{}, errors.New(bench + " output has no result row")
	}
	v, _ := strconv.ParseFloat(string(m[2]), 64)
	if b.Bandwidth {
		return scenario.ToolResult{ThroughputBps: v * 8e6}, nil
	}
	ms := v / 1000
	return scenario.ToolResult{LatMeanMs: &ms}, nil
}

// dataIface is the testbed's fabric interface. MPICH here is built on UCX, which otherwise spreads traffic over every
// interface, including the mgmt network that must never carry load (testbed/README.md).
const dataIface = "eth1"

// osuCmd runs a two-rank benchmark from the first host: rank 0 there, rank 1 on the peer, both addressed by data IP.
func osuCmd(bench string, size, iterations int, fromIP, toIP string) string {
	b := osuBenchmarks[bench]
	if size == 0 {
		size = b.Size
	}
	warm := b.Warm
	if iterations == 0 {
		iterations = b.Iterations
	} else {
		warm = max(1, iterations/10)
	}
	return fmt.Sprintf("mpirun -launcher ssh -genv UCX_NET_DEVICES=%s -genv UCX_TLS=tcp,self,sm -n 2 -ppn 1 -hosts %s,%s %s/%s/%s -m %d:%d -i %d -x %d",
		dataIface, fromIP, toIP, osuRoot, b.Dir, bench, size, size, iterations, warm)
}
