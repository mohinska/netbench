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

## Results

Requirements of four workload classes (AI/HPC, frontend, distributed storage, cloud-native) are the main result:
[class × requirement matrix with sources](docs/traffic-profiles.md). What the demo could check:

| Claim | Outcome |
|---|---|
| 1 % loss detaches the HTTP tail from the median | confirmed, repeated on two machines |
| Loss, bandwidth limit, delay and busy CPU get the expected verdict | confirmed in 5 repetitions |
| A saturated 1 Gbit/s link is recognised | **not on every machine**: it read as "network" on one of two |
| Incast collapses goodput on a small buffer | not reproduced with up to 5 senders |
| Isolation between workloads | inconclusive |
| ECMP, link failure, tail of a collective | not measured |

Details: [results at a glance](docs/results/experiments.md#1-результати-одним-поглядом) · [validation](docs/results/validation.md) · [recommendations](docs/recommendations.md).

## netbench

A demo, not a product. It runs a scenario over SSH, records a baseline with no load, steps up the load, samples host
metrics and names the first limit that shows: bandwidth, host CPU or network. A verdict is a symptom, not a root cause.

![netbench run: seven stages](docs/img/pipeline.png)

The preflight stage in the picture is not implemented: `make testbed-push` copies the binary to the hosts.
Commands: `netbench run`, `analyze [--baseline <run>]`, `compare`, `agent` (started by `run`).

## Quick start

```sh
make testbed-up testbed-push                      # leaf-spine of 10 containers (Linux)
testbed/profiles/clean.sh                         # all links 1 Gbit/s
bin/netbench run scenarios/demo-loss.yaml         # clean network: no bottleneck
testbed/profiles/lossy.sh 1                       # add 1 % loss on the uplinks
bin/netbench run scenarios/demo-loss.yaml         # now the verdict is: network
```

Linux, Go 1.26+, Docker and containerlab; on macOS run it in a Linux VM ([testbed/README.md](testbed/README.md)).
Tests: `make test`. Re-analyse a stored run without a testbed: copy it from `testdata/runs/` and run
`go run ./cmd/netbench analyze <copy>`.

## Limitations

A virtual 1 Gbit/s network on one CPU: only scale-free results carry over to real hardware. No GPU or RDMA, no
switch-side metrics, cloud-native in theory only.

## Deliverables

- [x] Network requirements (SLA) with sources: [traffic-profiles.md](docs/traffic-profiles.md)
- [x] Traffic profile taxonomy: [traffic-profiles.md](docs/traffic-profiles.md)
- [x] Tool comparison matrix: [tools.md](docs/tools.md)
- [x] Test scenario matrix: [test-matrix.md](docs/test-matrix.md)
- [x] PoC utility (demo): `cmd/`, `internal/`, `scenarios/`, [testbed](testbed/README.md)
- [x] Experimental reports and validation: [experiments.md](docs/results/experiments.md), [validation.md](docs/results/validation.md)
- [x] Recommendations: [recommendations.md](docs/recommendations.md)

Also: [proposal (UA)](docs/proposal.md) · [task list](tasks/todo.md).
