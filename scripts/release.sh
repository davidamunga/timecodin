#!/bin/bash
# Builds the files of a release into a folder:
#
#   scripts/release.sh v0.2.0 out
#
# The web app must be built first (pnpm --dir web build), and the VS Code
# extension's libraries installed (pnpm --dir editors/vscode install). The Release workflow
# runs this when a version tag is pushed; it is safe to run yourself.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: scripts/release.sh v0.2.0 <folder>}
out=${2:?usage: scripts/release.sh v0.2.0 <folder>}
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || { echo "$version isn't a version like v0.2.0"; exit 1; }
[ -f web/dist/client/_shell.html ] || { echo "build the web app first: pnpm --dir web build"; exit 1; }
mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for target in ${TARGETS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64}; do
  os=${target%/*} arch=${target#*/} program=timecodin
  [ "$os" = windows ] && program=timecodin.exe
  dir=$work/$os-$arch
  mkdir "$dir"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.release=$version ${LDFLAGS_EXTRA:-}" -o "$dir/$program" ./cmd/timecodin
  cp LICENSE "$dir/"
  cp web/public/licenses.txt "$dir/THIRD_PARTY_LICENSES.txt"
  tar --no-xattrs -C "$dir" -czf "$out/timecodin_${version#v}_${os}_${arch}.tar.gz" "$program" LICENSE THIRD_PARTY_LICENSES.txt
  echo "built $os/$arch"
done
# The same version for the extension, without a suffix like -rc.1, which VS Code
# doesn't take. The name has no version, so one link always gets the newest.
number=${version#v}
pnpm --dir editors/vscode build
(cd editors/vscode && pnpm exec vsce package "${number%%-*}" --no-git-tag-version --no-update-package-json \
  --no-dependencies --skip-license --out "$out/timecodin-vscode.vsix")
echo "built the VS Code extension"
cd "$out"
if command -v sha256sum >/dev/null; then sha256sum timecodin* >SHA256SUMS; else shasum -a 256 timecodin* >SHA256SUMS; fi
