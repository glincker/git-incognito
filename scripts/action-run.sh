#!/bin/sh
# Installs git-incognito for the composite action and runs one command.
# Input comes from INPUT_VERSION, INPUT_COMMAND and INPUT_ARGS, never from the command line.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${INPUT_VERSION:-latest}"
COMMAND="${INPUT_COMMAND:-version}"
ARGS="${INPUT_ARGS:-}"

die() { printf 'git-incognito action: %s\n' "$*" >&2; exit 1; }

case "$COMMAND" in
'' | *[!a-z-]*) die "command must be a single word such as version or guard" ;;
esac
case "$VERSION" in
latest) ;;
v[0-9]* | [0-9]*) ;;
*) die "version must be latest or a release such as v0.2.0 (got: $VERSION)" ;;
esac

DEST="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/git-incognito.XXXXXX")"
if [ "$VERSION" = latest ]; then
	INSTALL_DIR="$DEST" sh "$ROOT/install.sh"
else
	INSTALL_DIR="$DEST" sh "$ROOT/install.sh" --version "$VERSION"
fi

PATH="$DEST:$PATH"
export PATH
[ -z "${GITHUB_PATH:-}" ] || printf '%s\n' "$DEST" >>"$GITHUB_PATH"

# Arguments are split on whitespace on purpose and never glob-expanded.
set -f

status=0
# shellcheck disable=SC2086
git-incognito "$COMMAND" $ARGS || status=$?

# Job summary for ci: rule kinds, paths and counts only, never a detail line or note text.
if [ "$COMMAND" = ci ] && [ -n "${GITHUB_STEP_SUMMARY:-}" ] && command -v jq >/dev/null 2>&1; then
	REPORT="$DEST/report.json"
	# shellcheck disable=SC2086
	git-incognito "$COMMAND" $ARGS --json >"$REPORT" 2>/dev/null || true
	if jq -e '.findings' "$REPORT" >/dev/null 2>&1; then
		{
			if [ "$(jq '.findings | length' "$REPORT")" -eq 0 ]; then
				printf '### git-incognito guard\n\nClean: no findings.\n'
			else
				printf '### git-incognito guard\n\n**Blocked: %s finding(s).**\n\n| Rule | Commit | Path |\n| --- | --- | --- |\n' "$(jq '.findings | length' "$REPORT")"
				jq -r '.findings[] | "| \(.kind) | \(.ref // "") | \((.path // "") | gsub("[|`\\n]"; "_")) |"' "$REPORT"
				printf '\nCounts by rule:\n\n'
				jq -r '.findings | group_by(.kind)[] | "- \(.[0].kind): \(length)"' "$REPORT"
			fi
		} >>"$GITHUB_STEP_SUMMARY"
	fi
	rm -f "$REPORT"
fi

exit "$status"
