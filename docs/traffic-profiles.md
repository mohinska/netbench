# Traffic profiles and network requirements of data center workloads

This document describes four data center workload classes: what their traffic looks like (the *profile*)
and what they need from the network (the *requirements*, in SLA form). The requirements are the main result
of the project: the test scenario matrix and the experiments are built from them. The PoC utility only
demonstrates how some of them can be checked from host metrics.

Status: the structure of the requirements part is agreed and all four classes are filled from the sources
(first-hand reading, 2026-12). Cloud-native is the weakest part: for bandwidth, incast, ECMP and link failure
no source read measures microservices directly, so those rows give neighbouring facts and our assessment
*(assumption)*. A number without a stated threshold in the source is left as `TODO` or
marked as our reading, not guessed. The profile part is literature-based. Measured profiles from our testbed are
added after the experiments (T15): see "What the testbed showed" before the sources.

## Summary: what each class needs from the network

Priority: **critical** = a violation breaks the workload's goal; **important** = it degrades the goal;
`—` = not relevant or minor; `TODO` = not yet assessed. Details, targets and sources are in the class sections.

| Requirement | AI/HPC backend | Frontend / HTTP | Distributed storage | Cloud-native |
|---|---|---|---|---|
| Goal | Iteration completion time | p99 request latency | Goodput, no throughput collapse | End-to-end request tail |
| Bandwidth | **critical** | — | important | — *(assumption)* |
| Base latency | important | important | important | important |
| Tail latency and jitter | **critical** | **critical** | important | **critical** |
| Loss and reordering | **critical** | **critical** | **critical** (synchronized reads) | important |
| Burst / incast tolerance | **critical** | **critical** | **critical** | important *(assumption)* |
| Path balance (ECMP) | **critical** | — | important | — *(assumption)* |
| Isolation from other traffic | important | **critical** | important | important |
| Behaviour on link failure | **critical** | important *(assumption)* | important | important *(assumption)* |

## Method

### Requirements

A requirement links the workload's goal to what the network must provide:

**goal → mechanism (why the network affects it) → requirement.**

The profile (next subsection) is the input: it explains *why* a requirement has its value. Every class is
described with the same eight requirements:

1. **Bandwidth:** sustained and peak per host.
2. **Base latency:** unloaded, small messages.
3. **Tail latency and jitter:** under load.
4. **Loss and reordering.**
5. **Burst / incast tolerance:** fan-in degree the network must absorb.
6. **Path balance:** ECMP behaviour for a few large flows.
7. **Isolation:** how much other traffic may hurt this one (links to the mixed-workload experiments).
8. **Behaviour on link failure.**

A requirement that does not apply to a class is marked `n/a` with a one-line reason.

Each class gets a table with these columns:

| Column | Content |
|---|---|
| Requirement | One of the eight above |
| Target | Metric, statistic, **load condition** and threshold, e.g. "p99 RTT with competing bulk traffic at 70 % utilization ≤ k × idle". A target without a load condition is not an SLA. The condition also ties the row to the mixed-workload experiments. |
| Priority | critical / important / `—` (see the summary) |
| Mechanism → consequence | Why the network affects the goal, and what happens when the target is violated. This column makes a row a requirement and not just a characteristic. |
| Source / status | Citation, and one of: *fact* (measured in the source), *vendor guidance*, *assumption* |

Where possible, targets are also stated in a **scale-free form** (share of line rate, loss fraction,
tail/median ratio, fan-in degree). Absolute values (Gbit/s, µs) are marked *at source's scale*: a 1 Gbit/s
testbed cannot reproduce them, but it can show the scale-free form. How a requirement is checked from host
metrics belongs to the test scenario matrix, not to this document.

### Profile

Each class is also described along ten dimensions:

| Dimension | Question it answers | Values |
|---|---|---|
| Direction | Where the traffic goes | North-South (to/from outside), East-West (server to server) |
| Communication pattern | Who talks to whom | One-to-one, one-to-many, many-to-one, all-to-all |
| Flow count | How many concurrent flows and src/dst pairs | Few, many |
| Load distribution | How evenly traffic spreads over hosts and links | Uniform, concentrated, hotspot |
| Time structure | How intensity changes over time | Constant, bursty, periodic, on-off |
| Transfer size | Data per transfer | Short, long, mixed |
| Synchronization | Whether senders act at the same moment | Synchronized, asynchronous |
| Bandwidth demand | Share of link capacity needed | Low, moderate, high, near line-rate |
| Latency sensitivity | What hurts the workload more | Latency-sensitive, throughput-oriented |
| Loss sensitivity | How much one lost packet costs | Loss-sensitive, loss-tolerant |

Every value cites a source from the [list at the end](#sources). A value marked *assumption* is our own
reasoning from how the workload works; no source in the list states it directly. Experiments (T15) check
these first.

General background for all classes: in measured data centers most flows are small (80 % under 10 KB), most
bytes are in the largest 10 % of flows, and traffic from a rack is ON/OFF with heavy-tailed periods [1].

## Profile summary

| Dimension | AI/HPC backend | Frontend / HTTP | Distributed storage | Cloud-native |
|---|---|---|---|---|
| Direction | East-West [4] | North-South at the edge, East-West to caches behind it [2] | East-West (replication) + client side [7] | Mostly East-West *(assumption)* |
| Pattern | All-to-all; ring / tree [4] | One-to-many fan-out, many-to-one replies [3] | One-to-many writes [7], many-to-one reads [6] | Tree-shaped call graphs [10] |
| Flow count | Few (low entropy) [4][5] | Many: 100s of peers at once [2] | Few, large *(assumption)* | Many *(assumption)* |
| Distribution | Concentrated, uneven over ECMP paths [4][5] | Uniform, load-balanced [2] | Concentrated in the storage cluster [2] | Hotspots [10] |
| Time | Periodic, on-off bursts at ms scale [4][5] | Continuous, no on-off [2] | Bursty *(assumption)* | Bursty *(assumption)* |
| Transfer size | Long: 128–512 KB per NIC message [4] | Short: 2–20 KB queries [3] | Long: 1–100 MB background flows [3] | Short RPCs, heavy tail [17] |
| Synchronization | Synchronized every iteration [4] | Async across users, synchronized within a query [3] | Synchronized striped reads [6] | Mostly RPC (76 %), 23 % asynchronous via message queues [10] |
| Bandwidth | Near line-rate in bursts [4][5] | Low per server [2] | High [7] | Low–moderate *(assumption)* |
| Latency | Sensitive: step waits for the slowest transfer [4] | Sensitive, tail latency [3][8] | Throughput-oriented [3] | Sensitive, tail amplified by fan-out [8][9] |
| Loss | Sensitive: lossless fabric [4] | Sensitive: timeouts on short flows [3] | Tolerant in bulk, collapses under incast [6] | Sensitive *(assumption)* |
| Our tool | OSU over MPI | wrk2 | iperf3 (approximation) | Theory; wrk2 for the ingress part |

## AI/HPC backend

Distributed model training and HPC jobs. Training repeats iterations; in each one the GPUs synchronize
gradients or parameters several times, moving large amounts of data within milliseconds [4]. Meta runs this
traffic on a separate backend network; the frontend network carries data ingestion, checkpointing and
logging [4].

**Goal:** iteration completion time. A collective step finishes when its slowest transfer finishes [4].

### Profile

| Dimension | Value | Source |
|---|---|---|
| Direction | East-West, on a dedicated backend fabric | [4] |
| Pattern | Depends on the collective: AlltoAll(v) is a full mesh with possible incast; AllReduce is a ring or tree (2-to-1 incast for tree); AllGather and ReduceScatter are rings | [4] |
| Flow count | Few flows with low diversity; low entropy in the 5-tuple compared with other DC traffic | [4][5] |
| Distribution | Concentrated: low entropy makes ECMP hashing uneven (hash polarization); ECMP "rendered poor performance" | [4][5] |
| Time | On-off at millisecond granularity; repetitive and predictable flow patterns; periodic | [4][5] |
| Transfer size | Long: 1–4 MB per GPU message, 128–512 KB per NIC message | [4] |
| Synchronization | Synchronized: all GPUs exchange data at the same steps of every iteration | [4] |
| Bandwidth | Near line-rate: each flow can reach NIC line rate during a burst | [4][5] |
| Latency | Needs "high bandwidth and low, predictable latency"; a slow transfer delays the whole collective | [4] |
| Loss | Loss-sensitive: the backend provides lossless transport (RoCEv2) | [4] |

**Depends on:** parallelism strategy (DDP → AllReduce, FSDP → AllGather / ReduceScatter, embedding
distribution → AlltoAll(v)) [4]; number of NICs and collective channels, which set flow entropy
(log(M·N) for AlltoAll, log(M) for ring collectives) [4]; message size [4]; job size, which in production
is mostly a multiple of 8 GPUs (one host) [4]; iteration time *(assumption)*.

**In this project:** OSU Micro-Benchmarks over MPI (`osu_latency`, `osu_bw`, `osu_alltoall`) on CPUs over
TCP. There is no GPU or RDMA, and links are 1 Gbit/s, so we reproduce the communication pattern
(synchronized collectives, all-to-all, few large flows), not its scale or the lossless transport.

### Network requirements

| Requirement | Target | Priority | Mechanism → consequence | Source / status |
|---|---|---|---|---|
| Bandwidth | One 400 Gbit/s NIC per GPU on a non-blocking backend (*at source's scale*). Scale-free: bursts reach ≈100 % of NIC rate for seconds to tens of seconds; leaf-to-spine capacity ≥ 1:1, kept at 1:1.125 to leave room for up to two link failures | critical | Every flow can hit NIC line rate during a gradient burst, so a shortfall shows up as persistent congestion. Meta's 1:1 stage had lower and inconsistent AllReduce bandwidth, attributed to static-routing collisions; adding capacity (1:2) fixed it at 2× network cost | [4] §2.4, §3.2, §6.2; [5] §2.2, §3. Fact |
| Base latency | Low, stable unloaded RTT against a baseline. Meta measured ≈22 µs unloaded (*at source's scale*), while NCCL defaults assume < 10 µs. No source states an absolute threshold, only the assumption NCCL makes: TODO | important | NCCL's tuning assumes a low-latency fabric; a higher RTT needed larger messages and more data in flight. Cutting switch latency gave up to 15 % for small latency-sensitive collectives. A firmware change that raised port-to-port latency regressed jobs while no congestion metric moved | [4] §6.1, §6.4.1. Fact; threshold TODO |
| Tail latency and jitter | No long-tail flow: a collective's slowest flow ≈ the median flow. Scale-free measure: P99/P50 of collective latency. No source states an SLA value; the measured reference points are 1.5×–4× in large public-cloud data centers (cited in [15] from earlier work; [15]'s own measurement is up to 3.2× for an 8-node Gloo all-reduce on AI cloud platforms), where the gradient-aggregation step took about three times longer under tail-heavy conditions. Our target is to stay clearly below that range on a dedicated fabric: numeric value TODO (no source). Meta cut the P90 wait for rendezvous messages (CTS/ACK) from 43 µs to 4 µs with a high-priority queue (*at source's scale*) | critical | A collective completes only when its slowest flow does; any long-tail flow holds up every parallel group. Synchronous pretraining "does not care about mean performance, only the tail matters" | [4] §5, §6.1; [5] §2.2; [11] §5.2.6; [15] §1, §2, §5. Fact (measured range); numeric SLA absent in sources |
| Loss and reordering | Lossless fabric: RoCEv2 with DSCP-based PFC and one lossless queue; drops only from unhealthy elements or misconfiguration. Persistent loss far below 0.1 % *(our reading of the data below)*. The two measured anchors are at least five orders of magnitude apart: below 1 lost packet in 25 M (4×10⁻⁸, over MRC, not RoCEv2) at the low end, and zero goodput at 1/256 (3.9×10⁻³) on an older go-back-0 NIC at the high end; where between them the limit lies depends on the loss-recovery scheme, and no source states it. In a 64-way ring all-reduce, RoCE at 1 % loss was "pretty much unusable" and the selective-retransmit transport reached only about a third of intended throughput; a 75K-GPU job ran below 1 lost packet in 25 million after warm-up. Observation, not a requirement: in a flowlet-switching experiment [4], reordering was below 1 packet/s with a 256–512 µs flowlet interval (≈ half the RTT) | critical | Loss recovery is go-back-N; a dropped ACK/NACK causes a Local ACK Timeout on the order of milliseconds. With an older go-back-0 NIC a drop rate of 1/256 (0.4 %) gave zero goodput (livelock, link at line rate, no progress). Alibaba: provide enough bandwidth for bursts "to avoid packet loss" | [4] §4.5, §5.1, §6.3; [5] §2.2; [11] §3, §5.2.6 (preprint); [13] §4.1. Fact; no stated numeric SLA, threshold is our reading |
| Burst / incast tolerance | Absorb AlltoAll microbursts and incast. Meta ran a 16:1 incast on 400G with PFC only plus receiver-driven admission in the collective library; spine switches have deep buffers; alarm at 80 % leaf buffer occupancy (*at source's scale*) | critical | AlltoAll is N-to-N with possible incast, tree AllReduce has 2-to-1 incast. Measured leaf buffer occupancy (128 GPUs): AlltoAll 65.6 MB vs AllReduce 13 MB. DCQCN tuning gained ≤ 3 % but made PFC 2–3× worse, so Meta dropped it | [4] Table 1, Table 2, §5.2, §6.3.2. Fact |
| Path balance (ECMP) | Few large flows spread evenly. Scale-free: Max-Mean Ratio (flows on the busiest link / mean per link) close to 1. Meta: average MMR > 1.2 for 1,000 flows on 16 links in simulation, worse in production; link utilization 40–90 % with E-ECMP vs ≈80 % with traffic engineering | critical | Low 5-tuple entropy makes elephant flows collide, causing persistent congestion. E-ECMP with QP scaling gave up to 40 % better AllReduce. Alibaba: three hash stages on the same 5-tuple cause hash polarization; a 2-tier dual-plane design avoids it | [4] §2.4, §4.1–§4.4; [5] §2.2, §3. Fact |
| Isolation | Training traffic on its own backend fabric; ingestion, checkpointing and logging on a separate frontend network with enough ingress bandwidth; CTS/ACK in a higher-priority queue. Scale-free: victim slowdown ratio = uncongested runtime / congested runtime of a collective (1.0 = fully isolated), measured in the mixed-workload experiments. Measured reference points on HPC fabrics (steady all-to-all aggressor on half the nodes): ≈ 0.95–1.05 on Leonardo (HDR InfiniBand) and ≈ 1.0 on LUMI (Slingshot), but down to 0.45 on a blocking fat-tree (CRESCO8) at 64+ nodes; with a steady incast aggressor Leonardo fell to 0.2 (> 5× slower) at 32–64 nodes. No source gives an acceptable ratio: TODO | important | The two networks have "very different and often conflicting requirements"; physical separation gave an ideal environment for latency-sensitive RoCE. Alibaba separates them so frontend traffic does not affect training. On shared HPC networks, congestion from other jobs caused runtime variability of up to 100 % for a 512-node MILC job | [4] §3.2, §3.4; [5] §3; [12] §1 (citing an earlier measurement); [16] §V. Fact (design and measured range); numeric threshold TODO. GPCNeT's own paper could not be fetched (HTTP 403 on three attempts), so its congestion-impact figures are not used |
| Link failure | No single point of failure at the access layer (dual-ToR: each NIC port on a different ToR); headroom for up to two link failures. Alibaba production: 0.057 % of NIC–ToR links fail per month, 0.051 % of ToRs crash, 5K–60K link flaps per day | critical | A failure delays or crashes the current iteration and rolls the job back to its last checkpoint (taken every 2–4 h); a fault costs 20× more than in general cloud computing. A job saw 1–2 crashes per month. Meta: traffic engineering underperformed ECMP once several links failed, which happened more than expected | [5] §1, §2.3; [4] §4.4, §6.2. Fact |

## Frontend / HTTP services

User requests enter from outside and hit web servers behind load balancers. To build a reply, a web server
fetches data from cache servers, and on a miss the cache reads from the database [2]. Search-style services
split a query across many workers and aggregate the answers (partition/aggregate) [3].

**Goal:** p99 request latency. Variability of each component is magnified at the service level [8].

### Profile

| Dimension | Value | Source |
|---|---|---|
| Direction | North-South for user requests; East-West behind it: web servers talk primarily to cache servers | [2] |
| Pattern | One-to-many fan-out to workers or caches, then many-to-one replies to the aggregator, which can cause incast | [3] |
| Flow count | Many: servers talk to hundreds of hosts and racks concurrently | [2] |
| Distribution | Uniform: load balancing spreads traffic so evenly that heavy hitters are not much larger than the median flow | [2] |
| Time | Continuous arrivals, no on-off behavior; demands are stable even over sub-second intervals | [2] |
| Transfer size | Short: query traffic is 2–20 KB; median packet under 200 bytes for non-Hadoop traffic | [2][3] |
| Synchronization | Asynchronous across users; within one query the worker replies are synchronized | [3] |
| Bandwidth | Low per server: web server link utilization is low | [2] |
| Latency | Latency-sensitive; variability of each component is magnified at the service level, so the tail matters | [3][8] |
| Loss | Loss-sensitive: a lost packet in a short flow often means a retransmission timeout, far longer than the flow | [3] |

**Depends on:** request rate; fan-out degree (number of workers or caches per request) [3][8]; response size;
cache hit rate [2]; queue buildup from background traffic on shared links [3].

**In this project:** wrk2 at a fixed request rate against an HTTP server, measuring p50/p95/p99. This
covers the North-South request/response part; the fan-out to caches behind the web tier is not reproduced.

### Network requirements

| Requirement | Target | Priority | Mechanism → consequence | Source / status |
|---|---|---|---|---|
| Bandwidth | Low per host: at Facebook the average 1-minute host link utilization was below 1 % on 10 Gbit/s links; median 10–20 % on RSW–CSW links, busiest 5 % of links 23–46 % (*at source's scale*) | — | Load balancing spreads traffic so evenly that demand is stable over sub-second intervals; capacity is not what decides the SLA, queueing is | [2] §4.1, §5. Fact |
| Base latency | Unloaded RTT ≈ 100 µs intra-rack and < 250 µs inter-rack (*at source's scale*), small against per-task deadlines of 10–100 ms inside an all-up SLA of 230–300 ms | important | A request makes 1–4 partition/aggregate iterations (up to 20), so per-hop delays add up and lag in one layer delays the next | [3] §2.1. Fact |
| Tail latency and jitter | p99.9 of worker responses inside the 10–100 ms task deadline; queueing delay kept far below it. Scale-free: p99.9 / median response time. Measured: with long flows on the same queue 90 % of responses waited < 1 ms, 10 % waited 1–14 ms | critical | A task that misses its deadline is dropped from the result (lower quality or long lag for ≥ 1 in 1000 responses). Long flows build queues in shallow shared buffers, so short flows wait behind them even with no loss. In one measured service at ≈ 350 Mbit/s peak per server, TCP p99 was 700 µs with spikes of several ms, against 90 µs for RDMA without drops | [3] §2.1–§2.3; [13] §5. Fact |
| Loss and reordering | No packet loss on short query flows. Stack RTO_min was 300 ms against 10–100 ms deadlines | critical | A 2 KB response is two packets, so one loss almost always means a timeout, and the response misses the aggregator deadline | [3] §2.3.2. Fact |
| Burst / incast tolerance | Absorb a fan-in of tens of workers answering together. Production case: 43 workers × 2 KB = 86 KB (≈ 1 ms at 1 Gbit/s) still caused loss because long flows occupied the queue | critical | Partition/aggregate synchronizes the responses. All but one arrived within 12.4 ms; the lost one came back after RTO_min (300 ms). Developers capped responses at 2 KB and jittered requests over a 10 ms window to avoid timeouts; switching the jitter off cut the 95th percentile 10× but doubled the 99.9th | [3] §2.3.2. Fact |
| Path balance (ECMP) | Not a binding requirement: many small flows spread evenly; heavy hitters are not much larger than the median flow | — | Hash-based balancing works with high flow entropy; the contrast with AI/HPC is the point | [2] §5. Fact |
| Isolation | Short query flows must not queue behind background bulk flows. Scale-free: p99 inflation of the HTTP workload when bulk traffic shares the path, measured in the mixed-workload experiments | critical | Queue buildup from large flows is the second delay source after incast and needs no packet loss; the switch buffer is shared between both kinds of flow | [3] §2.3. Fact; threshold TODO (no source read gives an acceptable p99 inflation) |
| Link failure | Redundant paths must actually carry the traffic when a link fails: over a year in Microsoft data centers, redundancy reduced the median impact of failures by up to 40 % (*at source's scale*, 1:1 redundant tree, not leaf-spine). Load balancers failed most often (about 1 in 5 in a year), top-of-rack switches under 5 %; these counts include planned maintenance, and the authors say they should not be read as application impact | important *(assumption)* | A lost packet on a short flow means a timeout [3], so a failover that drops or blackholes traffic lands directly in p99 | [18] §1, §4.3, §5.1, §6. Fact (general data center); priority is our assessment |

## Distributed storage

Storage clusters such as Ceph keep several copies of data. A client writes to a primary node, which forwards
the write to the replicas [7]. Ceph separates a public network (clients) from a cluster network (replication,
heartbeats, recovery, backfill) [7]. Reads striped over several servers return data to one client at the same
moment [6].

**Goal:** goodput of transfers, without throughput collapse under incast [6].

### Profile

| Dimension | Value | Source |
|---|---|---|
| Direction | East-West between storage nodes (replication, recovery) plus client-to-storage traffic | [7] |
| Pattern | One-to-many on write (primary → replicas); many-to-one on striped reads | [6][7] |
| Flow count | Few large flows per transfer | *assumption* |
| Distribution | Concentrated inside the storage cluster: at Facebook, Hadoop traffic stays within Hadoop hosts (99.8 %) | [2] |
| Time | Bursty: client bursts plus long background periods during recovery or rebalancing | *assumption* |
| Transfer size | Long: throughput-sensitive background flows of 1–100 MB | [3] |
| Synchronization | Synchronized reads from many servers to one client | [6] |
| Bandwidth | High: replication "imposes additional load on Ceph networks", and the network carries client, replication and recovery traffic | [7] |
| Latency | Throughput-oriented for bulk transfers | [3] |
| Loss | Tolerant in steady bulk transfer; under incast, losses cause retransmission timeouts of hundreds of ms and throughput collapse | [6] |

**Depends on:** replication factor (each client write becomes several copies on the cluster network) [7];
number of servers per striped read and switch buffer size, which decide incast [6]; object or block size;
recovery and rebalancing events *(assumption)*.

**In this project:** iperf3 bulk TCP with parallel flows as a storage-like load. It reproduces long,
bandwidth-hungry flows and their competition with other traffic. It does not reproduce replication logic,
striped reads, or disk behavior.

### Network requirements

| Requirement | Target | Priority | Mechanism → consequence | Source / status |
|---|---|---|---|---|
| Bandwidth | At least 10 Gbit/s between hosts and clients; 25 Gbit/s for substantial workloads; 40 Gbit/s or more on rack uplinks (*vendor guidance, at source's scale*). 1 Gbit/s only for small clusters in normal operation | important | The network carries client traffic plus replication and recovery traffic. Re-replicating 1 TiB takes 3 h at 1 Gbit/s and 20 min at 10 Gbit/s; a faster network shortens the window in which a second failure can lose data | [7] (Ceph hardware and network sizing pages; Red Hat Ceph Storage 1.3 hardware guide). Vendor guidance |
| Base latency | The network should add only microseconds to a storage path whose NVMe SSD devices respond in hundreds of µs. Azure: RDMA gives a few µs of processing latency; RTT within a region ranges from a few µs to 2 ms. No numeric target is stated for TCP-based storage such as Ceph | important | A slow stack or slow loss recovery lands directly in request latency: Azure's first NICs needed hundreds of µs to recover one lost packet, worse than the TCP stack | [14] §2.1, §2.3. Fact; numeric target TODO |
| Tail latency and jitter | Time to read a striped block ≈ the slowest server's time; no retransmission timeout inside a block read. Scale-free measure: block read time / ideal time (bytes ÷ line rate), target ≈ 1. In [6]'s setup (1 Gbit/s, 256 KB per server) the ideal time is 2.1 ms for one server and 14.7 ms for 7 servers; one 200 ms stall is ≈ 95× the first and ≈ 14× the second. No source states an SLA value: numeric target TODO (derived reading: ratio far above 1 means a timeout happened) | important | A striped read is limited by the request completion time of the slowest storage node. One stalled flow during a block transfer leaves the link idle for about 200 ms (RTO_min), one to two orders of magnitude over the transfer itself | [6] §1, §4.2 (Fig. 5). Fact; arithmetic ours; numeric SLA TODO |
| Loss and reordering | Zero timeout-causing loss during synchronized reads; steady bulk transfer tolerates loss. Scale-free: retransmitted bytes were only ≈2 % of transmissions, yet goodput fell by up to an order of magnitude. Azure's design target for RDMA storage: near-zero packet loss (PFC plus DCQCN) | critical (synchronized reads) | The cost of a loss is the idle link while one flow waits for its timeout (RTO_min 200 ms), not the resent bytes. NewReno/SACK improve goodput over Reno but do not prevent the collapse | [6] §4.2, §5.1, Table 2; [14] §1, §2.3. Fact |
| Burst / incast tolerance | Fan-in the client-side switch port can absorb: with 1 Gbit/s links, ≈100 µs RTT and 256 KB per server, goodput collapsed by about an order of magnitude beyond ≈7 servers on a small-buffer switch. Scale-free: the number of servers before collapse grows with per-port buffer (doubling the buffer doubled it in simulation) | critical | Many servers answer one client at once; their burst overflows the port buffer, TCP loses packets and times out. A large-buffer switch (≥ 1 MB per port) showed no collapse up to 87 servers, but even a 1 MB buffer gave only ≈65 % of line rate at 64 servers. Cutting RTO_min to 200 µs gave about 10× goodput in simulation; Ethernet flow control worked only in the simplest single-switch case | [6] §4.1–§4.3, §5.2, §6, Table 2. Fact (2008 hardware; at source's scale) |
| Path balance (ECMP) | Bonded links spread traffic: active/active across two switches; check that the hash policy distributes traffic (LACP layer 2+3 or 3+4) | important | The wrong hash choice "can result in imbalanced network link utilization". Bonding across separate switches also removes a single switch as a failure domain | [7] (Ceph network config reference, network sizing). Vendor guidance |
| Isolation | Optional dedicated cluster network for replication, recovery and heartbeats; worth it when client traffic is high or links are slow (1–10 Gbit/s) | important | OSDs send replication and recovery over the cluster network, so it "may improve performance"; the docs also say it often has no significant effect on overall performance and adds complexity | [7] (Ceph network config reference). Vendor guidance |
| Link failure | Both public and cluster networks must work; links bonded to redundant switches | important | Heartbeats run over both networks: if the cluster network fails while the public one works, OSDs report each other down and can flap, which disrupts client I/O. A slow network lengthens recovery | [7] (Ceph network config reference, hardware recommendations, OSD troubleshooting: "Flapping OSDs"). Vendor guidance |

## Cloud-native services

Applications built from many small services that call each other over RPC or HTTP [9]. A user request
becomes a call graph across services [10].

**Goal:** end-to-end request tail latency. Fan-out magnifies component tail latency [8][9].

### Profile

| Dimension | Value | Source |
|---|---|---|
| Direction | Mostly East-West between services; North-South only at the ingress | *assumption* |
| Pattern | Call graphs are tree-like, with heavy-tailed size | [10] |
| Flow count | Many: one request touches many services | *assumption* |
| Distribution | Hotspots: many microservices are hot-spots in production traces | [10] |
| Time | Bursty, following user load | *assumption* |
| Transfer size | Short RPC messages, heavy tail: half of methods have a median request under 1530 B and response under 315 B; P99 196 KB and 563 KB | [17] §2.5 |
| Synchronization | Mixed: 76 % of calls between stateless microservices are RPC, 23 % go through message queues (asynchronous), 1 % IPC. That an RPC caller waits for its callee is our assumption | [10] §2 |
| Bandwidth | Low to moderate per service | *assumption* |
| Latency | Latency-sensitive: fan-out magnifies component tail latency, and one slow dependency degrades end-to-end tail | [8][9] |
| Loss | Loss-sensitive: a timeout on one RPC adds to the request tail | *assumption* |

**Depends on:** call graph depth and width (mean depth 4.27, more than 4 % of graphs deeper than 10) [10]; number of services and their placement *(assumption)*; RPC
framework and message size *(assumption)*; request rate.

**In this project:** studied in theory only. wrk2 approximates the ingress HTTP part.

### Network requirements

| Requirement | Target | Priority | Mechanism → consequence | Source / status |
|---|---|---|---|---|
| Bandwidth | No numeric target: no source read states per-service bandwidth (TODO). Message sizes are known: half of RPC methods have a median request under 1530 B and response under 315 B, while P99 reaches 196 KB and 563 KB (*at source's scale*) | — *(assumption)* | Typical calls fit in a few packets, and the measured cost of the network in microservices is processing time [9]. The risk is the tail of sizes: a small RPC queued behind a large one waits for it | [17] §2.5; [9] §1. Fact (sizes); priority is our assessment |
| Base latency | Low, stable per-hop latency: every call in the graph pays it. In DeathStarBench, network processing took 36.3 % of the Social Network's execution time (3.8 ms end to end) against 13.6 % for a monolithic MongoDB (0.38 ms) | important | Microservices spend much more time sending and processing RPCs, so base latency multiplies along the call chain. Offloading RPC processing to an FPGA improved network performance 10–60× | [9] §1, Fig. 3. Fact (benchmark, at source's scale) |
| Tail latency and jitter | Per-hop p99 much tighter than the end-to-end target. Responses within 100 ms feel fluid to users | critical | Variability of each component is magnified at the service level: with 10 ms typical and 1 s p99 servers, 100 parallel calls make 63 % of requests exceed 1 s; at 1 slow in 10,000 and 2,000 servers, almost 1 in 5 do. In a real Google service p99 of one request was 10 ms but 140 ms for all. Queueing in switches amplifies it | [8] pp. 74–77. Fact |
| Loss and reordering | No retransmission timeout on an RPC (assumption: sources measure this on partition/aggregate traffic, not on microservice RPCs) | important | A 200–300 ms timeout on one call adds directly to the request tail and is amplified by fan-out and call depth *(our inference from [3] and [8])* | [3], [8]. Assumption |
| Burst / incast tolerance | Absorb the replies to one service's parallel calls arriving together. Call graphs branch like a tree, and more than 10 % contain over 40 unique microservices; no source read gives a fan-in degree or measures incast between microservices: numeric target TODO | important *(assumption)* | The same many-to-one pattern as partition/aggregate, where synchronized replies overflow the switch queue [3] | [10] §1, §3.1 (graph shape, fact); [3] §2.3.2; applying it to RPCs is our inference |
| Path balance (ECMP) | Not a binding requirement, as for frontend: many small flows spread evenly | — *(assumption)* | Load is uneven across *services* (more than 5 % of microservices handle 95 % of invocations [10]), which is placement and load balancing, not ECMP hashing. Open point: RPCs multiplexed on a few long-lived connections would give ECMP little to spread; no source read measures this | [10] §3.1; [2] §5. Assumption |
| Isolation | A slow or congested dependency must not spread. Scale-free: p99 inflation of an RPC chain under cross traffic, measured in the mixed-workload experiments | important | In the Social Network benchmark, mismanaging a single dependency raised tail latency 10.4× and needed a long time to recover. This is a software dependency effect; the same amplification applies to network-induced delay *(our inference)* | [9] §1. Fact (software); inference for network |
| Link failure | Redundant paths must actually carry the traffic when a link fails. In Microsoft data centers over a year, redundancy reduced the median impact of failures by up to 40 %: in the median a redundancy group carried 93 % of its pre-failure traffic, a single failed link 65 % (*at source's scale*, 1:1 redundant tree, not leaf-spine) | important *(assumption)* | Failures lose many small packets (keep-alives, ACKs); a lost RPC packet costs a timeout that adds to the request tail | [18] §1, §5.1. Fact (general data center, not microservice-specific); priority is our assessment |

## What the testbed showed

The demo ([experiments](results/experiments.md), [validation](results/validation.md)) checked part of the scale-free forms
of these requirements on a 1 Gbit/s virtual leaf-spine. This does not change the targets above; it says which of them a run
could confirm.

| Requirement | Result of the runs |
|---|---|
| Loss and reordering (frontend) | **Confirmed:** under 1 % loss the request tail detaches from the median (one lost packet = a retransmission timeout) |
| Bandwidth | **Confirmed** where the shaped link delivers its capacity; on one of the two machines a saturated 1 Gbit/s link read as "network" |
| Base latency (AI/HPC) | Measurable with OSU; shows as a verdict only against a clean baseline |
| Burst / incast (storage, AI/HPC) | **Not reproduced as a collapse** with up to 5 senders, also with a shortened queue |
| Isolation | **Inconclusive:** the shared queue grew but no workload lost throughput or MPI latency, which a 1 Gbit/s link cannot explain; the shaper holds the rate only approximately |
| Tail latency of a collective, ECMP, link failure | **Not measured:** OSU prints an average; no per-link counters or failure profile |

Numbers, repetitions and limits: [results at a glance](results/experiments.md#1-results-at-a-glance).

Gaps that remain in the sources: no numeric SLA for tail latency, base latency (AI/HPC), isolation or storage block reads,
and no cloud-native source that measures incast, ECMP or link failure for microservices. [Recommendations](recommendations.md) puts the requirements in order with the tests.

## Sources

1. T. Benson, A. Akella, D. A. Maltz. *Network Traffic Characteristics of Data Centers in the Wild.* IMC 2010.
   [PDF](https://www.cl.cam.ac.uk/teaching/2122/L50/papers/paper7.pdf)
2. A. Roy, H. Zeng, J. Bagga, G. Porter, A. C. Snoeren. *Inside the Social Network's (Datacenter) Network.*
   SIGCOMM 2015. [doi:10.1145/2785956.2787472](https://doi.org/10.1145/2785956.2787472)
3. M. Alizadeh et al. *Data Center TCP (DCTCP).* SIGCOMM 2010.
   [PDF](https://people.csail.mit.edu/alizadeh/papers/dctcp-sigcomm10.pdf)
4. A. Gangidi et al. *RDMA over Ethernet for Distributed AI Training at Meta Scale.* SIGCOMM 2024.
   [PDF](https://engineering.fb.com/wp-content/uploads/2024/08/sigcomm24-final246.pdf)
5. K. Qian et al. *Alibaba HPN: A Data Center Network for Large Language Model Training.* SIGCOMM 2024.
   [doi:10.1145/3651890.3672265](https://doi.org/10.1145/3651890.3672265),
   [PDF](https://ennanzhai.github.io/pub/sigcomm24-hpn.pdf)
6. A. Phanishayee et al. *Measurement and Analysis of TCP Throughput Collapse in Cluster-based Storage
   Systems.* FAST 2008. [PDF](https://www.pdl.cmu.edu/ftp/Storage/FASTIncast.pdf)
7. Ceph documentation: [Network Configuration Reference](https://docs.ceph.com/en/tentacle/_sources/rados/configuration/network-config-ref.rst.txt),
   [Primary log-based replication](https://docs.ceph.com/en/pacific/dev/osd_internals/log_based_pg/),
   [Hardware recommendations](https://docs.ceph.com/en/latest/start/hardware-recommendations/),
   [Network sizing](https://docs.ceph.com/en/latest/start/hardware-networks/) (the last two are the
   development version, read 2026-12-07);
   [Troubleshooting OSDs](https://docs.ceph.com/en/latest/rados/troubleshooting/troubleshooting-osd/) (section "Flapping OSDs", read 2026-12-16);
   Red Hat Ceph Storage [Networking Recommendations](https://docs.redhat.com/en/documentation/red_hat_ceph_storage/1.3/html/hardware_guide/networking_recommendations).
8. J. Dean, L. A. Barroso. *The Tail at Scale.* Communications of the ACM 56(2), 2013.
   [PDF](https://pdos.csail.mit.edu/6.824/papers/tail-dean.pdf)
9. Y. Gan et al. *An Open-Source Benchmark Suite for Microservices and Their Hardware-Software Implications
   for Cloud & Edge Systems* (DeathStarBench). ASPLOS 2019.
   [PDF](https://www.csl.cornell.edu/~delimitrou/papers/2019.asplos.microservices.pdf)
10. S. Luo et al. *Characterizing Microservice Dependency and Performance: Alibaba Trace Analysis.* SoCC 2021.
    [PDF](https://repository.um.edu.mo/bitstream/10692/110083/1/2021_Characterizing%20microservice.pdf)
11. J. Araujo et al. (OpenAI, Microsoft, AMD, Broadcom and others). *Resilient AI Supercomputer Networking using MRC and SRv6.*
    arXiv:2605.04333, May 2026 (**preprint**, not peer reviewed). [PDF](https://arxiv.org/pdf/2605.04333)
12. A. Patke et al. *Delay Sensitivity-driven Congestion Mitigation for HPC Systems.* ICS 2021.
    [doi:10.1145/3447818.3460362](https://doi.org/10.1145/3447818.3460362)
13. C. Guo et al. *RDMA over Commodity Ethernet at Scale.* SIGCOMM 2016.
    [PDF](https://www.microsoft.com/en-us/research/wp-content/uploads/2016/11/rdma_sigcomm2016.pdf)
14. W. Bai et al. *Empowering Azure Storage with RDMA.* NSDI 2023.
    [PDF](https://www.usenix.org/system/files/nsdi23-bai.pdf)
15. E. Warraich et al. *OptiReduce: Resilient and Tail-Optimal AllReduce for Distributed Deep Learning in the Cloud.*
    arXiv:2310.06993v2, May 2025 (preprint). [PDF](https://arxiv.org/pdf/2310.06993)
16. L. Piarulli et al. *Characterizing the Impact of Congestion in Modern HPC Interconnects.* arXiv:2604.11432, April 2026
    (**preprint**). [PDF](https://arxiv.org/pdf/2604.11432)
17. K. Seemakhupt et al. *A Cloud-Scale Characterization of Remote Procedure Calls.* SOSP 2023.
    [PDF](https://foci.uw.edu/papers/sosp23-rpc.pdf)
18. P. Gill, N. Jain, N. Nagappan. *Understanding Network Failures in Data Centers: Measurement, Analysis, and
    Implications.* SIGCOMM 2011. [PDF](https://www.microsoft.com/en-us/research/wp-content/uploads/2017/01/sigcomm11netwiser.pdf)
