#!/bin/bash
# Runs the checks CI runs that work on any computer:
#
#   pnpm check                  everything
#   pnpm check go web vscode    only these parts
set -euo pipefail
cd "$(dirname "$0")/.."
export BOARDUI_TELEMETRY_DISABLED=1
[ $# -gt 0 ] || set -- go web vscode

for part in "$@"; do
  echo "== $part"
  case $part in
    go)
      unformatted=$(gofmt -l cmd internal web)
      [ -z "$unformatted" ] || { printf 'Not formatted (gofmt -w fixes it):\n%s\n' "$unformatted"; exit 1; }
      go vet ./...
      go test ./...
      ;;
    web | vscode)
      dir=web
      [ "$part" = web ] || dir=editors/vscode
      pnpm --dir "$dir" install --frozen-lockfile
      pnpm --dir "$dir" lint --error-on-warnings
      pnpm --dir "$dir" typecheck
      pnpm --dir "$dir" test
      pnpm --dir "$dir" build
      [ "$part" = vscode ] || node scripts/notices.mjs -check
      ;;
    *)
      echo "There is no part called $part: use go, web or vscode."
      exit 2
      ;;
  esac
done
echo "All good."
