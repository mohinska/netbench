#!/usr/bin/env python3
"""Mixed workloads with the uplinks as the bottleneck: each alone, every pair, all three, and all three on one uplink.

Run from the repo root on the lab machine after `make testbed-up testbed-push`:
testbed/mixed.py [reps] > docs/results/mixed-oversub.csv
"""
import json, pathlib, re, subprocess, sys, time

WORKLOAD = {"h1": "ai", "h3": "storage", "h5": "frontend"}  # sending host of each flow
CONDITIONS = ["ai-alone", "storage-alone", "frontend-alone", "ai-storage", "ai-frontend", "frontend-storage", "all"]
HERE = pathlib.Path(__file__).parent


def leaf1_eth1(state):
    subprocess.run(["docker", "exec", "clab-netbench-leaf1", "ip", "link", "set", "eth1", state], check=True)


def attempt(scenario):
    """One netbench run; returns the tool result files, or None if the run cannot be trusted."""
    for n in range(1, 7):  # leftovers of an interrupted run
        subprocess.run(["docker", "exec", f"clab-netbench-h{n}", "pkill", "-f", "netbench agent|iperf3|wrk2|mpirun|hydra|osu_"])
    start = time.time()
    try:
        out = subprocess.run(["bin/netbench", "run", "--out", "results/mixed", f"scenarios/oversub-{scenario}.yaml"],
                             capture_output=True, text=True, timeout=240)
    except subprocess.TimeoutExpired:
        return None
    found = re.search(r"results in (\S+)", out.stdout)
    flows = (pathlib.Path("scenarios") / f"oversub-{scenario}.yaml").read_text().count("- {from:")
    tools = sorted(pathlib.Path(found[1]).glob("steps/*/tool/*.json")) if found else []
    # a run takes about 80 s; a much longer one means the laptop slept in the middle of it
    if out.returncode or len(tools) != flows or time.time() - start > 200:
        print(out.stdout + out.stderr, file=sys.stderr)
        return None
    return tools


def run(condition, scenario, rep):
    for _ in range(30):  # enough to ride out a laptop that keeps dozing off
        tools = attempt(scenario)
        if tools:
            break
        print(f"{condition} rep {rep}: run discarded, retrying", file=sys.stderr)
        time.sleep(10)
    else:
        sys.exit(f"{condition} rep {rep} failed 30 times")
    for tool in tools:
        r, w = json.loads(tool.read_text()), WORKLOAD[tool.stem]
        metrics = {"ai": {"mpi_latency_us": r.get("lat_mean_ms", 0) * 1000},
                   "storage": {"gbit_s": r["throughput_bps"] / 1e9, "tcp_rtt_mean_ms": r.get("lat_mean_ms")},
                   "frontend": {"p50_ms": r.get("lat_p50_ms"), "p99_ms": r.get("lat_p99_ms"),
                                "req_s": r.get("requests_per_sec")}}[w]
        for metric, value in metrics.items():
            print(f"{condition},{rep},{w},{metric},{value:.3f}", flush=True)


reps = int(sys.argv[1]) if len(sys.argv) > 1 else 3
env = {"UPLINK_RATE": "200mbit", "PATH": "/usr/sbin:/usr/bin:/sbin:/bin"}
subprocess.run(["sh", str(HERE / "profiles" / "oversub.sh")], check=True, env=env)
print("condition,rep,workload,metric,value")
try:
    for rep in range(1, reps + 1):
        for c in CONDITIONS:
            run(c, c, rep)
        leaf1_eth1("down")  # resilience: the same mix when one of the two uplinks is gone
        try:
            run("all-one-uplink", "all", rep)
        finally:
            leaf1_eth1("up")
finally:
    subprocess.run(["sh", str(HERE / "profiles" / "clean.sh")], check=True)
