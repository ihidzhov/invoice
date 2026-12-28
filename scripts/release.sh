#!/bin/sh
# Builds the downloads and their checksums in dist/. Needs a Mac.
# Usage: scripts/release.sh 0.2.0
#   Mac:     a ZIP file with FastInvoice.app for Apple silicon and Intel
#   Windows: one program file without a console window
#   Linux:   an archive with the program
set -eu
cd "$(dirname "$0")/.."
version=${1:?enter a version such as 0.2.0}
case $version in *[!0-9A-Za-z.-]*) echo "invalid version: $version" >&2; exit 1;; esac
[ "$(uname)" = Darwin ] || { echo "the Mac app can only be built on a Mac" >&2; exit 1; }
rm -rf dist
mkdir -p dist/work
trap 'rm -rf dist/work cmd/fastinvoice/*.syso' EXIT
flags="-s -w -X github.com/ihidzhov/invoice/internal/config.Version=$version"
export CGO_ENABLED=0

build() { # system machine output extra-flags
  GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "$flags ${4:-}" -o "$3" ./cmd/fastinvoice
}

# Windows: icon and version details, no console window
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --out cmd/fastinvoice/rsrc --icon packaging/icon.png \
  --manifest gui --product-name FastInvoice --file-description FastInvoice --original-filename FastInvoice.exe \
  --product-version "$version" --file-version "$version"
build windows amd64 "dist/fastinvoice-$version-windows-amd64.exe" "-H=windowsgui -X main.windowed=1"

# Mac: one app for both processors
app=dist/work/FastInvoice.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
build darwin arm64 dist/work/arm64
build darwin amd64 dist/work/amd64
lipo -create dist/work/arm64 dist/work/amd64 -output "$app/Contents/MacOS/fastinvoice"
sed "s/VERSION/$version/" packaging/Info.plist > "$app/Contents/Info.plist"
cp packaging/FastInvoice.icns LICENSE web/static/vendor/LICENSE-third-party "$app/Contents/Resources/"
codesign --force --sign - --identifier com.fastinvoicepdf.fastinvoice "$app"
codesign --verify --strict "$app"
ditto -c -k --keepParent "$app" "dist/fastinvoice-$version-mac.zip"

for machine in amd64 arm64; do
  name=fastinvoice-$version-linux-$machine
  mkdir "dist/work/$name"
  build linux $machine "dist/work/$name/fastinvoice"
  cp LICENSE web/static/vendor/LICENSE-third-party "dist/work/$name/"
  tar -C dist/work -czf "dist/$name.tar.gz" "$name"
done
(cd dist && shasum -a 256 fastinvoice-* > SHA256SUMS && cat SHA256SUMS)
