# Validation of the PoC (T14)

Does the demo give the verdict we expect for a condition we set ourselves? Every row is a real run on the containerlab
testbed, kept as a fixture in `testdata/runs/<run>` (re-analyse it with `netbench analyze`). Thresholds are the starting
values in `internal/analyze` and were **not** tuned to these runs.

## Expected vs measured

| Condition | How it was set | Expected | Measured | Run |
|---|---|---|---|---|
| Clean | `clean.sh`, `demo-loss.yaml` (one flow capped at 300 Mbit/s) | no bottleneck | no bottleneck (RTT p99 0.14 ms, 0 retrans/s, CPU 14 %) | `demo-clean` |
| Packet loss | `lossy.sh 1`, same scenario | network (loss) | **network**: 39 retrans/s vs 0, RTT p99 0.71 ms vs 0.16 ms (×4.5); names *Loss and reordering* | `demo-loss` |
| Bandwidth limit | `UPLINK_RATE=200mbit oversub.sh`, `bandwidth-limit.yaml` | bandwidth | **bandwidth**: 0.20 Gbit/s = 99 % of capacity; RTT p99 30 ms (the queue, explained by saturation) | `bandwidth-limit` |
| Saturated link | `clean.sh`, `iperf3-streams.yaml` (1/2/4/8 streams) | bandwidth | **bandwidth** on all four steps at 0.99 Gbit/s | `streams-clean` |
| Network delay | `delay.sh 5`, same scenario | network (RTT) | none with the run's own baseline (the delay is already in it); **network** with the baseline of a clean run (RTT p99 20.3 ms vs 0.17 ms) | `demo-delay` + `demo-clean` |
| CPU saturation | `cpu-saturation.yaml`: `stress-ng --cpu 16` on the sender, flow capped at 300 Mbit/s | host cpu | **host cpu** (busiest core 100 %, throughput 30 % of capacity) | `cpu-saturation` |

Before the rules of T9, the same uncapped scenario on a clean network gave "network" (RTT p99 ×15–37 from queueing at
1 Gbit/s). The saturation rule fixed that; see the PR of T9.

## Spread of the clean baseline

Three runs of the same clean condition (`demo-loss.yaml`, `clean.sh`), nothing else changed:

| Run | Baseline RTT p99 | Step RTT p99 | Step / baseline | Busiest core p99 | Retrans/s | Verdict |
|---|---:|---:|---:|---:|---:|---|
| `demo-clean` | 0.169 ms | 0.139 ms | 0.82 | 14 % | 0.0 | no bottleneck |
| `demo-clean-2` | 0.161 ms | 0.148 ms | 0.92 | **92 %** | 0.1 | **host cpu** |
| `demo-clean-3` | 0.194 ms | 0.277 ms | 1.43 | 15 % | 0.4 | no bottleneck |

- **RTT ratio** moved 0.82–1.43 on an unchanged network. The threshold is 2, so the margin is real but not large, and
  at sub-millisecond RTT one noisy second can move p99 by tens of percent. In other runs the same rule fired on clean runs
  (`http-clean` step 2, ×3.5; `mixed-ai-alone`).
- **CPU** gave a false "host cpu" once (92 % against a 90 % threshold) with no stress running. Hosts and routers share one CPU,
  so a router's softirq or the agent itself can fill a core for a second. A verdict from the CPU rule is a hint, not a finding.
- **Throughput** (capped) and **retransmits** were stable.

What this means for the demo: the loss (retransmits ×39), bandwidth (99 % of capacity) and delay (×120 against a clean
baseline) conditions are far outside the spread; RTT-ratio and CPU-percent rules close to their thresholds are not reliable.
The repeats below check how often the verdicts hold.

## Repeats

Five repetitions of each condition with `testbed/bench.sh 5`, on a second machine (macOS, OrbStack VM, arm64). The
runs above were made on Linux; compare ratios between the two, not absolute values. One row per run step is in
[repeats.csv](repeats.csv) (`python3 testbed/bench-summary.py results/bench docs/results/repeats.csv`). Values are
median (min–max).

| Condition | Expected | Verdict as expected | Numbers |
|---|---|---|---|
| Clean, `demo-loss` | no bottleneck | 5 of 5 | RTT p99 0.13 ms (0.11–0.19); retrans 0/s (0–0.2); busiest core 10 % (5–27) |
| Loss 1 %, `demo-loss` | network | 5 of 5 | retrans 40/s (33–42); RTT p99 1.49 ms (0.23–4.12) |
| Bandwidth 200 Mbit/s | bandwidth | 5 of 5 | 0.199 Gbit/s (0.198–0.199) |
| Delay, baseline from the clean run of the same repetition | network | 5 of 5 | RTT p99 27 ms (26–27.4) |
| CPU saturation | host cpu | 5 of 5 | busiest core 100 % |
| HTTP clean, 3 request rates | no bottleneck | 15 of 15 | at 500 req/s: p99/p50 2.3 (2.1–17.2) |
| HTTP loss 1 %, 3 request rates | network | 15 of 15 | at 500 req/s: p99/p50 149 (98–204) |
| Uncapped flows on a clean 1 Gbit/s link (`iperf3-incast`, 20 ms queue, 1–5 senders, 3 repetitions) | bandwidth | **0 of 12: all read "network"** | 0.75–0.86 Gbit/s in total |

What the repeats add:

- **A false verdict on the second machine.** The shaped 1 Gbit/s link delivers only 0.75–0.86 Gbit/s there, below the
  0.9 × capacity threshold, so the saturation rule stays silent and the queue (RTT p99 5–30 ms against about 0.2 ms)
  reads as a network problem. On Linux the same single flow reached 0.99 Gbit/s. The saturation rule works only when
  `capacity` matches what the path can deliver. Neither `capacity` nor the threshold was changed to hide this.
- **Retransmits are the stable loss signal.** RTT p99 under loss was sometimes at the baseline level.
- **One clean HTTP run had a long tail** (p99 35.7 ms, p99/p50 17.2) and still read "no bottleneck".

## What was not validated

- **Probe loss.** The agent pings once a second, so a 10 s baseline has about ten probes; one lost probe is 10 %.
  `demo-loss` had 5 % lost probes in the baseline under the lossy profile and 3 % in the step: the loss was visible only
  through retransmits.
- **CPU as a real limit.** `stress-ng` does not slow iperf3 here (a fair scheduler, and 1 Gbit/s needs less than a core).
  The run shows that the symptom is detected, not that the CPU limits throughput.
- **Isolation and MPI.** The mixed and OSU runs were not repeated.
