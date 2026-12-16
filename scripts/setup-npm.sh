#!/bin/sh
# One-time owner setup for npm Trusted Publishing. Safe to re-run.
# Usage: sh scripts/setup-npm.sh [--dry-run]   (--dry-run performs no writes)
# Env: TRUST_WORKFLOW (default release-please.yml), TRUST_REPO (default glincker/git-incognito),
#      TRUST_ENV (default release)
set -eu

dry=0
[ "${1:-}" = "--dry-run" ] && dry=1

repo=${TRUST_REPO:-glincker/git-incognito}
workflow=${TRUST_WORKFLOW:-release-please.yml}
env_name=${TRUST_ENV:-release}
packages="git-incognito git-incognito-darwin-arm64 git-incognito-darwin-x64 git-incognito-linux-arm64 git-incognito-linux-x64 git-incognito-win32-arm64 git-incognito-windows-x64"

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
# version_ge A B: true when A >= B (dotted numbers)
version_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -t. -k1,1n -k2,2n -k3,3n | head -n1)" = "$2" ]; }

command -v node >/dev/null 2>&1 || die "node is not installed (need 22.14.0 or newer)"
command -v npm >/dev/null 2>&1 || die "npm is not installed"
node_v=$(node -v | sed 's/^v//')
npm_v=$(npm -v)
say "node $node_v, npm $npm_v"
version_ge "$node_v" 22.14.0 || say "warning: trusted publishing needs Node 22.14.0 or newer on the CI runner (CI pins its own). Local node is only used for this script."

have_trust=0
if version_ge "$npm_v" 11.15.0 && npm trust --help >/dev/null 2>&1; then
	have_trust=1
else
	say "note: 'npm trust' needs npm 11.15.0 or newer. Without it you enter the trusted publisher on the npm website."
fi

me=$(npm whoami 2>/dev/null || true)
if [ -z "$me" ]; then
	if [ "$dry" -eq 1 ]; then
		say "not logged in (dry run continues). Before the real run: npm login"
	else
		die "not logged in. Run 'npm login' (2FA must be enabled on the account), then run this script again."
	fi
else
	say "logged in as $me"
fi

say ""
say "Checking package names on the registry:"
missing=""
for p in $packages; do
	if npm view "$p" version >/dev/null 2>&1; then
		say "  $p: exists"
	else
		say "  $p: free"
		missing="$missing $p"
	fi
done

if [ -n "$missing" ]; then
	say ""
	say "Trusted publishing can only be attached to a package that already exists, so each free name needs a 0.0.0 placeholder."
	say "Placeholders to publish:$missing"
	if [ "$dry" -eq 1 ]; then
		say "dry run: nothing is published."
	else
		printf 'Type "publish placeholders" to publish them now (anything else skips): '
		read -r answer
		if [ "$answer" = "publish placeholders" ]; then
			tmp=$(mktemp -d)
			trap 'rm -rf "$tmp"' EXIT
			for p in $missing; do
				mkdir -p "$tmp/$p"
				cat > "$tmp/$p/package.json" <<JSON
{
  "name": "$p",
  "version": "0.0.0",
  "description": "Placeholder. The real package is published by CI from https://github.com/$repo",
  "license": "MIT",
  "repository": { "type": "git", "url": "git+https://github.com/$repo.git" }
}
JSON
				say "publishing placeholder $p@0.0.0"
				(cd "$tmp/$p" && npm publish --access public --tag placeholder)
			done
		else
			say "skipped placeholders."
		fi
	fi
fi

say ""
say "Trusted publisher for every package: repository $repo, workflow $workflow, environment $env_name."
say "Note: when release.yml is called from another workflow, npm validates the CALLING workflow name (release-please.yml here)."
say "A new trusted publisher config expires if no publish succeeds within 2 days, so run this shortly before the release PR is merged."
for p in $packages; do
	if [ "$dry" -eq 0 ] && ! npm view "$p" version >/dev/null 2>&1; then
		say "  $p: does not exist yet, skipping"
		continue
	fi
	if [ "$have_trust" -eq 1 ] && [ "$dry" -eq 0 ]; then
		if npm trust list "$p" 2>/dev/null | grep -q "$repo"; then
			say "  $p: trusted publisher already set"
		else
			say "  $p: registering"
			npm trust github "$p" --file "$workflow" --repo "$repo" --env "$env_name" --allow-publish --yes
		fi
	else
		say "  $p: npm trust github $p --file $workflow --repo $repo --env $env_name --allow-publish --yes"
		say "      or on the website: https://www.npmjs.com/package/$p/access (Trusted publishing, GitHub Actions)"
		say "      fields: owner ${repo%%/*}, repository ${repo#*/}, workflow $workflow, environment $env_name"
	fi
done

say ""
say "Next: merge the release PR. CI publishes with provenance. See docs/npm.md."
