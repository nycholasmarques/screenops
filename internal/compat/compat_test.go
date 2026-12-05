// Package compat checks that this build reads every file an earlier ScreenOps
// version wrote, including the 0.x development builds that preceded the first
// public release. testdata/<version>/ holds files written by that version's
// own code (profiles, monitor registry, export, settings, recovery snapshot,
// user templates) from the shared fake monitor setup; the monitor names and
// IDs in them were then replaced by the fictional ones of displaytest.
package compat

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
	"github.com/nycholasmarques/screenops/internal/settings"
	"github.com/nycholasmarques/screenops/internal/templates"
)

// What each version persisted.
var versions = []struct {
	name                       string
	profiles, settings, inputs bool
	hotkeys, templates         bool
}{
	{name: "v0.2.0"},
	{name: "v0.3.0", profiles: true},
	{name: "v0.4.0", profiles: true, settings: true},
	{name: "v0.5.0", profiles: true, settings: true, hotkeys: true},
	{name: "v0.6.0", profiles: true, settings: true, hotkeys: true, inputs: true},
	{name: "v0.7.0", profiles: true, settings: true, hotkeys: true, inputs: true, templates: true},
}

// copyDir gives each test a writable copy: loading must not depend on, or
// change, the checked-in files.
func copyDir(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", version))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFilesFromEarlierVersions(t *testing.T) {
	snap, err := display.NewManager(&displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range versions {
		t.Run(v.name, func(t *testing.T) {
			dir := copyDir(t, v.name)

			rec, err := recovery.Store{Dir: filepath.Join(dir, "recovery")}.Load()
			if err != nil || rec == nil || len(rec.Changes) != 1 || rec.Native.Platform != "fake" {
				t.Fatalf("recovery snapshot: %+v %v", rec, err)
			}
			if v.profiles {
				checkProfiles(t, dir, snap, v.inputs)
			}
			if v.settings {
				checkSettings(t, dir, v.hotkeys, v.inputs)
			}
			if v.templates {
				c, err := templates.Load(filepath.Join(dir, templates.DirName))
				if err != nil || len(c.Problems) != 0 || c.Templates[len(c.Templates)-1].ID != "night-2" {
					t.Fatalf("templates: %+v %v", c, err)
				}
			}
		})
	}
}

func checkProfiles(t *testing.T, dir string, snap display.Snapshot, inputs bool) {
	t.Helper()
	store := profiles.Store{Dir: dir}
	all, bad, err := store.List()
	if err != nil || len(bad) != 0 || len(all) != 2 {
		t.Fatalf("profiles: %d %v %v", len(all), bad, err)
	}
	var console profiles.Profile
	for _, e := range all {
		if e.ReadOnly {
			t.Fatalf("%s is read-only", e.Profile.Name)
		}
		if err := e.Profile.Validate(); err != nil {
			t.Fatalf("%s: %v", e.Profile.Name, err)
		}
		// The monitors are recognized as the same ones (identity unchanged).
		for _, m := range profiles.MatchProfile(e.Profile, snap).Matches {
			if m.Status != profiles.MatchExact {
				t.Fatalf("%s: %s is %s", e.Profile.Name, m.Display.Monitor.ID, m.Status)
			}
		}
		if e.Profile.Name == "Console" {
			console = e.Profile
		}
	}
	if console.UnlistedPolicy != profiles.UnlistedDisable || console.Description == "" {
		t.Fatalf("console: %+v", console)
	}
	withInput := 0
	for _, d := range console.Displays {
		if d.InputSource != nil && *d.InputSource == 0x11 {
			withInput++
		}
	}
	if (withInput == 1) != inputs {
		t.Fatalf("console input source: %d displays", withInput)
	}

	reg, err := store.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Find("Side"); err != nil {
		t.Fatalf("nickname: %v", err)
	}
	named := 0
	for _, k := range reg.Monitors {
		named += len(k.Inputs)
	}
	if (named == 1) != inputs {
		t.Fatalf("named inputs: %d", named)
	}

	ex, err := profiles.ReadExport(filepath.Join(dir, "export.json"))
	if err != nil || len(ex.Profiles) != 2 || len(ex.Monitors) == 0 {
		t.Fatalf("export: %+v %v", ex, err)
	}
	if _, err := store.Conflicts(ex); err != nil {
		t.Fatal(err)
	}

	// Saving with this build and reading back keeps everything.
	if err := store.Save(console); err != nil {
		t.Fatal(err)
	}
	again, err := store.Find(console.ID)
	if err != nil || !reflect.DeepEqual(again.Profile.Displays, console.Displays) {
		t.Fatalf("profile round trip: %v\n%+v\n%+v", err, again.Profile.Displays, console.Displays)
	}
	if err := store.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	reg2, err := store.LoadRegistry()
	if err != nil || !reflect.DeepEqual(reg2.Monitors, reg.Monitors) {
		t.Fatalf("registry round trip: %v", err)
	}
}

func checkSettings(t *testing.T, dir string, hotkeys, inputs bool) {
	t.Helper()
	st := settings.Store{Dir: dir}
	s, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != settings.ThemeLight || s.ConfirmTimeoutSeconds != 30 || len(s.Favorites) != 1 {
		t.Fatalf("settings: %+v", s)
	}
	if s.Language != settings.LanguageSystem { // written before the language setting existed
		t.Fatalf("language: %q", s.Language)
	}
	wantSwitcher := settings.DefaultSwitcherHotkey // a file without hotkeys gets the default
	if hotkeys {
		wantSwitcher = "Ctrl+Alt+K"
		if !s.QuitOnClose || s.ProfileHotkeys[s.Favorites[0]] != "Ctrl+Alt+2" {
			t.Fatalf("hotkeys: %+v", s)
		}
	}
	if s.SwitcherHotkey != wantSwitcher || s.ExperimentalInputSwitching != inputs {
		t.Fatalf("settings: %+v", s)
	}
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	if s2, err := st.Load(); err != nil || !reflect.DeepEqual(s2, s) {
		t.Fatalf("settings round trip: %+v %v", s2, err)
	}
}
