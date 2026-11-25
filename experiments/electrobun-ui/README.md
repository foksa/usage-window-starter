# Electrobun UI panel probe

The prototype behind [docs/research/electrobun-ui-panel.md](../../docs/research/electrobun-ui-panel.md). It is not
part of the app: it has its own Go module (`go.mod`), its own `electrobun.config.ts` and `hutch.config.ts`, and the
root `tsconfig.json` and `go test ./...` don't include it.

It is one Electrobun 2.0.7 app with a **Go** main process, like the app, that opens the Usage Window Starter panel in
one of two ways:

- `EBUI_MODE=webview`: the shipping way (`src/go/panel.go`), a transparent, frameless window with a WKWebView that
  loads the real `src/panel/index.html`, `index.css`, logos and `index.ts`. The host serves fixed sample state over
  the same RPC, and `panel-probe.ts` reports when the rendered state was painted.
- `EBUI_MODE=ui`: the same window with a full-size WGPU view and an Electrobun UI document in it, holding the real
  `index.css` and the panel body as `index.ts` renders it for the sample state (`panel-rendered.html`). Go drives
  `libElectrobunUI` through its C ABI with cgo (`ebui.go`): the 2.0.7 Go SDK has no binding.

Both are 340 × 320 px and closed on hide (the app's default, without KeepPanelLoaded).

## Files
- `main.go`: tray, plans (manual / launch / idle / shot), the JSON record per open, memory sampling
- `webview.go`, `ui.go`: the two panels; `ebui.go`: the libElectrobunUI binding; `mem.go`: resident sizes
- `panel-probe.ts`: the webview's entry: the real `src/panel/index.ts` plus the paint probe
- `panel-rendered.html`: the panel body for the sample state, dumped by the webview variant
  (`EBUI_MODE=webview EBUI_PLAN=launch EBUI_REOPEN=0 EBUI_DUMP=$PWD/panel-rendered.html <launcher>`, then rebuild)
- `build.sh`: builds, writes `results/bundle-sizes.txt`; `measure.sh`: timing runs, one directory per run
  under `results/runs/`; `summarize/`: tables
- `screenshots.sh`, `snapshot-webkit.swift`: the fidelity screenshots in `screenshots/`
- `results/`: `launch.jsonl`, `idle.jsonl` and `env-*.txt` are the committed T-2 dataset the doc's tables come
  from; reruns write `results/runs/<UTC timestamp>-<mode>/` instead

## Run
```sh
hutch electrobun sync          # once: .hutch/devkit, which go.mod's replace points at
./build.sh                     # dev build + bundle sizes
./measure.sh launch 25         # first open after launch, and reopens
caffeinate -d ./measure.sh idle 21 180   # opens 3 min apart; the display must stay on (no rAF/frames when it is off)
~/.hutch/toolchains/go/1.26.10/macos-arm64/bin/go run ./summarize \
  results/runs/20261125T162300Z-launch/launch.jsonl \
  results/runs/20261125T162900Z-idle/idle.jsonl
./screenshots.sh
```

Each `measure.sh` invocation writes its own `results/runs/<UTC timestamp>-<mode>/` with `<mode>.jsonl` (both
variants of that invocation append to the one file) and `env-<mode>.txt`; a second run in the same second gets a
`-2` suffix. Summarize that directory's JSONL, as above: records from different runs never mix. The committed
`results/launch.jsonl`, `results/idle.jsonl` and `results/env-*.txt` are the T-2 dataset and are not written by
reruns. Set `EBUI_OUT=/path/to/file.jsonl` to append the records to that file instead (on purpose, e.g. to add to a
chosen dataset); the environment description still goes to the new run directory.

The launcher is `build/dev-macos-arm64/EBUI Panel Probe-dev.app/Contents/MacOS/launcher`; without `EBUI_PLAN` the
tray icon (titled with the mode) toggles the panel and each open is logged to stderr.
