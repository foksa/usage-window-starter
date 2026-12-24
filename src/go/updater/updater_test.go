package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testUpdater() *Updater {
	return &Updater{Info: LocalInfo{Identifier: "dev.foksa.usage-window-starter", Channel: "stable", Hash: "aaaa"}}
}

func goodManifest() Manifest {
	m := Manifest{SchemaVersion: 1, Identifier: "dev.foksa.usage-window-starter", Channel: "stable", Version: "0.3.0",
		Hash: "bbbb", Platform: goOS(), Arch: goArch()}
	m.Artifact.File = "stable-" + goOS() + "-" + goArch() + "-UsageWindowStarter.app.tar.zst"
	return m
}

func TestValidateAcceptsMatchingRelease(t *testing.T) {
	m := goodManifest()
	if err := testUpdater().validate(&m); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsUnsafeOrForeignReleases(t *testing.T) {
	cases := map[string]func(*Manifest){
		"other app":         func(m *Manifest) { m.Identifier = "com.example.other" },
		"other channel":     func(m *Manifest) { m.Channel = "canary" },
		"bad hash":          func(m *Manifest) { m.Hash = "../../x" },
		"path in artifact":  func(m *Manifest) { m.Artifact.File = "stable-macos-arm64-../evil.tar.zst" },
		"wrong prefix":      func(m *Manifest) { m.Artifact.File = "canary-macos-arm64-App.app.tar.zst" },
		"not a tar.zst":     func(m *Manifest) { m.Artifact.File = "stable-macos-arm64-App.zip" },
		"unknown schema":    func(m *Manifest) { m.SchemaVersion = 2 },
		"control character": func(m *Manifest) { m.Version = "1.0\n" },
	}
	for name, mutate := range cases {
		m := goodManifest()
		mutate(&m)
		if err := testUpdater().validate(&m); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestChannelRootPrefersRootWithCurrentBuild(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	u := testUpdater()
	u.Info.Name = "UsageWindowStarter"
	idRoot := filepath.Join(home, "Library", "Application Support", u.Info.Identifier)
	legacy := filepath.Join(idRoot, u.Info.Name, "self-extraction")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, u.Info.Hash+".tar"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := u.channelRoot()
	if err != nil || root != filepath.Join(idRoot, u.Info.Name) {
		t.Fatal(root, err)
	}
	if err := os.RemoveAll(filepath.Join(idRoot, u.Info.Name)); err != nil {
		t.Fatal(err)
	}
	if root, _ := u.channelRoot(); root != filepath.Join(idRoot, "stable") {
		t.Fatal("fallback root", root)
	}
}

func TestDevBuildsNeverUpdate(t *testing.T) {
	u := testUpdater()
	u.Info.Channel = "dev"
	if res, err := u.Check(t.Context()); err != nil || res.Available {
		t.Fatal(res, err)
	}
}

func TestNewResultReportsEachInstallOnce(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	u := testUpdater()
	u.Info.Version = "0.2.0"
	root := filepath.Join(home, "Library", "Application Support", u.Info.Identifier, "stable")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(tx string, r NativeResult) {
		r.SchemaVersion, r.TransactionID, r.Identifier, r.Channel = 1, tx, u.Info.Identifier, u.Info.Channel
		if err := writeJSONAtomic(filepath.Join(root, ".electrobun-update-"+tx+".result.json"), r, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tx := "0123456789abcdef0123456789abcdef"
	write(tx, NativeResult{Success: false, Phase: "swapping", Message: "disk full", Version: "0.3.0", Hash: "bbbb"})

	r, err := u.NewResult()
	if err != nil || r == nil || r.Success || r.Phase != "swapping" || r.Version != "0.3.0" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ := u.NewResult(); r != nil {
		t.Fatal("reported twice")
	}

	// A success must describe the running build.
	tx2 := "fedcba9876543210fedcba9876543210"
	write(tx2, NativeResult{Success: true, Phase: "complete", Message: "done", Version: "0.2.0", Hash: "aaaa"})
	if r, _ := u.NewResult(); r == nil || !r.Success || r.TransactionID != tx2 {
		t.Fatalf("%+v", r)
	}
}

func TestNewResultIgnoresMalformedFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	u := testUpdater()
	root := filepath.Join(home, "Library", "Application Support", u.Info.Identifier, "stable")
	_ = os.MkdirAll(root, 0o755)
	name := filepath.Join(root, ".electrobun-update-0123456789abcdef0123456789abcdef.result.json")
	// success doesn't match phase, and an extra field
	_ = os.WriteFile(name, []byte(`{"schema_version":1,"transaction_id":"0123456789abcdef0123456789abcdef","success":true,"phase":"swapping","message":"x","identifier":"dev.foksa.usage-window-starter","channel":"stable","version":"0.3.0","hash":"bbbb","extra":1}`), 0o644)
	if r, err := u.NewResult(); r != nil || err != nil {
		t.Fatalf("%+v %v", r, err)
	}
}

// releaseServer serves one release to an updater that runs in a temporary home, with a
// stand-in for zig-zstd that copies the archive.
type releaseServer struct {
	u        *Updater
	manifest Manifest
	artifact http.HandlerFunc
}

func newReleaseServer(t *testing.T, running string) *releaseServer {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	s := &releaseServer{u: testUpdater(), manifest: goodManifest()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "-update.json") {
			_ = json.NewEncoder(w).Encode(s.manifest)
			return
		}
		s.artifact(w, r)
	}))
	t.Cleanup(srv.Close)
	s.u.Info.Version, s.u.Info.BaseURL, s.u.exeDir = running, srv.URL, t.TempDir()
	s.u.signatures = &fakeSignatures{team: testTeam}
	s.zstd(t, `cp "$3" "$5"`)
	return s
}

func (s *releaseServer) zstd(t *testing.T, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.u.exeDir, "zig-zstd"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (s *releaseServer) publish(version, hash, content string) {
	s.manifest.Version, s.manifest.Hash = version, hash
	s.artifact = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(content)) }
}

// download checks for and downloads the published release, which must be an update.
func (s *releaseServer) download(t *testing.T) {
	t.Helper()
	if res, err := s.u.Check(t.Context()); err != nil || !res.Available || res.Ready {
		t.Fatalf("precondition: %s should be downloadable: %+v %v", s.manifest.Version, res, err)
	}
	if err := s.u.Download(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := s.u.Waiting(); got != s.manifest.Version {
		t.Fatalf("waiting %q after downloading %s", got, s.manifest.Version)
	}
}

func TestOnlyAHigherVersionIsAnUpdate(t *testing.T) {
	cases := []struct {
		name, running, latest string
		available, refused    bool
	}{
		{"higher", "0.4.0", "0.5.0", true, false},
		{"higher patch", "0.4.0", "0.4.1", true, false},
		{"higher major, lower rest", "0.9.9", "1.0.0", true, false},
		{"compared as numbers", "0.9.0", "0.10.0", true, false},
		{"equal with another hash", "0.4.0", "0.4.0", false, false},
		{"lower", "0.5.0", "0.4.0", false, false},
		{"lower as numbers", "0.10.0", "0.9.0", false, false},
		{"two parts", "0.4.0", "0.5", false, true},
		{"four parts", "0.4.0", "0.5.0.1", false, true},
		{"suffix", "0.4.0", "0.5.0-beta", false, true},
		{"prefix", "0.4.0", "v0.5.0", false, true},
		{"sign", "0.4.0", "0.+5.0", false, true},
		{"empty part", "0.4.0", "1..0", false, true},
		{"running version doesn't parse", "dev", "0.5.0", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newReleaseServer(t, c.running)
			s.publish(c.latest, "bbbb", "new")
			if s.manifest.Hash == s.u.Info.Hash {
				t.Fatal("precondition: the hashes differ")
			}
			res, err := s.u.Check(t.Context())
			if (err != nil) != c.refused || res.Available != c.available {
				t.Fatalf("%+v %v", res, err)
			}
			if err := s.u.Download(t.Context()); (err == nil) != c.available {
				t.Fatalf("download: %v", err)
			}
		})
	}
}

func TestCheckComparesWithTheWaitingUpdate(t *testing.T) {
	cases := []struct {
		name, latest, hash string
		ready              bool
	}{
		{"same release", "0.4.0", "bbbb", true},
		{"same version, another hash", "0.4.0", "cccc", true},
		{"older than the waiting one", "0.3.5", "cccc", true},
		{"newer", "0.5.0", "cccc", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newReleaseServer(t, "0.3.0")
			s.publish("0.4.0", "bbbb", "old")
			s.download(t)
			s.publish(c.latest, c.hash, "new")
			res, err := s.u.Check(t.Context())
			if err != nil || !res.Available || res.Ready != c.ready {
				t.Fatalf("%+v %v", res, err)
			}
		})
	}
}

func TestWaitingUpdateMustBeNewerThanTheRunningVersion(t *testing.T) {
	s := newReleaseServer(t, "0.3.0")
	s.publish("0.4.0", "bbbb", "old")
	s.download(t)
	for _, running := range []string{"0.4.0", "0.5.0"} {
		s.u.Info.Version = running
		if got := s.u.Waiting(); got != "" {
			t.Errorf("%s: offered %s", running, got)
		}
		// There is no update helper in the temporary home, so nothing can start.
		if err := s.u.Apply(); err == nil || !strings.Contains(err.Error(), "not newer") {
			t.Errorf("%s: apply: %v", running, err)
		}
	}
}

func TestFailedDownloadLeavesTheWaitingUpdateUsable(t *testing.T) {
	failures := map[string]func(*testing.T, *releaseServer, context.CancelFunc){
		"server error": func(_ *testing.T, s *releaseServer, _ context.CancelFunc) {
			s.artifact = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }
		},
		"cut off": func(_ *testing.T, s *releaseServer, _ context.CancelFunc) {
			s.artifact = func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "1000")
				_, _ = w.Write([]byte("part"))
			}
		},
		"cancelled": func(_ *testing.T, s *releaseServer, cancel context.CancelFunc) {
			s.artifact = func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("part"))
				_ = http.NewResponseController(w).Flush()
				cancel()
				<-r.Context().Done()
			}
		},
		"bad archive": func(t *testing.T, s *releaseServer, _ context.CancelFunc) {
			s.zstd(t, `echo part > "$5"; exit 1`)
		},
	}
	for name, breakIt := range failures {
		t.Run(name, func(t *testing.T) {
			s := newReleaseServer(t, "0.3.0")
			s.publish("0.4.0", "bbbb", "old")
			s.download(t)
			before, root, err := s.u.prepared()
			if err != nil {
				t.Fatal(err)
			}

			s.publish("0.5.0", "cccc", "new")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			breakIt(t, s, cancel)
			if res, err := s.u.Check(t.Context()); err != nil || !res.Available || res.Ready {
				t.Fatalf("precondition: 0.5.0 should be downloadable: %+v %v", res, err)
			}
			if err := s.u.Download(ctx); err == nil {
				t.Fatal("precondition: the download should fail")
			}

			// prepared is what Apply installs from.
			after, _, err := s.u.prepared()
			if err != nil || after != before || after.Version != "0.4.0" {
				t.Errorf("record: %+v %v", after, err)
			}
			if data, err := os.ReadFile(after.RetainedTarPath); err != nil || string(data) != "old" {
				t.Errorf("archive: %q %v", data, err)
			}
			files, err := os.ReadDir(filepath.Join(root, "self-extraction"))
			if err != nil || len(files) != 2 {
				t.Errorf("only the record and its archive should be left: %v %v", files, err)
			}

			s.zstd(t, `cp "$3" "$5"`)
			s.publish("0.5.0", "cccc", "new")
			s.download(t) // and a later try replaces it
		})
	}
}
