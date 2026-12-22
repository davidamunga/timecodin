#!/bin/bash
# Fails when a branch changes what a release contains but has no changeset:
#
#   scripts/needs-changeset.sh origin/main
set -euo pipefail
cd "$(dirname "$0")/.."
base=${1:?usage: scripts/needs-changeset.sh origin/main}
changed=$(git diff --name-only "$base...HEAD" -- cmd internal web editors go.mod go.sum Dockerfile \
  ':!*_test.go' ':!*.test.ts' ':!*.md')
[ -n "$changed" ] || { echo "Nothing here goes into a release."; exit 0; }
if [ -n "$(git diff --name-only --diff-filter=AM "$base...HEAD" -- '.changeset/*.md')" ]; then
  echo "This has a changeset."
  exit 0
fi
echo "This changes what people get, but doesn't say how. Run: pnpm changeset"
echo "If nobody would notice the change, run: pnpm changeset add --empty"
exit 1
