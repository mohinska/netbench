# Tool comparison

Which tools reproduce the [traffic profiles](traffic-profiles.md), what they measure, where they fall short,
and why some common tools are not used.

## Load generators

| Tool | Reproduces | Metrics | Strengths | Limitations | Used in |
|---|---|---|---|---|---|
| [OSU Micro-Benchmarks](https://mvapich.cse.ohio-state.edu/benchmarks/) over MPI | AI/HPC: point-to-point and collectives (`osu_latency`, `osu_bw`, `osu_alltoall`) | Latency and bandwidth per message size; average latency per collective | Standard suite for comparing MPI implementations and interconnects; message size sweep built in | Runs on CPU over TCP here: no GPU, no RDMA, so absolute numbers do not match real training clusters | Synchronized communication, mixed workloads |
| [wrk2](https://github.com/giltene/wrk2) | Frontend / HTTP: request-response at a fixed rate | Request rate, latency p50/p95/p99 (HdrHistogram) | Constant request rate (`-R`); latency counted from the scheduled send time, so it avoids coordinated omission | Latency accurate to about ±1 ms; HTTP only; the project is marked experimental | HTTP load, mixed workloads |
| [iperf3](https://github.com/esnet/iperf) | Bulk TCP: storage-like and background traffic, parallel flows | Throughput, TCP retransmits, mean RTT; JSON output (`-J`) | Simple, scriptable, parallel streams (`-P`) | Bulk transfer only: no replication logic or striped reads. Before 3.16 all streams share one thread and one core | Two-node transfer, parallel flows, bandwidth limit, storage-like traffic |
| ping | RTT probe next to the load | RTT, probe loss | Available everywhere; measures the path while other traffic runs | ICMP, one probe per interval: misses sub-second spikes | Every scenario (agent probe) |
| [stress-ng](https://github.com/ColinIanKing/stress-ng) | Host CPU load | — (load only; CPU read by the agent) | Controlled CPU saturation with a known answer | Not network traffic; used only to create the CPU-limit case | CPU saturation validation |

## Network conditions

| Tool | What it does | Limitations | Used in |
|---|---|---|---|
| [tc netem](https://man7.org/linux/man-pages/man8/tc-netem.8.html) | Delay with jitter and correlation, loss (with correlation), duplication, corruption, reordering | Acts on egress only, so a link is shaped at both ends (`testbed/profiles/lib.sh`); limited by kernel timer granularity | Controlled faults, delay and loss validation |
| [tc tbf](https://man7.org/linux/man-pages/man8/tc-tbf.8.html) / [htb](https://man7.org/linux/man-pages/man8/tc-htb.8.html) | Bandwidth limit (tbf: one rate per interface; htb: classes with separate rates) | Egress only; burst size changes short-term behavior | Bandwidth limit, link speeds of the testbed |

## Not used

| Tool | Why not |
|---|---|
| [GPCNeT](https://github.com/netbench/GPCNET) | Its congestion test is meant to run on at least 95 % of a system's nodes; with 6 hosts the result is not meaningful. Used as a method only: baseline first, then the same test with congestor traffic, which our mixed scenarios follow. |
| [fio](https://github.com/axboe/fio) over network storage | Needs a storage server (NFS, iSCSI or Ceph) in the testbed, and disk speed would mix with network effects. iperf3 bulk flows approximate the network side of storage. |
| [netperf](https://github.com/HewlettPackard/netperf) | Overlaps with iperf3 (throughput) and with ping and OSU (request-response latency). One tool per job keeps the parsers and reports small. |
| [sockperf](https://github.com/Mellanox/sockperf) | Same overlap as netperf: socket latency is covered by ping and OSU. |

## Existing benchmarks and diagnosis systems

The tools above only generate load. These are the existing ways to answer "is the network good enough, and is it to
blame?". Every cell comes from the source in the first column; a source we could not read is not listed.

| System | Question it answers | What it needs | What it does not tell |
|---|---|---|---|
| [MLPerf Training](https://arxiv.org/abs/1910.01500) | How long a whole system takes to train a model to a target quality (time to train) | A full training system; the report lists nodes, accelerators, storage and interconnect | One end-to-end number: the network is part of the system description, not a separate result |
| [NCCL tests](https://github.com/NVIDIA/nccl-tests) | Are NCCL collectives correct, and how fast (bus bandwidth) | NVIDIA GPUs and CUDA | The README claims no way to say whether a slow result is the network or the host |
| [perftest](https://github.com/linux-rdma/perftest) | Bandwidth and latency of RDMA operations between two hosts, for HW/SW tuning | RDMA devices (libibverbs) on a client and a server | "Not designed to emulate any real application traffic" (README §4) |
| [Pingmesh](https://conferences.sigcomm.org/sigcomm/2015/pdf/papers/p139.pdf) (Microsoft, SIGCOMM 2015) | Is an application's latency problem caused by the network; where do drops and latency appear | An agent on **every** server, plus a controller and a data analysis pipeline | Latency and drop rate from probes; it does not generate the workload |
| [007](https://www.usenix.org/system/files/conference/nsdi18/nsdi18-arzani.pdf) (Microsoft, NSDI 2018) | Which link dropped the packet of a given TCP flow | A host agent; traceroute answers from switches; no changes to the network | Packet drops only |
| [NetBouncer](https://www.usenix.org/system/files/nsdi19-tan.pdf) (Microsoft, NSDI 2019) | Which device or link is failing, including gray failures | Probing agents on servers; switches that forward IP-in-IP | Non-transient packet loss only |

**Why the question matters.** Pingmesh reports that about 50 % of problems that look like "network" problems in
Microsoft's data centers are not caused by the network (§1).

**Where netbench stands.** Benchmarks (MLPerf, NCCL tests, perftest) measure how fast something is. Diagnosis systems
(Pingmesh, 007, NetBouncer) run in production and look for faults in the network. netbench is between them, and much
smaller than either: it generates the traffic of a workload class, compares host metrics with an idle baseline and says
which limit shows up: bandwidth, host CPU or network. It needs no switch access and no special hardware, and for the
same reason it cannot locate a fault inside the network.

## Pitfalls

- **iperf3 version:** check `iperf3 --version` ≥ 3.16. In older versions all streams share one core, so the
  load generator itself becomes the bottleneck at high rates.
- **Open-loop vs closed-loop:** wrk2 keeps the request rate fixed. A closed-loop tool slows down when the
  server slows down and hides the tail latency.
- **netem on one end:** shaping only the sender side leaves the reverse path (ACKs) clean. Our profiles shape
  both ends of each link.
- **MPI over TCP:** OSU results show the communication pattern, not the RDMA performance of the MPI library.

## Sources

- iperf3 3.16 multi-threading: [ESnet iperf3 FAQ](https://software.es.net/iperf/faq.html),
  [ESnet release news](https://es.net/news-and-publications/esnet-news/2024/esnet-releases-new-version-of-iperf-network-performance-measurement-tool)
- wrk2 rate and latency recording: [wrk2 README](https://raw.githubusercontent.com/giltene/wrk2/master/README.md)
- OSU benchmark definitions: [LLNL OMB page](https://software.llnl.gov/benchmarks/71_omb/omb.html),
  [MVAPICH benchmarks](https://mvapich.cse.ohio-state.edu/benchmarks/)
- netem options and egress behavior: [tc-netem(8)](https://man7.org/linux/man-pages/man8/tc-netem.8.html)
- GPCNeT scale requirement: [GPCNET README](https://github.com/netbench/GPCNET); paper:
  S. Chunduri et al., *GPCNeT: Designing a Benchmark Suite for Inducing and Measuring Contention in HPC
  Networks*, SC19 ([doi:10.1145/3295500.3356215](https://doi.org/10.1145/3295500.3356215))
