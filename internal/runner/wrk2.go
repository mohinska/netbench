package runner

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"netbench/internal/scenario"
)

var (
	wrkPercentile = regexp.MustCompile(`(?m)^\s*(\d+\.\d+)%\s+([\d.]+)(us|ms|s)\s*$`)
	wrkSpectrum   = regexp.MustCompile(`(?m)^\s*([\d.]+)\s+(\d\.\d+)\s+\d+\s+(?:[\d.]+|inf)\s*$`)
	wrkRate       = regexp.MustCompile(`(?m)^Requests/sec:\s+([\d.]+)`)
	wrkTransfer   = regexp.MustCompile(`(?m)^Transfer/sec:\s+([\d.]+)(B|KB|MB|GB)`)
	wrkBad        = regexp.MustCompile(`(?m)^(unable to connect.*|Non-2xx or 3xx responses: \d+|Socket errors:.*)$`)
)

func toMs(v float64, unit string) float64 {
	switch unit {
	case "us":
		return v / 1000
	case "s":
		return v * 1000
	}
	return v
}

// ParseWrk2 turns the text output of `wrk2 --latency` into a ToolResult: p50 and p99 from the latency distribution,
// p95 from the percentile spectrum (the summary skips it), the achieved request rate, and the transfer rate as throughput.
// Connect errors, socket errors and non-2xx answers are errors, not results.
func ParseWrk2(data []byte) (scenario.ToolResult, error) {
	if m := wrkBad.FindSubmatch(data); m != nil {
		return scenario.ToolResult{}, errors.New("wrk2: " + string(m[1]))
	}
	pct := map[string]float64{}
	for _, m := range wrkPercentile.FindAllSubmatch(data, -1) {
		v, _ := strconv.ParseFloat(string(m[2]), 64)
		pct[string(m[1])] = toMs(v, string(m[3]))
	}
	p50, ok50 := pct["50.000"]
	p99, ok99 := pct["99.000"]
	rate := wrkRate.FindSubmatch(data)
	if !ok50 || !ok99 || rate == nil {
		return scenario.ToolResult{}, errors.New("wrk2 output has no latency distribution or request rate")
	}
	res := scenario.ToolResult{LatP50Ms: &p50, LatP99Ms: &p99}
	res.RequestsPerSec, _ = strconv.ParseFloat(string(rate[1]), 64)
	for _, m := range wrkSpectrum.FindAllSubmatch(data, -1) { // first row at or above the 95th percentile
		if p, _ := strconv.ParseFloat(string(m[2]), 64); p >= 0.95 {
			v, _ := strconv.ParseFloat(string(m[1]), 64)
			res.LatP95Ms = &v
			break
		}
	}
	if m := wrkTransfer.FindSubmatch(data); m != nil { // wrk counts KB, MB, GB as powers of 1024
		v, _ := strconv.ParseFloat(string(m[1]), 64)
		mult := map[string]float64{"B": 1, "KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30}[string(m[2])]
		res.ThroughputBps = v * mult * 8
	}
	return res, nil
}

// wrk2Cmd is the client command line: -c connections, -R requests per second, one thread.
func wrk2Cmd(ip string, connections, rps int, seconds int) string {
	return fmt.Sprintf("wrk2 -t1 -c%d -d%ds -R%d --latency http://%s:8080/", connections, seconds, rps, ip)
}

// nginxUp starts the host's nginx unless it already runs (flows of one step may share a server).
// ponytail: the server is never stopped; it idles on :8080 until the testbed is redeployed.
const nginxUp = `sh -c 'kill -0 $(cat /run/nginx-netbench.pid 2>/dev/null) 2>/dev/null || nginx -c /etc/nginx/nginx.conf'`
