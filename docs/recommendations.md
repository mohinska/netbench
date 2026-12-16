# Recommendations: which requirements to check first, and how

This is what the project concludes about evaluating a data center network for the four workload classes. **Facts** cite a
source from [traffic-profiles.md](traffic-profiles.md) or a run in [results/](results/experiments.md); **assumptions** are
marked. Each requirement names the test of [test-matrix.md](test-matrix.md) that checks it, and what the demo could not show.

## 1. Order of checking, by class

Priority is from the summary matrix of `traffic-profiles.md` (critical = a violation breaks the workload's goal).

### AI/HPC backend (goal: iteration completion time)

| # | Requirement | Why first | Test | Status of the evidence |
|---|---|---|---|---|
| 1 | Loss and reordering | A collective waits for its slowest transfer; RoCE at 1 % loss was "pretty much unusable" [11]; a 75K-GPU job over MRC ran below one lost packet in 25 M [11]; zero goodput at 1/256 on a go-back-0 NIC [13] | `demo-loss.yaml` + `lossy.sh` (loss sensitivity only) | Fact (sources). The demo cannot test a lossless fabric. No source gives an SLA value; the loss bounds are our reading of the anchors |
| 2 | Tail latency of a collective | The slowest flow sets the step [4]; P99/P50 of 1.5×–4× in public clouds, cited in [15] | `osu-sync.yaml`; P99/P50 needs per-iteration data OSU does not print | Fact for the mechanism; **no numeric target exists** in the sources read |
| 3 | Burst / incast and path balance | AlltoAll microbursts and few large flows hashing onto the same link [4][5] | `iperf3-incast.yaml` (queueing only); ECMP and failure **not testable** here | Fact (sources). The demo showed no collapse (deep buffer) |
| 4 | Bandwidth and link failure | Near line rate during bursts; 0.057 % of NIC–ToR links fail per month [5] | `iperf3-streams.yaml`, `bandwidth-limit.yaml` for bandwidth; failure not tested | Fact (sources); bandwidth tested at 1 Gbit/s only |
| 5 | Isolation | Training traffic belongs on its own fabric [4][5]; up to 100 % runtime variation from other jobs on a shared HPC network [12] | `mixed-ai-storage.yaml`, `netbench compare` | Fact for the design; **our runs were inconclusive** (the queue grew, yet no workload lost throughput or MPI latency) |

### Frontend / HTTP (goal: p99 request latency)

| # | Requirement | Why first | Test | Status of the evidence |
|---|---|---|---|---|
| 1 | Loss and reordering | A 2 KB answer is two packets, so one loss is a timeout (RTO_min 300 ms against 10–100 ms deadlines) [3] | `http-tail.yaml` + `lossy.sh 1` | **Fact, reproduced**: p99/p50 1.8 → 318 under 1 % loss |
| 2 | Tail latency | Task deadlines of 10–100 ms inside a 230–300 ms SLA [3]; with 100 servers and a p99 of 1 s, 63 % of requests exceed 1 s [8] | `http-tail.yaml` (p99/p50 per rate) | Fact (sources); measured 1.8–2.2 clean |
| 3 | Burst / incast | 43 workers × 2 KB still caused loss when long flows held the queue [3] | not tested (one wrk2 client) | Fact (sources) |
| 4 | Isolation | Short flows must not queue behind bulk flows [3] | `mixed-ai-frontend.yaml` | Fact for the mechanism; our runs were inconclusive |

### Distributed storage (goal: goodput without collapse)

| # | Requirement | Why first | Test | Status of the evidence |
|---|---|---|---|---|
| 1 | Burst / incast and loss on synchronized reads | Throughput collapses by an order of magnitude beyond ≈ 7 servers on a small-buffer 1 Gbit/s switch; ≈ 2 % retransmitted bytes [6] | `iperf3-incast.yaml` | Fact (sources); **not reproduced**: our `tbf` buffer is deep |
| 2 | Bandwidth | ≥ 10 Gbit/s, 25 Gbit/s for heavy workloads; re-replicating 1 TiB takes 3 h at 1 Gbit/s [7] | `iperf3-streams.yaml` | Vendor guidance |
| 3 | Tail of a block read | A block read is as slow as its slowest server; one timeout = 200 ms [6] | no test (iperf3 gives throughput) | Fact; arithmetic only; **no SLA value** |

### Cloud-native (goal: end-to-end request tail)

Tail latency is critical [8]; base latency and isolation are important [9]; the other five rows (loss, bandwidth, incast, ECMP, link failure) are our assessment *(assumption)*.
No demo run: the class is studied in theory. *Assumption:* what holds for frontend loss and queueing applies per hop.

## 2. What to do when evaluating a network

1. **State requirements in scale-free form first** (share of line rate, loss fraction, p99/p50, fan-in, isolation ratio). Absolute
   numbers from the sources (400 Gbit/s per GPU, µs RTT) do not transfer to another network. *Fact:* we could reproduce only
   the ratios.
2. **Measure a clean baseline before applying any condition, and keep it.** A constant fault (delay) is invisible to a
   baseline taken after it is applied: our delay run read "no bottleneck" until the baseline of a clean run was used (×120).
3. **Do not read a rising RTT as a network problem when the link is saturated.** At 99 % of capacity the queue alone made the
   RTT p99 grow 2–37×; the saturation check has to come first.
4. **Distrust single readings near a threshold.** On an unchanged clean network the RTT ratio moved 0.82–1.43 (threshold 2) and
   one run showed a busy core at 92 % (threshold 90 %). Require a condition to hold across repetitions.
5. **Check which interface carries the load.** MPI on UCX spread traffic over the management network and doubled the reported
   bandwidth until it was pinned to the data interface.
6. **For loss, look at the tail, not the mean.** Under 1 % loss the median request latency moved from 1.25 to 1.43 ms while the
   p99 went from 2.3 to 454 ms.

## 3. What this project cannot answer

- Whether a network meets the lossless-transport requirement of RoCE training (no RDMA, PFC or 400G here).
- Path balance and link failure (no per-link counters, no failure profile): both are *critical* for AI/HPC.
- Isolation: the runs showed no contention, and the shaper holds the link rate only approximately.
- Any numeric SLA for tail latency, base latency and isolation: the sources give measured ranges, not thresholds.
- Cloud-native workloads.
