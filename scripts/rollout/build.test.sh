#!/usr/bin/env bash
# Behaviour of rollout's release (ADR-005): built into a temp folder, reached the
# way rollout links it (~/.local/bin/<name> -> current/... -> bin/janus), it runs
# this machine's janus, and the name it was called by still picks the mode.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/janus-rollout-test.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

"$ROOT/scripts/rollout/build.sh" "$tmp/release/janus/.release/janus" >/dev/null
rel="$tmp/release/janus/.release/janus"
for t in linux-amd64 linux-arm64 darwin-arm64 darwin-amd64; do
  [ -x "$rel/libexec/janus-$t" ] || fail "missing libexec/janus-$t"
done
grep -q "janus-linux-amd64" "$rel/SHA256SUMS" || fail "SHA256SUMS lists no linux-amd64"

# The links rollout makes: bin/<name> -> opt/current -> releases/<sha>.
mkdir -p "$tmp/opt" "$tmp/bin"
ln -s "$tmp/release" "$tmp/opt/current"
ln -s "$tmp/opt/current/janus/.release/janus/bin/janus" "$tmp/bin/janus"
ln -s "$tmp/opt/current/janus/.release/janus/bin/janus" "$tmp/bin/janus-cli"

want="$(sed -n 's/^var Version = "\(.*\)"/\1/p' "$ROOT/internal/version/version.go")"
[ "$("$tmp/bin/janus" --version)" = "$want" ] || fail "janus --version via link is not $want"
[ "$("$rel/bin/janus" --version)" = "$want" ] || fail "janus --version by its real path is not $want"
"$tmp/bin/janus-cli" --help | grep -q "janus ui" || fail "janus-cli via link did not open as janus-cli"
"$tmp/bin/janus" --help | grep -q "janus COMMAND" || fail "janus --help is not the CLI usage"

# Arguments arrive unchanged (a profile wrapper execs ~/.local/bin/janus run <name> …),
# and in an empty home Janus reads no profiles (nothing of this machine's is touched).
iso=(env -u MADERA_HOME -u XDG_CONFIG_HOME -u JANUS_CONFIG_DIR -u JANUS_BIN_DIR -u JANUS_DATA_DIR -u JANUS_ROOT HOME="$tmp/home")
mkdir -p "$tmp/home"
out="$("${iso[@]}" "$tmp/bin/janus" list --json)"
case "$out" in *'"source":"janus"'*) fail "janus list --json in an empty home has Janus profiles: $out" ;; esac
case "$out" in *"$tmp/home/.claude"*) ;; *) fail "janus list --json did not read the given home: $out" ;; esac
echo "ok: rollout release runs $want via links (janus, janus-cli)"
