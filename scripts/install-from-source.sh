#!/usr/bin/env bash
# Builds Janus from this copy of the source and installs it. Needs Go; people
# who only want to use Janus take ./install.sh.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_DIR="${JANUS_BIN_DIR:-$HOME/.local/bin}"
DATA_DIR="${JANUS_DATA_DIR:-$HOME/.local/share/janus}"

command -v go >/dev/null 2>&1 || {
  echo "Go toolchain is required to build from source. Install Go 1.22 or newer, or use ./install.sh, which downloads Janus." >&2
  exit 1
}

tmp_bin="$(mktemp "${TMPDIR:-/tmp}/janus-build.XXXXXX")"
trap 'rm -f "$tmp_bin"' EXIT

CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$tmp_bin" "$ROOT/cmd/janus"
chmod 755 "$tmp_bin"
"$tmp_bin" install --data-dir "$DATA_DIR" --bin-dir "$BIN_DIR"

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) echo "Warning: $BIN_DIR is not in PATH. Add: export PATH=\"$BIN_DIR:\$PATH\"" >&2 ;;
esac

if [[ "${JANUS_SKIP_SETUP:-}" != "1" && -t 0 ]]; then
  read -r -p "Create a Janus profile now? [Y/n] " answer
  if [[ ! "$answer" =~ ^[Nn]$ ]]; then
    JANUS_BIN_DIR="$BIN_DIR" "$BIN_DIR/janus" add
  fi
fi
