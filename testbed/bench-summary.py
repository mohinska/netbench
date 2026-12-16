#!/usr/bin/env python3
"""Turn the runs of testbed/bench.sh into one CSV row per run step and print a median/min/max table."""
import csv, json, pathlib, statistics, sys

bench, out = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
rows = []
for line in (bench / "runs.tsv").read_text().splitlines():
    cond, rep, run = (line.split("\t") + [""])[:3]
    f = pathlib.Path(run) / "verdict.json"
    if not run or not f.exists():
        print(f"missing run: {cond} rep {rep}", file=sys.stderr)
        continue
    for s in json.loads(f.read_text())["steps"]:
        st, http = s["stats"], s.get("http") or {}
        rows.append({
            "condition": cond, "rep": rep, "step": s["name"], "verdict": s["verdict"],
            "gbit_s": round(s["throughput_bps"] / 1e9, 3),
            "rtt_p99_ms": round(st.get("rtt_ms", {}).get("p99", 0), 3),
            "retrans_s": round(st.get("RetransSegs", {}).get("mean", 0), 1),
            "cpu_p99_pct": round(st.get("cpu_busy_pct_max", {}).get("p99", 0), 1),
            "http_p50_ms": http.get("p50_ms", ""), "http_p99_ms": http.get("p99_ms", ""),
            "http_p99_p50": round(http["p99_over_p50"], 1) if http else "",
        })
with out.open("w", newline="") as fh:
    w = csv.DictWriter(fh, fieldnames=list(rows[0]), lineterminator="\n")
    w.writeheader()
    w.writerows(rows)

def span(group, key):
    v = [r[key] for r in group if r[key] != ""]
    return f"{statistics.median(v):g} ({min(v):g}–{max(v):g})" if v else "—"

groups = {}
for r in rows:
    groups.setdefault((r["condition"], r["step"]), []).append(r)
print("| Condition | Step | N | Verdicts | Gbit/s | RTT p99, ms | Retrans/s | CPU p99, % | HTTP p99/p50 |")
print("|---|---|---:|---|---|---|---|---|---|")
for (cond, step), g in groups.items():
    verdicts = ", ".join(f"{v} {sum(r['verdict'] == v for r in g)}" for v in sorted({r["verdict"] for r in g}))
    cells = [span(g, k) for k in ("gbit_s", "rtt_p99_ms", "retrans_s", "cpu_p99_pct", "http_p99_p50")]
    print(f"| {cond} | {step} | {len(g)} | {verdicts} | " + " | ".join(cells) + " |")
