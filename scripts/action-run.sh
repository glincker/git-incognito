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
# shellcheck disable=SC2086
exec git-incognito "$COMMAND" $ARGS
