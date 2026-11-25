// EBUI Panel Probe: opens the Usage Window Starter panel either as a WKWebView
// (the shipping way, src/go/panel.go) or as an Electrobun UI window, and times
// each open. See docs/research/electrobun-ui-panel.md.
//
// Environment:
//
//	EBUI_MODE   webview | ui                      (default webview)
//	EBUI_PLAN   manual | launch | idle            (default manual: the tray icon toggles the panel)
//	EBUI_OUT    file that gets one JSON line per open (default stderr)
//	EBUI_REOPEN launch plan: reopens after the first open (default 3)
//	EBUI_GAP    idle plan: seconds between opens (default 180)
//	EBUI_COUNT  idle plan: number of opens (default 20)
//	EBUI_DUMP   webview mode: write the rendered panel body to this file (makes panel-rendered.html)
//	EBUI_DARK   ui mode: 1 or 0 forces the colour scheme (default: follow the system)
//	EBUI_SHOT   ui mode, shot plan: write a PNG of the panel's first frames here
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"electrobun"
)

const (
	appName = "EBUI Panel Probe"
	// src/go/panel.go
	panelWidth  = 340
	panelHeight = 320
)

// The webview API needs a key; with the RPC socket off packets use the host bridge.
const secretKey = "1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32"

var app struct {
	core     *electrobun.Core
	bundle   electrobun.BundlePaths
	viewsDir string
	trayID   uint32
	mode     string
	launched time.Time
	out      *os.File
	outMu    sync.Mutex
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "[ebui-probe]", err)
		os.Exit(1)
	}
}

func run() error {
	app.launched = time.Now()
	app.mode = env("EBUI_MODE", "webview")
	app.out = os.Stderr
	if path := os.Getenv("EBUI_OUT"); path != "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		app.out = f
	}
	c, err := electrobun.LoadCore()
	if err != nil {
		return err
	}
	bundle, err := electrobun.ResolveBundlePaths()
	if err != nil {
		return err
	}
	info, err := electrobun.ResolveAppInfoFromBundle(bundle)
	if err != nil {
		return err
	}
	app.core, app.bundle = c, bundle
	app.viewsDir = filepath.Join(bundle.ResourcesDir, "app", "views")
	go startUI()
	go drainHostMessages()
	return c.RunMainThread(info)
}

func startUI() {
	time.Sleep(150 * time.Millisecond) // as src/go/app.go: the event loop is up
	c := app.core
	_ = c.SetExitOnLastWindowClosed(false)
	_ = c.SetDockIconVisible(false)
	if err := c.ConfigureWebviewRuntimeFromExecutableDir(app.bundle, 0); err != nil {
		fail("webview runtime: %v", err)
	}
	if app.mode == "ui" {
		if err := loadEBUI(filepath.Join(app.bundle.ExeDir, "libElectrobunUI.dylib")); err != nil {
			fail("%v", err)
		}
	}
	trayID, err := c.CreateTray(electrobun.TrayOptions{
		Title:      app.mode,
		Image:      filepath.Join(app.viewsDir, "assets", "tray-template.png"),
		IsTemplate: true,
		Width:      18,
		Height:     18,
		Handler:    func(uint32, string) { togglePanel() },
	})
	if err != nil {
		fail("tray: %v", err)
	}
	app.trayID = trayID
	switch env("EBUI_PLAN", "manual") {
	case "launch":
		go launchPlan()
	case "idle":
		go idlePlan()
	case "shot":
		go shotPlan()
	}
}

// launchPlan: the first open after launch, then EBUI_REOPEN reopens, each after
// the previous panel was closed the way the app closes it; then quit.
func launchPlan() {
	reopens := envInt("EBUI_REOPEN", 3)
	time.Sleep(2 * time.Second) // the app is idle in the menu bar
	measureOpen("first", 0)
	for i := 1; i <= reopens; i++ {
		time.Sleep(2 * time.Second)
		measureOpen("reopen", i)
	}
	quit()
}

// idlePlan: EBUI_COUNT opens, EBUI_GAP seconds apart, panel closed in between.
func idlePlan() {
	gap := time.Duration(envInt("EBUI_GAP", 180)) * time.Second
	n := envInt("EBUI_COUNT", 20)
	time.Sleep(2 * time.Second)
	for i := 0; i < n; i++ {
		kind := "idle"
		if i == 0 {
			kind = "first"
		}
		measureOpen(kind, i)
		if i < n-1 {
			time.Sleep(gap)
		}
	}
	quit()
}

// shotPlan: open the UI panel, read back a frame, write it as a PNG, quit.
func shotPlan() {
	time.Sleep(2 * time.Second)
	res := openPanel(10 * time.Second)
	if res.err != nil {
		fail("open: %v", res.err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := writeShot(os.Getenv("EBUI_SHOT")); err != nil {
		fail("shot: %v", err)
	}
	hidePanel()
	quit()
}

// openRecord is one line of EBUI_OUT. Times are milliseconds from the open call,
// on Go's monotonic clock in the main process.
type openRecord struct {
	Mode         string  `json:"mode"`
	Case         string  `json:"case"`
	Seq          int     `json:"seq"`
	SinceLaunchS float64 `json:"sinceLaunchS"`
	// webview: the page asked for its state (its script runs) / the frame with the
	// rendered state was committed (the probe's rAF+setTimeout, reported over RPC).
	// ui: the attach returned (Dawn and the device are up) / a frame was presented
	// after the window was shown.
	ScriptMs float64 `json:"scriptMs,omitempty"`
	AttachMs float64 `json:"attachMs,omitempty"`
	PaintMs  float64 `json:"paintMs"`
	// helpers that existed before the open call (warm WebKit, MTLCompilerService)
	HelpersBefore int `json:"helpersBefore"`
	// resident size in KiB: the app process, plus its helper processes
	OpenAppKiB        int64    `json:"openAppKiB"`
	OpenHelperKiB     int64    `json:"openHelperKiB"`
	OpenHelpers       int      `json:"openHelpers"`
	ClosedAppKiB      int64    `json:"closedAppKiB"`
	ClosedHelperKiB   int64    `json:"closedHelperKiB"`
	ClosedHelpers     int      `json:"closedHelpers"`
	ClosedHelperNames []string `json:"closedHelperNames,omitempty"`
	Error             string   `json:"error,omitempty"`
}

var baseline map[int]bool

func measureOpen(kind string, seq int) {
	if baseline == nil {
		baseline = foreignHelpers()
	}
	rec := openRecord{Mode: app.mode, Case: kind, Seq: seq, SinceLaunchS: time.Since(app.launched).Seconds()}
	_, n, _ := helperMemory(baseline)
	rec.HelpersBefore = n
	res := openPanel(10 * time.Second)
	rec.ScriptMs, rec.AttachMs, rec.PaintMs = res.script, res.attach, res.paint
	if res.err != nil {
		rec.Error = res.err.Error()
	}
	time.Sleep(1500 * time.Millisecond)
	rec.OpenAppKiB = appRSS()
	rec.OpenHelperKiB, rec.OpenHelpers, _ = helperMemory(baseline)
	hidePanel()
	// the WebKit processes leave a moment after the window closes
	time.Sleep(1500 * time.Millisecond)
	rec.ClosedAppKiB = appRSS()
	rec.ClosedHelperKiB, rec.ClosedHelpers, rec.ClosedHelperNames = helperMemory(baseline)
	writeRecord(rec)
}

// appRSS: this process plus the launcher that started it (Contents/MacOS/launcher).
func appRSS() int64 { return rss(os.Getpid()) + rss(os.Getppid()) }

func writeRecord(v any) {
	data, _ := json.Marshal(v)
	app.outMu.Lock()
	defer app.outMu.Unlock()
	fmt.Fprintln(app.out, string(data))
}

type openResult struct {
	script, attach, paint float64
	err                   error
}

var panelMu sync.Mutex

func togglePanel() {
	panelMu.Lock()
	open := panelOpen()
	panelMu.Unlock()
	if open {
		hidePanel()
		return
	}
	go func() {
		res := openPanel(10 * time.Second)
		writeRecord(map[string]any{"mode": app.mode, "case": "manual", "scriptMs": res.script, "attachMs": res.attach, "paintMs": res.paint, "err": fmt.Sprint(res.err)})
	}()
}

func openPanel(timeout time.Duration) openResult {
	if app.mode == "ui" {
		return openUIPanel(timeout)
	}
	return openWebviewPanel(timeout)
}

func panelOpen() bool {
	if app.mode == "ui" {
		return uiPanel.windowID != 0
	}
	return webPanel.windowID != 0
}

func hidePanel() {
	if app.mode == "ui" {
		closeUIPanel()
		return
	}
	closeWebviewPanel()
}

// panelFrame: centred under the tray icon, as src/go/panel.go placePanel.
func panelFrame() electrobun.Rect {
	c := app.core
	icon, err1 := c.GetTrayBounds(app.trayID)
	primary, err2 := c.GetPrimaryDisplay()
	if err1 != nil || err2 != nil {
		return electrobun.NewRect(200, 40, panelWidth, panelHeight)
	}
	iconTop := primary.Bounds.Height - (icon.Y + icon.Height)
	x := icon.X + icon.Width/2 - panelWidth/2
	area := primary.WorkArea
	if x > area.X+area.Width-panelWidth-8 {
		x = area.X + area.Width - panelWidth - 8
	}
	if x < area.X+8 {
		x = area.X + 8
	}
	return electrobun.NewRect(x, iconTop+icon.Height+4, panelWidth, panelHeight)
}

// panelWindowOptions are src/go/panel.go createPanel's.
func panelWindowOptions() electrobun.WindowOptions {
	opts := electrobun.NewWindowOptions(appName, electrobun.NewRect(0, 0, panelWidth, panelHeight))
	opts.Style = electrobun.WindowStyle{FullSizeContentView: true}
	opts.TitleBarStyle = "hidden"
	opts.Transparent = true
	opts.Hidden = true
	opts.Activate = false
	return opts
}

func quit() {
	_ = app.core.RemoveTray(app.trayID)
	_ = app.core.StopEventLoop()
	time.Sleep(2 * time.Second)
	os.Exit(0)
}

func ms(since time.Time) float64 { return float64(time.Since(since).Microseconds()) / 1000 }

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func fail(format string, args ...any) {
	writeRecord(map[string]any{"mode": app.mode, "fatal": fmt.Sprintf(format, args...)})
	os.Exit(1)
}
