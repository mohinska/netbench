#!/bin/sh
# Like clean, but with a shorter queue on the switch port towards h4 (the incast receiver).
# Usage: smallbuf.sh [latency] (default 1ms). The queue holds about burst + 1 Gbit x latency:
# 20ms is ~2.75 MB (as in clean), 0.1ms is ~270 KB. The burst stays at 256kb: with 32kb the
# shaper delivered only ~0.14 Gbit/s on the testbed VM, so the queue cannot go below ~256 KB.
. "$(dirname "$0")/lib.sh"
shape "$HOSTLINKS $UPLINKS" 1gbit
LATENCY=${1:-1ms}
shape "leaf2:eth3" 1gbit
