#!/usr/bin/env python3
"""Recovery after a leaf1-spine1 link failure while 8 TCP flows run h1 -> h4.

Run on the lab machine after `make testbed-up`: testbed/failover.py [reps] > docs/results/failover.csv
  down       the interface goes down (loss of carrier: the router notices at once)
  blackhole  the link stays up but drops every packet (only the BGP hold timer, 9 s here, notices)
reroute_s: until leaf1 no longer routes 10.0.4.0/24 over the failed link.
stall_s:   the longest time one of the affected flows moved no data (routing plus TCP backoff).
"""
import json, pathlib, subprocess, sys, threading, time

LAB = "clab-netbench"
HERE = pathlib.Path(__file__).parent
FAIL_AT, RESTORE_AT, TOTAL, STEP = 5, 30, 40, 0.1
FAILED_NEXTHOP = "10.255.11.0"  # spine1, seen from leaf1
ENDS = "leaf1:eth1 spine1:eth1"


def sh(node, cmd, detach=False):
    args = ["docker", "exec"] + (["-d"] if detach else []) + [f"{LAB}-{node}", "sh", "-c", cmd]
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def shape(extra=""):
    subprocess.run(["sh", "-c", f'. {HERE}/profiles/lib.sh; shape "{ENDS}" 1gbit {extra}'], check=True)


def longest_zero_run(values):
    best = run = 0
    for v in values:
        run = run + 1 if v == 0 else 0
        best = max(best, run)
    return best


assert longest_zero_run([1, 0, 0, 1, 0]) == 2


def routes_via_failed():
    return FAILED_NEXTHOP in sh("leaf1", "ip route show 10.0.4.0/24")


def trial(mode):
    for _ in range(300):  # both BGP paths must be back before the next failure
        if routes_via_failed() and "10.255.12.0" in sh("leaf1", "ip route show 10.0.4.0/24"):
            break
        time.sleep(0.2)
    else:
        sys.exit("leaf1 does not have both paths")
    sh("h4", "iperf3 -s -1", detach=True)
    time.sleep(0.5)
    out = {}
    client = threading.Thread(target=lambda: out.update(
        json=sh("h1", f"iperf3 -c 10.0.4.2 -P 8 -t {TOTAL} -i {STEP} -J")))
    client.start()
    start = time.monotonic()
    time.sleep(FAIL_AT)
    if mode == "down":
        sh("leaf1", "ip link set eth1 down")
    else:
        shape("loss 100%")
    failed = time.monotonic()
    reroute = None
    while time.monotonic() - start < RESTORE_AT:
        if reroute is None and not routes_via_failed():
            reroute = time.monotonic() - failed
        time.sleep(0.05)
    if mode == "down":
        sh("leaf1", "ip link set eth1 up")
    else:
        shape()
    client.join()

    intervals = json.loads(out["json"])["intervals"]
    during = [i for i in intervals if FAIL_AT <= i["sum"]["start"] < RESTORE_AT]
    before = [i for i in intervals if 1 <= i["sum"]["start"] < FAIL_AT]
    # per flow: the longest silence after the failure
    stalls = [longest_zero_run([i["streams"][s]["bytes"] for i in during]) * STEP
              for s in range(len(during[0]["streams"]))]
    mean = lambda xs: sum(i["sum"]["bits_per_second"] for i in xs) / len(xs) / 1e9
    affected = [t for t in stalls if t >= 0.5]
    return reroute, len(affected), max(stalls), mean(before), mean(during)


reps = int(sys.argv[1]) if len(sys.argv) > 1 else 3
subprocess.run(["sh", str(HERE / "profiles" / "clean.sh")], check=True)
print("mode,rep,reroute_s,affected_flows_of_8,max_stall_s,gbit_s_before,gbit_s_during_failure")
try:
    for mode in ("down", "blackhole"):
        for rep in range(1, reps + 1):
            reroute, n, stall, before, during = trial(mode)
            print(f"{mode},{rep},{'' if reroute is None else f'{reroute:.2f}'},{n},{stall:.1f},"
                  f"{before:.3f},{during:.3f}", flush=True)
finally:
    sh("leaf1", "ip link set eth1 up")
    subprocess.run(["sh", str(HERE / "profiles" / "clean.sh")], check=True)
