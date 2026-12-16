# Recommendations: which requirements to check first, and how

This is what the project concludes about evaluating a data center network for the four workload classes. **Facts** cite a
source from [traffic-profiles.md](traffic-profiles.md) or a run in [results/](results/experiments.md); **assumptions** are
marked. Each requirement names the test of [test-matrix.md](test-matrix.md) that checks it, and what the demo could not show.

## 1. Order of checking, by class

Priority is from the summary matrix of `traffic-profiles.md` (critical = a violation breaks the workload's goal).

### AI/HPC backend (goal: iteration completion time)

| # | Requirement | Why first | Test | Status of the evidence |
|---|---|---|---|---|
| 1 | Loss and reordering | A collective waits for its slowest transfer, and loss recovery in RoCE is expensive enough to stall it [11][13] | `demo-loss.yaml` + `lossy.sh` (loss sensitivity only) | Fact (sources). The demo cannot test a lossless fabric. No source gives an SLA value; the loss bounds are our reading of the anchors |
| 2 | Tail latency of a collective | The slowest flow sets the step [4]; the tail in public clouds is far from the median [15] | `osu-sync.yaml`; P99/P50 needs per-iteration data OSU does not print | Fact for the mechanism; **no numeric target exists** in the sources read |
| 3 | Burst / incast and path balance | AlltoAll microbursts and few large flows hashing onto the same link [4][5] | `iperf3-incast.yaml` (queueing only); ECMP and failure **not testable** here | Fact (sources). The demo showed no collapse (deep buffer) |
| 4 | Bandwidth and link failure | Near line rate during bursts; access links fail every month in production [5] | `iperf3-streams.yaml`, `bandwidth-limit.yaml` for bandwidth; failure not tested | Fact (sources); bandwidth tested at 1 Gbit/s only |
| 5 | Isolation | Training traffic belongs on its own fabric [4][5]; other jobs on a shared HPC network change runtimes widely [12] | `mixed-ai-storage.yaml`, `netbench compare` | Fact for the design; **our runs were inconclusive** (the queue grew, yet no workload lost throughput or MPI latency) |

### Frontend / HTTP (goal: p99 request latency)

| # | Requirement | Why first | Test | Status of the evidence |
|---|---|---|---|---|
| 1 | Loss and reordering | A short answer is a few packets, so one loss is a timeout far longer than the deadline [3] | `http-tail.yaml` + `lossy.sh 1` | **Fact, reproduced** on two machines ([results](results/experiments.md#1-results-at-a-glance)) |
| 2 | Tail latency | Tight task deadlines inside the request SLA [3]; fan-out turns a rare slow server into a common slow request [8] | `http-tail.yaml` (p99/p50 per rate) | Fact (sources); measurable, no SLA value to compare with |
| 3 | Burst / incast | Even small replies from many workers are lost when long flows hold the queue [3] | not tested (one wrk2 client) | Fact (sources) |
| 4 | Isolation | Short flows must not queue behind bulk flows [3] | `mixed-ai-frontend.yaml` | Fact for the mechanism; our runs were inconclusive |

### Distributed storage (goal: goodput without collapse)

| # | Requirement | Why first | Test | Status of the evidence |
|---|---|---|---|---|
| 1 | Burst / incast and loss on synchronized reads | Throughput collapses beyond a handful of servers on a small-buffer switch [6] | `iperf3-incast.yaml` | Fact (sources); **not reproduced** with up to 5 senders of bulk TCP |
| 2 | Bandwidth | Replication and recovery share the network, and recovery time sets the risk of data loss [7] | `iperf3-streams.yaml` | Vendor guidance |
| 3 | Tail of a block read | A block read is as slow as its slowest server, and one timeout dominates it [6] | no test (iperf3 gives throughput) | Fact; arithmetic only; **no SLA value** |

### Cloud-native (goal: end-to-end request tail)

Tail latency is critical [8]; base latency and isolation are important [9]; the other five rows (loss, bandwidth, incast, ECMP, link failure) are our assessment *(assumption)*.
No demo run: the class is studied in theory. *Assumption:* what holds for frontend loss and queueing applies per hop.

## 2. What to do when evaluating a network

1. **State requirements in scale-free form first** (share of line rate, loss fraction, p99/p50, fan-in, isolation ratio). Absolute
   numbers from the sources (400 Gbit/s per GPU, µs RTT) do not transfer to another network. *Fact:* we could reproduce only
   the ratios.
2. **Measure a clean baseline before applying any condition, and keep it.** A constant fault (delay) is invisible to a
   baseline taken after it is applied: our delay run read "no bottleneck" until the baseline of a clean run was used.
3. **Do not read a rising RTT as a network problem when the link is saturated.** A full link builds a queue on its own, so the saturation check has to come first.
   It works only if the stated capacity is what the path really delivers: on our second machine a 1 Gbit/s shaper gave
   less, and the queue was blamed on the network.
4. **Distrust single readings near a threshold.** On an unchanged clean network one run crossed the CPU threshold by chance.
   Require a condition to hold across repetitions.
5. **Check which interface carries the load.** MPI on UCX spread traffic over the management network and doubled the reported
   bandwidth until it was pinned to the data interface.
6. **For loss, look at the tail, not the mean.** Under 1 % loss the median request latency moved by less than a factor of two
   while the p99 grew about a hundredfold or more.

## 3. What this project cannot answer

- Whether a network meets the lossless-transport requirement of RoCE training (no RDMA, PFC or 400G here).
- Path balance and link failure (no per-link counters, no failure profile): both are *critical* for AI/HPC.
- Isolation: the runs showed no contention, and the shaper holds the link rate only approximately.
- Any numeric SLA for tail latency, base latency and isolation: the sources give measured ranges, not thresholds.
- Cloud-native workloads.
