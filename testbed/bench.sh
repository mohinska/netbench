#!/bin/bash
# Repeat every validation condition, the HTTP tail pair and the incast buffer sweep on a running lab.
# Run from the repo root in Linux, after `make testbed-up` and the binary copy: testbed/bench.sh [reps]
# Then: python3 testbed/bench-summary.py results/bench docs/results/repeats.csv
set -uo pipefail
reps=${1:-5}
out=results/bench
p=testbed/profiles
mkdir -p "$out"
: > "$out/runs.tsv"

run() { # run <condition> <rep> <scenario>; sets $dir
    dir=$(bin/netbench run --out "$out" "scenarios/$3.yaml" | tee /dev/stderr | sed -n 's/.*results in //p')
    printf '%s\t%s\t%s\n' "$1" "$2" "$dir" >> "$out/runs.tsv"
}

for i in $(seq "$reps"); do
    echo "=== repetition $i of $reps"
    sh $p/clean.sh;     run clean "$i" demo-loss; clean=$dir
    run cpu "$i" cpu-saturation
    sh $p/delay.sh 5;   run delay "$i" demo-loss
    bin/netbench analyze --baseline "$clean" "$dir" > /dev/null # a constant delay is inside the run's own baseline
    sh $p/lossy.sh 1;   run loss "$i" demo-loss
    UPLINK_RATE=200mbit sh $p/oversub.sh; run bandwidth "$i" bandwidth-limit
    sh $p/clean.sh;     run http-clean "$i" http-tail
    sh $p/lossy.sh 1;   run http-loss "$i" http-tail
    for buf in 20ms 2ms 0.5ms 0.1ms; do
        sh $p/smallbuf.sh $buf; run "incast-$buf" "$i" iperf3-incast
    done
done
sh $p/clean.sh
echo "=== done: $out/runs.tsv"
