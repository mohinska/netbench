#!/bin/sh
# Like clean, plus fixed delay on every leaf<->spine link end. Usage: delay.sh [ms] (default 5).
# A packet crosses two such ends per direction, so the RTT grows by about 4 x this value.
. "$(dirname "$0")/lib.sh"
shape "$HOSTLINKS" 1gbit
shape "$UPLINKS" 1gbit delay "${1:-5}ms"
