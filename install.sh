#!/bin/sh
# Install the witt CLI. Run again to update.
#
#   curl -fsSL https://raw.githubusercontent.com/pavel-fokin/witt/main/install.sh | sh
#
# WITT_BIN_DIR  where to put witt (default ~/.local/bin)
# WITT_SOURCE   where to take it from: a URL or a local folder with the files
#               of a release (default the latest release)
set -eu

WITT_SOURCE="${WITT_SOURCE:-https://github.com/pavel-fokin/witt/releases/latest/download}"
WITT_BIN_DIR="${WITT_BIN_DIR:-$HOME/.local/bin}"

die() { echo "witt install: $*" >&2; exit 1; }

# fetch <file name> <where to put it>
fetch() {
  case "$WITT_SOURCE" in
    http://* | https://*)
      curl -fsSL "$WITT_SOURCE/$1" -o "$2" || die "can't download $WITT_SOURCE/$1"
      ;;
    *)
      cp "$WITT_SOURCE/$1" "$2" || die "can't read $WITT_SOURCE/$1"
      ;;
  esac
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum <"$1"
  else
    shasum -a 256 <"$1"
  fi | cut -d ' ' -f 1
}

command -v git >/dev/null 2>&1 || die "git is required"
command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 ||
  die "sha256sum or shasum is required"
case "$WITT_SOURCE" in
  http://* | https://*) command -v curl >/dev/null 2>&1 || die "curl is required" ;;
esac

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) die "no witt for $(uname -s), only for macOS and Linux" ;;
esac
case "$(uname -m)" in
  arm64 | aarch64) arch=arm64 ;;
  x86_64 | amd64) arch=amd64 ;;
  *) die "no witt for $(uname -m), only for arm64 and x86_64" ;;
esac
name="witt-$os-$arch"

mkdir -p "$WITT_BIN_DIR"
tmp=$(mktemp -d "$WITT_BIN_DIR/.witt.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

fetch "$name" "$tmp/witt"
fetch checksums.txt "$tmp/checksums.txt"
want=$(awk -v name="$name" '$2 == name { print $1 }' "$tmp/checksums.txt")
[ -n "$want" ] || die "no checksum for $name"
[ "$(sha256 "$tmp/witt")" = "$want" ] || die "$name does not match its checksum"

chmod 755 "$tmp/witt"
mv -f "$tmp/witt" "$WITT_BIN_DIR/witt"
echo "witt installed to $WITT_BIN_DIR/witt"

case ":$PATH:" in
  *":$WITT_BIN_DIR:"*) ;;
  *)
    echo "$WITT_BIN_DIR is not on PATH. Add this to your shell profile:"
    echo "  export PATH=\"$WITT_BIN_DIR:\$PATH\""
    ;;
esac
