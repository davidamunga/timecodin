#!/bin/bash
# Prints what CHANGELOG.md says about a version: scripts/release-notes.sh v0.2.0
# Changesets' own headings are left out, so it reads as one list.
set -euo pipefail
cd "$(dirname "$0")/.."
v=${1#v}
notes=$(awk -v v="$v" '/^## /{on = ($2 == v); next} /^### (Major|Minor|Patch) Changes$/ {getline; next} on' CHANGELOG.md)
[ -n "${notes//[[:space:]]/}" ] || { echo "CHANGELOG.md has no section '## $v'" >&2; exit 1; }
printf '%s\n' "$notes"
