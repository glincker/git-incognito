#!/bin/sh
# Publishes the packages assembled by build-npm.mjs: platform packages first, main last.
# Skips versions that already exist so a re-run is safe. Needs trusted publishing (OIDC) in CI.
# Set NPM_SKIP_PLATFORMS (space separated names) to leave a platform out.
# Usage: sh scripts/publish-npm.sh <npm-dir> <version>
set -eu

dir=${1:?npm dir}
version=${2:?version}
version=${version#v}

for name in git-incognito-darwin-arm64 git-incognito-darwin-x64 git-incognito-linux-arm64 git-incognito-linux-x64 git-incognito-win32-arm64 git-incognito-windows-x64 git-incognito; do
	case " ${NPM_SKIP_PLATFORMS:-} " in *" $name "*)
		echo "$name skipped (NPM_SKIP_PLATFORMS)"
		continue
		;;
	esac
	if npm view "$name@$version" version >/dev/null 2>&1; then
		echo "$name@$version already published, skipping"
		continue
	fi
	echo "publishing $name@$version"
	(cd "$dir/$name" && npm publish --provenance --access public)
done
