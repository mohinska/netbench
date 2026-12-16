<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/logo-dark.svg">
    <img src="docs/img/logo-light.svg" alt="netbench" width="420">
  </picture>
</h1>

<p align="center">
  <b>Data Center Network Traffic Profiles and Testing.</b><br>
  What data center workloads need from the network, and how much of it can be checked from the end hosts.
</p>

<p align="center">
  <a href="docs/proposal.md"><img src="https://img.shields.io/badge/Есе-читати-2962FF?logo=readdotcv&logoColor=white" alt="Есе"></a>
  <a href="https://docs.google.com/presentation/d/1izi_l7UTY0jyZlwaZx6capNtuTNxQqoQkeKX__L-kFE/edit?usp=sharing"><img src="https://img.shields.io/badge/Презентація-Google_Slides-FBBC04?logo=googleslides&logoColor=white" alt="Презентація"></a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26%2B-00add8?logo=go&logoColor=white" alt="Go 1.26+">
  <img src="https://img.shields.io/badge/platform-Linux-333333?logo=linux&logoColor=white" alt="Linux">
  <img src="https://img.shields.io/badge/testbed-containerlab_+_FRR-5c4ee5" alt="containerlab and FRR">
  <img src="https://img.shields.io/badge/status-proof_of_concept-orange" alt="Proof of concept">
</p>

<p align="center">
  <b>Docs</b>: <a href="docs/traffic-profiles.md">Requirements</a> · <a href="docs/tools.md">Tools</a> · <a href="docs/test-matrix.md">Test matrix</a> · <a href="testbed/README.md">Testbed</a>
  &nbsp;|&nbsp; <b>Results</b>: <a href="docs/results/validation.md">Validation</a> · <a href="docs/results/experiments.md">Experiments</a>
  &nbsp;|&nbsp; <a href="docs/recommendations.md">Recommendations</a>
</p>

Research into what typical data center workloads need from the network: their traffic profiles and the network
requirements (SLA) that follow from them, the tools that reproduce them, and a demo utility, `netbench`, that
shows how some of these requirements and network bottlenecks can be checked from host-side metrics.

## Team

| | Name | GitHub | Owns |
|:-:|---|---|---|
| <img src="https://github.com/mohinska.png?size=80" width="48" alt="mohinska"/> | Maryna Ohinska | [@mohinska](https://github.com/mohinska) | Traffic profiles and network requirements (frontend, cloud-native) · traffic generator analysis · test scenarios · documentation · PoC analysis module · MPI testing |
| <img src="https://github.com/partum55.png?size=80" width="48" alt="partum55"/> | Nazar Mykhailyshchuk | [@partum55](https://github.com/partum55) | Network requirements (AI/HPC, storage) · testbed · traffic generator integration · metric collection · bottleneck detection · profile research · experiments |
| | Together | | Methodology · mixed workloads · PoC calibration · experiments · result analysis |

## Problem

Data centers run AI/HPC, frontend, cloud-native and distributed storage workloads. Each one creates its own
traffic profile: direction, intensity, communication pattern, sensitivity to latency and loss. These
differences affect network performance and make it hard to tell why a workload degrades.

The network is treated as a **black box**. The point of the project is not to build a product but to understand
the real need: what each workload class requires from the network. Those requirements are what lets people
decide how to build, test and evaluate a data center network. The PoC only demonstrates how some of them can
be checked from end-host metrics.

## Network requirements

The main result. For each workload class the requirements follow one chain:
**workload goal → mechanism (why the network affects it) → requirement.** The goal is the metric the workload
optimizes: iteration time for AI/HPC, p99 request latency for frontend, goodput without throughput collapse for
storage, end-to-end request tail for cloud-native.

Every class is described with the same eight requirements: bandwidth, base latency, tail latency and jitter,
loss and reordering, burst / incast tolerance, path balance (ECMP), isolation from other traffic, behaviour on
link failure. Each one has a **target** (metric, statistic, load condition, threshold), a **priority**
(critical / important), the **mechanism and consequence** of violating it, and a **source with status** (fact,
vendor guidance or assumption). Where possible the target is also given in a scale-free form (share of line
rate, loss fraction, tail/median ratio, fan-in degree), because absolute numbers such as 400 Gbit/s per GPU
cannot be reproduced on a 1 Gbit/s testbed. Where a source states no numeric threshold, the document says so.

The class × requirement matrix and the per-class tables are in [docs/traffic-profiles.md](docs/traffic-profiles.md).

## Traffic profiles

The profile is the input that explains why a requirement has its value. It is a formal description of the
traffic of each workload class:

| Workload | Practical part |
|---|---|
| AI/HPC backend (distributed training, HPC) | OSU Micro-Benchmarks over MPI |
| Frontend / HTTP services | wrk2 |
| Distributed storage | iperf3 bulk TCP as a storage-like approximation |
| Cloud-native services | Theory only; wrk2 approximates part of the API traffic |

Each profile is described along these dimensions:

| Dimension | Values |
|---|---|
| Direction | North-South, East-West |
| Communication pattern | One-to-one, one-to-many, many-to-one, all-to-all |
| Flow count | Few flows, many flows |
| Load distribution | Uniform, concentrated, hotspot |
| Time structure | Constant, bursty, periodic, on-off |
| Transfer size | Short flows, long flows, mixed |
| Synchronization | Synchronized, asynchronous |
| Bandwidth demand | Low, moderate, high, near line-rate |
| Latency sensitivity | Latency-sensitive, throughput-oriented |
| Loss sensitivity | Loss-sensitive, loss-tolerant |

For each workload the profile also names what it depends on: application architecture, node count, algorithm,
message size, parallel flow count, synchronization frequency. Sources: technical publications, published
measurements, benchmark results.

## Tools

| Tool | Role |
|---|---|
| OSU Micro-Benchmarks + MPI (MPICH) | AI/HPC-like traffic: latency, bandwidth, all-to-all |
| wrk2 | HTTP load at a fixed rate, latency p50/p95/p99 |
| iperf3 | TCP throughput, parallel flows, background and storage-like traffic, retransmits |
| ping | RTT under load, measured separately from iperf3 |
| tc netem | Injected delay, loss, jitter |
| tc tbf / htb | Bandwidth limits |
| stress-ng | CPU load, to reproduce a host CPU bottleneck |
| GPCNeT | Methodology reference for congestion experiments only, not integrated |

## Test scenarios

Metrics in every scenario: throughput, RTT, tail latency (p50/p95/p99), packet loss, TCP retransmits,
CPU utilization.

### Baseline

- **Transfer between two nodes** (iperf3 + ping): baseline throughput, RTT and CPU.
- **Parallel flows** (iperf3 + ping): how aggregate throughput and RTT change as flows are added.

### Workloads

- **Synchronized communication** (OSU Micro-Benchmarks): AI/HPC-like traffic; latency, bandwidth,
  completion time.
- **HTTP load** (wrk2): frontend traffic; request rate and p50/p95/p99 latency.

### Network conditions

- **Controlled faults** (tc netem + ping): delay, loss and jitter; how RTT, loss and retransmits react.
- **Bandwidth limit** (tc tbf / htb + iperf3): effect of a narrow link on throughput, RTT and retransmits.

### Mixed workloads

Each pair is run alone and together, and the results are compared:

- **AI/HPC + frontend:** how heavy backend traffic affects HTTP latency and throughput.
- **AI/HPC + storage-like (iperf3):** competition for bandwidth.

## PoC utility: netbench

A demo, not a product. It shows how a part of the requirements and bottleneck signs can be checked from host
metrics; it does not try to cover every requirement above.

### Pipeline

![netbench run: seven stages](docs/img/pipeline.png)

| # | Stage | What happens |
|:-:|---|---|
| 1 | Scenario | Load the YAML scenario, validate it |
| 2 | Preflight | SSH to every host, check that the tools exist, copy the `netbench` binary (**not implemented**: `make testbed-push` copies the binary, a missing tool is an SSH error) |
| 3 | Baseline | Agents record metrics with no load (no generator runs) |
| 4 | Load steps | Step up flows and nodes; agents sample every second; `tc` limits applied if the scenario sets them |
| 5 | Collect | Fetch generator output and host metrics over SSH into `results/<run-id>/` |
| 6 | **Analyze** | Deltas against the baseline → rules below → verdict per step and the step where the bottleneck starts |
| 7 | Report | Terminal summary, `verdict.json`, `report.md` with PNG charts |

### Host metrics

The agent reads the kernel's counters directly: CPU (`/proc/stat`), TCP/IP (`/proc/net/snmp`, `netstat`, `softnet_stat`),
interfaces (`/sys/class/net/*/statistics`), cgroup CPU, and RTT and loss from `ping`. The controller also records the CPU
of the Docker host and of the lab containers. Socket statistics (`ss`) are not collected yet.

### Rules

> [!NOTE]
> The utility names symptoms and the likely type of limit. It cannot prove the root cause, because it has no
> access to network internals.

| Observation | Likely limit |
|---|---|
| CPU near 100 %, throughput does not grow | Host CPU |
| Throughput near the link capacity | Bandwidth saturation |
| RTT grows with load | Queue buildup / congestion |
| TCP retransmits grow | Packet loss or delivery problems |
| More flows do not add throughput | Network or host limit (decided by the rows above) |

In one step the first rule that fires gives the verdict, in the order bandwidth, host CPU, network, scaling: a saturated
link explains its own queue, and a busy CPU is counted only while throughput does not grow (MPI busy-polls, so OSU steps
ignore CPU). The bandwidth rule needs `capacity` in the scenario. A constant fault such as netem delay sits in the run's own
baseline; `netbench analyze --baseline <clean run>` takes the baseline from a clean run.

Thresholds are relative to the baseline and live in one table in `internal/analyze`. They are starting values, not tuned:
[docs/results/validation.md](docs/results/validation.md) documents how much a clean run moves.

### Report

Every verdict shows the numbers it is based on, compared with the baseline. Rules that could not be checked are listed as *not checked*, so missing data never looks like the absence of a problem.

### Commands

| Command | Where it runs | Does |
|---|---|---|
| `netbench run <scenario.yaml>` | Controller | Stages 1–7 |
| `netbench agent` | Each host | Metric collection (started by `run`) |
| `netbench analyze [--baseline <run>] <results/run-id>` | Anywhere | Stages 6–7 on saved results |
| `netbench compare <alone-dir>... <together-dir>` | Anywhere | Isolation ratio of each workload alone vs in a mixed run |

## Test environment and validation

### Topology

![Fixed leaf-spine test topology](docs/img/topology.png)

| Property | Value |
|---|---|
| Deployment | [containerlab](https://containerlab.dev): FRR routers, BGP, ECMP over both spines |
| Nodes | 2 spine · 2 leaf · 6 hosts (3 per leaf) · controller |
| Links | 1 Gbit/s |
| Generators and metrics | On the end hosts |

### Validation

The PoC is validated on controlled conditions with a known answer:

| Experiment | Tools | Expected verdict |
|---|---|---|
| CPU saturation | stress-ng + `/proc/stat` | Host CPU |
| Bandwidth limit | tc tbf / htb + iperf3 | Bandwidth saturation |
| Network delay | tc netem + ping | RTT growth |
| Packet loss | tc netem + ping + iperf3 | Loss / retransmits |

## Deliverables

- [x] **Network requirements (SLA):** what each workload class requires from the network, with sources ([docs/traffic-profiles.md](docs/traffic-profiles.md); where the sources give no number it says `TODO` with the reason)
- [x] **Traffic profile taxonomy:** profile of each workload class, with sources
- [x] **Tool comparison matrix:** tools, what they can and cannot do
- [x] **Test scenario matrix:** reproducible scenarios with tools and metrics
- [x] **PoC utility (demo):** runs tests, collects metrics, detects signs of network bottlenecks
- [x] **Experimental reports:** single and mixed scenarios, PoC validation
- [x] **Recommendations:** prioritized list of tests for evaluating data center networks

## Limitations

Hosts and routers share one physical CPU in containerlab, so a "network" verdict can really be a CPU limit. The Docker host CPU is recorded and such verdicts are flagged.
Router forwarding runs in softirq, which is not charged to the router container, so router load is read
from the Docker host softirq CPU, not from per-container CPU (observed on the testbed: container ≤ 0.12 %,
host softirq ≈ 25 % at ~1 Gbit).

- A virtual network differs from a physical one; results are not directly transferable to real hardware.
- Absolute requirement values (for example 400 Gbit/s per GPU) cannot be reproduced at 1 Gbit/s; only the scale-free forms are checked.
- Some sources give no numeric threshold; those cells are `TODO` or marked as assumptions.
- No GPU or RDMA: AI training communication is modeled with CPU-based MPI patterns.
- Six hosts limit the scale of experiments.
- Host CPU and network stack can be the bottleneck themselves.
- Host-side metrics cannot always pinpoint the cause of network degradation.
- Benchmark results depend on system configuration and test parameters.
- Storage-like traffic via iperf3 is a simplified model without real distributed storage mechanisms.
- Cloud-native workloads are studied in theory only.

## Tech

| | |
|---|---|
| Language | Go, one binary `netbench` (Linux only) |
| Platform | Linux; on macOS the utility and topology run in a Linux VM (OrbStack / Docker Desktop) |
| Build and test | `make build` · `make test` |
| Libraries | Go stdlib · `gopkg.in/yaml.v3` · `gonum` (statistics, `gonum/plot` charts) · system `ssh` |

## Project structure

```text
cmd/netbench/         # entry point: netbench run | agent | analyze
internal/scenario/    # scenario YAML and results/ data contract
internal/runner/      # scenario runner (iperf3, ping, OSU, wrk2, stress-ng), stepping flows and nodes
internal/collect/     # metric collection: /proc and /sys counters, ping
internal/analyze/     # baseline comparison, rules, verdict, report
scenarios/            # YAML scenarios from the test matrix
testbed/              # containerlab topology, tc profiles, host images
docs/                 # proposal, profiles, tool and test matrices, results
docs/diagrams/        # diagram sources (HTML) → docs/img/ (PNG)
tasks/                # implementation plan and task list
results/              # measurement output (gitignored)
```

## Documentation

| Document | Contents |
|---|---|
| [docs/proposal.md](docs/proposal.md) | Project proposal (UA) |
| [docs/traffic-profiles.md](docs/traffic-profiles.md) | Network requirements (SLA) and traffic profiles of the four workload classes, with sources |
| [docs/tools.md](docs/tools.md) | Tool comparison: what each tool reproduces and measures, limitations, rejected tools |
| [docs/test-matrix.md](docs/test-matrix.md) | Each requirement → how the demo can check it, or why it cannot |
| [docs/results/validation.md](docs/results/validation.md) | PoC validation: expected vs measured verdicts, spread of a clean run |
| [docs/results/experiments.md](docs/results/experiments.md) | Experiments: single and mixed runs, what they confirmed and what they did not |
| [docs/recommendations.md](docs/recommendations.md) | Which requirements to check first and how, facts vs assumptions |
| [tasks/plan.md](tasks/plan.md) | Implementation plan: architecture, phases, risks |
| [tasks/todo.md](tasks/todo.md) | Task list with acceptance criteria |

## Quick start

```sh
make testbed-up testbed-push                      # leaf-spine of 10 containers (Linux)
testbed/profiles/clean.sh                         # all links 1 Gbit/s
bin/netbench run scenarios/demo-loss.yaml         # clean network: no bottleneck
testbed/profiles/lossy.sh 1                       # add 1 % loss on the uplinks
bin/netbench run scenarios/demo-loss.yaml         # now the verdict is: network
```
