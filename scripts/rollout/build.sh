#!/usr/bin/env bash
# rollout's build of janus (platform.json build.janus, run by `fleet build janus`;
# ADR-005): any host may build it, so it cross-compiles every Unix target the
# fleet runs on and ships scripts/rollout/janus as the entry that picks one.
# Out: .release/janus/{bin/janus, libexec/janus-<os>-<arch>, SHA256SUMS}.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT="${1:-$ROOT/.release/janus}"
rm -rf "$OUT"
mkdir -p "$OUT/bin" "$OUT/libexec"

for target in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64; do
  goos=${target%/*}
  goarch=${target#*/}
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags="-s -w" -o "$OUT/libexec/janus-$goos-$goarch" "$ROOT/cmd/janus"
done
install -m 755 "$ROOT/scripts/rollout/janus" "$OUT/bin/janus"
(cd "$OUT/libexec" && shasum -a 256 janus-* > ../SHA256SUMS 2>/dev/null || sha256sum janus-* > ../SHA256SUMS)
