package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"electrobun"
)

// The webview panel: src/go/panel.go's createPanel/revealPanel/destroyPanel with
// the same window and webview options, serving fixed sample state.
var webPanel struct {
	mu                  sync.Mutex
	windowID, webviewID uint32
	opened              time.Time
	script, painted     chan time.Time
}

func openWebviewPanel(timeout time.Duration) openResult {
	c := app.core
	t0 := time.Now()
	script, painted := make(chan time.Time, 1), make(chan time.Time, 1)
	webPanel.mu.Lock()
	webPanel.opened, webPanel.script, webPanel.painted = t0, script, painted
	webPanel.mu.Unlock()

	opts := panelWindowOptions()
	opts.Callbacks = electrobun.WindowCallbacks{Blur: func(uint32) {}}
	windowID, err := c.CreateWindow(opts)
	if err != nil {
		return openResult{err: err}
	}
	_ = c.SetWindowAlwaysOnTop(windowID, true)
	_ = c.SetWindowVisibleOnAllWorkspaces(windowID, true)
	url := "views://panel/index.html"
	if os.Getenv("EBUI_DUMP") != "" {
		url += "#dump"
	}
	wv := electrobun.NewWebviewOptions(windowID, url, electrobun.NewRect(0, 0, panelWidth, panelHeight))
	wv.SecretKey = secretKey
	wv.Partition = "persist:default"
	wv.Callbacks = electrobun.WebviewCallbacks{
		DecideNavigation: electrobun.AllowAllNavigation,
		Event:            electrobun.NoopWebviewEvent,
		EventBridge:      electrobun.NoopWebviewPostMessage,
		HostBridge:       hostBridge,
	}
	webviewID, err := c.CreateWebview(wv)
	if err != nil {
		_ = c.CloseWindow(windowID)
		return openResult{err: err}
	}
	webPanel.mu.Lock()
	webPanel.windowID, webPanel.webviewID = windowID, webviewID
	webPanel.mu.Unlock()
	// revealPanel: shown at once, see-through until the page paints
	_ = c.SetWindowFrame(windowID, panelFrame())
	_ = c.ShowWindow(windowID, true)
	_ = c.ActivateWindow(windowID)

	res := openResult{}
	deadline := time.After(timeout)
	for res.paint == 0 {
		select {
		case t := <-script:
			res.script = float64(t.Sub(t0).Microseconds()) / 1000
		case t := <-painted:
			res.paint = float64(t.Sub(t0).Microseconds()) / 1000
		case <-deadline:
			res.err = errors.New("no paint before the timeout")
			return res
		}
	}
	return res
}

func closeWebviewPanel() {
	webPanel.mu.Lock()
	windowID := webPanel.windowID
	webPanel.windowID, webPanel.webviewID = 0, 0
	webPanel.mu.Unlock()
	if windowID == 0 {
		return
	}
	_ = app.core.HideWindow(windowID)
	_ = app.core.CloseWindow(windowID)
}

type rpcPacket struct {
	Type    string          `json:"type"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Payload json.RawMessage `json:"payload"`
}

func hostBridge(webviewID uint32, message string) {
	now := time.Now()
	var p rpcPacket
	if json.Unmarshal([]byte(message), &p) != nil {
		return
	}
	webPanel.mu.Lock()
	script, painted := webPanel.script, webPanel.painted
	webPanel.mu.Unlock()
	switch p.Type {
	case "request":
		if p.Method == "getState" {
			select {
			case script <- now:
			default:
			}
			sendPacket(webviewID, map[string]any{"type": "response", "id": p.ID, "success": true, "payload": sampleState()})
		}
	case "message":
		var name string
		_ = json.Unmarshal(p.ID, &name)
		switch name {
		case "painted":
			select {
			case painted <- now:
			default:
			}
		case "dump":
			var d struct {
				HTML string `json:"html"`
			}
			if json.Unmarshal(p.Payload, &d) == nil {
				_ = os.WriteFile(os.Getenv("EBUI_DUMP"), []byte(d.HTML+"\n"), 0o644)
			}
		case "close":
			go hidePanel()
		}
	}
}

func drainHostMessages() {
	for {
		id, message, ok := app.core.PopNextQueuedHostMessageString()
		if !ok {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		hostBridge(id, message)
	}
}

func sendPacket(webviewID uint32, packet any) {
	data, _ := json.Marshal(packet)
	if err := app.core.SendHostMessageToWebviewJSON(webviewID, string(data)); err != nil {
		fmt.Fprintln(os.Stderr, "[ebui-probe] send to view:", err)
	}
}

// sampleState is a PanelState (src/shared/rpc.ts): both sessions running, an update
// ready, auto-start on.
func sampleState() any {
	now := time.Now().UnixMilli()
	window := func(pct int, in time.Duration) map[string]any {
		return map[string]any{"active": true, "usedPct": pct, "resetsAt": now + in.Milliseconds()}
	}
	return map[string]any{
		"providers": []any{
			map[string]any{"id": "claude", "label": "Claude", "model": "sonnet", "enabled": true, "busy": false, "activity": "",
				"fiveHour": window(42, 3*time.Hour+12*time.Minute), "weekly": window(18, 4*24*time.Hour)},
			map[string]any{"id": "codex", "label": "Codex", "model": "gpt-5.5-codex", "enabled": true, "busy": false, "activity": "",
				"fiveHour": window(91, 47*time.Minute), "weekly": window(63, 2*24*time.Hour)},
		},
		"autoStart":  true,
		"resting":    false,
		"appVersion": "0.4.0",
		"activeFrom": nil,
		"update":     map[string]any{"phase": "ready", "version": "0.4.1"},
	}
}
