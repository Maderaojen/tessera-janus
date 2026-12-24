#!/usr/bin/env bash
# The part of CHANGELOG.md about the version of a tag: scripts/release-notes.sh v0.5.0
# Fails when the tag is not the version of the program, or has no notes.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
tag="${1:?which tag, such as v0.5.0}"
version="$(sed -n 's/^var Version = "\(.*\)"/\1/p' internal/version/version.go)"
[ "$tag" = "v$version" ] || { echo "The tag is $tag, but the program is $version." >&2; exit 1; }
notes="$(awk -v title="## $version" '$0 == title { on = 1; next } /^## / { on = 0 } on' CHANGELOG.md)"
[ -n "${notes//[[:space:]]/}" ] || { echo "CHANGELOG.md says nothing about $version." >&2; exit 1; }
printf '%s\n' "$notes"
