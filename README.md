# Data Center Network Traffic Profiles and Testing

Research of the network traffic profiles of typical data center workloads, the tools that reproduce them,
and a PoC utility, `netbench`, that checks whether host-side metrics can tell a network bottleneck from a
problem on the hosts themselves.

## Team

| | Name | GitHub | Owns |
|:-:|---|---|---|
| <img src="https://github.com/mohinska.png?size=80" width="48" alt="mohinska"/> | Maryna Ohinska | [@mohinska](https://github.com/mohinska) | Traffic profiles and workload taxonomy · traffic generator analysis · test scenarios · documentation · PoC analysis module · MPI testing |
| <img src="https://github.com/partum55.png?size=80" width="48" alt="partum55"/> | Nazar Mykhailyshchuk | [@partum55](https://github.com/partum55) | Testbed · traffic generator integration · metric collection · bottleneck detection · profile research · experiments |
| | Together | | Methodology · mixed workloads · PoC calibration · experiments · result analysis |

## Problem

Data centers run AI/HPC, frontend, cloud-native and distributed storage workloads. Each one creates its own
traffic profile: direction, intensity, communication pattern, sensitivity to latency and loss. These
differences affect network performance and make it hard to tell why a workload degrades.

The network is treated as a **black box**. So the project studies the typical profiles and checks how, from
end-host metrics alone, to tell network limits apart from limits of the compute nodes.

> [!IMPORTANT]
> **Goal.** Describe the traffic profiles of the main data center workloads, choose tools that reproduce them,
> and check whether network bottlenecks can be detected from end-host metrics.

## Traffic profiles

The main result is a formal description of the traffic profile of each workload class:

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
| OSU Micro-Benchmarks + MPI (MVAPICH) | AI/HPC-like traffic: latency, bandwidth, all-to-all |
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

### Pipeline

![netbench run: seven stages](docs/img/pipeline.png)

| # | Stage | What happens |
|:-:|---|---|
| 1 | Scenario | Load the YAML scenario, validate it |
| 2 | Preflight | SSH to every host, check that the tools exist, copy the `netbench` binary |
| 3 | Baseline | Agents record metrics with no load, plus one minimal (1-flow) generator run |
| 4 | Load steps | Step up flows and nodes; agents sample every second; `tc` limits applied if the scenario sets them |
| 5 | Collect | `scp` generator output and host metrics into `results/<run-id>/` |
| 6 | **Analyze** | Deltas against the baseline → rules below → verdict per step and the step where the bottleneck starts |
| 7 | Report | Terminal summary, `verdict.json`, `report.md` with PNG charts |

### Host metrics

CPU (`mpstat`), sockets (`ss`), TCP/IP counters (`nstat`), interface counters (`ip -s link`),
RTT and loss (`ping`).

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

Thresholds are relative to the baseline and live in one table in `internal/analyze`; they are tuned on
the validation runs.

### Report

Every verdict shows the numbers it is based on, compared with the baseline. Rules that could not be checked are listed as *not checked*, so missing data never looks like the absence of a problem.

### Commands

| Command | Where it runs | Does |
|---|---|---|
| `netbench run <scenario.yaml>` | Controller | Stages 1–7 |
| `netbench agent` | Each host | Metric collection (started by `run`) |
| `netbench analyze <results/run-id>` | Anywhere | Stages 6–7 on saved results |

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
| CPU saturation | stress-ng + mpstat | Host CPU |
| Bandwidth limit | tc tbf / htb + iperf3 | Bandwidth saturation |
| Network delay | tc netem + ping | RTT growth |
| Packet loss | tc netem + ping + iperf3 | Loss / retransmits |

## Deliverables

- [ ] **Traffic profile taxonomy:** profile of each workload class, with sources
- [ ] **Tool comparison matrix:** tools, what they can and cannot do
- [ ] **Test scenario matrix:** reproducible scenarios with tools and metrics
- [ ] **PoC utility:** runs tests, collects metrics, detects signs of network bottlenecks
- [ ] **Experimental reports:** single and mixed scenarios, PoC validation
- [ ] **Recommendations:** prioritized list of tests for evaluating data center networks

## Limitations

Hosts and routers share one physical CPU in containerlab, so a "network" verdict can really be a CPU limit. The Docker host CPU is recorded and such verdicts are flagged.
Router forwarding runs in softirq, which is not charged to the router container, so router load is read
from the Docker host softirq CPU, not from per-container CPU (observed on the testbed: container ≤ 0.12 %,
host softirq ≈ 25 % at ~1 Gbit).

- A virtual network differs from a physical one; results are not directly transferable to real hardware.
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
| Libraries | Go stdlib · `gopkg.in/yaml.v3` · `gonum` (statistics, `gonum/plot` charts) · system `ssh` / `scp` |

## Project structure

```text
cmd/netbench/         # entry point: netbench run | agent | analyze
internal/scenario/    # scenario YAML and results/ data contract
internal/runner/      # scenario runner (iperf3, ping, OSU, wrk2, stress-ng), stepping flows and nodes
internal/collect/     # metric collection: mpstat, ss, nstat, ip -s link, ping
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
| [docs/traffic-profiles.md](docs/traffic-profiles.md) | Traffic profiles of the four workload classes, with sources |
| [docs/tools.md](docs/tools.md) | Tool comparison: what each tool reproduces and measures, limitations, rejected tools |
| [tasks/plan.md](tasks/plan.md) | Implementation plan: architecture, phases, risks |
| [tasks/todo.md](tasks/todo.md) | Task list with acceptance criteria |
