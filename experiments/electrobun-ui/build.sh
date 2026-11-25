#!/bin/sh
# Builds the prototype and records bundle sizes in results/bundle-sizes.txt:
#   dev build with Dawn + libElectrobunUI (bundleWGPU), used by measure.sh and screenshots.sh;
#   stable builds with and without bundleWGPU (EBUI_WGPU=0), the download size of each.
# Run `hutch electrobun sync` here once first (creates .hutch/devkit for go.mod's replace).
set -eu
cd "$(dirname "$0")"
hutch=${HUTCH:-"$HOME/.hutch/bin/hutch"}
mkdir -p results
out=results/bundle-sizes.txt
: > "$out"
size() { du -sk "$1" | cut -f1; }

for wgpu in 1 0; do
  name="EBUI Panel Probe"; [ $wgpu = 0 ] && name="EBUI Panel Probe NoWGPU"
  EBUI_WGPU=$wgpu "$hutch" electrobun build --env=stable >/dev/null
  tarball=$(ls artifacts/stable-macos-arm64-*.app.tar.zst | grep -F "$(echo "$name" | tr -d ' ')." )
  EBUI_WGPU=$wgpu "$hutch" electrobun build >/dev/null
  app="build/dev-macos-arm64/$name-dev.app"
  {
    echo "bundleWGPU=$wgpu"
    echo "  installed .app (unpacked, dev build): $(size "$app") KiB"
    echo "  stable download (.app.tar.zst):       $(( $(stat -f %z "$tarball") / 1024 )) KiB"
    echo "  Contents/MacOS:"
    ls -l "$app/Contents/MacOS" | awk 'NR>1 {printf "    %-26s %8d KiB\n", $9, $5/1024}'
  } >> "$out"
done
# leave the measured build (with Dawn) in place
EBUI_WGPU=1 "$hutch" electrobun build >/dev/null
cat "$out"
