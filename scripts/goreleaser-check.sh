#!/bin/sh
# Runs `goreleaser check`. The only tolerated finding is the soft deprecation of
# `brews`: a formula (not a cask) is deliberate, so unsigned CLI binaries are not quarantined.
set -u

raw=$(goreleaser check 2>&1)
status=$?
esc=$(printf '\033')
out=$(printf '%s\n' "$raw" | sed "s/${esc}\[[0-9;]*[A-Za-z]//g")
printf '%s\n' "$out"
[ "$status" -eq 0 ] && exit 0

if printf '%s\n' "$out" | grep -q 'configuration is valid, but uses deprecated properties'; then
	others=$(printf '%s\n' "$out" | grep 'DEPRECATED' | grep -v ' brews ' || true)
	if [ -z "$others" ]; then
		echo "goreleaser-check: only the accepted brews deprecation was reported"
		exit 0
	fi
fi
exit 1
