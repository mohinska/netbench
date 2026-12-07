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
- **Scenario**: a file in `scenarios/` (`TODO` = not written yet). Network conditions come from `testbed/profiles/`.

## 1. Requirements → tests

Priorities are from the summary matrix in `traffic-profiles.md`. Only critical requirements and the ones a demo can touch are listed.
Frontend and cloud-native rows are marked *for review (Maryna)*.

### AI/HPC backend

| Requirement (priority) | Visible from a host | Scale-free test | Demo covers | Why / limit | Scenario |
|---|---|---|---|---|---|
| Loss and reordering (critical) | TCP retransmits, ping loss | Retransmit and probe-loss growth against baseline under injected loss (`lossy.sh`) | partly | The real requirement is a lossless RoCEv2 fabric (PFC); TCP over netem shows loss sensitivity, not lossless behaviour | `demo-loss.yaml` + `lossy.sh 1` (run, T6) |
| Tail latency and jitter (critical) | Ping RTT p99 vs baseline; OSU latency distribution | P99/P50 of collective latency (reference range 1.5×–4× in public clouds [15]) | partly | OSU over TCP, 6 hosts; RTT p99 / baseline p99 is the only ratio the analysis computes today | TODO (OSU, T11) |
| Burst / incast (critical) | RTT growth, retransmits during `osu_alltoall` | Fan-in up to 5 senders to one receiver; goodput share of line rate | partly | No PFC and no 400G buffers; a 1 Gbit/s port with a small buffer shows TCP incast, not RoCE incast | TODO (T11 + incast step) |
| Path balance, ECMP (critical) | — (needs per-uplink counters) | Max-Mean Ratio over the two spine uplinks, close to 1 | no | The agent reads host counters only; leaf and spine interface counters are not collected. A step over several parallel flows is the first step toward it (B2) | TODO |
| Bandwidth (critical) | iperf3 throughput | Throughput as a share of line rate; leaf oversubscription effect (`oversub.sh`, 3:1) | partly | Throughput is measured, but a saturated link currently reads as a latency verdict (RTT p99 grows ×15–37 from queueing) because there is no bandwidth-saturation rule (T9). 1 Gbit/s instead of 400 Gbit/s; the share, not the number, is what is checked | `iperf3-basic.yaml` + `oversub` profile |
| Link failure (critical) | Throughput and RTT during a failed uplink | Share of throughput kept after one of two uplinks goes down | no | No profile that takes a link down yet (B2); no dual-ToR on the testbed | TODO (backlog B2) |
| Isolation (important) | Slowdown of OSU latency with iperf3 bulk running | Victim slowdown ratio = uncongested / congested runtime ([16] reference 0.2–1.0) | yes, once T13 exists | Needs the mixed scenario; the reference ratios in [16] are from HPC fabrics, not Ethernet over TCP | TODO (T13) |

### Distributed storage

| Requirement (priority) | Visible from a host | Scale-free test | Demo covers | Why / limit | Scenario |
|---|---|---|---|---|---|
| Loss and reordering (critical for synchronized reads) | TCP retransmits, throughput | Goodput drop against retransmitted bytes (reference: ≈2 % retransmitted bytes, order-of-magnitude goodput drop [6]) | partly | iperf3 bulk, no striped read; shows loss cost on long flows only | `demo-loss.yaml` + `lossy.sh 1` (run, T6) |
| Burst / incast (critical) | Throughput of N→1 flows, retransmits | Number of servers before goodput collapses; grows with per-port buffer | partly | Needs an N→1 step with a small-buffer port; the FAST'08 setup (1 Gbit/s, ≈100 µs RTT) is close to our testbed | TODO (T7 + incast step) |
| Tail latency (important) | Time of a fixed-size transfer | Transfer time / ideal time (bytes ÷ line rate), target ≈ 1 | partly | iperf3 reports throughput, not per-block time | TODO |
| Bandwidth (important) | iperf3 throughput | Share of line rate with parallel flows | partly | Same limit: saturation is reported as a latency verdict until T9 | `iperf3-basic.yaml` |

### Frontend / HTTP — *for review (Maryna)*

| Requirement (priority) | Visible from a host | Scale-free test | Demo covers | Why / limit | Scenario |
|---|---|---|---|---|---|
| Tail latency (critical) | wrk2 p50/p95/p99 | p99/p50 per request-rate step | yes | wrk2 gives the distribution; no Facebook-scale fan-out | TODO (wrk2, T12) |
| Loss and reordering (critical) | Request p99 and TCP retransmits | p99 inflation under injected loss | yes | A lost packet in a short flow costs an RTO: [3] | TODO (T12 + `lossy`) |
| Burst / incast (critical) | p99 under fan-in | p99 vs number of parallel clients | partly | Fan-out of a real frontend is not reproduced | TODO |
| Isolation (critical) | HTTP p99 with bulk iperf3 on the same path | p99 inflation of HTTP under bulk traffic | yes (mixed) | The AI/HPC + frontend pair | TODO (T13) |

### Cloud-native — *for review (Maryna)*

Studied in theory (proposal). The demo covers none of it directly; wrk2 against a single service is only an approximation of one hop.
Tail latency and isolation are critical; the other requirements are `TODO` in the source document.

## 2. Scenarios of the proposal → requirements

| Scenario | Tools | Requirements it exercises | Scenario file |
|---|---|---|---|
| Transfer between two nodes | iperf3 + ping | Bandwidth, base latency; baseline for everything | `iperf3-basic.yaml` |
| Parallel flows | iperf3 + ping | Bandwidth, path balance (partly), incast (partly) | `iperf3-basic.yaml` (streams 1/4/8) |
| Synchronous communication | OSU over MPI | AI/HPC tail latency, loss, incast | TODO (T11) |
| HTTP load | wrk2 | Frontend tail latency, loss, incast | TODO (T12) |
| Controlled faults | tc netem + ping | Loss and reordering, base latency, jitter | TODO (T10, `lossy.sh`) |
| Bandwidth limit | tc tbf / htb + iperf3 | Bandwidth, burst | TODO (T9, `oversub.sh`) |
| AI/HPC + frontend (mixed) | OSU + wrk2 | Isolation (frontend critical, AI/HPC important) | TODO (T13) |
| AI/HPC + storage-like (mixed) | OSU + iperf3 | Isolation, bandwidth sharing | TODO (T13) |

## 3. Validation conditions (does the PoC itself work)

These do not check a requirement; they check that the demo's verdicts match a condition we set.

| Condition | How it is set | Expected verdict |
|---|---|---|
| Clean | `testbed/profiles/clean.sh` with `demo-loss.yaml` (capped at `rate: 300M`; an uncapped flow saturates the link and reads as a latency verdict) | no bottleneck (run: RTT p99 0.14 ms, 0 retrans/s) |
| Packet loss | `lossy.sh 1` with `demo-loss.yaml` (netem loss on uplinks; end-to-end loss ≈ 2× the value) | network: loss / retransmits (run: 42 retrans/s vs 0; RTT p99 ×2.2) |
| Bandwidth limit | `oversub.sh` (a `tbf` profile through `lib.sh`'s `shape` for a single link) | bandwidth saturation (rule not implemented yet; today the one rule, network latency/loss, fires on the RTT growth instead) |
| Network delay | netem delay (profile not written yet) | RTT growth |
| CPU saturation | stress-ng next to iperf3 | host CPU (today the analysis only discounts the network verdict when CPU is saturated) |

## 4. What the demo does not check (summary)

- **Lossless transport (PFC, RoCEv2)** and its failure modes: no RDMA on the testbed.
- **Absolute values** (400 Gbit/s per GPU, µs-level latency): links are 1 Gbit/s, hosts and routers share one CPU.
- **Switch-side behaviour** (buffer occupancy, per-link balance, ECN/PFC counters): only host metrics are collected.
- **Link failure and dual-homing**: no profile takes a link down yet.
- **Real storage and microservice call graphs**: iperf3 is a bulk-flow stand-in; cloud-native is theory.
