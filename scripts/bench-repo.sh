#!/bin/sh
# Times the guard scan, sync and the pre-push hook on a synthetic repo.
# Usage: scripts/bench-repo.sh   (prints a table, no network, temp dir only)
# Env: BENCH_FILES (5000)    tracked files in the project
#      BENCH_NOTES (200)     fake notes in the private store
#      BENCH_COMMITS (500)   commits of history
#      BENCH_DIFF_FILES (20) files changed per guard scan and per push
#      BENCH_SYNC_NOTES (50) notes changed per sync
#      BENCH_RUNS (5)        measured runs
#      GIT_INCOGNITO_BIN     use this binary instead of building one
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
files=${BENCH_FILES:-5000}
notes=${BENCH_NOTES:-200}
commits=${BENCH_COMMITS:-500}
dfiles=${BENCH_DIFF_FILES:-20}
snotes=${BENCH_SYNC_NOTES:-50}
runs=${BENCH_RUNS:-5}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

bin=${GIT_INCOGNITO_BIN:-}
if [ -z "$bin" ]; then
	mkdir -p "$tmp/bin"
	bin="$tmp/bin/git-incognito"
	(cd "$root" && go build -o "$bin" ./cmd/git-incognito)
fi

# Isolate from the real machine: home, git config and identity are temp.
export HOME="$tmp/home" GITINCOGNITO_HOME="$tmp/home/.incognito"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=bench GIT_AUTHOR_EMAIL=bench@example.invalid
export GIT_COMMITTER_NAME=bench GIT_COMMITTER_EMAIL=bench@example.invalid
export GITINCOGNITO_SYNC_DEBOUNCE_SECS=0
mkdir -p "$HOME"
PATH="$(dirname "$bin"):$PATH"
export PATH

# Fake prose: made-up words from a seeded generator. Args: seed, lines.
gen() {
	awk -v seed="$1" -v n="$2" 'BEGIN {
		srand(seed); s = "bcdfglmnprstvz"; v = "aeiou"
		for (l = 0; l < n; l++) {
			line = ""
			for (w = 0; w < 9; w++) {
				word = ""
				for (k = 0; k < 3; k++)
					word = word substr(s, int(rand() * 14) + 1, 1) substr(v, int(rand() * 5) + 1, 1)
				line = line word " "
			}
			print line
		}
	}'
}

now_ms() { perl -MTime::HiRes=time -e 'printf "%d\n", time() * 1000'; }

# timed LABEL cmd...: appends the elapsed milliseconds to $tmp/LABEL.
timed() {
	label=$1
	shift
	t0=$(now_ms)
	"$@" >/dev/null 2>&1
	t1=$(now_ms)
	echo $((t1 - t0)) >>"$tmp/$label"
}

touch_files() {
	seed=$1
	i=0
	while [ "$i" -lt "$dfiles" ]; do
		gen "$((seed + i))" 8 >>"src/pkg$i/file$i.txt"
		i=$((i + 1))
	done
}

echo "==> building project: $files files, $commits commits, $notes notes" >&2
git init -q --bare "$tmp/pub.git"
git init -q --bare "$tmp/notes.git"
proj="$tmp/proj"
git init -q -b work "$proj"
cd "$proj"
awk -v files="$files" 'BEGIN {
	srand(1); s = "bcdfglmnprstvz"; v = "aeiou"
	for (f = 0; f < files; f++) {
		d = "src/pkg" (f % 50)
		system("mkdir -p " d)
		out = d "/file" f ".txt"
		for (l = 0; l < 4; l++) {
			line = ""
			for (w = 0; w < 9; w++) {
				word = ""
				for (k = 0; k < 3; k++)
					word = word substr(s, int(rand() * 14) + 1, 1) substr(v, int(rand() * 5) + 1, 1)
				line = line word " "
			}
			print line > out
		}
		close(out)
	}
}'
git add -A
git commit -q -m "chore: seed"
i=1
while [ "$i" -lt "$commits" ]; do
	echo "revision $i" >>"src/pkg$((i % 50))/file$((i % 50)).txt"
	git commit -q -am "chore: change $i"
	i=$((i + 1))
done
git remote add origin "$tmp/pub.git"
git push -q origin work

echo "==> linking notes" >&2
git-incognito init --remote "$tmp/notes.git" >/dev/null
git-incognito link --guard >/dev/null
mkdir -p .incognito/notes
i=0
while [ "$i" -lt "$notes" ]; do
	gen "$((100000 + i))" 40 >".incognito/notes/note$i.md"
	i=$((i + 1))
done
git-incognito guard index >/dev/null
git-incognito sync --force >/dev/null

echo "==> measuring $runs runs" >&2
n=0
while [ "$n" -lt "$runs" ]; do
	n=$((n + 1))
	touch_files $((500000 + n * 1000))
	git add -A src
	timed guard git-incognito guard check --staged
	git commit -q --no-verify -m "chore: bench change $n"
	timed push_hook git push -q origin work
	touch_files $((700000 + n * 1000))
	git commit -q --no-verify -am "chore: bench change $n b"
	timed push_plain git push -q --no-verify origin work
	i=0
	while [ "$i" -lt "$snotes" ]; do
		gen "$((900000 + n * 1000 + i))" 5 >>".incognito/notes/note$i.md"
		i=$((i + 1))
	done
	timed sync git-incognito sync --force
done

row() {
	sort -n "$tmp/$1" | awk -v name="$2" '{ a[NR] = $1 } END {
		m = (NR % 2) ? a[(NR + 1) / 2] : (a[NR / 2] + a[NR / 2 + 1]) / 2
		printf "| %s | %d | %d | %d |\n", name, m, a[1], a[NR] }'
}

echo
echo "| Step | Median ms | Min ms | Max ms |"
echo "| --- | --- | --- | --- |"
row guard "guard check on a diff of $dfiles files"
row sync "sync with $snotes changed notes"
row push_hook "push with the pre-push hook"
row push_plain "push with --no-verify (same size, no hook)"
echo
echo "files=$files notes=$notes commits=$commits runs=$runs os=$(uname -s) arch=$(uname -m)"
