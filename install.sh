#!/bin/sh
# Install git-incognito from a GitHub release. No Go toolchain needed.
#
#   curl -fsSL https://raw.githubusercontent.com/glincker/git-incognito/main/install.sh | sh
#
# Options: --version <vX.Y.Z>  --dry-run  --uninstall  --sudo  --help
# Env: GIT_INCOGNITO_VERSION, INSTALL_DIR (default ~/.local/bin).
# GIT_INCOGNITO_REPO, GIT_INCOGNITO_API and GIT_INCOGNITO_BASE_URL override the release source (used by tests).
set -eu

REPO="${GIT_INCOGNITO_REPO:-glincker/git-incognito}"
API="${GIT_INCOGNITO_API:-https://api.github.com/repos/$REPO/releases/latest}"
BASE="${GIT_INCOGNITO_BASE_URL:-https://github.com/$REPO/releases/download}"
VERSION="${GIT_INCOGNITO_VERSION:-}"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
DRY_RUN=0
UNINSTALL=0
SUDO=""
TMP=""

say() { printf '%s\n' "$*"; }
die() { printf 'install.sh: %s\n' "$*" >&2; exit 1; }

cleanup() { [ -z "$TMP" ] || rm -rf "$TMP"; }
trap cleanup EXIT INT TERM

usage() {
	cat <<'USAGE'
usage: install.sh [--version vX.Y.Z] [--dry-run] [--uninstall] [--sudo]

Installs git-incognito (and the git-incognitor alias) into INSTALL_DIR,
default ~/.local/bin. The download is verified against the release checksums.
sudo is only used when you pass --sudo.
USAGE
}

while [ $# -gt 0 ]; do
	case "$1" in
	--version)
		[ $# -ge 2 ] || die "--version needs a value"
		VERSION="$2"
		shift
		;;
	--dry-run) DRY_RUN=1 ;;
	--uninstall) UNINSTALL=1 ;;
	--sudo) SUDO="sudo" ;;
	-h | --help)
		usage
		exit 0
		;;
	*) die "unknown option: $1" ;;
	esac
	shift
done

run() {
	if [ "$DRY_RUN" -eq 1 ]; then
		say "dry-run: $*"
	else
		"$@"
	fi
}

if [ "$UNINSTALL" -eq 1 ]; then
	for f in git-incognito git-incognitor; do
		if [ -e "$INSTALL_DIR/$f" ] || [ -L "$INSTALL_DIR/$f" ]; then
			# shellcheck disable=SC2086
			run $SUDO rm -f "$INSTALL_DIR/$f"
			say "removed $INSTALL_DIR/$f"
		fi
	done
	say "your notes store (~/.incognito) was left untouched"
	exit 0
fi

have() { command -v "$1" >/dev/null 2>&1; }

fetch() {
	rm -f "$2"
	if have curl; then
		curl -fsSL --retry 3 -o "$2" "$1" || return 1
	elif have wget; then
		wget -q -O "$2" "$1" || return 1
	else
		die "curl or wget is required"
	fi
	[ -s "$2" ]
}

sha256_of() {
	if have sha256sum; then
		sha256sum "$1" | cut -d ' ' -f 1
	elif have shasum; then
		shasum -a 256 "$1" | cut -d ' ' -f 1
	elif have openssl; then
		openssl dgst -sha256 "$1" | sed 's/^.*= //'
	else
		die "no sha256 tool found (sha256sum, shasum or openssl)"
	fi
}

case "$(uname -s)" in
Linux) OS=linux ;;
Darwin) OS=darwin ;;
*) die "unsupported OS $(uname -s): on Windows use Scoop or the zip from the releases page" ;;
esac
case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
arm64 | aarch64) ARCH=arm64 ;;
*) die "unsupported architecture $(uname -m)" ;;
esac

TMP="$(mktemp -d)"

if [ -z "$VERSION" ]; then
	fetch "$API" "$TMP/latest.json" || die "could not reach $API"
	VERSION="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$TMP/latest.json" | head -n 1)"
	[ -n "$VERSION" ] || die "could not resolve the latest release from $API"
fi
case "$VERSION" in v*) ;; *) VERSION="v$VERSION" ;; esac
BARE="${VERSION#v}"

ASSET="git-incognito_${BARE}_${OS}_${ARCH}.tar.gz"
URL="$BASE/$VERSION/$ASSET"
SUMS_URL="$BASE/$VERSION/checksums.txt"

say "git-incognito $VERSION ($OS/$ARCH) -> $INSTALL_DIR"
if [ "$DRY_RUN" -eq 1 ]; then
	say "dry-run: download $URL"
	say "dry-run: download $SUMS_URL and verify sha256"
	say "dry-run: install git-incognito and symlink git-incognitor in $INSTALL_DIR"
	exit 0
fi

fetch "$URL" "$TMP/$ASSET" || die "download failed: $URL"
fetch "$SUMS_URL" "$TMP/checksums.txt" || die "download failed: $SUMS_URL"

WANT="$(awk -v f="$ASSET" '$2 == f || $2 == "*" f { print $1 }' "$TMP/checksums.txt" | head -n 1)"
[ -n "$WANT" ] || die "no checksum listed for $ASSET"
GOT="$(sha256_of "$TMP/$ASSET")"
[ "$WANT" = "$GOT" ] || die "checksum mismatch for $ASSET, nothing was installed"
say "sha256 verified"

if have cosign && fetch "$SUMS_URL.sig" "$TMP/checksums.txt.sig" 2>/dev/null && fetch "$SUMS_URL.pem" "$TMP/checksums.txt.pem" 2>/dev/null; then
	cosign verify-blob \
		--certificate "$TMP/checksums.txt.pem" \
		--signature "$TMP/checksums.txt.sig" \
		--certificate-identity-regexp "^https://github.com/$REPO/\\.github/workflows/release\\.yml@refs/(tags/v|heads/main)" \
		--certificate-oidc-issuer "https://token.actions.githubusercontent.com" \
		"$TMP/checksums.txt" >/dev/null 2>&1 || die "cosign signature check failed, nothing was installed"
	say "cosign signature verified"
fi

mkdir "$TMP/x"
tar -xzf "$TMP/$ASSET" -C "$TMP/x" git-incognito

# shellcheck disable=SC2086
$SUDO mkdir -p "$INSTALL_DIR" || die "cannot create $INSTALL_DIR (set INSTALL_DIR, or pass --sudo)"
[ -w "$INSTALL_DIR" ] || [ -n "$SUDO" ] || die "$INSTALL_DIR is not writable (set INSTALL_DIR, or pass --sudo)"
# shellcheck disable=SC2086
$SUDO cp "$TMP/x/git-incognito" "$INSTALL_DIR/.git-incognito.new"
# shellcheck disable=SC2086
$SUDO chmod 755 "$INSTALL_DIR/.git-incognito.new"
# shellcheck disable=SC2086
$SUDO mv -f "$INSTALL_DIR/.git-incognito.new" "$INSTALL_DIR/git-incognito"
# shellcheck disable=SC2086
$SUDO ln -sf git-incognito "$INSTALL_DIR/git-incognitor"
say "installed $INSTALL_DIR/git-incognito (alias: git-incognitor)"

case ":$PATH:" in
*":$INSTALL_DIR:"*) ;;
*)
	say ""
	say "$INSTALL_DIR is not on your PATH. Add it, for example:"
	say "  export PATH=\"$INSTALL_DIR:\$PATH\""
	;;
esac
"$INSTALL_DIR/git-incognito" version
