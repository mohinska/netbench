# Test scenario matrix

Each row starts from a **requirement** in [traffic-profiles.md](traffic-profiles.md) and says how, if at all,
the demo can check it. The PoC is a demonstration: it checks only what host metrics and a 1 Gbit/s
virtual leaf-spine can show. Everything else is listed with the reason, so it is clear what the demo does not prove.

How to read the columns:

- **Visible from a host**: the metric the demo collects that would move if the requirement is violated.
  Collected: iperf3 throughput and TCP retransmits, ping RTT and loss, per-host `/proc` counters (CPU, TCP/IP, interface), CPU of the Docker host.
- **Scale-free test**: the form of the requirement that does not depend on 400 Gbit/s or µs-level hardware
  (share of line rate, loss fraction, tail/median ratio, fan-in, slowdown ratio).
- **Demo covers**: **yes** (a run can show it), **partly** (a symptom only), **no** (reason given).
- **Scenario**: a file in `scenarios/`. Network conditions come from `testbed/profiles/`. Results of the runs are in [results/experiments.md](results/experiments.md); the real runs are kept as fixtures in `testdata/runs/`.

## 1. Requirements → tests

Priorities are from the summary matrix in `traffic-profiles.md`. Only critical requirements and the ones a demo can touch are listed.
Frontend and cloud-native rows are marked *for review (Maryna)*.

### AI/HPC backend

| Requirement (priority) | Visible from a host | Scale-free test | Demo covers | Why / limit | Scenario |
|---|---|---|---|---|---|
| Loss and reordering (critical) | TCP retransmits, ping loss | Retransmit and probe-loss growth against baseline under injected loss (`lossy.sh`) | partly | The real requirement is a lossless RoCEv2 fabric (PFC); TCP over netem shows loss sensitivity, not lossless behaviour | `demo-loss.yaml` + `lossy.sh 1` (run) |
| Tail latency and jitter (critical) | OSU mean latency; ping RTT p99 vs baseline | P99/P50 of collective latency (reference range 1.5×–4× in public clouds, cited in [15]) | partly | OSU prints an average only, so no p99/p50 of a collective; the delay run shows the mean moves (6 µs → 10 ms with +20 ms RTT) | `osu-sync.yaml` (run, clean and `delay.sh 5`) |
| Burst / incast (critical) | RTT growth, retransmits with N senders into one receiver | Fan-in up to 5 senders to one receiver; goodput share of the receiver link | partly | No PFC; the `tbf` queue is ≈ 2.5 MB (`latency 20ms`), so the run shows queueing (RTT p99 3 → 22 ms), not the collapse of a small-buffer switch | `iperf3-incast.yaml` (run) |
| Path balance, ECMP (critical) | — (needs per-uplink counters) | Max-Mean Ratio over the two spine uplinks, close to 1 | no | The agent reads host counters only; leaf and spine counters are not collected (backlog B2) | — |
| Bandwidth (critical) | iperf3 throughput vs `capacity` | Throughput as a share of line rate | yes | 1 Gbit/s instead of 400 Gbit/s; the share, not the number, is checked. A saturated link reads as "bandwidth", also under a 200 Mbit/s `tbf` | `iperf3-streams.yaml`, `bandwidth-limit.yaml` (run) |
| Link failure (critical) | Throughput and RTT during a failed uplink | Share of throughput kept after one of two uplinks goes down | no | No profile takes a link down yet (backlog B2); no dual-ToR on the testbed | — |
| Isolation (important) | OSU latency with iperf3 bulk running | Isolation ratio = alone / together ([16] reference 0.2–1.0) | partly | `netbench compare` gives the ratio, but the queue grew (iperf3 RTT ×2.6) while neither workload lost throughput or MPI latency (ratio ≈ 1.0 for the AI + storage pair), which a 1 Gbit/s link cannot explain; the shaper does not hold 1 Gbit/s strictly, so indicative only | `mixed-ai-storage.yaml` + `mixed-ai-alone.yaml` + `mixed-storage-alone.yaml` (run) |

### Distributed storage

| Requirement (priority) | Visible from a host | Scale-free test | Demo covers | Why / limit | Scenario |
|---|---|---|---|---|---|
| Loss and reordering (critical for synchronized reads) | TCP retransmits, throughput | Goodput drop against retransmitted bytes (reference: ≈2 % retransmitted bytes, order-of-magnitude goodput drop [6]) | partly | iperf3 bulk, no striped read; shows loss cost on long flows only | `demo-loss.yaml` + `lossy.sh 1` (run) |
| Burst / incast (critical) | Throughput of N→1 flows, retransmits | Number of servers before goodput collapses; grows with per-port buffer | partly | Total throughput stayed ≈ 1 Gbit/s from 1 to 5 senders: the deep `tbf` buffer hides the collapse that [6] saw on a small-buffer switch. A small-buffer profile does not exist yet | `iperf3-incast.yaml` (run) |
| Tail latency (important) | Time of a fixed-size transfer | Transfer time / ideal time (bytes ÷ line rate), target ≈ 1 | no | iperf3 reports throughput, not per-block time | — |
| Bandwidth (important) | iperf3 throughput | Share of line rate with parallel flows | yes | — | `iperf3-streams.yaml` (run) |

### Frontend / HTTP — *for review (Maryna)*

| Requirement (priority) | Visible from a host | Scale-free test | Demo covers | Why / limit | Scenario |
|---|---|---|---|---|---|
| Tail latency (critical) | wrk2 p50/p95/p99 | p99/p50 per request-rate step | yes | Clean: p99/p50 1.8–2.2 at 500–8000 req/s; no Facebook-scale fan-out | `http-tail.yaml` (run) |
| Loss and reordering (critical) | Request p99 and TCP retransmits | p99 inflation under injected loss | yes | 1 % loss: p99 454 ms vs 2.3 ms clean (p99/p50 = 318): one lost packet costs an RTO, as [3] says | `http-tail.yaml` + `lossy.sh 1` (run) |
| Burst / incast (critical) | p99 under fan-in | p99 vs number of parallel clients | no | One wrk2 client; connections and request rate are stepped, but there is no multi-client fan-in | — |
| Isolation (critical) | HTTP p99 with AI/HPC traffic on the same receiver | Isolation ratio of HTTP p99 | partly | p99 2.20 → 2.39 ms (ratio 0.92) next to an all-to-all; the queue grew but no workload lost throughput (see AI/HPC isolation) | `mixed-ai-frontend.yaml` + `mixed-ai-alone.yaml` + `mixed-frontend-alone.yaml` (run) |

### Cloud-native — *for review (Maryna)*

Studied in theory (proposal). The demo covers none of it directly; wrk2 against a single service is only an approximation of one hop.
Tail latency is critical [8]; base latency and isolation are important [9]; the other five rows (loss, bandwidth, incast, ECMP, link failure) are our assessment in the source document.

## 2. Scenarios of the proposal → requirements

| Scenario | Tools | Requirements it exercises | Scenario file |
|---|---|---|---|
| Transfer between two nodes | iperf3 + ping | Bandwidth, base latency; baseline for everything | `iperf3-basic.yaml` |
| Parallel flows | iperf3 + ping | Bandwidth, scaling with flows | `iperf3-streams.yaml`, `iperf3-incast.yaml` |
| Synchronous communication | OSU over MPI | AI/HPC latency, bandwidth, all-to-all | `osu-sync.yaml` |
| HTTP load | wrk2 | Frontend tail latency, loss | `http-tail.yaml` |
| Controlled faults | tc netem + ping | Loss and reordering (`lossy.sh`), base latency (`delay.sh`) | `demo-loss.yaml`, `osu-sync.yaml` |
| Bandwidth limit | tc tbf + iperf3 | Bandwidth | `bandwidth-limit.yaml` (`UPLINK_RATE=200mbit oversub.sh`) |
| AI/HPC + frontend (mixed) | OSU + wrk2 | Isolation | `mixed-ai-frontend.yaml` |
| AI/HPC + storage-like (mixed) | OSU + iperf3 | Isolation, bandwidth sharing | `mixed-ai-storage.yaml` |

## 3. Validation conditions (does the PoC itself work)

These do not check a requirement; they check that the demo's verdicts match a condition we set.
Expected and measured results: [results/validation.md](results/validation.md).

| Condition | How it is set | Expected verdict | Run |
|---|---|---|---|
| Clean | `clean.sh` with `demo-loss.yaml` (capped at 300 Mbit/s; an uncapped flow saturates the link) | no bottleneck | `demo-clean`, `-2`, `-3` |
| Packet loss | `lossy.sh 1` with `demo-loss.yaml` | network (loss / retransmits) | `demo-loss` |
| Bandwidth limit | `UPLINK_RATE=200mbit oversub.sh` with `bandwidth-limit.yaml` | bandwidth | `bandwidth-limit` |
| Network delay | `delay.sh 5` with `demo-loss.yaml`, baseline from a clean run | network (RTT) | `demo-delay` |
| CPU saturation | `cpu-saturation.yaml` (stress-ng next to a capped flow) | host cpu | `cpu-saturation` |

## 4. What the demo does not check (summary)

- **Lossless transport (PFC, RoCEv2)** and its failure modes: no RDMA on the testbed.
- **Absolute values** (400 Gbit/s per GPU, µs-level latency): links are 1 Gbit/s, hosts and routers share one CPU.
- **Switch-side behaviour** (buffer occupancy, per-link balance, ECN/PFC counters): only host metrics are collected.
- **Link failure and dual-homing**: no profile takes a link down yet.
- **Real storage and microservice call graphs**: iperf3 is a bulk-flow stand-in; cloud-native is theory.
- **A strictly enforced link rate**: the `tbf` shaper let a mixed pair carry more than 1 Gbit/s in a manual check, so contention results are indicative.
