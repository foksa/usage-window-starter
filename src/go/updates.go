package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"electrobun"

	"usagewindowstarter/src/go/core"
	"usagewindowstarter/src/go/updater"
)

// checkEvery is how often to look for a new release in the background.
const checkEvery = 24 * time.Hour

// installCheckLimit is how long a click on Install waits for the check for a newer
// version before it installs the one that's waiting.
const installCheckLimit = 10 * time.Second

// updatePhase is where the updater is; the value is what the panel gets.
type updatePhase string

const (
	updateIdle        updatePhase = "idle"
	updateChecking    updatePhase = "checking"
	updateDownloading updatePhase = "downloading"
	updateReady       updatePhase = "ready"
	updateInstalling  updatePhase = "installing"
	updateError       updatePhase = "error"
)

// updateSource is what Updates needs from *updater.Updater; tests use a fake.
type updateSource interface {
	Check(context.Context) (updater.Result, error)
	Download(context.Context) error
	Waiting() string
	Apply() error
	NewResult() (*updater.NativeResult, error)
}

// Updates checks GitHub Releases (release.baseUrl in electrobun.config.ts) and
// downloads a new version in the background. Installing waits for the user, since
// it restarts the app.
type Updates struct {
	u        updateSource      // nil when version.json can't be read
	info     updater.LocalInfo // the running build
	onChange func()
	notify   func(title, message string)
	// Installing stops the scheduler, then quits; a failed install runs it again.
	stopScheduler, runScheduler, quit func()

	mu         sync.Mutex
	waiting    string     // the downloaded version that Install offers, or ""
	look       *updateRun // the check and download in progress, or nil
	installing bool       // from the click on Install until the app quits or it fails
	failed     bool       // the last check, download or install failed
	lastCheck  time.Time
}

// updateRun is one check and, for a newer version, its download.
type updateRun struct {
	ctx         context.Context // for the check only
	cancelCheck context.CancelCauseFunc
	done        chan struct{}
	manual      bool   // the user asked, so also report "up to date" and errors
	downloading string // the version being downloaded, or "" during the check
}

func newUpdates(bundle electrobun.BundlePaths, onChange func()) *Updates {
	up := &Updates{
		onChange:      onChange,
		notify:        core.Notify,
		stopScheduler: func() { app.scheduler.Stop() }, // created after this
		runScheduler:  func() { app.scheduler.Run() },
		quit:          quit,
	}
	u, err := updater.New(bundle.ExeDir, bundle.ResourcesDir)
	if err != nil {
		up.failed = true
		return up
	}
	up.u, up.info = u, u.Info
	// Offer an update recorded by an earlier launch before the first check. Waiting
	// reads only the prepared record; Apply verifies the archive before installing it.
	up.waiting = u.Waiting()
	core.AppVersion = u.Info.Version
	u.HelperLog = filepath.Join(core.HomeDir, "update-helper.log")
	u.Log = core.Log
	return up
}

// status is what the panel shows. A check or download in the background doesn't hide
// an update that can be installed already.
func (up *Updates) status() (phase updatePhase, version string) {
	up.mu.Lock()
	defer up.mu.Unlock()
	switch {
	case up.look != nil && (up.waiting == "" || up.installing):
		if up.look.downloading != "" {
			return updateDownloading, up.look.downloading
		}
		return updateChecking, ""
	case up.installing:
		return updateInstalling, up.waiting
	case up.waiting != "":
		return updateReady, up.waiting
	case up.failed:
		return updateError, ""
	}
	return updateIdle, ""
}

// run checks shortly after launch, then once a day. Hourly ticks compare
// wall-clock time, so sleep doesn't delay it.
func (up *Updates) run() {
	time.AfterFunc(3*time.Second, up.reportLastInstall)
	time.AfterFunc(time.Minute, func() { up.check(false) })
	go func() {
		for range time.Tick(time.Hour) {
			up.mu.Lock()
			due := time.Since(up.lastCheck) >= checkEvery
			up.mu.Unlock()
			if due {
				up.check(false)
			}
		}
	}()
}

// reportLastInstall tells the user how the last install went. The helper does its
// work after this app quits, so a failure is only known on the next launch.
func (up *Updates) reportLastInstall() {
	if up.u == nil {
		return
	}
	r, err := up.u.NewResult()
	if err != nil || r == nil {
		return
	}
	if r.Success {
		core.Log("event", "update-complete", "version", r.Version)
		up.notify(appName, "Updated to version "+r.Version)
		return
	}
	core.Log("event", "update-error", "phase", "native-"+r.Phase, "version", r.Version, "error", r.Message)
	up.notify(appName, fmt.Sprintf("Update to %s failed during %s: %s", r.Version, r.Phase, truncate(r.Message, 100)))
}

// check looks for a new version and downloads it, also while an older one waits to be
// installed. manual also reports "up to date" and errors.
func (up *Updates) check(manual bool) {
	up.mu.Lock()
	if up.installing {
		up.mu.Unlock()
		return
	}
	if up.look != nil {
		up.look.manual = up.look.manual || manual // the one in progress answers the click
		up.mu.Unlock()
		return
	}
	r := up.startLook(manual)
	up.mu.Unlock()
	up.runLook(r)
}

// startLook claims the check; the caller holds up.mu, has seen that up.look is nil, and
// calls runLook next. Panel actions arrive on separate goroutines, and two checks at
// once would share the manifest and the download files.
func (up *Updates) startLook(manual bool) *updateRun {
	r := &updateRun{manual: manual, done: make(chan struct{})}
	r.ctx, r.cancelCheck = context.WithCancelCause(context.Background())
	up.look, up.failed, up.lastCheck = r, false, time.Now()
	return r
}

func (up *Updates) runLook(r *updateRun) {
	defer close(r.done)
	defer r.cancelCheck(nil)
	up.onChange()
	step, err := up.fetch(r)
	waiting := ""
	if up.u != nil {
		waiting = up.u.Waiting()
	}

	up.mu.Lock()
	before := up.waiting
	up.look, up.waiting, up.failed = nil, waiting, err != nil
	manual, installing := r.manual, up.installing
	up.mu.Unlock()
	if err != nil {
		core.Log("event", "update-error", "phase", step, "manual", manual, "error", err.Error())
	}
	up.onChange()

	switch {
	case installing: // install goes on with whatever is waiting now
	case err != nil && manual:
		up.notify(appName, "Update check failed: "+truncate(err.Error(), 120))
	case waiting != "" && waiting != before:
		up.notify(appName, fmt.Sprintf(`Version %s is ready. Choose "Install" in the panel.`, waiting))
	case waiting == "" && manual:
		up.notify(appName, fmt.Sprintf("You're up to date (%s)", up.info.Version))
	}
}

// fetch checks for a new version and downloads it. step is where an error happened.
func (up *Updates) fetch(r *updateRun) (step string, err error) {
	step = "check"
	if up.u == nil {
		return step, errors.New("can't read version.json")
	}
	res, err := up.u.Check(r.ctx)
	if err != nil {
		return step, err
	}
	up.mu.Lock()
	manual := r.manual
	up.mu.Unlock()
	core.Log("event", "update-check", "manual", manual, "current", up.info.Version, "latest", res.Version,
		"available", res.Available, "alreadyDownloaded", res.Ready)
	if !res.Available || res.Ready {
		return step, nil
	}
	step = "download"
	up.mu.Lock()
	r.downloading = res.Version
	up.mu.Unlock()
	up.onChange()
	started := time.Now()
	if err := up.u.Download(context.Background()); err != nil {
		return step, err
	}
	core.Log("event", "update-download", "version", res.Version, "seconds", int(time.Since(started).Seconds()))
	return step, nil
}

// install replaces the app with the downloaded version and restarts it. It looks for a
// newer version first, and installs the waiting one when there is none or that fails.
func (up *Updates) install() {
	// Claim the install under the lock: duplicate clicks arrive on separate goroutines
	// and must not start two helpers against the same bundle.
	up.mu.Lock()
	if up.installing || up.waiting == "" {
		up.mu.Unlock()
		return
	}
	up.installing = true
	r, joined := up.look, up.look != nil
	if !joined {
		r = up.startLook(false)
	}
	up.mu.Unlock()
	// Only ends the check: a download that has started isn't limited by it.
	limit := time.AfterFunc(installCheckLimit, func() {
		r.cancelCheck(fmt.Errorf("no answer within %s", installCheckLimit))
	})
	if joined {
		up.onChange()
		<-r.done
	} else {
		up.runLook(r)
	}
	limit.Stop()

	_, version := up.status()
	core.Log("event", "update-install", "from", up.info.Version, "to", version)
	up.stopScheduler()
	if err := up.u.Apply(); err != nil {
		core.Log("event", "update-error", "phase", "install", "error", err.Error())
		waiting := up.u.Waiting()
		up.mu.Lock()
		up.installing, up.waiting, up.failed = false, waiting, true
		up.mu.Unlock()
		up.onChange()
		up.notify(appName, "Couldn't install the update: "+truncate(err.Error(), 120))
		up.runScheduler()
		return
	}
	up.quit() // the helper waits for this app to exit, then swaps it and relaunches
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
