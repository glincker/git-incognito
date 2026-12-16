#!/bin/sh
# Serves a snapshot dist/ over loopback in the layout install.sh expects, for CI tests of the
# installer and the action. Prints GIT_INCOGNITO_API and GIT_INCOGNITO_BASE_URL lines to stdout.
# Usage: scripts/serve-snapshot.sh <dist-dir> <site-dir>   (leaves the server running)
set -eu

DIST="$1"
SITE="$2"
VERSION="$(sed -n 's/^.*git-incognito_\(.*\)_linux_amd64\.tar\.gz$/\1/p' "$DIST/checksums.txt" | head -n 1)"
[ -n "$VERSION" ] || { echo "cannot read the snapshot version" >&2; exit 1; }
TAG="v$VERSION"

mkdir -p "$SITE/dl/$TAG" "$SITE/api"
cp "$DIST"/git-incognito_*.tar.gz "$DIST/checksums.txt" "$SITE/dl/$TAG/"
printf '{"tag_name": "%s"}\n' "$TAG" >"$SITE/api/latest"

PORT="$(python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')"
(cd "$SITE" && nohup python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1 &)
i=0
until python3 -I -c 'import sys, urllib.request; urllib.request.urlopen(sys.argv[1])' "http://127.0.0.1:$PORT/api/latest" >/dev/null 2>&1; do
	i=$((i + 1))
	[ "$i" -lt 50 ] || { echo "local server did not start" >&2; exit 1; }
	sleep 0.1
done
echo "GIT_INCOGNITO_API=http://127.0.0.1:$PORT/api/latest"
echo "GIT_INCOGNITO_BASE_URL=http://127.0.0.1:$PORT/dl"
echo "GIT_INCOGNITO_TAG=$TAG"
