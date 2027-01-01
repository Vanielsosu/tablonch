#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-1.1.0}"
ARCH="${2:-amd64}"
PKG_DIR="build/tablonch_${VERSION}_${ARCH}"

rm -rf "$PKG_DIR"
mkdir -p "$PKG_DIR/DEBIAN" "$PKG_DIR/usr/bin" "$PKG_DIR/usr/share/doc/tablonch"

go build -tags novulkan -trimpath \
  -ldflags "-s -w -X main.version=v${VERSION}" \
  -o "$PKG_DIR/usr/bin/tablonch" .

sed -e "s/^Version:.*/Version: ${VERSION}/" \
    -e "s/^Architecture:.*/Architecture: ${ARCH}/" \
    packaging/debian/control > "$PKG_DIR/DEBIAN/control"

install -m 644 LICENSE "$PKG_DIR/usr/share/doc/tablonch/copyright"
install -m 644 README.md "$PKG_DIR/usr/share/doc/tablonch/README.md"
install -m 644 docs/configuration.md "$PKG_DIR/usr/share/doc/tablonch/configuration.md"

dpkg-deb --build --root-owner-group "$PKG_DIR"
echo "Built ${PKG_DIR}.deb"
