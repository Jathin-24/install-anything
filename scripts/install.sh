#!/bin/sh
# Install ia on Linux, macOS or WSL:
#   curl -fsSL https://raw.githubusercontent.com/Jathin-24/install-anything/main/scripts/install.sh | sh
#
# Options (environment variables):
#   IA_VERSION   release tag to install (default: latest)
#   IA_BIN_DIR   where to put the binary (default: ~/.local/bin)
#   IA_REPO      GitHub owner/name (default: Jathin-24/install-anything)
#   IA_BASE_URL  override the download location (used by tests)
set -eu

REPO="${IA_REPO:-Jathin-24/install-anything}"
VERSION="${IA_VERSION:-latest}"
BIN_DIR="${IA_BIN_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$*"; }
die() { printf 'install.sh: %s\n' "$*" >&2; exit 1; }

case "$(uname -s)" in
  Linux)  OS=linux ;;
  Darwin) OS=darwin ;;
  *) die "unsupported OS '$(uname -s)'. On Windows use install.ps1 (PowerShell) or run this inside WSL." ;;
esac
case "$(uname -m)" in
  x86_64|amd64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "unsupported CPU '$(uname -m)'" ;;
esac

if [ -n "${IA_BASE_URL:-}" ]; then
  BASE="$IA_BASE_URL"
elif [ "$VERSION" = latest ]; then
  BASE="https://github.com/$REPO/releases/latest/download"
else
  BASE="https://github.com/$REPO/releases/download/$VERSION"
fi

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -qO "$2" "$1"; }
else
  die "need curl or wget"
fi

if command -v sha256sum >/dev/null 2>&1; then
  hash_of() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
  hash_of() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  die "need sha256sum or shasum to verify the download"
fi

ASSET="ia_${OS}_${ARCH}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

say "Downloading $ASSET ($VERSION) ..."
fetch "$BASE/$ASSET" "$TMP/$ASSET" || die "download failed: $BASE/$ASSET"
fetch "$BASE/checksums.txt" "$TMP/checksums.txt" || die "download failed: $BASE/checksums.txt"

EXPECTED="$(awk -v f="$ASSET" '$2==f || $2=="*"f {print $1}' "$TMP/checksums.txt" | head -n1)"
[ -n "$EXPECTED" ] || die "no checksum listed for $ASSET; refusing to install"
ACTUAL="$(hash_of "$TMP/$ASSET")"
[ "$EXPECTED" = "$ACTUAL" ] || die "checksum mismatch (expected $EXPECTED, got $ACTUAL); nothing was installed"

mkdir -p "$BIN_DIR"
chmod +x "$TMP/$ASSET"
mv "$TMP/$ASSET" "$BIN_DIR/ia"
say "Installed: $BIN_DIR/ia"

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) say ""
     say "NOTE: $BIN_DIR is not on your PATH yet."
     say "Use ia in this shell now:"
     say "  export PATH=\"$BIN_DIR:\$PATH\""
     say "Keep it for new shells: add that same line to ~/.bashrc or ~/.zshrc,"
     say "or run:  ia doctor --fix-path" ;;
esac
say ""
"$BIN_DIR/ia" version
if [ "$OS" = darwin ]; then
  say "Note (macOS): if macOS says ia is blocked, open System Settings > Privacy & Security and allow ia, then run it again. ia never removes that warning for you."
fi
say "Try:  ia search   |   ia install git   |   ia upgrade --self"
