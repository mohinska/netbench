# Experiments (T15)

Scenarios of [test-matrix.md](../test-matrix.md), single and mixed, on the containerlab testbed (2 spine, 2 leaf,
6 hosts, 1 Gbit/s links). The first runs (one per scenario, Linux) are kept as fixtures in `testdata/runs/<run>`; the
repeats (macOS, OrbStack VM) are in [repeats.csv](repeats.csv). The three manual checks of §4 were typed by hand and
are **not stored**. Absolute numbers belong to the machine; only ratios carry over.

## 1. Results at a glance

| Claim | How checked | N | Result | Conclusion |
|---|---|---|---|---|
| Loss breaks the request tail (frontend) | `http-tail`, clean against `lossy.sh 1`, 500 req/s | 1 Linux + 5 macOS | p99/p50 1.8 → 318; repeats: median 2.3 → 149 | **Confirmed** on two machines: one lost packet costs a retransmission timeout [3] |
| A host sees loss as retransmits | `demo-loss` + `lossy.sh 1` | 1 + 5 | 0 → 39/s; repeats 40/s | **Confirmed.** RTT is not a reliable loss signal |
| A saturated link is recognised | `bandwidth-limit` (200 Mbit/s), `iperf3-streams` | 1 + 5, 1 | 99 % of capacity | **Confirmed** where the path delivers its capacity; missed at 1 Gbit/s on the macOS VM ([validation](validation.md#repeats)) |
| A constant delay needs a clean baseline | `delay.sh 5` | 1 + 5 | own baseline: no bottleneck (1 run); clean baseline: network (6 of 6) | **Confirmed** |
| A busy CPU is detected | `cpu-saturation` | 1 + 5 | busiest core 100 % | Symptom detected; `stress-ng` does not actually limit throughput here |
| Incast collapses goodput on a small buffer | `iperf3-incast`, queue 2.75 MB → 270 KB | 3 per queue size | total stays about 0.8 Gbit/s; retransmits grow | **Not reproduced** with up to 5 senders of bulk TCP |
| Isolation between workloads | `mixed-*`, `netbench compare` | 1 | ratios mostly near 1 (§3) | **Inconclusive** (§4) |
| Tail of a collective, ECMP, link failure | — | 0 | — | **Not measured:** OSU prints an average; no per-link counters or failure profile |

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
goodput collapse because nothing is dropped.

### Fan-in with a shorter queue (`smallbuf.sh`, macOS VM, 3 repetitions, medians)

The queue of the switch port towards h4 is shortened; it holds about 256 KB of burst plus 1 Gbit/s × the latency
setting. Each cell: total Gbit/s · retransmits/s · RTT p99 ms.

| Queue (setting) | 1 sender | 2 senders | 3 senders | 5 senders |
|---|---|---|---|---|
| ≈ 2.75 MB (20 ms) | 0.75 · 0 · 5 | 0.86 · 1 · 30 | 0.83 · 1 · 32 | 0.82 · 2 · 31 |
| ≈ 0.51 MB (2 ms) | 0.75 · 0 · 6 | 0.85 · 1 · 28 | 0.82 · 14 · 8 | 0.80 · 31 · 9 |
| ≈ 0.32 MB (0.5 ms) | 0.74 · 0 · 7 | 0.85 · 1 · 34 | 0.81 · 2 · 28 | 0.78 · 52 · 6 |
| ≈ 0.27 MB (0.1 ms) | 0.74 · 0 · 6 | 0.83 · 7 · 29 | 0.82 · 47 · 7 | 0.81 · 66 · 5 |

A shorter queue drops more and delays less, but total throughput does not collapse. This does not show that buffers
do not matter: [6] saw the collapse beyond about 7 servers, with smaller buffers and synchronized block reads, while we
have at most 5 senders, bulk flows, and a queue that cannot go below the burst. A first attempt with a 32 KB burst was
dropped: the shaper then delivered only 0.14 Gbit/s even to one sender.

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
- **One repetition** of the mixed and MPI runs; the repeats of the other conditions are in [validation.md](validation.md#repeats).
- **Absolute numbers** (µs, Gbit/s) belong to a software network on one machine; only ratios carry over.
