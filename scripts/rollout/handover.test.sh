#!/usr/bin/env bash
# Behaviour of scripts/rollout/handover in a temp HOME with a fake rollout on PATH.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/janus-handover-test.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

export HOME="$tmp/home"
unset JANUS_BIN_DIR JANUS_DATA_DIR XDG_STATE_HOME
bin="$HOME/.local/bin"; old="$HOME/.local/share/janus"; opt="$HOME/.local/opt/tessera-janus"
mkdir -p "$bin" "$old/versions/0.3.0-aaaa/bin" "$tmp/fake"
printf '#!/bin/sh\necho 0.3.0\n' > "$old/versions/0.3.0-aaaa/bin/janus"; chmod 755 "$old/versions/0.3.0-aaaa/bin/janus"
ln -s "$old/versions/0.3.0-aaaa" "$old/current"
ln -s "$old/current/bin/janus" "$bin/janus"; ln -s "$old/current/bin/janus" "$bin/janus-cli"
printf '#!/usr/bin/env sh\n# janus-wrapper\nexec %s run x "$@"\n' "$bin/janus" > "$bin/claude-x"

# fake rollout: status --json says what $tmp/fake/state holds; unplace removes rollout's links
cat > "$tmp/fake/rollout" <<'FAKE'
#!/bin/sh
case "$1" in
  status) cat "$FAKE_STATE" ;;
  unplace) echo unplaced >> "$FAKE_LOG"; for n in janus janus-cli; do l="$HOME/.local/bin/$n"; case "$(readlink "$l" 2>/dev/null)" in "$HOME/.local/opt/"*) rm "$l" ;; esac; done ;;
esac
FAKE
chmod 755 "$tmp/fake/rollout"
export PATH="$tmp/fake:$PATH" FAKE_STATE="$tmp/fake/state" FAKE_LOG="$tmp/fake/log"
h="$ROOT/scripts/rollout/handover"

echo '{"placements": []}' > "$FAKE_STATE"
if "$h" take >/dev/null 2>&1; then fail "take without a staged release succeeded"; fi
[ "$(readlink "$bin/janus")" = "$old/current/bin/janus" ] || fail "take without a release moved the link"

# placed --prepare, held on the old links (RO-LINK): no "staged", only a release on disk
echo '{"placements": [{"project": "tessera-janus", "mode": "prepare", "staged": null, "current": null, "state": "held"}]}' > "$FAKE_STATE"
if "$h" take >/dev/null 2>&1; then fail "take with no release on disk succeeded"; fi
mkdir -p "$opt/releases/abc/janus/.release/janus/bin"
printf '#!/bin/sh\necho 0.4.0\n' > "$opt/releases/abc/janus/.release/janus/bin/janus"; chmod 755 "$opt/releases/abc/janus/.release/janus/bin/janus"
"$h" take >/dev/null
[ ! -e "$bin/janus" ] && [ ! -L "$bin/janus-cli" ] || fail "take left the old links"
[ -f "$bin/claude-x" ] || fail "take touched a profile wrapper"
"$h" take >/dev/null || fail "take twice failed"

# rollout links them
ln -s "$opt/current/janus/.release/janus/bin/janus" "$bin/janus"; ln -s "$opt/current/janus/.release/janus/bin/janus" "$bin/janus-cli"
"$h" take >/dev/null || fail "take after rollout linked them failed"
[ "$(readlink "$bin/janus")" = "$opt/current/janus/.release/janus/bin/janus" ] || fail "take moved rollout's link"

echo '{"placements":[{"project":"tessera-janus","current":"abc"}]}' > "$FAKE_STATE"
"$h" back >/dev/null
grep -q unplaced "$FAKE_LOG" || fail "back did not unplace"
[ "$(readlink "$bin/janus")" = "$old/current/bin/janus" ] && [ "$(readlink "$bin/janus-cli")" = "$old/current/bin/janus" ] || fail "back did not restore both links"
[ "$("$bin/janus")" = "0.3.0" ] || fail "restored janus does not run"
"$h" back >/dev/null || fail "back twice failed"

# a command that is not Janus's: refused, untouched
rm "$bin/janus"; ln -s /usr/bin/true "$bin/janus"
if "$h" take >/dev/null 2>&1; then fail "take replaced a foreign link"; fi
[ "$(readlink "$bin/janus")" = /usr/bin/true ] || fail "foreign link changed"
echo "ok: handover take/back"
