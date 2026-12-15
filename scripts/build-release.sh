#!/bin/sh
# Build release archives for every supported platform into dist/.
# Usage: scripts/build-release.sh v1.2.3
set -eu
VERSION="${1:-dev}"
cd "$(dirname "$0")/.."
rm -rf dist && mkdir -p dist
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  name="lss_${os}_${arch}"
  work="dist/$name"; mkdir -p "$work"
  exe="lss"; [ "$os" = windows ] && exe="lss.exe"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X github.com/letswritetw/lets-skill-sync/internal/app.Version=$VERSION" \
    -o "$work/$exe" ./cmd/lss
  cp README.md "$work/"
  if [ "$os" = windows ]; then
    (cd "$work" && zip -q "../$name.zip" "$exe" README.md)
  else
    tar -C "$work" -czf "dist/$name.tar.gz" "$exe" README.md
  fi
  rm -rf "$work"
done
# Double-click installers. The macOS one is zipped so it keeps its executable bit.
cp packaging/windows/install-lss-windows.cmd dist/
(cd packaging/macos && zip -q -X ../../dist/install-lss-macos.zip install-lss-macos.command)
(cd dist && sha256sum lss_* install-lss-* > checksums.txt)
ls -l dist
