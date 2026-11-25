#!/bin/sh
# Timing runs for docs/research/electrobun-ui-panel.md, on the dev build from build.sh.
#
#   ./measure.sh launch N        N launches per variant, alternating webview / ui; each
#                                launch opens the panel once 2 s after start ("first"),
#                                then reopens it 3 times, 2 s after each close ("reopen")
#                                -> results/runs/<UTC timestamp>-launch/launch.jsonl
#   ./measure.sh idle N GAP      one launch per variant, both running at once, offset by
#                                GAP/2: N opens GAP seconds apart, the panel closed (and
#                                its WebKit processes gone) in between
#                                -> results/runs/<UTC timestamp>-idle/idle.jsonl
#
# Each invocation gets a fresh run directory holding its records and env-<mode>.txt; the
# committed results/launch.jsonl and results/idle.jsonl (the T-2 dataset) are never written.
# A user-supplied EBUI_OUT is kept: records append to that file instead, on purpose (the
# environment description still goes to the run directory).
#
# One JSON line per open (fields: main.go openRecord). summarize/ turns them into tables.
set -eu
cd "$(dirname "$0")"
app="$PWD/build/dev-macos-arm64/EBUI Panel Probe-dev.app/Contents/MacOS/launcher"

# run_dir MODE: a fresh, absolute results/runs/<UTC timestamp>-<mode>/ (the launcher gets
# it as EBUI_OUT, and its cwd is its own); a counter keeps two runs started in the same
# second apart.
run_dir() {
  mode=$1
  stamp=$(date -u +%Y%m%dT%H%M%SZ)
  dir="$PWD/results/runs/$stamp-$mode"
  n=2
  while [ -e "$dir" ]; do
    dir="$PWD/results/runs/$stamp-$mode-$n"
    n=$((n + 1))
  done
  mkdir -p "$dir"
  echo "$dir"
}

env_info() {
  {
    echo "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "machine: $(sysctl -n hw.model) $(sysctl -n machdep.cpu.brand_string), $(( $(sysctl -n hw.memsize) / 1073741824 )) GB, $(sysctl -n hw.ncpu) cores"
    echo "macOS: $(sw_vers -productVersion) ($(sw_vers -buildVersion))"
    echo "appearance: $(defaults read -g AppleInterfaceStyle 2>/dev/null || echo Light)"
  } > "$1/env-$2.txt"
}

case "${1:-}" in
launch)
  n=${2:?N}
  dir=$(run_dir launch)
  env_info "$dir" launch
  out=${EBUI_OUT:-"$dir/launch.jsonl"}
  echo "run: $dir"
  echo "records: $out"
  for i in $(seq 1 "$n"); do
    for mode in webview ui; do
      echo "launch $i/$n $mode, load $(sysctl -n vm.loadavg)"
      EBUI_MODE=$mode EBUI_PLAN=launch EBUI_REOPEN=3 EBUI_OUT="$out" "$app" >/dev/null 2>&1
      sleep 2
    done
  done
  ;;
idle)
  n=${2:?N}
  gap=${3:?GAP seconds}
  dir=$(run_dir idle)
  env_info "$dir" idle
  out=${EBUI_OUT:-"$dir/idle.jsonl"}
  echo "run: $dir"
  echo "records: $out"
  EBUI_MODE=webview EBUI_PLAN=idle EBUI_COUNT=$n EBUI_GAP=$gap EBUI_OUT="$out" "$app" >/dev/null 2>&1 &
  web=$!
  sleep $(( gap / 2 ))
  EBUI_MODE=ui EBUI_PLAN=idle EBUI_COUNT=$n EBUI_GAP=$gap EBUI_OUT="$out" "$app" >/dev/null 2>&1 &
  ui=$!
  wait $web $ui
  ;;
*)
  sed -n '2,18p' "$0"
  exit 2
  ;;
esac
