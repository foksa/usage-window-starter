#!/bin/sh
# Timing runs for docs/research/electrobun-ui-panel.md, on the dev build from build.sh.
#
#   ./measure.sh launch N        N launches per variant, alternating webview / ui; each
#                                launch opens the panel once 2 s after start ("first"),
#                                then reopens it 3 times, 2 s after each close ("reopen")
#                                -> results/launch.jsonl
#   ./measure.sh idle N GAP      one launch per variant, both running at once, offset by
#                                GAP/2: N opens GAP seconds apart, the panel closed (and
#                                its WebKit processes gone) in between -> results/idle.jsonl
#
# One JSON line per open (fields: main.go openRecord). summarize/ turns them into tables.
set -eu
cd "$(dirname "$0")"
app="$PWD/build/dev-macos-arm64/EBUI Panel Probe-dev.app/Contents/MacOS/launcher"
mkdir -p results

env_info() {
  {
    echo "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "machine: $(sysctl -n hw.model) $(sysctl -n machdep.cpu.brand_string), $(( $(sysctl -n hw.memsize) / 1073741824 )) GB, $(sysctl -n hw.ncpu) cores"
    echo "macOS: $(sw_vers -productVersion) ($(sw_vers -buildVersion))"
    echo "appearance: $(defaults read -g AppleInterfaceStyle 2>/dev/null || echo Light)"
  } > "results/env-$1.txt"
}

case "${1:-}" in
launch)
  n=${2:?N}
  env_info launch
  for i in $(seq 1 "$n"); do
    for mode in webview ui; do
      echo "launch $i/$n $mode, load $(sysctl -n vm.loadavg)"
      EBUI_MODE=$mode EBUI_PLAN=launch EBUI_REOPEN=3 EBUI_OUT="$PWD/results/launch.jsonl" "$app" >/dev/null 2>&1
      sleep 2
    done
  done
  ;;
idle)
  n=${2:?N}
  gap=${3:?GAP seconds}
  env_info idle
  EBUI_MODE=webview EBUI_PLAN=idle EBUI_COUNT=$n EBUI_GAP=$gap EBUI_OUT="$PWD/results/idle.jsonl" "$app" >/dev/null 2>&1 &
  web=$!
  sleep $(( gap / 2 ))
  EBUI_MODE=ui EBUI_PLAN=idle EBUI_COUNT=$n EBUI_GAP=$gap EBUI_OUT="$PWD/results/idle.jsonl" "$app" >/dev/null 2>&1 &
  ui=$!
  wait $web $ui
  ;;
*)
  sed -n '2,15p' "$0"
  exit 2
  ;;
esac
