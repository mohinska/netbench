# Traffic profiles and network requirements of data center workloads

This document describes four data center workload classes: what their traffic looks like (the *profile*)
and what they need from the network (the *requirements*, in SLA form). The requirements are the main result
of the project: the test scenario matrix and the experiments are built from them. The PoC utility only
demonstrates how some of them can be checked from host metrics.

Status: **template.** The structure of the requirements part is agreed here; most cells are `TODO` and are
filled class by class with sourced values. The profile part is literature-based. Measured profiles from our
testbed are added after the experiments (T15).

## Summary: what each class needs from the network

Priority: **critical** = a violation breaks the workload's goal; **important** = it degrades the goal;
`—` = not relevant or minor; `TODO` = not yet assessed. Details, targets and sources are in the class sections.

| Requirement | AI/HPC backend | Frontend / HTTP | Distributed storage | Cloud-native |
|---|---|---|---|---|
| Goal | Iteration completion time | p99 request latency | Goodput, no throughput collapse | End-to-end request tail |
| Bandwidth | TODO | TODO | TODO | TODO |
| Base latency | TODO | TODO | TODO | TODO |
| Tail latency and jitter | TODO | TODO | TODO | TODO |
| Loss and reordering | **critical** | **critical** | TODO | TODO |
| Burst / incast tolerance | TODO | TODO | **critical** | TODO |
| Path balance (ECMP) | TODO | TODO | TODO | TODO |
| Isolation from other traffic | TODO | TODO | TODO | TODO |
| Behaviour on link failure | TODO | TODO | TODO | TODO |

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
| Transfer size | Long: 128–512 KB per NIC message [4] | Short: 2–20 KB queries [3] | Long: 1–100 MB background flows [3] | Short *(assumption)* |
| Synchronization | Synchronized every iteration [4] | Async across users, synchronized within a query [3] | Synchronized striped reads [6] | Synchronous call chains *(assumption)* |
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
| Bandwidth | TODO | TODO | TODO | TODO |
| Base latency | TODO | TODO | TODO | TODO |
| Tail latency and jitter | TODO | TODO | TODO | TODO |
| Loss and reordering | TODO: loss fraction under collective load | critical | The step waits for the slowest transfer; the backend is built as a lossless fabric (RoCEv2). A loss delays one transfer and, with it, the whole step *(our inference)* | [4]; lossless design is fact, threshold TODO |
| Burst / incast tolerance | TODO | TODO | TODO | TODO |
| Path balance (ECMP) | TODO | TODO | TODO | TODO |
| Isolation | TODO | TODO | TODO | TODO |
| Link failure | TODO | TODO | TODO | TODO |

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
| Bandwidth | TODO | TODO | TODO | TODO |
| Base latency | TODO | TODO | TODO | TODO |
| Tail latency and jitter | TODO | TODO | TODO | TODO |
| Loss and reordering | TODO: loss fraction at a given load | critical | A lost packet in a short flow (2–20 KB) often means a retransmission timeout, far longer than the flow itself, and it lands in the tail | [3][8]; fact, threshold TODO |
| Burst / incast tolerance | TODO | TODO | TODO | TODO |
| Path balance (ECMP) | TODO | TODO | TODO | TODO |
| Isolation | TODO | TODO | TODO | TODO |
| Link failure | TODO | TODO | TODO | TODO |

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
| Bandwidth | High: with replication, traffic between storage nodes "easily dwarfs" client traffic | [7] |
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
| Bandwidth | TODO | TODO | TODO | TODO |
| Base latency | TODO | TODO | TODO | TODO |
| Tail latency and jitter | TODO | TODO | TODO | TODO |
| Loss and reordering | TODO | TODO | TODO | TODO |
| Burst / incast tolerance | TODO: fan-in degree vs switch buffer | critical | Striped reads return from many servers to one client at the same moment; the burst overflows the switch buffer, losses cause timeouts of hundreds of ms, and throughput collapses | [6]; fact, threshold TODO |
| Path balance (ECMP) | TODO | TODO | TODO | TODO |
| Isolation | TODO | TODO | TODO | TODO |
| Link failure | TODO | TODO | TODO | TODO |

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
| Transfer size | Short RPC messages | *assumption* |
| Synchronization | Synchronous chains: a caller waits for its callees | *assumption* |
| Bandwidth | Low to moderate per service | *assumption* |
| Latency | Latency-sensitive: fan-out magnifies component tail latency, and one slow dependency degrades end-to-end tail | [8][9] |
| Loss | Loss-sensitive: a timeout on one RPC adds to the request tail | *assumption* |

**Depends on:** call graph depth and width [10]; number of services and their placement *(assumption)*; RPC
framework and message size *(assumption)*; request rate.

**In this project:** studied in theory only. wrk2 approximates the ingress HTTP part.

### Network requirements

| Requirement | Target | Priority | Mechanism → consequence | Source / status |
|---|---|---|---|---|
| Bandwidth | TODO | TODO | TODO | TODO |
| Base latency | TODO | TODO | TODO | TODO |
| Tail latency and jitter | TODO | TODO | TODO | TODO |
| Loss and reordering | TODO | TODO | TODO | TODO |
| Burst / incast tolerance | TODO | TODO | TODO | TODO |
| Path balance (ECMP) | TODO | TODO | TODO | TODO |
| Isolation | TODO | TODO | TODO | TODO |
| Link failure | TODO | TODO | TODO | TODO |

## Sources

1. T. Benson, A. Akella, D. A. Maltz. *Network Traffic Characteristics of Data Centers in the Wild.* IMC 2010.
   [PDF](https://www.cl.cam.ac.uk/teaching/2122/L50/papers/paper7.pdf)
2. A. Roy, H. Zeng, J. Bagga, G. Porter, A. C. Snoeren. *Inside the Social Network's (Datacenter) Network.*
   SIGCOMM 2015. [doi:10.1145/2785956.2787472](https://doi.org/10.1145/2785956.2787472)
3. M. Alizadeh et al. *Data Center TCP (DCTCP).* SIGCOMM 2010.
   [PDF](https://people.csail.mit.edu/alizadeh/papers/dctcp-sigcomm10.pdf)
4. A. Gangidi et al. *RDMA over Ethernet for Distributed AI Training at Meta Scale.* SIGCOMM 2024.
   [PDF](https://engineering.fb.com/wp-content/uploads/2024/08/sigcomm24-final246.pdf)
5. *Alibaba HPN: A Data Center Network for Large Language Model Training.* SIGCOMM 2024 (Alibaba Cloud).
   [PDF](https://dcmpx.remotevs.com/io/github/ennanzhai/SL/pub/sigcomm24-hpn.pdf)
6. A. Phanishayee et al. *Measurement and Analysis of TCP Throughput Collapse in Cluster-based Storage
   Systems.* FAST 2008. [PDF](https://www.pdl.cmu.edu/ftp/Storage/FASTIncast.pdf)
7. Ceph documentation: [Network Configuration Reference](https://docs.ceph.com/en/tentacle/_sources/rados/configuration/network-config-ref.rst.txt),
   [Primary log-based replication](https://docs.ceph.com/en/pacific/dev/osd_internals/log_based_pg/);
   Red Hat Ceph Storage [Networking Recommendations](https://docs.redhat.com/en/documentation/red_hat_ceph_storage/1.3/html/hardware_guide/networking_recommendations).
8. J. Dean, L. A. Barroso. *The Tail at Scale.* Communications of the ACM 56(2), 2013.
   [PDF](https://pdos.csail.mit.edu/6.824/papers/tail-dean.pdf)
9. Y. Gan et al. *An Open-Source Benchmark Suite for Microservices and Their Hardware-Software Implications
   for Cloud & Edge Systems* (DeathStarBench). ASPLOS 2019.
   [PDF](https://www.csl.cornell.edu/~delimitrou/papers/2019.asplos.microservices.pdf)
10. S. Luo et al. *Characterizing Microservice Dependency and Performance: Alibaba Trace Analysis.* SoCC 2021.
