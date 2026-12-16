#!/usr/bin/env bash
# Creates or updates every label in .github/labels.yml. Never deletes labels.
set -euo pipefail

file="${1:-.github/labels.yml}"
count=$(yq 'length' "$file")
for i in $(seq 0 $((count - 1))); do
  name=$(yq ".[$i].name" "$file")
  color=$(yq ".[$i].color" "$file")
  desc=$(yq ".[$i].description" "$file")
  gh label create "$name" --color "$color" --description "$desc" --force
done
