# Testbed

Fixed leaf-spine topology in [containerlab](https://containerlab.dev): the "given network" of the project.
Do not change it, so results stay comparable. Diagram: `docs/img/topology.png`.

```
        spine1 (AS 65000)    spine2 (AS 65000)       FRR, eBGP, ECMP over both spines
          │  ╲               ╱  │
        leaf1 (AS 65001)    leaf2 (AS 65002)
        │    │    │         │    │    │
        h1   h2   h3        h4   h5   h6             Linux hosts: iperf3, wrk2, OSU, stress-ng, sshd
```

## Two networks

| | Interface | Addresses | Used for |
|---|---|---|---|
| mgmt | `eth0` | `172.20.20.0/24`, names `clab-netbench-<node>` | Controller SSH, copying files. **Never load or probe it:** it goes through the Docker bridge, not through the fabric |
| data | `eth1`+ | `h<N>`: `10.0.<N>.2/24`, gateway `10.0.<N>.1` on its leaf | All load generators and probes. Always use data IPs |

Fabric links are `10.255.<leaf><spine>.0/31` (`10.255.11.0/31` = leaf1–spine1). Leaf1 serves `10.0.1–3.0/24`,
leaf2 `10.0.4–6.0/24`. A host reaches all of `10.0.0.0/16` through its leaf; its default route stays on mgmt.

| Path | Route |
|---|---|
| h1 → h2 (same leaf) | h1 → leaf1 → h2 |
| h1 → h4 (across spine) | h1 → leaf1 → spine1 **or** spine2 → leaf2 → h4 |

## Run (Linux)

Needs Docker, containerlab and the FRR image (`docker pull quay.io/frrouting/frr:10.7.1`).

```sh
make testbed-up        # builds the netbench-host image, creates testbed/.ssh key, deploys (root or clab_admins)
make testbed-down
```

SSH from the controller (your machine):

```sh
ssh -i testbed/.ssh/id_ed25519 -o StrictHostKeyChecking=no root@clab-netbench-h1
```

The metric agent is the same `netbench` binary: after `make build`, `make testbed-push` copies it into the
running hosts (`docker cp`). `netbench run` starts `netbench agent` on every host over SSH.

## Run (macOS)

containerlab does not run natively on macOS, so everything runs inside a Linux machine of
[OrbStack](https://orbstack.dev). These steps were run on Apple Silicon (Ubuntu 26.04, arm64); Docker Desktop was not
tried. Clone the repository on the Mac: the machine sees it under the same `/Users/...` path.

On the Mac, create the machine once and enter it. Allow the folder access that macOS may ask OrbStack for,
otherwise reading the repository from the machine hangs.

```sh
orb create ubuntu:resolute netbench
orb -m netbench
```

Inside the machine, install Docker and containerlab once:

```sh
sudo apt-get update && sudo apt-get install -y docker.io docker-buildx make curl
sudo systemctl enable --now docker
cd ~
base=https://github.com/srl-labs/containerlab/releases/download/v0.83.0
deb=containerlab_0.83.0_linux_arm64.deb
curl -fLO $base/$deb && curl -fLO $base/checksums.txt && sha256sum -c --ignore-missing checksums.txt
sudo apt-get install -y ./$deb
sudo usermod -aG docker,clab_admins $USER
exit                   # log in again so that the new groups apply
```

On the Mac, in the repository, build the binary (the machine has no Go):

```sh
make build
```

Then enter the machine again (`orb -m netbench`), go to the repository and deploy:

```sh
docker pull quay.io/frrouting/frr:10.7.1
make testbed-up
for n in 1 2 3 4 5 6; do docker cp bin/netbench clab-netbench-h$n:/usr/local/bin/netbench; done  # testbed-push needs Go
```

Demo: the same network without and with loss.

```sh
testbed/profiles/clean.sh   && bin/netbench run scenarios/demo-loss.yaml   # no bottleneck found
testbed/profiles/lossy.sh 1 && bin/netbench run scenarios/demo-loss.yaml   # network is the bottleneck
```

To stop: `make testbed-down`, `exit`, then `orb stop netbench` on the Mac. The images are kept.

## Link profiles

`tc` shapes only egress, so each profile shapes **both ends** of every link. They change `tc` on a running lab.

| Script | Effect |
|---|---|
| `profiles/clean.sh` | All links 1 Gbit, no loss. Leaf oversubscription 3:2 |
| `profiles/delay.sh [ms]` | `clean` plus fixed delay on every leaf–spine link end (default 5 ms, so RTT grows by ~4× this value) |
| `profiles/oversub.sh` | Uplinks 500 Mbit → 3:1 (`UPLINK_RATE=…` to change) |
| `profiles/lossy.sh [loss%]` | `clean` plus random loss on every leaf–spine link end (default 1 %, end-to-end about twice that) |
| `profiles/smallbuf.sh [latency]` | `clean` plus a shorter queue on the port towards h4, for incast (20ms ≈ 2.75 MB, 0.1ms ≈ 270 KB) |

`testbed/bench.sh [reps]` repeats the validation conditions, the HTTP pair and the incast queue sweep (about 1 min per
run, 11 runs per repetition); `testbed/bench-summary.py` turns the runs into `docs/results/repeats.csv`.

Calibration: if CPU of the Docker host or a router limits iperf3 at 1 Gbit, lower the rate (`RATE=500mbit profiles/clean.sh`)
so that the network, not CPU, is the bottleneck.

## Load balancing, failure and mixed experiments

Run from the repository root inside the lab machine, after the binary is in the hosts. Each script applies its own link
profile, restores `clean` at the end and prints CSV (needs `python3`).

```sh
testbed/ecmp.py     > docs/results/ecmp.csv           # split over leaf1 uplinks, 1-8 flows, both hash policies (~4 min)
testbed/failover.py > docs/results/failover.csv       # uplink down and silent blackhole under 8 flows (~5 min)
testbed/mixed.py    > docs/results/mixed-oversub.csv  # oversubscribed mix, alone / pairs / all / one uplink (~35 min)
```

Keep the laptop awake while they run (lid open): a sleeping host stops the OrbStack machine. `mixed.py` discards a run
that a sleep has interrupted and repeats it; the other two do not.

## Faults and knobs

```sh
# loss / delay on one link end (replace the whole qdisc tree of that interface)
docker exec clab-netbench-leaf1 tc qdisc replace dev eth1 root netem loss 2% delay 5ms
# link failure
docker exec clab-netbench-leaf1 ip link set eth1 down
# container CPU limit
docker update --cpus 0.5 clab-netbench-h1
# ECMP hash: 1 = 5-tuple (default here, high entropy), 0 = src/dst IP only (low entropy, like AI backend flows)
docker exec clab-netbench-leaf1 sysctl -w net.ipv4.fib_multipath_hash_policy=0
```

## Check that it works

```sh
docker exec clab-netbench-h1 ping -c3 10.0.4.2                 # data IP across the spine
docker exec clab-netbench-h1 traceroute -n 10.0.4.2            # leaf1 -> spine -> leaf2 -> h4
docker exec clab-netbench-leaf1 vtysh -c 'show ip route 10.0.4.0/24'   # two next-hops
```

Under `iperf3 -P 8` (h4 runs `iperf3 -s`), bytes grow on both uplinks of leaf1 (`ip -s link show eth1 eth2`).
