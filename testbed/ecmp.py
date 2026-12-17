#!/usr/bin/env python3
"""ECMP balance: how N TCP flows h1 -> h4 split over the two uplinks of leaf1.

Run on the lab machine after `make testbed-up`: testbed/ecmp.py [reps] > docs/results/ecmp.csv
Policy 0 hashes src/dst IP only, policy 1 hashes the 5-tuple (the lab default, restored at the end).
"""
import json, pathlib, subprocess, sys, time

LAB = "clab-netbench"
UPLINKS = ("eth1", "eth2")


def sh(node, cmd, detach=False):
    args = ["docker", "exec"] + (["-d"] if detach else []) + [f"{LAB}-{node}", "sh", "-c", cmd]
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def tx_bytes():
    return [int(sh("leaf1", f"cat /sys/class/net/{d}/statistics/tx_bytes")) for d in UPLINKS]


def max_over_mean(loads):
    return max(loads) / (sum(loads) / len(loads))


assert max_over_mean([10, 0]) == 2 and max_over_mean([5, 5]) == 1

reps = int(sys.argv[1]) if len(sys.argv) > 1 else 5
subprocess.run(["sh", str(pathlib.Path(__file__).parent / "profiles" / "clean.sh")], check=True)
print("hash_policy,flows,rep,eth1_bytes,eth2_bytes,max_over_mean,gbit_s")
try:
    for policy in (0, 1):
        sh("leaf1", f"sysctl -qw net.ipv4.fib_multipath_hash_policy={policy}")
        for flows in (1, 2, 4, 8):
            for rep in range(1, reps + 1):
                sh("h4", "iperf3 -s -1", detach=True)
                time.sleep(0.5)
                before = tx_bytes()
                end = json.loads(sh("h1", f"iperf3 -c 10.0.4.2 -P {flows} -t 5 -J"))["end"]
                loads = [a - b for a, b in zip(tx_bytes(), before)]
                gbit = end["sum_received"]["bits_per_second"] / 1e9
                print(f"{policy},{flows},{rep},{loads[0]},{loads[1]},{max_over_mean(loads):.2f},{gbit:.3f}", flush=True)
finally:
    sh("leaf1", "sysctl -qw net.ipv4.fib_multipath_hash_policy=1")
