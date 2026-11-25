# Electrobun UI vs the WKWebView panel on first open

Task T-2. This is research only: the shipping app is unchanged. The prototype and measuring scripts are in
[experiments/electrobun-ui/](../../experiments/electrobun-ui/). Everything here is for Electrobun 2.0.7 on macOS arm64.

## The answer
- **Can our Go main process use it?** Yes, but only through the UI engine's C ABI. The prototype calls it from Go with
  cgo. Electrobun's Go SDK has no binding, and the docs support only Bun, Cottontail and Zig.
- **Is it faster on first open?** Yes, 2.5–10× by median, and it stays fast.

  | case (median / p90) | Electrobun UI | WKWebView |
  |---|---|---|
  | first open after launch (N = 25) | 148 / 280 ms | 384 / 1,228 ms (max 2.9 s) |
  | reopen after close, the app's default (N = 72–75) | 15 / 33 ms | 143 / 213 ms |
  | after 3 min idle (N = 11 / 8 painted) | 43 / 102 ms | 521 / 2,790 ms |

  Electrobun UI never took more than 340 ms. The webview took 2–3 s now and then, after launch and after idle: the
  "seconds" the comment in `showPanel` describes. In the idle runs, the display turned off part-way through, so
  fewer opens than planned have a paint time (section 3).
- **Recommendation:** don't adopt it now. Revisit when Electrobun supports the UI engine from Go and the CSS gaps
  the panel hits are closed (section 5).

## 1. Can our Go main process create an Electrobun UI window?

**Yes, but only through the UI engine's C ABI. The 2.0.7 Go SDK has no binding, and the docs don't support Go.** The
prototype does it with about 200 lines of cgo ([ebui.go](../../experiments/electrobun-ui/ebui.go)).

The evidence (paths are in the 2.0.7 devkit, `.hutch/devkit/` or `~/.hutch/releases/electrobun/2.0.7/macos-arm64/`):

- **The docs** ([Electrobun UI guide](https://docs.electrobun.dev/electrobun/guides/electrobun-ui/)) say "Electrobun
  UI works with the Bun and Cottontail main processes". There is also a Zig template and Zig API page. Go, Rust and
  Odin are not mentioned.
- **The engine is a C library.** `libElectrobunUI.dylib` is Zig code behind a C ABI. `zig-sdk/ui/capi.zig:1-2`
  says it is the "C ABI for the UI core, shared by every Electrobun language backend (TypeScript via FFI, Go, Rust,
  Odin, C, Zig)". The TypeScript `createUIWindow` (`api/sdks/main/ui/index.ts:345`) is only a wrapper: it creates a
  `GpuWindow` (a window plus a full-size WGPU view) and calls `ebui_create`, `ebui_attach_wgpu_view` and
  `ebui_add_stylesheet` through `bun:ffi` (`api/sdks/main/ui/ffi.ts`, `index.ts:90-110`). JSX goes in as
  `ebui_apply` command buffers.
- **The Go SDK has every piece except the binding.** `go-sdk/electrobun.go` has `CreateWindow` (:1137),
  `CreateWGPUView` (:1562) and `GetWGPUViewPointer` (:1615), plus Dawn loading (`LoadWgpuNative`, :546). It has no
  `ebui_*` symbol. Neither do the Rust and Odin SDKs. Only Zig drives the engine natively
  (`zig-sdk/ui/host/electrobun_app.zig`).
- **The library ships with any main process.** `bundleWGPU` copies `libwebgpu_dawn.dylib` and
  `libElectrobunUI.dylib` into `Contents/MacOS` (`api/shared/native-devkit-manifest.ts:204-210`). The prototype's Go
  build has both (`results/bundle-sizes.txt`).
- **Calling it from Go works.** `ebui_attach_wgpu_view` "Call[s] from any thread" and runs the attach on the main
  thread itself (`zig-sdk/ui/host/electrobun.zig:228-252`). It finds libNativeWrapper's symbols in the process
  (`:83-108`), and `electrobun.LoadCore()` has already loaded that library. The prototype `dlopen`s
  `libElectrobunUI.dylib` and makes the same calls as `createUIWindow`: `ebui_create`, `ebui_set_transparent`,
  `ebui_set_base_dir`, `ebui_add_stylesheet`, `ebui_append_html` (an HTML string for the body, `capi.zig:369`), and
  `ebui_attach_wgpu_view` with the view from `GetWGPUViewPointer`. A transparent window also needs
  `wgpuViewSetAlphaBlending`, a libNativeWrapper symbol the Go SDK doesn't wrap either. The panel renders, and the
  screenshots below are its own frames.

**What the real panel would take, by route:**

| route | what it takes | rough size | risk |
|---|---|---|---|
| **Go + cgo binding** (the prototype's route) | Grow `ebui.go` into a small package. Input: `ebui_listen` + `ebui_poll_events` + a thread-safe `ebui_set_wakeup` callback, and decoding the binary event records (`zig-sdk/ui/events.zig`), for the buttons, the switch and Esc. Rendering: port `src/panel/index.ts`'s `render` (160 lines) to Go, either building HTML and replacing the body on each state push, or using the engine's templates and scopes (`ebui_template_*`, `ebui_scope_set_*`). Fit the window to the content with `ebui_get_rect`. Follow the system appearance with `ebui_set_dark`: the guide says the engine "follows the dark option / ui.setDark(), not the system appearance automatically". Fix the CSS gaps in section 4. | ~500–800 lines of Go replacing 160 of TS, 3–5 days | We'd depend on an unsupported ABI of an experimental engine ("APIs may change between releases, including stable Electrobun releases"). Every Electrobun update means re-checking the signatures by hand: cgo has no type check against Zig. |
| **Bun or Cottontail main process** | Port `src/go` to TypeScript: 3,753 lines (`core` with the CLI drivers, scheduler and config; the updater; app/panel/settings) and 1,034 lines of tests. Electrobun's TS updater would replace the 582-line `src/go/updater`. The panel then uses `createUIWindow` and JSX as documented. | ~3,000 lines of TS plus the tests, 2–3 weeks | A rewrite of tested code for one window. A Bun main process also adds the Bun runtime to the bundle and to resident memory. Cottontail is lighter but itself experimental. |
| **Separate helper process** (a small Bun/Zig app that only draws the panel) | A second executable, IPC for state and actions, and coordinating focus and position across two processes from a tray click | ~1 week | macOS only lets the clicked app take focus (see `showPanel`'s comment), so the panel would have to activate across processes. It adds memory, which cancels the point. Not worth it. |
| **Wait for Go SDK support** | Nothing now | – | No public plan or date. The C ABI's header comment suggests Go is intended. |

## 2. The prototype
[experiments/electrobun-ui/](../../experiments/electrobun-ui/) (see its README) is a standalone Electrobun 2.0.7 app
with its own `electrobun.config.ts`, `hutch.config.ts` and Go module. Its main process is **Go**, like the app's, so
both variants run in the same process model as the shipping app. A tray click or a timed plan opens the panel one of
two ways. `EBUI_MODE` picks the way, so one process never loads both WebKit and Dawn:

- **(a) webview**: `src/go/panel.go`'s window (340 × 320, frameless, transparent, always on top, on all Spaces),
  shown at once. It has a WKWebView loading the real `src/panel/index.html`, `index.css`, logos and `index.ts`,
  copied by the build from `src/`. The host answers `getState` with fixed sample state: both sessions running, Codex
  at 91 %, an update ready.
- **(b) Electrobun UI**: the same window with a full-size WGPU view and an Electrobun UI document. The document gets
  the real `index.css` as a stylesheet and, as its body, the panel exactly as `index.ts` rendered it for the same
  state (`panel-rendered.html`, dumped from variant (a)). So both variants show the same DOM and CSS. Variant (b)
  has no logic: no input handlers, and no re-render on state pushes (section 1 lists what that would take).

Both close on hide like the app without KeepPanelLoaded. (a) closes the window, which ends its WebContent and
Networking processes. (b) detaches and destroys the UI, then closes the window.

## 3. Measurements
`results/` below is `experiments/electrobun-ui/results/`: the raw JSON records, one per open, and the summaries.

**Machine:** Mac16,10 (Apple M4, 10 cores, 16 GB), macOS 27.2.1 (26B131), dark appearance. The dev build from
`build.sh` (unpacked, `bundleWGPU` on), launched by `measure.sh` through `Contents/MacOS/launcher`, on 2026-11-25.
The machine was shared with other agent lanes during the runs: the 1-minute load average at each launch ranged from
4.7 to 42.5, median 9.0 (`results/launch-load-part*.log`). So the absolute numbers are noisy and the p90s include
contention. Both variants alternated launch by launch, so they saw the same conditions.

**Clock and signal.** Each time is Go's monotonic clock in the main process, from the open call (before
`CreateWindow`) to:
- **webview:** the arrival over the host bridge of a message `panel-probe.ts` posts. A `MutationObserver` sees
  `index.ts` render the state into `#providers`; the probe then waits for the next `requestAnimationFrame` and posts
  from a `setTimeout(0)` queued in it, which runs once that frame was committed. The "script" column is when the
  page's `getState` request arrived, i.e. when its script started running.
- **Electrobun UI:** `ebui_host_frames` going past its value at `ShowWindow`, after `ebui_request_frame`, polled
  every 0.25 ms. The engine bumps that counter right after it presents a surface texture
  (`zig-sdk/ui/host/electrobun.zig:643-659`). The content is in the document before the attach, so every presented
  frame has it. The "attach" column is when `ebui_attach_wgpu_view` returned: Dawn is loaded, the device exists and
  the renderer is set up.

**Cases** (`main.go` launchPlan): each launch waits 2 s, opens the panel ("first"), keeps it open 1.5 s, closes it,
then reopens it 3 times, 2 s after each close ("reopen"). 25 launches per variant, in two parts: 19, then 6 more
later the same day. The first part was stopped at the owner's request (the windows took focus) and was interrupted
in the middle of one UI launch, so that variant has 72 reopens instead of 75.

### Time from open call to first painted frame (`results/launch.jsonl`)

| variant / case | N | median | p90 | min | max | script ran / attach done (median) |
|---|---|---|---|---|---|---|
| WKWebView, first open after launch | 25 | **384 ms** | 1,228 ms | 265 | 2,941 | 362 ms |
| Electrobun UI, first open after launch | 25 | **148 ms** | 280 ms | 79 | 337 | 78 ms |
| WKWebView, reopen after close | 75 | **143 ms** | 213 ms | 102 | 966 | 130 ms |
| Electrobun UI, reopen after close | 72 | **15 ms** | 33 ms | 10 | 42 | 2 ms |

Raw values, in run order, are in `experiments/electrobun-ui/results/summary-launch.md` (from
`go run ./summarize results/launch.jsonl`). Almost all the webview's time is before its script runs: starting
WebContent and Networking (when they weren't already running), then loading the page. Rendering and painting take
~30 ms after that. Electrobun UI's first open is mostly the one-time attach: loading Dawn, creating the Metal
device and the renderer. Dawn's device stays for the life of the process (`dawn_ctx`, `electrobun.zig:110-113`),
so reopens cost only the window and one frame.

Two single runs right after the first build (in a scratch log, not in the table) show the cost when nothing is
cached on disk: the webview took 1,065 ms, and Electrobun UI 819 ms. 771 ms of that was the attach, which also
started Metal's `MTLCompilerService` for the first shader compile (37 MB). That service never appeared again in the
measured runs, since Metal caches compiled shaders.

### WebKit: opens 3 minutes apart (`results/idle.jsonl`)

`./measure.sh idle 21 180` runs one launch per variant, side by side and offset by 90 s. Each opens the panel 21
times, 3 minutes apart, and closes it in between. With the webview, WebKit's WebContent and Networking processes
exit when the window closes. Its GPU process (~19–26 MB) stayed through most of the run: `closedHelperNames` lists
`com.apple.WebKit.GPU` after 19 of the 20 idle opens. `helpersBefore` was 1 in 13 of those 20 webview opens and 0 in
the other 7, so a helper was usually already running when the panel opened. That helper was probably the GPU
process, but the records cannot say: `helpersBefore` counts every newly seen process whose name contains
`com.apple.WebKit.` or `MTLCompilerService`, whatever its type and whichever app started it (the UI variant ran
beside the webview and also starts Metal's compiler service). It cannot show that WebContent and Networking were
absent either, so it does not establish that every webview open started WebKit's processes from scratch. To
establish a per-process cold start, a future run would have to record each helper's identity (pid, name, and owning
app or parent) at every open, and tell the probe's own services apart from other apps' — here, from the UI variant
running alongside. In the launch runs, `helpersBefore` was 1 at 69 of the 75 webview reopens (and 2–5 at the
other 6), so a helper was present there too.

**The display turned off part-way through the hour.** `pmset -g log` says "Display is turned off" at 16:04:51, and
the webview's failures start a few minutes earlier, probably when the screen dimmed or locked. With nothing on
screen, WebKit doesn't fire `requestAnimationFrame` and Electrobun UI doesn't present frames, so those opens hit the
10 s timeout. The paint times below are only the opens before that: **N = 8 webview and 11 UI**, against the spec's
20. The webview's "script ran" time doesn't depend on the display, so it gives a lower bound for all 20 idle opens.
On a visible screen, painting took 25–85 ms after it.

| variant, opens 3 min apart | N | median | p90 | min | max |
|---|---|---|---|---|---|
| WKWebView, first frame painted | 8 | **521 ms** | 2,790 ms | 285 | 2,790 |
| WKWebView, page script ran (paint ≥ this) | 20 | 303 ms | 819 ms | 221 | 2,758 |
| Electrobun UI, first frame presented | 11 | **43 ms** | 102 ms | 13 | 107 |
| Electrobun UI, attach done (all 20) | 20 | 4 ms | 21 ms | 3 | 36 |

Raw values are in `results/summary-idle.md`; failed opens are in `results/idle.jsonl` with `error`. The webview
took 2.8 s once, with a script time of 2.2 s at another open, on a machine that wasn't idle (other lanes were
running). Electrobun UI keeps Dawn's device across opens, so idle time hardly changes it: 13–107 ms, against
10–42 ms right after a close.

Limits: 3 minutes idle is not the hours-idle, memory-pressure state the comment in `showPanel` describes. Evicting
WebKit's pages on purpose needs `sudo purge`, which a lane can't run. Generating memory pressure is load the shared
machine can't take. A rerun for the full N needs `caffeinate -d` (or the owner at the Mac) to keep the display on,
which also keeps the screen from locking while the Mac is unattended. So it wasn't done without asking.

### Memory: resident size (RSS), medians (`results/launch.jsonl`)

| variant | panel open: app + helpers | panel closed: app + helpers |
|---|---|---|
| WKWebView | 87–89 MB + 70–72 MB (WebContent, Networking, GPU) = **156–159 MB** | 89–90 MB + 19–20 MB (WebKit GPU) = **108–109 MB** |
| Electrobun UI | 100 MB + 0 = **100 MB** | 99–101 MB + 0 = **99–101 MB** |

After minutes idle, macOS compresses the idle app. In the idle runs, the open-panel medians were ~49 MB for
Electrobun UI against ~55 MB + ~76 MB of WebKit helpers for the webview (`results/idle.jsonl`, the painted opens).

"App" is the Go process plus the launcher. "Helpers" are the WebKit and `MTLCompilerService` processes that
appeared after launch. They're XPC services, not the app's children, so they're found by being new: the ones
running before the first open are the baseline (`mem.go`). RSS counts shared framework pages in every process, so
the sums overstate what the app really costs. They do compare the variants, though. Electrobun UI keeps ~11–13 MB
more in the app process: Dawn, the device and the glyph atlases. It doesn't give that back on close, which is why
"closed" doesn't drop.

### Bundle size (`results/bundle-sizes.txt`, from `build.sh`)

| build | installed .app | download (stable .app.tar.zst) |
|---|---|---|
| prototype without `bundleWGPU` (as the app builds today) | 10.6 MB | 2.5 MB |
| prototype with `bundleWGPU` | 20.4 MB | 4.9 MB |
| the shipping app 0.4.0, for reference | – | 5.0 MB (`artifacts/`) |

`bundleWGPU` adds `libwebgpu_dawn.dylib` (8.9 MB) and `libElectrobunUI.dylib` (0.9 MB): **+9.7 MB installed,
+2.4 MB per download**. The updater always downloads the full bundle (`release.generatePatch: false`), so every
update would grow by the same amount.

## 4. Fidelity
Screenshots, 2x, 340 × 320, in `experiments/electrobun-ui/screenshots/` (`screenshots.sh`).
`ui-light.png`/`ui-dark.png` are frames read back from the Electrobun UI panel (`ebui_request_capture` +
`ebui_capture_pixel`, the engine's test hook). `webview-light.png`/`webview-dark.png` are a WKWebView rendering
the same body and CSS (`snapshot-webkit.swift`). Screen captures of the real windows weren't possible: the agent's
terminal has no Screen Recording permission. One flaw in the WebKit reference: it loads from `file://`, where
WebKit blocks the logo `mask-image`s, so the logo circles are empty. The app loads them from `views://` and shows
them.

| ![Electrobun UI, dark](../../experiments/electrobun-ui/screenshots/ui-dark.png) | ![WKWebView, dark](../../experiments/electrobun-ui/screenshots/webview-dark.png) |
|---|---|
| Electrobun UI | WKWebView |

What works in Electrobun UI, unchanged:
- The layout: flex rows, the grid header, `place-items`, `min-width: 0`, `flex: none`.
- Rounded corners, 0.5 px borders, `rgba()` backgrounds, `box-shadow` (inset), CSS variables.
- The bars: inline `style="width: 42%"`, `.bar.high` with `!important`, the weekly bar's `opacity`.
- `:checked` (the switch turns accent blue).
- The system font (`-apple-system` renders as SF), weights, sizes and `font-variant-numeric: tabular-nums`.
- **Dark mode via `@media (prefers-color-scheme: dark)`**, when the host sets the scheme (`ebui_set_dark`; both
  screenshots were forced). The guide says the engine "follows the dark option / ui.setDark(), not the system
  appearance automatically". So the host would have to watch the system appearance itself. Not verified here.

What doesn't:
- **The logos.** `mask-image: url(logos/*.svg)` draws the white `background` as a square. Masks are on the docs'
  unsupported list. A fix would use the SVGs as `<img>` or inline `<svg>`: the docs say inline SVG is rasterized,
  and images work.
- **The stroke icons** (gear, refresh, play, download): `svg { fill: none; stroke: currentColor }` from the
  stylesheet isn't applied. The paths come out filled, in black even in dark mode. A likely fix is putting
  `fill`/`stroke` on the elements themselves; not tried.
- **The switch.** `appearance: none` on the checkbox is ignored. The engine draws its own checkbox with a tick, and
  the `::after` knob is missing. A fix would build the switch from spans.
- **Spacing.** There is about 35 px of extra space above the provider list. The likely cause is the hidden banner
  (`[hidden] { display: none !important }`) or whitespace between blocks; not pinned down. Rows sit lower, so less
  fits in 320 px.
- **Not checked:** `backdrop-filter` (the docs list it as supported, but the readback is the surface before the
  window server composites it), the `.spin` animation, `:hover`, Esc and clicks (no input wired), and
  `text-overflow` on a long error.

## 5. Recommendation
**Revisit later, not now.** Electrobun UI opens the panel faster, and steadily so. The median is ~240 ms less on
first open after launch, ~130 ms less on reopen and ~480 ms less after a few idle minutes. It never took longer than
340 ms; the webview sometimes took 2–3 s. It also uses about 55 MB less resident while open. But the cost is high
for this app today:

- **Unsupported from Go.** Section 1's cheapest route is a hand-written cgo binding to an ABI the docs call
  experimental and liable to change "including stable Electrobun releases". It would take ~3–5 days, plus manual
  re-checks at every Electrobun update. The supported route ports `src/go` to TypeScript (2–3 weeks).
- **Visual gaps.** The logos, the icons and the switch need rewrites, and the panel's look would need care with
  every CSS change.
- **Bigger downloads.** +2.4 MB (about 50 %) on every update download and +9.7 MB installed.
- **The open-time problem has a cheap fix already.** KeepPanelLoaded keeps the WebKit panel loaded while hidden,
  at the cost of its ~70 MB of helpers, so an open only shows the window (not measured here). Without it, the usual
  open is ~140–520 ms. The slow cases are rare: 2 of the 34 painted webview first or idle opens took over 2 s (2.9 and
  2.8 s), and one more idle open spent 2.2 s before its script ran.

Revisit when **both** of these hold:
1. Electrobun supports the UI engine from a Go main process: a Go binding in the SDK, or Go listed in the guide.
2. Masks or SVG styling via CSS, and `appearance: none`, are supported.

Revisit sooner if users report the multi-second opens seen here (2.8–2.9 s worst case) and KeepPanelLoaded's
memory cost is unacceptable, or if the app moves to a Bun or Cottontail main process for other reasons.
