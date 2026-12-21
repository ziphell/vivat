#!/bin/sh
# vivat installer — fetches the latest vivat CLI build from vivat's own
# distribution manifest and installs it to ~/.local/bin (override: VIVAT_INSTALL_DIR).
#
#   curl -fsSL https://vivat-ai.com/install.sh | sh
#
# Environment:
#   VIVAT_CHANNEL      stable | next            (default: stable, falls back to next while unpublished)
#   VIVAT_BASE_URL     distribution base URL    (default: https://dl.vivat-ai.com)
#   VIVAT_INSTALL_DIR  install directory        (default: ~/.local/bin)
set -eu

requested_channel="${VIVAT_CHANNEL:-}"
channel="${requested_channel:-stable}"
base_url="${VIVAT_BASE_URL:-https://dl.vivat-ai.com}"
install_dir="${VIVAT_INSTALL_DIR:-$HOME/.local/bin}"

say() { echo "vivat install: $*"; }
fail() { echo "vivat install: $*" >&2; exit 1; }

os=$(uname -s 2>/dev/null | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux|darwin) ;;
  mingw*|msys*|cygwin*|windows*) os=windows ;;
  *) fail "unsupported operating system: $os" ;;
esac
case "$(uname -m 2>/dev/null)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported architecture: $(uname -m)" ;;
esac

key="$os/$arch"

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL "$1" -o "$2"; }
  fetch_stdout() { curl -fsSL "$1"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -qO "$2" "$1"; }
  fetch_stdout() { wget -qO- "$1"; }
else
  fail "curl or wget is required"
fi

tmpdir=$(mktemp -d 2>/dev/null || mktemp -d -t vivat)
trap 'rm -rf "$tmpdir"' EXIT

manifest="$tmpdir/manifest.json"
if ! fetch "$base_url/update/$channel.json" "$manifest" 2>/dev/null; then
  if [ -z "$requested_channel" ]; then
    say "stable channel is not published yet — using the next channel"
    channel=next
    fetch "$base_url/update/$channel.json" "$manifest" || fail "could not fetch $base_url/update/$channel.json"
  else
    fail "could not fetch $base_url/update/$channel.json"
  fi
fi

# Flatten the JSON and read this platform's asset block with sed (no jq needed).
flat=$(tr -d '\r\n\t ' < "$manifest")
version=$(printf '%s' "$flat" | sed -n 's|.*"version":"\([^"]*\)".*|\1|p')
url=$(printf '%s' "$flat" | sed -n 's|.*"'"$key"'":{[^{}]*"url":"\([^"]*\)".*|\1|p')
sha=$(printf '%s' "$flat" | sed -n 's|.*"'"$key"'":{[^{}]*"sha256":"\([^"]*\)".*|\1|p')
[ -n "$url" ] || fail "no build for $key in the $channel manifest"
[ -n "$sha" ] || fail "the $channel manifest has no sha256 for $key"

bin=vivat
[ "$os" = "windows" ] && bin=vivat.exe
out="$tmpdir/$bin"
say "downloading vivat $version ($key)"
fetch "$url" "$out" || fail "could not download $url"

if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$out" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$out" | awk '{print $1}')
else
  actual=""
  say "warning: no sha256sum/shasum found — skipping checksum verification"
fi
if [ -n "$actual" ]; then
  [ "$actual" = "$sha" ] || fail "checksum mismatch for $key (expected $sha, got $actual)"
fi

mkdir -p "$install_dir"
target="$install_dir/$bin"
cp "$out" "$target.new.$$"
chmod 755 "$target.new.$$"
mv -f "$target.new.$$" "$target"
say "installed vivat $version → $target"

case ":$PATH:" in
  *":$install_dir:"*) ;;
  *) say "add it to your PATH:  export PATH=\"$install_dir:\$PATH\"" ;;
esac
say "run: vivat version"
