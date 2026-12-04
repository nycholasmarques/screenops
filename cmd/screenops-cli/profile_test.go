package main

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

type profileRig struct {
	prov *displaytest.Provider
	ch   *displaytest.Changer
	env  cliEnv
	out  *bytes.Buffer
}

func newProfileRig(t *testing.T) *profileRig {
	t.Helper()
	r := &profileRig{prov: &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}, out: &bytes.Buffer{}}
	r.ch = &displaytest.Changer{P: r.prov}
	mgr := display.NewManager(r.prov)
	lock := func(string) (func() error, error) { return func() error { return nil }, nil }
	a := recovery.NewApplier(mgr, r.ch, recovery.Store{Dir: t.TempDir()}, lock, nil, "test")
	r.env = cliEnv{w: r.out, mgr: mgr, applier: a, store: profiles.Store{Dir: t.TempDir()},
		cf: changeFlags{timeout: time.Minute, orientation: -1}, pf: profileFlags{unlisted: "preserve"}}
	return r
}

func (r *profileRig) run(t *testing.T, input string, pf profileFlags, args ...string) error {
	t.Helper()
	r.out.Reset()
	r.env.in = bufio.NewReader(strings.NewReader(input))
	if pf.unlisted == "" {
		pf.unlisted = "preserve"
	}
	r.env.pf = pf
	return cmdProfile(r.env, args)
}

func TestProfileCreateListMatchApply(t *testing.T) {
	r := newProfileRig(t)
	if err := r.run(t, "", profileFlags{}, "create"); !errors.Is(err, errUsage) {
		t.Fatalf("create without --from-current: %v", err)
	}
	if err := r.run(t, "", profileFlags{fromCurrent: true, name: "Desktop"}, "create"); err != nil {
		t.Fatal(err)
	}
	if err := r.run(t, "", profileFlags{}, "match"); err != nil || !strings.Contains(r.out.String(), "Current profile: Desktop") {
		t.Fatalf("match: %v\n%s", err, r.out.String())
	}

	// Change the "hardware": the Beta goes to 60 Hz. Desktop is no longer current.
	r60 := display.Rational{Numerator: 60, Denominator: 1}
	r.prov.Snap.Monitors[1].Refresh = &r60
	if err := r.run(t, "", profileFlags{}, "list"); err != nil || strings.Contains(r.out.String(), "*  Desktop") {
		t.Fatalf("list after change: %v\n%s", err, r.out.String())
	}

	// Apply and confirm in the terminal.
	if err := r.run(t, "y\n", profileFlags{}, "apply", "desktop"); err != nil {
		t.Fatalf("apply: %v\n%s", err, r.out.String())
	}
	if r.ch.Applied != 1 || r.ch.Persisted != 1 || !strings.Contains(r.out.String(), "refresh 60 Hz -> 165 Hz") {
		t.Fatalf("applied=%d persisted=%d\n%s", r.ch.Applied, r.ch.Persisted, r.out.String())
	}
	if err := r.run(t, "", profileFlags{}, "apply", "Desktop"); err != nil || !strings.Contains(r.out.String(), "already the current configuration") {
		t.Fatalf("second apply: %v\n%s", err, r.out.String())
	}
}

func TestProfileApplyMissingAndProbable(t *testing.T) {
	r := newProfileRig(t)
	// Save a layout with the Gamma enabled.
	r.prov.Snap.Monitors[2].State = display.StateActive
	r.prov.Snap.Monitors[2].Bounds = &display.Rect{X: 0, Y: -1080, Width: 1920, Height: 1080}
	r.prov.Snap.Monitors[2].Resolution = &display.Size{Width: 1920, Height: 1080}
	o := display.Orientation(0)
	rate := display.Rational{Numerator: 60, Denominator: 1}
	r.prov.Snap.Monitors[2].Orientation, r.prov.Snap.Monitors[2].Refresh = &o, &rate
	if err := r.run(t, "", profileFlags{fromCurrent: true, name: "All"}, "create"); err != nil {
		t.Fatal(err)
	}

	// Gamma on another input: refused, then applied partially (nothing to do for the rest).
	r.prov.Snap.Monitors = r.prov.Snap.Monitors[:2]
	if err := r.run(t, "", profileFlags{}, "apply", "All"); !errors.Is(err, profiles.ErrIncompatible) {
		t.Fatalf("missing Gamma must refuse: %v", err)
	}

	// Gamma back on another port (weak identity): probable, declined → nothing applied.
	gamma := displaytest.ReferenceSetup()[2]
	gamma.Identity.DeviceInstance = `DISPLAY\GMA3C24\9`
	r.prov.Snap.Monitors = append(r.prov.Snap.Monitors, gamma)
	if err := r.run(t, "n\n", profileFlags{}, "apply", "All"); !errors.Is(err, profiles.ErrNotConfirmed) {
		t.Fatalf("declined probable: %v\n%s", err, r.out.String())
	}
	if r.ch.Applied != 0 {
		t.Fatal("nothing may be applied before the user confirms the monitor")
	}
	// Accepted → applied (Gamma enabled) and kept.
	if err := r.run(t, "y\ny\n", profileFlags{}, "apply", "All"); err != nil {
		t.Fatalf("accepted probable: %v\n%s", err, r.out.String())
	}
	if r.ch.Applied != 1 || !strings.Contains(r.out.String(), "GAMMA 24G") {
		t.Fatalf("applied=%d\n%s", r.ch.Applied, r.out.String())
	}
}

func TestProfileRenameDuplicateDelete(t *testing.T) {
	r := newProfileRig(t)
	if err := r.run(t, "", profileFlags{fromCurrent: true, name: "Work"}, "create"); err != nil {
		t.Fatal(err)
	}
	if err := r.run(t, "", profileFlags{}, "duplicate", "Work", "Hybrid"); err != nil {
		t.Fatal(err)
	}
	if err := r.run(t, "", profileFlags{}, "rename", "Hybrid", "work"); !errors.Is(err, profiles.ErrInvalidProfile) {
		t.Fatalf("rename to an existing name must fail: %v", err)
	}
	if err := r.run(t, "n\n", profileFlags{}, "delete", "Hybrid"); err != nil || !strings.Contains(r.out.String(), "Not deleted") {
		t.Fatalf("declined delete: %v", err)
	}
	if err := r.run(t, "", profileFlags{yes: true}, "delete", "Hybrid"); err != nil {
		t.Fatal(err)
	}
	if err := r.run(t, "", profileFlags{}, "show", "Hybrid"); !errors.Is(err, profiles.ErrNotFound) {
		t.Fatalf("deleted profile: %v", err)
	}
}

func TestProfileExportImport(t *testing.T) {
	r := newProfileRig(t)
	if err := r.run(t, "", profileFlags{fromCurrent: true, name: "Desktop"}, "create"); err != nil {
		t.Fatal(err)
	}
	file := t.TempDir() + `\export.json`
	if err := r.run(t, "", profileFlags{}, "export", file); err != nil || !strings.Contains(r.out.String(), "Exported 1") {
		t.Fatalf("export: %v %s", err, r.out.String())
	}
	if err := r.run(t, "", profileFlags{}, "import", file); !errors.Is(err, profiles.ErrConflict) {
		t.Fatalf("import over itself must report the conflict: %v", err)
	}
	if err := r.run(t, "", profileFlags{onConflict: "bogus"}, "import", file); !errors.Is(err, errUsage) {
		t.Fatalf("bad policy: %v", err)
	}
	if err := r.run(t, "", profileFlags{onConflict: "rename"}, "import", file); err != nil || !strings.Contains(r.out.String(), "renamed: Desktop (2)") {
		t.Fatalf("rename: %v %s", err, r.out.String())
	}
}
