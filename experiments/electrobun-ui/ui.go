package main

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"electrobun"
)

// The Electrobun UI panel: the window src/go/panel.go makes, with a full-size WGPU
// view instead of the webview (what createUIWindow's GpuWindow does), and a UI
// document holding the panel's real index.css and its body as index.ts renders it
// for the sample state (panel-rendered.html, dumped from the webview variant).
var uiPanel struct {
	windowID, viewID uint32
	ui               *uiInstance
}

func openUIPanel(timeout time.Duration) openResult {
	c := app.core
	t0 := time.Now()
	panelDir := filepath.Join(app.viewsDir, "panel")
	css, err := os.ReadFile(filepath.Join(panelDir, "index.css"))
	if err != nil {
		return openResult{err: err}
	}
	body, err := os.ReadFile(filepath.Join(panelDir, "rendered.html"))
	if err != nil {
		return openResult{err: err}
	}

	windowID, err := c.CreateWindow(panelWindowOptions())
	if err != nil {
		return openResult{err: err}
	}
	_ = c.SetWindowAlwaysOnTop(windowID, true)
	_ = c.SetWindowVisibleOnAllWorkspaces(windowID, true)
	viewID, err := c.CreateWGPUView(electrobun.NewWGPUViewOptions(windowID, electrobun.NewRect(0, 0, panelWidth, panelHeight)))
	if err != nil {
		_ = c.CloseWindow(windowID)
		return openResult{err: err}
	}
	view, err := c.GetWGPUViewPointer(viewID)
	if err != nil {
		_ = c.CloseWindow(windowID)
		return openResult{err: err}
	}
	uiPanel.windowID, uiPanel.viewID = windowID, viewID
	// a transparent window's full-window view alpha-composites (GpuWindow)
	setViewAlphaBlending(view, true)

	ui, err := newUI(true, panelDir)
	if err != nil {
		return openResult{err: err}
	}
	uiPanel.ui = ui
	if err := ui.addStylesheet(string(css)); err != nil {
		return openResult{err: err}
	}
	if err := ui.appendHTML(string(body)); err != nil {
		return openResult{err: err}
	}
	switch os.Getenv("EBUI_DARK") {
	case "1":
		ui.setDark(true)
	case "0":
		ui.setDark(false)
	}
	if err := ui.attach(unsafe.Pointer(view), filepath.Join(app.bundle.ExeDir, "libwebgpu_dawn.dylib")); err != nil {
		return openResult{err: err}
	}
	res := openResult{attach: ms(t0)}

	_ = c.SetWindowFrame(windowID, panelFrame())
	_ = c.ShowWindow(windowID, true)
	_ = c.ActivateWindow(windowID)
	// the first frame presented after the window is visible
	start := ui.frames()
	ui.requestFrame()
	deadline := time.Now().Add(timeout)
	for ui.frames() <= start {
		if time.Now().After(deadline) {
			res.err = errors.New("no frame before the timeout")
			return res
		}
		time.Sleep(250 * time.Microsecond)
	}
	res.paint = ms(t0)
	return res
}

func writeShot(path string) error {
	if uiPanel.ui == nil {
		return errors.New("no UI panel open")
	}
	img, err := uiPanel.ui.capture(panelWidth, panelHeight, 2, 5*time.Second)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func closeUIPanel() {
	windowID, ui := uiPanel.windowID, uiPanel.ui
	uiPanel.windowID, uiPanel.viewID, uiPanel.ui = 0, 0, nil
	if windowID == 0 {
		return
	}
	_ = app.core.HideWindow(windowID)
	if ui != nil {
		ui.destroy()
	}
	_ = app.core.CloseWindow(windowID)
}
