#!/bin/sh
# Fidelity screenshots, light and dark, into screenshots/:
#   ui-*.png       the Electrobun UI variant, read back from its own frames (EBUI_PLAN=shot)
#   webview-*.png  WebKit rendering the same body and CSS (snapshot-webkit.swift)
# Needs a dev build (build.sh). Screen capture of the real windows needs the Screen
# Recording permission, which the agent's terminal does not have.
set -eu
cd "$(dirname "$0")"
app="$PWD/build/dev-macos-arm64/EBUI Panel Probe-dev.app/Contents/MacOS/launcher"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p screenshots

for scheme in light dark; do
  dark=0; [ "$scheme" = dark ] && dark=1
  EBUI_MODE=ui EBUI_PLAN=shot EBUI_DARK=$dark EBUI_SHOT="$PWD/screenshots/ui-$scheme.png" "$app" >/dev/null 2>&1
done

cp ../../src/panel/index.css "$tmp/"
cp -R ../../src/panel/logos "$tmp/"
{
  printf '<!doctype html><html lang="en"><head><meta charset="utf-8"><link rel="stylesheet" href="index.css"></head><body>'
  cat panel-rendered.html
  printf '</body></html>\n'
} > "$tmp/shot.html"
swiftc -O snapshot-webkit.swift -o "$tmp/snapshot-webkit"
for scheme in light dark; do
  "$tmp/snapshot-webkit" "$tmp/shot.html" "$PWD/screenshots/webview-$scheme.png" "$scheme"
done
ls -l screenshots
