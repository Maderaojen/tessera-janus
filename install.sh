#!/bin/sh
# Installs or updates Janus on Linux and macOS, for your user only:
#
#   curl -fsSL https://github.com/Maderaojen/tessera-janus/releases/latest/download/install.sh | sh
#
# It downloads one program, checks it against SHA256SUMS of the same release and
# lets it install itself with `janus install`. It never uses sudo and does not
# change the startup files of your shell.
#
#   JANUS_VERSION=0.5.0   that version instead of the latest one
#   JANUS_BIN_DIR         folder for the commands (default: ~/.local/bin)
#   JANUS_DATA_DIR        folder for the program (default: ~/.local/share/janus)
#   JANUS_BASE_URL        only for tests: replaces https://github.com/Maderaojen/tessera-janus/releases

say() { printf '%s\n' "$@"; }
stop() {
  printf 'Janus was not installed: %s\n' "$*" >&2
  exit 1
}
has() { command -v "$1" >/dev/null 2>&1; }

checksum() { # FILE
  if has sha256sum; then
    sha256sum <"$1"
  elif has shasum; then
    shasum -a 256 <"$1"
  elif has openssl; then
    openssl dgst -sha256 -r <"$1"
  else
    stop "it needs sha256sum, shasum or openssl to check the download. Install one and try again."
  fi
}

main() {
  set -eu
  releases=https://github.com/Maderaojen/tessera-janus/releases

  case $(uname -s) in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    MINGW* | MSYS* | CYGWIN*)
      stop "on Windows, run this in PowerShell: irm $releases/latest/download/install.ps1 | iex" ;;
    *) stop "there is no Janus for $(uname -s), only for Linux, macOS and Windows." ;;
  esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) stop "there is no Janus for $(uname -m) processors, only for amd64 (x86_64) and arm64." ;;
  esac
  # A terminal that runs under Rosetta says x86_64 on an Apple processor.
  if [ "$os" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
    arch=arm64
  fi

  version=${JANUS_VERSION:-latest}
  version=${version#v}
  base=${JANUS_BASE_URL:-$releases}
  if [ "$version" = latest ]; then
    from=$base/latest/download
  else
    from=$base/download/v$version
  fi
  has curl || stop "it needs curl. Install curl and try again."
  [ -n "${HOME:-}" ] || stop "HOME is not set."
  bin=${JANUS_BIN_DIR:-$HOME/.local/bin}
  case $bin in
    /*) ;;
    *) bin=$PWD/$bin ;;
  esac
  file=janus-$os-$arch

  tmp=$(mktemp -d "${TMPDIR:-/tmp}/janus-install.XXXXXX") || stop "it cannot make a temporary folder."
  trap 'rm -rf "${tmp:?}"' EXIT
  trap 'exit 1' HUP INT TERM

  say "Downloading Janus ($version, $os $arch)..."
  for name in SHA256SUMS "$file"; do
    curl -fsSL --retry 2 -o "$tmp/$name" "$from/$name" || stop "$from/$name could not be downloaded."
  done
  mv "$tmp/$file" "$tmp/janus"
  want=$(awk -v file="$file" '$2 == file || $2 == "*" file { print $1; exit }' "$tmp/SHA256SUMS")
  got=$(checksum "$tmp/janus") || exit 1
  got=${got%% *}
  [ -n "$want" ] || stop "SHA256SUMS does not list $file, so the download cannot be checked."
  [ "$want" = "$got" ] || stop "the checksum of the download is wrong. Nothing was changed; try again later."

  chmod 755 "$tmp/janus"
  JANUS_LANG=en "$tmp/janus" --version >/dev/null 2>&1 ||
    stop "the program does not start from $tmp. If programs may not run there, set TMPDIR to another folder."
  # It puts itself in place, and refuses to replace what is not its own.
  JANUS_LANG=en JANUS_BIN_DIR=$bin "$tmp/janus" install </dev/null || exit 1

  case ":$PATH:" in
    *":$bin:"*)
      found=$(command -v janus || true)
      if [ -n "$found" ] && [ "$found" != "$bin/janus" ]; then
        say "" "Your shell finds another janus first: $found"
      fi
      ;;
    *)
      startup="the startup file of your shell"
      case "$os ${SHELL:-}" in
        *" "*/zsh) startup="~/.zshrc" ;;
        "linux "*/bash) startup="~/.bashrc" ;;
        "darwin "*/bash) startup="~/.bash_profile" ;;
      esac
      case ${SHELL:-} in
        */fish) say "" "$bin is not on your PATH. Run this once:" "  fish_add_path \"$bin\"" ;;
        *)
          say "" "$bin is not on your PATH. Add this line to $startup and open a new terminal:" \
            "  export PATH=\"$bin:\$PATH\""
          ;;
      esac
      ;;
  esac
  say "" "Next: janus add      make a profile for another account" "      janus --help   everything else"
}

# The whole script has to be here before anything runs.
main "$@"
