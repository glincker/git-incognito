#!/bin/sh
# Runs every Fuzz target for a short time, one after another.
# Usage: scripts/fuzz-short.sh
# Env:   FUZZ_TIME  time per target (default 20s)
# A crasher is written by go to <pkg>/testdata/fuzz/<Target>/ and the script
# exits 1. Commit the minimized file with the fix.
set -u

fuzz_time=${FUZZ_TIME:-20s}
fail=0
count=0

targets=$(grep -rE --include='*_test.go' '^func Fuzz[A-Za-z0-9_]+\(' internal cmd 2>/dev/null |
	sed -E 's/^([^:]+)\/[^\/:]+_test\.go:func (Fuzz[A-Za-z0-9_]+)\(.*/\1 \2/' | sort -u)

[ -n "$targets" ] || { echo "no fuzz targets found" >&2; exit 1; }

while read -r dir name; do
	count=$((count + 1))
	printf '==> %s %s (%s)\n' "$dir" "$name" "$fuzz_time"
	go test "./$dir" -run '^$' -fuzz "^${name}\$" -fuzztime "$fuzz_time" || {
		echo "FAILED: $dir $name" >&2
		fail=1
	}
done <<EOF2
$targets
EOF2

echo "ran $count fuzz targets"
exit "$fail"
