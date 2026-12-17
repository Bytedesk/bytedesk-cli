#!/bin/sh
# Install bytedesk-cli from GitHub Releases.
#   VERSION=v0.1.0 ./install.sh
#   ./install.sh            # latest release
#   BINDIR=/usr/local/bin ./install.sh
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

if [ "$VERSION" = "latest" ]; then
  VERSION=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -1)
  [ -n "$VERSION" ] || { echo "could not determine latest version" >&2; exit 1; }
fi
VERSION=${VERSION#v}

asset="bytedesk_${VERSION}_${os}_${arch}.tar.gz"
url="https://github.com/$REPO/releases/download/v${VERSION}/${asset}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "downloading $url"
curl -fsSL "$url" -o "$tmp/$asset"
curl -fsSL "${url%.tar.gz}.tar.gz" -o /dev/null 2>/dev/null || true
tar -xzf "$tmp/$asset" -C "$tmp"

if [ -f "$tmp/checksums.txt" ]; then
  (cd "$tmp" && grep " $asset\$" checksums.txt | sha256sum -c - >/dev/null 2>&1) \
    || { echo "checksum verification failed" >&2; exit 1; }
fi

mkdir -p "$BINDIR"
install -m 0755 "$tmp/bytedesk" "$BINDIR/bytedesk"
echo "installed $BINDIR/bytedesk ($VERSION)"
