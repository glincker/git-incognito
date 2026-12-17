#!/bin/sh
# Runs one shard of the test suite so a slow runner finishes sooner.
# Usage: scripts/test-shard.sh <shard> <total> [go test flags]
#
# The internal/cli tests are split by name, round robin, into <total> shards.
# Shard 1 also runs every other package. Every test runs in exactly one shard.
set -eu

[ $# -ge 2 ] || { echo "usage: test-shard.sh <shard> <total> [go test flags]" >&2; exit 2; }
shard=$1
total=$2
shift 2
case "$shard$total" in
*[!0-9]*) echo "test-shard: shard and total must be numbers" >&2; exit 2 ;;
esac
[ "$shard" -ge 1 ] && [ "$shard" -le "$total" ] || { echo "test-shard: shard must be 1 to $total" >&2; exit 2; }

listing=$(go test -list '.*' ./internal/cli) || { echo "test-shard: go test -list failed" >&2; printf '%s\n' "$listing" >&2; exit 1; }
names=$(printf '%s\n' "$listing" | grep '^Test' | sort) || true
[ -n "$names" ] || { echo "test-shard: no tests found in internal/cli" >&2; exit 1; }
mine=$(printf '%s\n' "$names" | awk -v s="$shard" -v t="$total" '(NR - 1) % t == s - 1' | paste -sd'|' -)

fail=0
if [ -n "$mine" ]; then
	go test "$@" ./internal/cli -run "^($mine)\$" || fail=1
fi
if [ "$shard" -eq 1 ]; then
	others=$(go list ./... | grep -v '/internal/cli$')
	# shellcheck disable=SC2086
	go test "$@" $others || fail=1
fi
exit "$fail"
