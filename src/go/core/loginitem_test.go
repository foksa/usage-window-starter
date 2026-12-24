package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoginHintDecision(t *testing.T) {
	cases := []struct {
		name         string
		marker       bool
		inBundle     bool
		version      string
		configExists bool
		launchAtOn   bool
		wantShow     bool
		wantMark     bool
	}{
		{"marker present", true, true, "0.5.0", true, false, false, false},
		{"not a bundle", false, false, "0.5.0", true, false, false, false},
		{"dev", false, true, "dev", true, false, false, false},
		{"fresh install", false, true, "0.5.0", false, false, false, true},
		{"already on", false, true, "0.5.0", true, true, false, true},
		{"updated and off", false, true, "0.5.0", true, false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecideLoginHint(tc.marker, tc.inBundle, tc.version, tc.configExists, tc.launchAtOn)
			if got.Show != tc.wantShow || got.Mark != tc.wantMark {
				t.Fatalf("%+v, want show=%v mark=%v", got, tc.wantShow, tc.wantMark)
			}
		})
	}
}

func TestLoginHintStaysHiddenAfterHandling(t *testing.T) {
	setup(t)
	before := DecideLoginHint(LoginHintDone(), true, "0.5.0", true, false)
	if !before.Show {
		t.Fatalf("precondition: before handling, an updated app with start at login off should show the line: %+v", before)
	}
	if err := MarkLoginHintDone(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(HomeDir, "login-hint-done")); err != nil {
		t.Fatal("marker not written:", err)
	}
	after := DecideLoginHint(LoginHintDone(), true, "0.5.0", true, false)
	if after.Show || after.Mark {
		t.Fatalf("after handling, a new startup decision should show no line and write nothing: %+v", after)
	}
}
