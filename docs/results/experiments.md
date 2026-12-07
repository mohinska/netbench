# Experiments (T15)

One run of each scenario of [test-matrix.md](../test-matrix.md), single and mixed, on the containerlab testbed (2 spine,
2 leaf, 6 hosts, 1 Gbit/s links). Every run in the tables is kept as a fixture in `testdata/runs/<run>`; the three manual checks of §4 were typed by hand and are **not stored**. These are demonstration runs:
one repetition each, no statistics. How much a clean run moves is in [validation.md](validation.md).

## 1. What the demo confirmed, in scale-free form

| Requirement (class) | Scale-free measure | Measured | Reading |
|---|---|---|---|
| Loss and reordering (frontend, critical) | p99/p50 of request latency under 1 % loss on the uplinks | 1.8 clean → **318** at 500 req/s | Confirmed: one lost packet costs a retransmission timeout, and the tail detaches from the median. Matches the mechanism in [3] |
| Loss and reordering (AI/HPC, storage) | Retransmits per second against baseline | 0 → 39/s (`demo-loss`) | The demo sees loss as retransmits; it cannot show what a lossless RoCEv2 fabric would do |
| Bandwidth (AI/HPC, storage) | Throughput as a share of capacity | 99 % of 1 Gbit/s and of a 200 Mbit/s `tbf` | Confirmed: the saturation rule works at two capacities |
| Burst / incast (storage, AI/HPC) | Aggregate goodput and RTT vs fan-in | 0.99 → 1.00 Gbit/s, RTT p99 2.7 → 22 ms for 1 → 5 senders | **Not confirmed as a collapse.** The `tbf` queue holds ≈ 2.5 MB, so the receiver link queues instead of dropping. [6] saw the collapse on a small-buffer switch |
| Tail latency (frontend, critical) | p99/p50 per request rate | 1.8–2.2 at 500–8000 req/s | Measurable; no SLA value exists in the sources to compare with |
| Base latency (AI/HPC) | OSU mean latency | 6.4 µs → 10 042 µs with `delay.sh 5` | Measurable (one-way +10 ms = RTT +20 ms), needs a clean baseline to show as a verdict |
| Isolation (all) | Isolation ratio = alone / together | 0.92–1.03 for HTTP p99, MPI latency and bulk throughput | **Inconclusive:** the shared queue grew (iperf3 RTT ×2.6) but neither workload lost throughput or MPI latency, which a 1 Gbit/s link cannot explain (see §4) |
| Tail latency (AI/HPC, critical) | P99/P50 of a collective | not measured | OSU prints an average only |
| Path balance, link failure | MMR, share of throughput kept | not measured | No per-link counters and no failure profile |

## 2. Single workloads

### Parallel streams and saturation (`iperf3-streams`, `streams-clean`; clean)

| Streams | Throughput, Gbit/s | RTT p99, ms | Verdict |
|---:|---:|---:|---|
| 1 | 0.99 | 3.2 | bandwidth |
| 2 | 0.99 | 3.7 | bandwidth |
| 4 | 0.99 | 4.1 | bandwidth |
| 8 | 0.99 | 7.3 | bandwidth |

One stream already fills the 1 Gbit/s link, so more streams add only queueing (RTT ×2.3). This is the saturation case the
T6 run had misread as a network problem.

### Fan-in (`iperf3-incast`, `incast-clean`; clean)

| Senders into h4 | Aggregate, Gbit/s | RTT p99, ms | Retrans/s |
|---:|---:|---:|---:|
| 1 | 0.99 | 2.7 | 0 |
| 2 | 1.02 | 21.8 | 0 |
| 3 | 1.03 | 22.0 | 1 |
| 5 | 1.00 | 22.0 | 1 |

The aggregate stays at the link rate and the queue sits at ≈ 22 ms, i.e. the full `tbf` queue (`latency 20ms`). There is no
goodput collapse because nothing is dropped. To see the collapse of [6] the testbed would need a profile with a small
buffer; it does not exist yet.

### HTTP (`http-tail`, 10 connections, 2 KB answers)

| Profile | Rate | Achieved req/s | p50, ms | p99, ms | p99/p50 |
|---|---:|---:|---:|---:|---:|
| clean | 500 | 499 | 1.25 | 2.30 | 1.8 |
| clean | 2000 | 1997 | 0.98 | 2.15 | 2.2 |
| clean | 8000 | 7987 | 0.88 | 1.82 | 2.1 |
| lossy 1 % | 500 | 495 | 1.43 | 454 | **318** |
| lossy 1 % | 2000 | 1142 | 5350 | 7160 | 1.3 |
| lossy 1 % | 8000 | 1160 | 10380 | 13260 | 1.3 |

At 2000 req/s and above under loss the client falls behind its schedule and wrk2, which counts latency from the planned send
time, reports the queue of requests that could not be sent; the p99/p50 ratio then reflects that backlog, not the tail of one
request. The row to read is 500 req/s.

### MPI (`osu-sync`, two ranks h1 → h4, MPICH over TCP)

| Benchmark | clean | `delay.sh 5` |
|---|---:|---:|
| `osu_latency`, 8 B | 6.4 µs | 10 042 µs |
| `osu_alltoall`, 64 KiB | 521 µs | 10 144 µs |
| `osu_bw`, 1 MiB | 124.1 MB/s | 120.0 MB/s |

`osu_bw` hits 99 % of 1 Gbit/s (bandwidth verdict) in both runs. Without `UCX_NET_DEVICES=eth1` the same run reported
1.94 Gbit/s because half of the bytes went over the management network; see the T11 PR.

### Loss, delay, bandwidth limit, CPU

Covered by the validation runs in [validation.md](validation.md).

## 3. Mixed workloads (all into h4; `netbench compare`)

| Pair | Metric | alone | together | Isolation ratio |
|---|---|---:|---:|---:|
| AI/HPC + frontend | MPI all-to-all latency, µs | 515 (471, 486 in repeats: `mixed-ai-alone-2`, `-3`) | 299 (300 in a repeat: `mixed-ai-frontend-2`) | 1.73 |
| | HTTP p99, ms | 2.20 | 2.39 | 0.92 |
| | HTTP p50, ms | 1.06 | 1.16 | 0.91 |
| AI/HPC + storage | MPI all-to-all latency, µs | 515 | 501 | 1.03 |
| | iperf3 throughput, Gbit/s | 0.993 | 0.983 | 0.99 |
| | iperf3 mean RTT, ms | 9.2 | 24.1 | 0.38 |

## 4. What these runs do not show

- **Contention that does not add up.** The shared queue grew (iperf3 mean RTT 9.2 → 24.1 ms), yet neither workload lost
  throughput or MPI latency. An all-to-all of 64 KiB takes ≈ 1 Gbit/s one way and iperf3 bulk ≈ 1 Gbit/s, both into the
  1 Gbit/s link of h4, and both stayed at full speed. Manual checks (typed by hand, not stored): `osu_bw` next to `iperf3 -P 4`
  gave 0.66 + 0.88 ≈ 1.5 Gbit/s, and iperf3 -P 10 held ≈ 990 Mbit/s every second while an all-to-all ran next to it. The OSU traffic does cross the shaper (the byte counter of `leaf2:eth3` grows), so the `tbf` profile holds the
  link rate only approximately; the cause was not found. The isolation ratios above are indicative, not a finding.
- **AI/HPC latency improved next to HTTP** (515 → 299 µs, repeated). No network explanation exists; a scheduling effect on the
  shared CPU (MPI busy-polling next to nginx and wrk2) is a guess.
- **One repetition** per condition; the spread of a clean run is in [validation.md](validation.md).
- **Absolute numbers** (µs, Gbit/s) belong to a software network on one machine; only ratios carry over.
