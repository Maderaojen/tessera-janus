#!/usr/bin/env bash
# The files of a release: scripts/build-release.sh [folder [system-processor...]]
# Without systems, all of them.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
out="${1:-dist}"
shift || true
[ $# -gt 0 ] || set -- linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64 windows-arm64

mkdir -p "$out"
rm -f "$out"/janus-* "$out/SHA256SUMS" # of an earlier build
for target in "$@"; do
  name="janus-$target"
  case "$target" in windows-*) name="$name.exe" ;; esac
  echo "$name"
  CGO_ENABLED=0 GOOS="${target%-*}" GOARCH="${target#*-}" \
    go build -trimpath -ldflags "-s -w" -o "$out/$name" ./cmd/janus
done
cp install.sh install.ps1 "$out/"

cd "$out"
if command -v sha256sum >/dev/null; then sum=(sha256sum); else sum=(shasum -a 256); fi
"${sum[@]}" janus-* install.sh install.ps1 >SHA256SUMS
