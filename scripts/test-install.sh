#!/bin/sh
# End to end test of install.sh against a local server that serves a snapshot dist/.
# Usage: scripts/test-install.sh [dist-dir]   (builds a snapshot first when dist is missing)
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="${1:-$ROOT/dist}"
WORK="$(mktemp -d)"
PID=""
cleanup() {
	[ -z "$PID" ] || kill "$PID" 2>/dev/null || true
	rm -rf "$WORK"
}
trap cleanup EXIT INT TERM

fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok: $*"; }

if [ ! -f "$DIST/checksums.txt" ]; then
	(cd "$ROOT" && goreleaser release --snapshot --clean --skip=publish,sign,sbom >/dev/null 2>&1) || fail "snapshot build failed"
fi

VERSION="$(sed -n 's/^.*git-incognito_\(.*\)_linux_amd64\.tar\.gz$/\1/p' "$DIST/checksums.txt" | head -n 1)"
[ -n "$VERSION" ] || fail "cannot read the snapshot version from checksums.txt"
TAG="v$VERSION"

SITE="$WORK/site"
mkdir -p "$SITE/dl/$TAG" "$SITE/dl/v9.9.9" "$SITE/api"
cp "$DIST"/git-incognito_*.tar.gz "$DIST/checksums.txt" "$SITE/dl/$TAG/"
printf '{"tag_name": "%s"}\n' "$TAG" >"$SITE/api/latest"

# Tampered copy: same archives, wrong checksum for every file.
cp "$DIST"/git-incognito_*.tar.gz "$SITE/dl/v9.9.9/"
sed 's/^[0-9a-f]\{64\}/0000000000000000000000000000000000000000000000000000000000000000/' "$DIST/checksums.txt" >"$SITE/dl/v9.9.9/checksums.txt"
for f in "$SITE"/dl/v9.9.9/git-incognito_*.tar.gz; do
	b="$(basename "$f")"
	mv "$f" "$SITE/dl/v9.9.9/$(echo "$b" | sed "s/_${VERSION}_/_9.9.9_/")"
done
sed -i.bak "s/_${VERSION}_/_9.9.9_/" "$SITE/dl/v9.9.9/checksums.txt" && rm -f "$SITE/dl/v9.9.9/checksums.txt.bak"

PORT="$(python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')"
(cd "$SITE" && exec python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1) &
PID=$!
i=0
until python3 -I -c 'import sys, urllib.request; urllib.request.urlopen(sys.argv[1])' "http://127.0.0.1:$PORT/api/latest" >/dev/null 2>&1; do
	i=$((i + 1))
	[ "$i" -lt 50 ] || fail "local server did not start"
	sleep 0.1
done

export GIT_INCOGNITO_API="http://127.0.0.1:$PORT/api/latest"
export GIT_INCOGNITO_BASE_URL="http://127.0.0.1:$PORT/dl"

D1="$WORK/bin1"
INSTALL_DIR="$D1" sh "$ROOT/install.sh" >"$WORK/out1" 2>&1 || { cat "$WORK/out1"; fail "latest install"; }
[ -x "$D1/git-incognito" ] || fail "binary missing"
[ -L "$D1/git-incognitor" ] || fail "alias symlink missing"
"$D1/git-incognito" version | grep -q "$TAG" || fail "installed binary reports the wrong version"
"$D1/git-incognitor" version >/dev/null || fail "alias does not run"
grep -q "sha256 verified" "$WORK/out1" || fail "no checksum verification line"
ok "install latest from the API, alias works, checksum verified"

# Keep git and the installed binaries away from the real home directory.
export HOME="$WORK/home"
mkdir -p "$HOME"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
# git turns --help into a man page lookup, so the subcommand form is "help".
PATH="$D1:$PATH" git incognito help 2>&1 | grep -q "^usage: git incognito" || fail "git incognito help does not run through git"
PATH="$D1:$PATH" git incognitor help 2>&1 | grep -q "^usage: git incognito" || fail "git incognitor alias does not run through git"
PATH="$D1:$PATH" git incognito version 2>&1 | grep -q "$TAG" || fail "git incognito version does not report $TAG"
ok "git incognito help, git incognitor help and version work through git"

D2="$WORK/bin2"
INSTALL_DIR="$D2" sh "$ROOT/install.sh" --version "$TAG" >/dev/null 2>&1 || fail "explicit version install"
[ -x "$D2/git-incognito" ] || fail "explicit version: binary missing"
ok "install with --version"

D3="$WORK/bin3"
INSTALL_DIR="$D3" sh "$ROOT/install.sh" --dry-run >/dev/null 2>&1 || fail "dry-run"
[ ! -e "$D3" ] || fail "dry-run created files"
ok "dry-run writes nothing"

D4="$WORK/bin4"
if INSTALL_DIR="$D4" sh "$ROOT/install.sh" --version v9.9.9 >"$WORK/out4" 2>&1; then
	fail "tampered checksum was accepted"
fi
grep -q "checksum mismatch" "$WORK/out4" || fail "tampered case failed for the wrong reason"
[ ! -e "$D4/git-incognito" ] || fail "tampered install left a binary behind"
ok "tampered checksum is rejected"

RT="$WORK/runner"
mkdir -p "$RT"
GP="$WORK/github-path"
: >"$GP"
# A runner exports its own GITHUB_PATH, which may not be writable here, so every action call uses ours.
export GITHUB_PATH="$GP"
INPUT_VERSION=latest INPUT_COMMAND=version INPUT_ARGS="" RUNNER_TEMP="$RT" \
	sh "$ROOT/scripts/action-run.sh" >"$WORK/out5" 2>&1 || { cat "$WORK/out5"; fail "action run"; }
grep -q "$TAG" "$WORK/out5" || fail "action did not run the installed binary"
grep -q "sha256 verified" "$WORK/out5" || fail "action skipped checksum verification"
[ -d "$(cat "$GP")" ] || fail "action did not add the install dir to GITHUB_PATH"
INPUT_VERSION="$TAG" INPUT_COMMAND=version INPUT_ARGS="--json" RUNNER_TEMP="$RT" \
	sh "$ROOT/scripts/action-run.sh" >"$WORK/out6" 2>&1 || { cat "$WORK/out6"; fail "action with explicit version and args"; }
if INPUT_VERSION=v9.9.9 INPUT_COMMAND=version RUNNER_TEMP="$RT" sh "$ROOT/scripts/action-run.sh" >"$WORK/out6" 2>&1; then
	fail "action accepted a tampered checksum"
fi
grep -q "checksum mismatch" "$WORK/out6" || fail "action tampered case failed for the wrong reason"
if INPUT_COMMAND='version;id' RUNNER_TEMP="$RT" sh "$ROOT/scripts/action-run.sh" >/dev/null 2>&1; then
	fail "action accepted a command with shell characters"
fi
ok "action script installs, verifies, runs and rejects bad input"

if command -v node >/dev/null 2>&1 && command -v npm >/dev/null 2>&1; then
	# Build only the host platform package so npm never needs a registry.
	HOSTPKG="$(node -p 'const m={"darwin-arm64":"git-incognito-darwin-arm64","darwin-x64":"git-incognito-darwin-x64","linux-arm64":"git-incognito-linux-arm64","linux-x64":"git-incognito-linux-x64"};m[process.platform+"-"+process.arch]||""')"
	if [ -n "$HOSTPKG" ]; then
		SKIP="$(for n in git-incognito-darwin-arm64 git-incognito-darwin-x64 git-incognito-linux-arm64 git-incognito-linux-x64 git-incognito-win32-arm64 git-incognito-windows-x64; do [ "$n" = "$HOSTPKG" ] || printf '%s ' "$n"; done)"
		NPMOUT="$WORK/npm"
		NPM_SKIP_PLATFORMS="$SKIP" node "$ROOT/scripts/build-npm.mjs" --version "$VERSION" --dist "$DIST" --out "$NPMOUT" >/dev/null || fail "build-npm failed"
		TARBALLS="$WORK/tarballs"
		mkdir -p "$TARBALLS"
		for p in "$HOSTPKG" git-incognito; do
			(cd "$NPMOUT/$p" && npm pack --ignore-scripts --pack-destination "$TARBALLS" >/dev/null 2>&1) || fail "npm pack $p"
		done
		PREFIX="$WORK/npmprefix"
		mkdir -p "$PREFIX"
		(cd "$PREFIX" && npm init -y >/dev/null 2>&1 && npm install --offline --no-audit --no-fund --ignore-scripts "$TARBALLS"/*.tgz >"$WORK/npm-install.log" 2>&1) || { cat "$WORK/npm-install.log"; fail "npm install from tarballs"; }
		"$PREFIX/node_modules/.bin/git-incognito" version | grep -q "$TAG" || fail "npm bin reports the wrong version"
		"$PREFIX/node_modules/.bin/git-incognitor" version >/dev/null || fail "npm alias bin does not run"
		ok "npm tarballs install offline into a temp prefix and the bins run"
	else
		echo "skip: no npm platform package for this host"
	fi
else
	echo "skip: node or npm not found, npm package not checked"
fi

INSTALL_DIR="$D1" sh "$ROOT/install.sh" --uninstall >/dev/null 2>&1 || fail "uninstall"
[ ! -e "$D1/git-incognito" ] && [ ! -L "$D1/git-incognitor" ] || fail "uninstall left files"
ok "uninstall removes binary and alias"

echo "all install tests passed"
