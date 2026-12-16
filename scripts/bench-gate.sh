#!/bin/sh
# Fails when guard recall drops or the check gets slower.
# Usage: scripts/bench-gate.sh [base-binary]
#
# 1. Quality: `bench guard --check-baseline docs/bench-baseline.json`.
#    Env: GITINCOGNITO_BENCH_TOL_RECALL (points, default 2.0) and
#    GITINCOGNITO_BENCH_TOL_FP (per 1,000 clean diffs, default 1.0).
# 2. Time: only when a base binary is given (CI builds the base ref on the
#    same runner). Median case time of head and base, median of BENCH_RUNS
#    runs each. Fails when head is more than BENCH_TIME_PCT percent slower
#    (default 50) and more than BENCH_TIME_FLOOR_US microseconds slower
#    (default 100), so noise on tiny timings does not trip it.
# Env: GIT_INCOGNITO_BIN  head binary (default: built from this tree)
#      BENCH_RUNS         runs per binary (default 5)
# Refresh the baseline after an intended change:
#   git-incognito bench guard --write-baseline docs/bench-baseline.json
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
baseline="$root/docs/bench-baseline.json"
pct=${BENCH_TIME_PCT:-50}
floor=${BENCH_TIME_FLOOR_US:-100}
runs=${BENCH_RUNS:-5}
base_bin=${1:-}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

head_bin=${GIT_INCOGNITO_BIN:-}
if [ -z "$head_bin" ]; then
	head_bin="$tmp/git-incognito"
	(cd "$root" && go build -o "$head_bin" ./cmd/git-incognito)
fi

echo "==> quality against $baseline"
"$head_bin" bench guard --check-baseline "$baseline"

[ -n "$base_bin" ] || { echo "no base binary given, time check skipped"; exit 0; }

median_us() {
	bin=$1
	i=0
	: >"$tmp/times"
	while [ "$i" -lt "$runs" ]; do
		"$bin" bench guard --json | jq '.latency.median_us' >>"$tmp/times"
		i=$((i + 1))
	done
	sort -n "$tmp/times" | sed -n "$(((runs + 1) / 2))p"
}

echo "==> time against base binary"
head_us=$(median_us "$head_bin")
base_us=$(median_us "$base_bin")
echo "median per case: base ${base_us}us, head ${head_us}us"

awk -v h="$head_us" -v b="$base_us" -v p="$pct" -v f="$floor" 'BEGIN {
	if (h - b > f && h > b * (1 + p / 100)) {
		printf "bench gate: head is %.0f%% slower than base (limit %s%%)\n", (h / b - 1) * 100, p
		exit 1
	}
}'
echo "bench gate: ok"
