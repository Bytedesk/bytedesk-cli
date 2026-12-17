#!/bin/sh
# Install bytedesk-cli from GitHub Releases.
#   VERSION=v0.1.0 ./install.sh
#   ./install.sh                       # latest release
#   BINDIR=$HOME/.local/bin ./install.sh
set -eu

REPO="Bytedesk/bytedesk-cli"
BINDIR="${BINDIR:-/usr/local/bin}"
VERSION="${VERSION:-latest}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "unsupported arch: $arch" >&2; exit 1 ;;
esac
case "$os" in
  linux|darwin) ;;
  *) echo "unsupported os: $os (use the Windows zip from Releases)" >&2; exit 1 ;;
esac

# --connect-timeout 10 --max-time 180: a stalled CDN fails fast instead of
# hanging forever. honour http_proxy/https_proxy if the user set them.
CURL="curl -fsSL --connect-timeout 10 --max-time 180"

if [ "$VERSION" = "latest" ]; then
  VERSION=$($CURL "https://api.github.com/repos/$REPO/releases/latest" \
    | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -1)
  [ -n "$VERSION" ] || { echo "could not determine latest release" >&2; exit 1; }
fi
VERSION=${VERSION#v}

base="https://github.com/$REPO/releases/download/v${VERSION}"
asset="bytedesk_${VERSION}_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "downloading $base/$asset"
$CURL "$base/$asset" -o "$tmp/$asset"

# checksums.txt is a separate release asset, not inside the archive. Verify
# it always; a missing or mismatching checksum is a hard failure.
$CURL "$base/checksums.txt" -o "$tmp/checksums.txt" \
  || { echo "checksums.txt not found for v$VERSION; refusing to install unverified binary" >&2; exit 1; }
expected=$(grep " $asset\$" "$tmp/checksums.txt" | awk '{print $1}')
[ -n "$expected" ] || { echo "no checksum entry for $asset" >&2; exit 1; }
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$asset" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
else
  echo "no sha256 tool found (sha256sum or shasum); refusing to install unverified binary" >&2; exit 1
fi
[ "$actual" = "$expected" ] || { echo "checksum mismatch: expected $expected got $actual" >&2; exit 1; }

tar -xzf "$tmp/$asset" -C "$tmp"
[ -f "$tmp/bytedesk" ] || [ -f "$tmp/bytedesk.exe" ] || { echo "binary missing in archive" >&2; exit 1; }
mkdir -p "$BINDIR"
install -m 0755 "$tmp/bytedesk" "$BINDIR/bytedesk" 2>/dev/null || install -m 0755 "$tmp/bytedesk.exe" "$BINDIR/bytedesk"
echo "installed $BINDIR/bytedesk ($VERSION, checksum verified)"
