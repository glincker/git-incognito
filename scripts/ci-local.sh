#!/bin/sh
# Runs the cheap CI checks locally so a push does not fail in CI.
# Usage: scripts/ci-local.sh [--fast]   (--fast skips go test and the installer test)
set -u

fast=0
[ "${1:-}" = "--fast" ] && fast=1
fail=0
step() { printf '==> %s\n' "$1"; }
run() { "$@" || { echo "FAILED: $*" >&2; fail=1; }; }

step "go vet"
run go vet ./...

if command -v shellcheck >/dev/null 2>&1; then
	step "shellcheck"
	run shellcheck install.sh scripts/*.sh
fi

if command -v actionlint >/dev/null 2>&1; then
	step "actionlint"
	run actionlint
fi

if command -v goreleaser >/dev/null 2>&1; then
	step "goreleaser check"
	run sh scripts/goreleaser-check.sh
fi

step "conventional commit subjects since the default branch"
base=$(git merge-base HEAD origin/main 2>/dev/null || true)
if [ -n "$base" ]; then
	pattern='^(feat|fix|perf|refactor|docs|test|chore)(\([a-z0-9-]+\))?!?: .+'
	git log --format=%s "$base..HEAD" | while IFS= read -r subject; do
		printf '%s\n' "$subject" | grep -Eq "$pattern" || { echo "bad subject: $subject" >&2; exit 1; }
	done || fail=1
fi

if [ "$fast" -eq 0 ]; then
	step "go test"
	# No global git identity or config, like a CI runner, so tests cannot lean on the developer machine.
	run env GOCACHE="$(go env GOCACHE)" HOME="$(mktemp -d)" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null go test ./...
	step "installer end to end"
	# Mimic the runner: bash -e, a clean HOME, and a GITHUB_PATH the test must not depend on.
	run env HOME="$(mktemp -d)" GOTOOLCHAIN=local GITHUB_PATH=/nonexistent/runner/add_path GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null bash -e scripts/test-install.sh
fi

[ "$fail" -eq 0 ] && echo "ci-local: all checks passed"
exit "$fail"
