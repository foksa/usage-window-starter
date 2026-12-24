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
		eligible     bool
		configExists bool
		launchAtOn   bool
		wantShow     bool
		wantMark     bool
	}{
		{"marker present", true, true, true, false, false, false},
		{"not eligible, updated and off", false, false, true, false, false, false},
		{"not eligible, start at login on", false, false, true, true, false, false},
		{"not eligible, fresh install", false, false, false, false, false, false},
		{"fresh install", false, true, false, false, false, true},
		{"already on", false, true, true, true, false, true},
		{"updated and off", false, true, true, false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecideLoginHint(tc.marker, tc.eligible, tc.configExists, tc.launchAtOn)
			if got.Show != tc.wantShow || got.Mark != tc.wantMark {
				t.Fatalf("%+v, want show=%v mark=%v", got, tc.wantShow, tc.wantMark)
			}
		})
	}
}

func TestLoginHintEligible(t *testing.T) {
	cases := []struct {
		name     string
		inBundle bool
		channel  string
		want     bool
	}{
		{"not a bundle", false, "stable", false},
		// A real dev bundle has a numeric version and no "dev" version string.
		{"dev channel with a numeric version", true, "dev", false},
		{"no channel", true, "", false},
		{"stable bundle", true, "stable", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LoginHintEligible(tc.inBundle, tc.channel); got != tc.want {
				t.Fatalf("LoginHintEligible(%v, %q) = %v, want %v", tc.inBundle, tc.channel, got, tc.want)
			}
		})
	}
}

func TestMarkLoginHintDoneOnlyWhenEligible(t *testing.T) {
	setup(t)
	if LoginHintDone() {
		t.Fatal("precondition: a fresh home should have no marker")
	}
	if err := MarkLoginHintDone(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(loginHintDoneFile()); err == nil {
		t.Fatal("an ineligible build created the marker")
	}
	if err := MarkLoginHintDone(true); err != nil {
		t.Fatal(err)
	}
	if !LoginHintDone() {
		t.Fatal("eligible build did not write the marker")
	}
}

func TestLoginHintStaysHiddenAfterHandling(t *testing.T) {
	setup(t)
	before := DecideLoginHint(LoginHintDone(), true, true, false)
	if !before.Show {
		t.Fatalf("precondition: before handling, an updated app with start at login off should show the line: %+v", before)
	}
	if err := MarkLoginHintDone(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(HomeDir, "login-hint-done")); err != nil {
		t.Fatal("marker not written:", err)
	}
	after := DecideLoginHint(LoginHintDone(), true, true, false)
	if after.Show || after.Mark {
		t.Fatalf("after handling, a new startup decision should show no line and write nothing: %+v", after)
	}
}
