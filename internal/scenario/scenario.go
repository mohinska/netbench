// Package scenario is the data contract of netbench: the scenario YAML that
// drives a run and the layout of results/<run-id>/ that every module reads
// or writes. See results.go for the results side.
package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Scenario describes one run: what to generate, between which hosts, with how many streams.
type Scenario struct {
	Name      string          `yaml:"name"`
	Generator string          `yaml:"generator"` // see generators
	Hosts     map[string]Host `yaml:"hosts"`
	Flows     []Flow          `yaml:"flows"`
	Steps     []Step          `yaml:"steps"`
	// Duration is the length of each step; Warmup is the part of it that is not measured.
	Duration         time.Duration `yaml:"duration"`
	Warmup           time.Duration `yaml:"warmup"`
	BaselineDuration time.Duration `yaml:"baseline_duration"` // metrics with no load
	// Rate caps each stream (iperf3 -b), e.g. "300M". Empty = as fast as the path allows.
	// A capped run stays below link capacity, so a bandwidth-saturation queue does not mask other symptoms.
	Rate string `yaml:"rate"`
	// Capacity is the bit rate of the narrowest link on the path, e.g. "1G" or "200M" under a tbf profile.
	// The bandwidth rule compares throughput with it; empty = the rule is not checked.
	Capacity string `yaml:"capacity"`
	// Stress runs stress-ng on one host during every step, to load its CPU next to the generator.
	Stress *Stress `yaml:"stress"`
}

// Stress is stress-ng --cpu CPU on Host for the length of a step.
type Stress struct {
	Host string `yaml:"host"`
	CPU  int    `yaml:"cpu"`
}

// CapacityBps is Capacity in bit/s, 0 if unset.
func (s *Scenario) CapacityBps() float64 {
	n, _ := strconv.ParseFloat(strings.TrimRight(s.Capacity, "KMG"), 64)
	switch {
	case strings.HasSuffix(s.Capacity, "K"):
		n *= 1e3
	case strings.HasSuffix(s.Capacity, "M"):
		n *= 1e6
	case strings.HasSuffix(s.Capacity, "G"):
		n *= 1e9
	}
	return n
}

// Host is reached over SSH on the mgmt network; load and probes use IP on the data network.
type Host struct {
	SSH string `yaml:"ssh"`
	IP  string `yaml:"ip"`
}

// Flow is one sender -> receiver pair, by host name.
type Flow struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
	// Generator overrides the scenario's generator for this flow, so one step can mix workloads.
	Generator string `yaml:"generator"`
}

// GeneratorOf is the generator of flow f: its own, or the scenario's.
func (s *Scenario) GeneratorOf(f Flow) string {
	if f.Generator != "" {
		return f.Generator
	}
	return s.Generator
}

// Step is one load level of a stepped run.
type Step struct {
	Streams int `yaml:"streams"`
	// Nodes is how many of the flows run in this step (the first N of Scenario.Flows); 0 = all of them.
	// With several senders into one receiver it is the fan-in of an incast.
	Nodes int `yaml:"nodes"`
	// RPS is the request rate of wrk2 flows (wrk2 -R); Streams is then the number of connections.
	RPS int `yaml:"rps"`
	// Bench and Size pick the OSU benchmark of an osu flow and its message size in bytes (0 = the benchmark's default).
	Bench string `yaml:"bench"`
	Size  int    `yaml:"size"`
	// Iterations overrides the OSU iteration count (0 = the benchmark's default), to keep a benchmark running
	// as long as the other flows of a mixed step.
	Iterations int `yaml:"iterations"`
}

var rateRE = regexp.MustCompile(`^[1-9][0-9]*[KMG]?$`)

// generators known to the runner. ponytail: new generators are added together with their runners.
var generators = map[string]bool{"iperf3": true, "wrk2": true, "osu": true}

// OSUBenchmarks are the benchmarks a step of an osu flow can name.
var OSUBenchmarks = map[string]bool{"osu_latency": true, "osu_bw": true, "osu_alltoall": true}

// Load reads and validates a scenario file.
func Load(path string) (*Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Parse decodes scenario YAML (unknown fields are an error) and validates it.
func Parse(data []byte) (*Scenario, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var s Scenario
	if err := dec.Decode(&s); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("empty scenario")
		}
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

func (s *Scenario) usesGenerator(g string) bool {
	for _, f := range s.Flows {
		if s.GeneratorOf(f) == g {
			return true
		}
	}
	return false
}

// Validate reports every problem found, each naming its field.
func (s *Scenario) Validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if s.Name == "" {
		bad("name: required")
	}
	if !generators[s.Generator] {
		bad("generator: %q is not supported", s.Generator)
	}
	if len(s.Hosts) == 0 {
		bad("hosts: at least one required")
	}
	for name, h := range s.Hosts {
		if h.SSH == "" {
			bad("hosts.%s.ssh: required", name)
		}
		if net.ParseIP(h.IP) == nil {
			bad("hosts.%s.ip: %q is not an IP address", name, h.IP)
		}
	}
	if len(s.Flows) == 0 {
		bad("flows: at least one required")
	}
	sender := map[string]int{} // results are stored per sending host, so a host can send only one flow
	for i, f := range s.Flows {
		if j, ok := sender[f.From]; ok {
			bad("flows[%d].from: host %q already sends in flows[%d]", i, f.From, j)
		}
		sender[f.From] = i
		if f.Generator != "" && !generators[f.Generator] {
			bad("flows[%d].generator: %q is not supported", i, f.Generator)
		}
		for field, host := range map[string]string{"from": f.From, "to": f.To} {
			if _, ok := s.Hosts[host]; !ok {
				bad("flows[%d].%s: unknown host %q", i, field, host)
			}
		}
		if f.From == f.To {
			bad("flows[%d]: from and to are the same host %q", i, f.From)
		}
	}
	if len(s.Steps) == 0 {
		bad("steps: at least one required")
	}
	for i, st := range s.Steps {
		if st.Streams <= 0 {
			bad("steps[%d].streams: must be > 0", i)
		}
		if st.RPS < 0 {
			bad("steps[%d].rps: must be >= 0", i)
		}
		if s.usesGenerator("osu") && !OSUBenchmarks[st.Bench] {
			bad("steps[%d].bench: %q is not an OSU benchmark here (osu_latency, osu_bw, osu_alltoall)", i, st.Bench)
		}
		if st.Size < 0 || st.Iterations < 0 {
			bad("steps[%d].size and iterations: must be >= 0", i)
		}
		if st.RPS == 0 && s.usesGenerator("wrk2") {
			bad("steps[%d].rps: required when a flow uses wrk2", i)
		}
		if st.Nodes < 0 || st.Nodes > len(s.Flows) {
			bad("steps[%d].nodes: must be between 0 and the number of flows (%d)", i, len(s.Flows))
		}
	}
	if s.Duration <= 0 {
		bad("duration: must be > 0")
	}
	if s.Warmup < 0 || (s.Duration > 0 && s.Warmup >= s.Duration) {
		bad("warmup: must be >= 0 and shorter than duration")
	}
	if s.BaselineDuration <= 0 {
		bad("baseline_duration: must be > 0")
	}
	if s.Rate != "" && !rateRE.MatchString(s.Rate) { // it ends up in a shell command on the host
		bad("rate: %q must look like 300M (digits and K, M or G)", s.Rate)
	}
	if st := s.Stress; st != nil {
		if _, ok := s.Hosts[st.Host]; !ok {
			bad("stress.host: unknown host %q", st.Host)
		}
		if st.CPU <= 0 {
			bad("stress.cpu: must be > 0")
		}
	}
	if s.Capacity != "" && !rateRE.MatchString(s.Capacity) {
		bad("capacity: %q must look like 1G (digits and K, M or G)", s.Capacity)
	}
	return errors.Join(errs...)
}
