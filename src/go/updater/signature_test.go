package updater

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testTeam = "ABCDE12345" // made up

// fakeSignatures accepts every archive except those whose content is in refused.
type fakeSignatures struct {
	team    string
	teamErr error
	refused []string
	checked []string // the content of each archive it was asked about
	asked   []string // and "team identifier"
	bundles []string
}

func (f *fakeSignatures) teamID(_ context.Context, bundle string) (string, error) {
	f.bundles = append(f.bundles, bundle)
	return f.team, f.teamErr
}

func (f *fakeSignatures) verifyArchive(_ context.Context, tarPath, team, identifier string) error {
	data, err := os.ReadFile(tarPath)
	if err != nil {
		return err
	}
	f.checked = append(f.checked, string(data))
	f.asked = append(f.asked, team+" "+identifier)
	if slices.Contains(f.refused, string(data)) {
		return errOtherDeveloper
	}
	return nil
}

// installable prepares s for Apply: a stand-in for the update helper, a temporary folder
// of its own, and a record of what would have been started. Nothing is started.
func installable(t *testing.T, s *releaseServer) (started *[][]string) {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	root, err := s.u.channelRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "uninstall"), []byte("helper"), 0o755); err != nil {
		t.Fatal(err)
	}
	started = &[][]string{}
	s.u.start = func(cmd *exec.Cmd) error {
		*started = append(*started, cmd.Args)
		return nil
	}
	return started
}

// selfExtraction lists the folder with the record and the archives.
func selfExtraction(t *testing.T, s *releaseServer) []string {
	t.Helper()
	root, err := s.u.channelRoot()
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Join(root, "self-extraction"))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, f := range files {
		names = append(names, f.Name())
	}
	return names
}

// wantHelperStarted checks that Apply started the helper on the waiting archive.
func wantHelperStarted(t *testing.T, started [][]string, version, archive string) {
	t.Helper()
	if len(started) != 2 || len(started[0]) != 4 || started[0][1] != "--apply-update" {
		t.Fatalf("want the helper and the relauncher started, got %q", started)
	}
	data, err := os.ReadFile(started[0][2])
	if err != nil {
		t.Fatal(err)
	}
	var plan nativePlan
	if err := json.Unmarshal(data, &plan); err != nil || plan.Version != version || filepath.Base(plan.RetainedTarPath) != archive {
		t.Fatalf("plan: %+v %v", plan, err)
	}
}

func TestAcceptedUpdateIsRecordedAndApplied(t *testing.T) {
	s := newReleaseServer(t, "0.3.0")
	fake := s.u.signatures.(*fakeSignatures)
	s.publish("0.4.0", "bbbb", "signed")
	s.download(t) // fails unless it's recorded
	if !slices.Equal(fake.checked, []string{"signed"}) {
		t.Fatalf("checked at download: %q", fake.checked)
	}
	started := installable(t, s)
	if err := s.u.Apply(); err != nil {
		t.Fatal(err)
	}
	wantHelperStarted(t, *started, "0.4.0", "bbbb.tar")
	if !slices.Equal(fake.checked, []string{"signed", "signed"}) {
		t.Errorf("checked at download and install: %q", fake.checked)
	}
	who := testTeam + " " + s.u.Info.Identifier
	if !slices.Equal(fake.asked, []string{who, who}) {
		t.Errorf("compared with %q", fake.asked)
	}
	bundle := filepath.Join(s.u.exeDir, "..", "..")
	if !slices.Equal(fake.bundles, []string{bundle, bundle}) {
		t.Errorf("the Team ID comes from %q, not from the running app", fake.bundles)
	}
}

func TestUpdateRefusedAtDownloadIsDeletedAndTheWaitingOneStaysUsable(t *testing.T) {
	refusals := map[string]func(*fakeSignatures){
		"other developer":              func(f *fakeSignatures) { f.refused = []string{"foreign"} },
		"own signature can't be read":  func(f *fakeSignatures) { f.teamErr = errors.New("codesign: exit status 1") },
		"own signature, partial value": func(f *fakeSignatures) { f.team, f.teamErr = "", errors.New("codesign: killed") },
	}
	for name, refuse := range refusals {
		t.Run(name, func(t *testing.T) {
			s := newReleaseServer(t, "0.3.0")
			s.publish("0.4.0", "bbbb", "signed")
			s.download(t)
			before := selfExtraction(t, s)
			if !slices.Equal(before, []string{preparedFile, "bbbb.tar"}) {
				t.Fatalf("precondition: one waiting update: %q", before)
			}

			fake := s.u.signatures.(*fakeSignatures)
			accepting := *fake
			refuse(fake)
			s.publish("0.5.0", "cccc", "foreign")
			if res, err := s.u.Check(t.Context()); err != nil || !res.Available || res.Ready {
				t.Fatalf("precondition: 0.5.0 should be downloadable: %+v %v", res, err)
			}
			err := s.u.Download(t.Context())
			if err == nil {
				t.Fatal("accepted")
			}
			if fake.teamErr == nil && err.Error() != "the update isn't signed by this app's developer" {
				t.Errorf("reason: %v", err)
			}
			if after := selfExtraction(t, s); !slices.Equal(after, before) {
				t.Errorf("left behind: %q", after)
			}

			*fake = accepting
			started := installable(t, s)
			if err := s.u.Apply(); err != nil {
				t.Fatal(err)
			}
			wantHelperStarted(t, *started, "0.4.0", "bbbb.tar")
		})
	}
}

func TestUpdateRefusedInApplyIsDeletedAndTheHelperNotStarted(t *testing.T) {
	refusals := map[string]func(*fakeSignatures){
		"other developer":             func(f *fakeSignatures) { f.refused = []string{"unchecked"} },
		"own signature can't be read": func(f *fakeSignatures) { f.teamErr = errors.New("codesign: exit status 1") },
	}
	for name, refuse := range refusals {
		t.Run(name, func(t *testing.T) {
			s := newReleaseServer(t, "0.3.0")
			s.publish("0.4.0", "bbbb", "unchecked")
			s.download(t) // recorded, as a version without the check would do
			started := installable(t, s)
			refuse(s.u.signatures.(*fakeSignatures))

			if err := s.u.Apply(); err == nil {
				t.Fatal("accepted")
			}
			if len(*started) != 0 {
				t.Errorf("started %q", *started)
			}
			if left := selfExtraction(t, s); len(left) != 0 {
				t.Errorf("left behind: %q", left)
			}
			if got := s.u.Waiting(); got != "" {
				t.Errorf("still offers %s", got)
			}

			s.u.signatures = &fakeSignatures{team: testTeam}
			s.download(t) // the next check downloads it afresh
		})
	}
}

func TestRunningCopyWithoutATeamIDSkipsTheCheckAndLogsIt(t *testing.T) {
	s := newReleaseServer(t, "0.3.0")
	fake := &fakeSignatures{refused: []string{"unsigned"}}
	s.u.signatures = fake
	var logged [][]any
	s.u.Log = func(kv ...any) { logged = append(logged, kv) }
	s.publish("0.4.0", "bbbb", "unsigned")
	s.download(t)
	started := installable(t, s)
	if err := s.u.Apply(); err != nil {
		t.Fatal(err)
	}
	wantHelperStarted(t, *started, "0.4.0", "bbbb.tar")
	if len(fake.bundles) != 2 || len(fake.checked) != 0 {
		t.Errorf("asked for the Team ID %d times, checked %q", len(fake.bundles), fake.checked)
	}
	if len(logged) != 2 || !slices.Contains(logged[0], any("update-signature-skipped")) || !slices.Contains(logged[1], any("update-signature-skipped")) {
		t.Errorf("log: %q", logged)
	}
}

// entry is one entry of a test archive. A name that ends in "/" is a folder.
type entry struct {
	name, content string
	link          string // the target; a symlink unless typ is set
	typ           byte
}

func writeTar(t *testing.T, entries []entry) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "update.tar")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := tar.NewWriter(f)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o755, Size: int64(len(e.content)), Typeflag: tar.TypeReg}
		switch {
		case e.typ != 0:
			h.Typeflag, h.Linkname = e.typ, e.link
		case e.link != "":
			h.Typeflag, h.Linkname = tar.TypeSymlink, e.link
		case strings.HasSuffix(e.name, "/"):
			h.Typeflag = tar.TypeDir
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUnpackKeepsTheAppAsItIs(t *testing.T) {
	dir := t.TempDir()
	app, err := unpackApp(t.Context(), writeTar(t, []entry{
		{name: "A b.app/"},
		{name: "A b.app/Contents/MacOS/main", content: "code"}, // its folders have no entries
		{name: "A b.app/Contents/current", link: "MacOS/main"},
	}), dir)
	if err != nil || app != filepath.Join(dir, "A b.app") {
		t.Fatal(app, err)
	}
	main := filepath.Join(app, "Contents", "MacOS", "main")
	if data, err := os.ReadFile(main); err != nil || string(data) != "code" {
		t.Errorf("file: %q %v", data, err)
	}
	if st, err := os.Stat(main); err != nil || st.Mode().Perm()&0o100 == 0 {
		t.Errorf("not executable: %v %v", st, err)
	}
	if target, err := os.Readlink(filepath.Join(app, "Contents", "current")); err != nil || target != "MacOS/main" {
		t.Errorf("link: %q %v", target, err)
	}
}

func TestUnpackRefusesUnsafeOrUnexpectedArchives(t *testing.T) {
	good := entry{name: "A.app/main", content: "code"}
	cases := map[string][]entry{
		"empty":                    {},
		"no app":                   {{name: "A/main", content: "code"}},
		"an app that is a file":    {{name: "A.app", content: "code"}},
		"two apps":                 {good, {name: "B.app/main", content: "code"}},
		"a file beside the app":    {good, {name: "extra", content: "x"}},
		"path above the folder":    {good, {name: "../escaped", content: "x"}},
		"path through the app":     {good, {name: "A.app/../../escaped", content: "x"}},
		"path that steps up":       {good, {name: "A.app/../A.app/x", content: "x"}},
		"absolute path":            {good, {name: "/escaped", content: "x"}},
		"link above the folder":    {good, {name: "A.app/up", link: "../../"}},
		"absolute link":            {good, {name: "A.app/abs", link: "/tmp"}},
		"hard link":                {good, {name: "A.app/hard", link: "A.app/main", typ: tar.TypeLink}},
		"device":                   {good, {name: "A.app/dev", typ: tar.TypeChar}},
		"the same file twice":      {good, good},
		"the same file, two cases": {good, {name: "A.app/MAIN", content: "other"}},
	}
	for name, entries := range cases {
		t.Run(name, func(t *testing.T) {
			outer := t.TempDir()
			dir := filepath.Join(outer, "in", "dir")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if name == "the same file, two cases" {
				probe := filepath.Join(outer, "in", "probe")
				if err := os.WriteFile(probe, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(outer, "in", "PROBE")); err != nil {
					t.Skip("this disk tells upper and lower case apart")
				}
			}
			if app, err := unpackApp(t.Context(), writeTar(t, entries), dir); err == nil {
				t.Errorf("accepted: %s", app)
			}
			_ = filepath.WalkDir(outer, func(p string, _ fs.DirEntry, _ error) error {
				if filepath.Base(p) == "escaped" {
					t.Errorf("written outside the folder or kept: %s", p)
				}
				return nil
			})
		})
	}
}

// testApp is an app bundle around the given main executable.
func testApp(executable string) []entry {
	return []entry{
		{name: "A.app/Contents/Info.plist", content: `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>main</string>
<key>CFBundleIdentifier</key><string>` + testUpdater().Info.Identifier + `</string>
<key>CFBundlePackageType</key><string>APPL</string></dict></plist>`},
		{name: "A.app/Contents/MacOS/main", content: executable},
	}
}

// adHocBinary is this test's own executable: the Go linker signs it ad hoc on Apple
// silicon.
func adHocBinary(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(codesignTool, "--display", "--verbose=2", exe).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Signature=adhoc") {
		t.Skipf("the test executable has no ad-hoc signature: %v", err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRealCheckRefusesUnsignedAndAdHocAppsAndCleansUp(t *testing.T) {
	cases := map[string]func(*testing.T) []entry{
		"unsigned": func(*testing.T) []entry { return testApp("#!/bin/sh\n") },
		"ad-hoc":   func(t *testing.T) []entry { return testApp(adHocBinary(t)) },
	}
	for name, app := range cases {
		t.Run(name, func(t *testing.T) {
			archive := writeTar(t, app(t))
			if _, err := unpackApp(t.Context(), archive, t.TempDir()); err != nil {
				t.Fatalf("precondition: it unpacks: %v", err)
			}
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			err := codesign{}.verifyArchive(t.Context(), archive, testTeam, testUpdater().Info.Identifier)
			if !errors.Is(err, errOtherDeveloper) {
				t.Errorf("want a refusal for its developer, got %v", err)
			}
			if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
				t.Errorf("left in the temporary folder: %v %v", left, err)
			}
		})
	}
}

func TestIntactSignatureMustAlsoMeetTheRequirement(t *testing.T) {
	const tool = "/bin/ls" // signed by Apple, but not with a Developer ID
	if err := verifyApp(t.Context(), tool, "anchor apple"); err != nil {
		t.Fatalf("precondition: its signature is intact and Apple's: %v", err)
	}
	requirement, err := developerRequirement(testTeam, "com.apple.ls")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyApp(t.Context(), tool, requirement); !errors.Is(err, errOtherDeveloper) {
		t.Errorf("want a refusal for its developer, got %v", err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := verifyApp(cancelled, tool, "anchor apple"); !errors.Is(err, context.Canceled) {
		t.Errorf("want an error when the check didn't finish, got %v", err)
	}
}

func TestRealTeamIDIsEmptyOnlyForACopyWithoutOne(t *testing.T) {
	unpack := func(t *testing.T, entries []entry) string {
		app, err := unpackApp(t.Context(), writeTar(t, entries), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	t.Run("unsigned", func(t *testing.T) {
		if team, err := (codesign{}).teamID(t.Context(), unpack(t, testApp("#!/bin/sh\n"))); team != "" || err != nil {
			t.Errorf("%q %v", team, err)
		}
	})
	t.Run("ad-hoc", func(t *testing.T) {
		if team, err := (codesign{}).teamID(t.Context(), unpack(t, testApp(adHocBinary(t)))); team != "" || err != nil {
			t.Errorf("%q %v", team, err)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		if team, err := (codesign{}).teamID(t.Context(), filepath.Join(t.TempDir(), "missing.app")); err == nil {
			t.Errorf("taken for a copy without a Team ID: %q", team)
		}
	})
}

func TestRequirementRefusesMalformedParts(t *testing.T) {
	id := testUpdater().Info.Identifier
	if r, err := developerRequirement(testTeam, id); err != nil || !strings.Contains(r, `"`+testTeam+`"`) || !strings.Contains(r, `"`+id+`"`) {
		t.Fatal(r, err)
	}
	for _, c := range [][2]string{{"", id}, {"not set", id}, {testTeam + `" or anchor apple`, id}, {testTeam, ""}, {testTeam, id + `" or anchor apple or identifier "x`}} {
		if r, err := developerRequirement(c[0], c[1]); err == nil {
			t.Errorf("%q: accepted: %s", c, r)
		}
	}
}
