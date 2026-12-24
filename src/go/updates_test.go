package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"usagewindowstarter/src/go/core"
	"usagewindowstarter/src/go/updater"
)

// fakeSource is a release server and a downloaded update, without files or requests.
type fakeSource struct {
	latest      string
	checkTime   time.Duration // how long a check takes; it ends early when cancelled
	checkErr    error
	downloadErr error
	applyErr    error

	mu        sync.Mutex
	waiting   string
	checks    int
	downloads int
	applied   []string
}

const (
	runningVersion = "0.3.0"
	downloadTime   = time.Minute
)

func (f *fakeSource) Check(ctx context.Context) (updater.Result, error) {
	f.mu.Lock()
	f.checks++
	f.mu.Unlock()
	select {
	case <-time.After(f.checkTime):
	case <-ctx.Done():
		return updater.Result{}, context.Cause(ctx)
	}
	if f.checkErr != nil {
		return updater.Result{}, f.checkErr
	}
	return updater.Result{Available: f.latest != runningVersion, Ready: f.latest == f.Waiting(), Version: f.latest}, nil
}

func (f *fakeSource) Download(context.Context) error {
	f.mu.Lock()
	f.downloads++
	f.mu.Unlock()
	time.Sleep(downloadTime)
	if f.downloadErr != nil {
		return f.downloadErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting = f.latest
	return nil
}

func (f *fakeSource) Waiting() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.waiting
}

func (f *fakeSource) Apply() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applied = append(f.applied, f.waiting)
	return f.applyErr
}

func (f *fakeSource) NewResult() (*updater.NativeResult, error) { return nil, nil }

// updatesRecord is what the user and the app saw: panel states, notifications, and
// the calls around an install.
type updatesRecord struct {
	mu            sync.Mutex
	panel         []string // "phase version", without repeats
	notifications []string
	calls         []string
}

func (r *updatesRecord) call(name string) func() {
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.calls = append(r.calls, name)
	}
}

func testUpdates(t *testing.T, f *fakeSource) (*Updates, *updatesRecord) {
	t.Helper()
	savedHome := core.HomeDir
	core.SetHome(t.TempDir()) // core.Log writes there
	t.Cleanup(func() { core.SetHome(savedHome) })
	rec := &updatesRecord{}
	up := &Updates{u: f, info: updater.LocalInfo{Version: runningVersion}, waiting: f.waiting,
		stopScheduler: rec.call("stop"), runScheduler: rec.call("run"), quit: rec.call("quit")}
	up.notify = func(_, message string) {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		rec.notifications = append(rec.notifications, message)
	}
	up.onChange = func() {
		phase, version := up.status()
		rec.mu.Lock()
		defer rec.mu.Unlock()
		if s := strings.TrimSpace(string(phase) + " " + version); len(rec.panel) == 0 || rec.panel[len(rec.panel)-1] != s {
			rec.panel = append(rec.panel, s)
		}
	}
	return up, rec
}

func wantList(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestDailyCheckWhileAnUpdateWaits(t *testing.T) {
	const ready = `Version 0.5.0 is ready. Choose "Install" in the panel.`
	cases := []struct {
		name          string
		source        fakeSource
		downloads     int
		panel         []string
		notifications []string
	}{
		{"same version still latest", fakeSource{latest: "0.4.0"}, 0, []string{"ready 0.4.0"}, nil},
		{"newer version", fakeSource{latest: "0.5.0"}, 1, []string{"ready 0.4.0", "ready 0.5.0"}, []string{ready}},
		{"newer version, download fails", fakeSource{latest: "0.5.0", downloadErr: errors.New("cut off")}, 1, []string{"ready 0.4.0"}, nil},
		{"offline", fakeSource{checkErr: errors.New("offline")}, 0, []string{"ready 0.4.0"}, nil},
	}
	for i := range cases {
		c := &cases[i]
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &c.source
				f.waiting, f.checkTime = "0.4.0", time.Second
				up, rec := testUpdates(t, f)
				up.check(false)
				if f.checks != 1 || f.downloads != c.downloads {
					t.Errorf("%d checks, %d downloads", f.checks, f.downloads)
				}
				wantList(t, "panel", rec.panel, c.panel...)
				wantList(t, "notifications", rec.notifications, c.notifications...)
				wantList(t, "applied", f.applied)
			})
		})
	}
}

func TestInstallLooksForANewerVersionFirst(t *testing.T) {
	cases := []struct {
		name    string
		source  fakeSource
		took    time.Duration
		panel   []string
		applied string
		logged  string
	}{
		{"nothing newer", fakeSource{latest: "0.4.0", checkTime: time.Second}, time.Second,
			[]string{"checking", "installing 0.4.0"}, "0.4.0", ""},
		{"newer", fakeSource{latest: "0.5.0", checkTime: time.Second}, time.Second + downloadTime,
			[]string{"checking", "downloading 0.5.0", "installing 0.5.0"}, "0.5.0", ""},
		{"offline", fakeSource{checkErr: errors.New("no route to host"), checkTime: time.Second}, time.Second,
			[]string{"checking", "installing 0.4.0"}, "0.4.0", "no route to host"},
		{"no answer", fakeSource{latest: "0.5.0", checkTime: time.Hour}, installCheckLimit,
			[]string{"checking", "installing 0.4.0"}, "0.4.0", "no answer within 10s"},
		{"newer, download fails", fakeSource{latest: "0.5.0", checkTime: time.Second, downloadErr: errors.New("cut off")}, time.Second + downloadTime,
			[]string{"checking", "downloading 0.5.0", "installing 0.4.0"}, "0.4.0", "cut off"},
	}
	for i := range cases {
		c := &cases[i]
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &c.source
				f.waiting = "0.4.0"
				up, rec := testUpdates(t, f)
				started := time.Now()
				up.install()
				if took := time.Since(started); took != c.took {
					t.Errorf("took %s, want %s", took, c.took)
				}
				if f.checks != 1 {
					t.Errorf("%d checks", f.checks)
				}
				wantList(t, "applied", f.applied, c.applied)
				wantList(t, "panel", rec.panel, c.panel...)
				wantList(t, "calls", rec.calls, "stop", "quit")
				wantList(t, "notifications", rec.notifications)
				log, err := os.ReadFile(core.LogFile)
				if err != nil || !strings.Contains(string(log), c.logged) ||
					strings.Contains(string(log), "update-error") != (c.logged != "") {
					t.Errorf("log should give the reason %q: %v\n%s", c.logged, err, log)
				}
			})
		})
	}
}

func TestTwoInstallClicksInstallOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeSource{latest: "0.5.0", waiting: "0.4.0", checkTime: time.Second}
		up, rec := testUpdates(t, f)
		var clicks sync.WaitGroup
		clicks.Go(up.install)
		clicks.Go(up.install)
		clicks.Wait()
		up.install() // and once more while the app is quitting
		if f.checks != 1 || f.downloads != 1 {
			t.Errorf("%d checks, %d downloads", f.checks, f.downloads)
		}
		wantList(t, "applied", f.applied, "0.5.0")
		wantList(t, "calls", rec.calls, "stop", "quit")
	})
}

// The click waits for the check in progress, whichever step it's in, and that check
// gets the same short limit.
func TestInstallDuringABackgroundCheck(t *testing.T) {
	cases := []struct {
		name      string
		checkTime time.Duration
		clickAt   time.Duration
		took      time.Duration // from the click
		panel     []string
		applied   string
	}{
		{"checking", 5 * time.Second, 2 * time.Second, 3*time.Second + downloadTime,
			[]string{"ready 0.4.0", "checking", "downloading 0.5.0", "installing 0.5.0"}, "0.5.0"},
		{"downloading", 5 * time.Second, 15 * time.Second, downloadTime - 10*time.Second,
			[]string{"ready 0.4.0", "downloading 0.5.0", "installing 0.5.0"}, "0.5.0"},
		{"no answer", time.Hour, 2 * time.Second, installCheckLimit,
			[]string{"ready 0.4.0", "checking", "installing 0.4.0"}, "0.4.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &fakeSource{latest: "0.5.0", waiting: "0.4.0", checkTime: c.checkTime}
				up, rec := testUpdates(t, f)
				go up.check(false)
				time.Sleep(c.clickAt)
				if phase, version := up.status(); phase != updateReady || version != "0.4.0" || f.checks != 1 {
					t.Fatalf("precondition: a check runs and Install is offered: %s %s, %d checks", phase, version, f.checks)
				}
				clicked := time.Now()
				up.install()
				if took := time.Since(clicked); took != c.took {
					t.Errorf("took %s, want %s", took, c.took)
				}
				synctest.Wait()
				if f.checks != 1 {
					t.Errorf("%d checks", f.checks)
				}
				wantList(t, "applied", f.applied, c.applied)
				wantList(t, "panel", rec.panel, c.panel...)
				wantList(t, "calls", rec.calls, "stop", "quit")
				wantList(t, "notifications", rec.notifications)
			})
		})
	}
}

func TestCheckClickDuringABackgroundCheckIsAnsweredByIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeSource{latest: runningVersion, checkTime: 5 * time.Second}
		up, rec := testUpdates(t, f)
		go up.check(false)
		time.Sleep(time.Second)
		up.check(true)
		up.check(true)
		wantList(t, "notifications before the answer", rec.notifications)
		time.Sleep(5 * time.Second)
		if f.checks != 1 {
			t.Errorf("%d checks", f.checks)
		}
		wantList(t, "notifications", rec.notifications, "You're up to date (0.3.0)")
		wantList(t, "panel", rec.panel, "checking", "idle")
	})
}

func TestFailedInstallKeepsTheUpdateAndRestartsTheScheduler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeSource{latest: "0.4.0", waiting: "0.4.0", applyErr: errors.New("no helper")}
		up, rec := testUpdates(t, f)
		up.install()
		wantList(t, "calls", rec.calls, "stop", "run")
		wantList(t, "notifications", rec.notifications, "Couldn't install the update: no helper")
		if phase, version := up.status(); phase != updateReady || version != "0.4.0" {
			t.Errorf("still offered: %s %s", phase, version)
		}
		f.applyErr = nil
		up.install()
		wantList(t, "calls after a second click", rec.calls, "stop", "run", "stop", "quit")
	})
}
