#!/bin/sh
# Builds the release archives and their checksums in dist/.
# Usage: scripts/release.sh 0.2.0
set -eu
cd "$(dirname "$0")/.."
version=${1:?enter a version such as 0.2.0}
case $version in *[!0-9A-Za-z.-]*) echo "invalid version: $version" >&2; exit 1;; esac
rm -rf dist
mkdir dist
for target in windows/amd64 darwin/arm64 darwin/amd64 linux/amd64 linux/arm64; do
  system=${target%/*} machine=${target#*/}
  name=fastinvoice-$version-$system-$machine
  program=fastinvoice
  [ "$system" != windows ] || program=fastinvoice.exe
  mkdir "dist/$name"
  CGO_ENABLED=0 GOOS=$system GOARCH=$machine go build -trimpath \
    -ldflags "-s -w -X github.com/ihidzhov/invoice/internal/config.Version=$version" -o "dist/$name/$program" ./cmd/fastinvoice
  cp LICENSE README.md docs/INSTALLATION.md web/static/vendor/LICENSE-third-party "dist/$name/"
  if [ "$system" = windows ]; then
    (cd dist && zip -qr "$name.zip" "$name")
  else
    tar -C dist -czf "dist/$name.tar.gz" "$name"
  fi
  rm -r "dist/$name"
done
cd dist
if command -v sha256sum >/dev/null; then sha256sum fastinvoice-*; else shasum -a 256 fastinvoice-*; fi > SHA256SUMS
cat SHA256SUMS
