#!/bin/sh
# Install the witt CLI. Run again to update.
#
#   curl -fsSL https://raw.githubusercontent.com/pavel-fokin/witt/main/install.sh | sh
#
# WITT_BIN_DIR  where to put witt (default ~/.local/bin)
# WITT_SOURCE   where to take it from: a URL or a local copy of the repo
set -eu

WITT_SOURCE="${WITT_SOURCE:-https://raw.githubusercontent.com/pavel-fokin/witt/main}"
WITT_BIN_DIR="${WITT_BIN_DIR:-$HOME/.local/bin}"

die() { echo "witt install: $*" >&2; exit 1; }

command -v bash >/dev/null 2>&1 || die "bash is required"
command -v git >/dev/null 2>&1 || die "git is required"

mkdir -p "$WITT_BIN_DIR"
tmp=$(mktemp "$WITT_BIN_DIR/.witt.XXXXXX")
trap 'rm -f "$tmp"' EXIT

case "$WITT_SOURCE" in
  http://* | https://*)
    command -v curl >/dev/null 2>&1 || die "curl is required"
    curl -fsSL "$WITT_SOURCE/bin/witt" -o "$tmp" ||
      die "can't download $WITT_SOURCE/bin/witt"
    ;;
  *)
    cp "$WITT_SOURCE/bin/witt" "$tmp" 2>/dev/null ||
      die "can't read $WITT_SOURCE/bin/witt"
    ;;
esac

# Refuse anything that isn't the script, such as an error page.
[ "$(head -n 1 "$tmp")" = "#!/usr/bin/env bash" ] ||
  die "$WITT_SOURCE/bin/witt is not the witt script"

chmod 755 "$tmp"
mv -f "$tmp" "$WITT_BIN_DIR/witt"
echo "witt installed to $WITT_BIN_DIR/witt"

case ":$PATH:" in
  *":$WITT_BIN_DIR:"*) ;;
  *)
    echo "$WITT_BIN_DIR is not on PATH. Add this to your shell profile:"
    echo "  export PATH=\"$WITT_BIN_DIR:\$PATH\""
    ;;
esac
