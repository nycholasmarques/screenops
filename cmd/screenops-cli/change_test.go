package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/recovery"
)

func TestParseMode(t *testing.T) {
	s, hz, err := parseMode("3440x1440@144.5")
	if err != nil || *s != (display.Size{Width: 3440, Height: 1440}) || *hz != 144.5 {
		t.Fatalf("got %v %v %v", s, hz, err)
	}
	if s, hz, err := parseMode("1920X1080"); err != nil || s.Width != 1920 || hz != nil {
		t.Fatalf("got %v %v %v", s, hz, err)
	}
	for _, bad := range []string{"", "1920", "axb", "1920x1080@", "0x0"} {
		if _, _, err := parseMode(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestChangeFromFlags(t *testing.T) {
	if _, err := changeFromFlags("X", changeFlags{orientation: -1}); err == nil {
		t.Error("empty change must fail")
	}
	if _, err := changeFromFlags("X", changeFlags{enable: true, disable: true, orientation: -1}); err == nil {
		t.Error("enable+disable must fail")
	}
	d, err := changeFromFlags("X", changeFlags{disable: true, orientation: 90, position: "-1440,0"})
	if err != nil {
		t.Fatal(err)
	}
	c := d.Monitors[0]
	if *c.Enabled || *c.Orientation != 90 || *c.Position != (display.Point{X: -1440, Y: 0}) {
		t.Fatalf("%+v", c)
	}
}

func newTestApplier(t *testing.T) (*recovery.Applier, *displaytest.Changer, string) {
	t.Helper()
	prov := &displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}
	ch := &displaytest.Changer{P: prov}
	mgr := display.NewManager(prov)
	held := false
	lock := func(string) (func() error, error) {
		if held {
			return nil, recovery.ErrLockHeld
		}
		held = true
		return func() error { held = false; return nil }, nil
	}
	a := recovery.NewApplier(mgr, ch, recovery.Store{Dir: t.TempDir()}, lock, nil, "test")
	s, _ := mgr.Snapshot(context.Background())
	for _, m := range s.Monitors {
		if m.Identity.ManufacturerID == "BTA" {
			return a, ch, m.ID
		}
	}
	t.Fatal("no Beta")
	return nil, nil, ""
}

func TestRunChangeConfirmInTerminal(t *testing.T) {
	a, ch, id := newTestApplier(t)
	d, _ := changeFromFlags(id, changeFlags{disable: true, orientation: -1})
	var out bytes.Buffer
	if err := runChange(context.Background(), strings.NewReader("y\n"), &out, a, d, changeFlags{timeout: time.Minute}, false); err != nil {
		t.Fatal(err)
	}
	if ch.Persisted != 1 || !strings.Contains(out.String(), "Kept and saved") {
		t.Fatalf("not confirmed: %s", out.String())
	}
}

func TestRunChangeRefuseAndTimeout(t *testing.T) {
	a, ch, id := newTestApplier(t)
	d, _ := changeFromFlags(id, changeFlags{disable: true, orientation: -1})
	var out bytes.Buffer
	if err := runChange(context.Background(), strings.NewReader("n\n"), &out, a, d, changeFlags{timeout: time.Minute}, false); !errors.Is(err, errNotConfirmed) {
		t.Fatalf("refuse: %v", err)
	}
	// Empty stdin (EOF): nobody answers, the timeout rolls back.
	if err := runChange(context.Background(), strings.NewReader(""), &out, a, d, changeFlags{timeout: 50 * time.Millisecond}, false); !errors.Is(err, errNotConfirmed) {
		t.Fatalf("timeout: %v", err)
	}
	if ch.Restored != 2 || ch.Persisted != 0 {
		t.Fatalf("restored=%d persisted=%d", ch.Restored, ch.Persisted)
	}
}

func TestRunChangeDryRun(t *testing.T) {
	a, ch, id := newTestApplier(t)
	d, _ := changeFromFlags(id, changeFlags{disable: true, orientation: -1})
	var out bytes.Buffer
	if err := runChange(context.Background(), strings.NewReader(""), &out, a, d, changeFlags{dryRun: true}, false); err != nil {
		t.Fatal(err)
	}
	if ch.Applied != 0 || !strings.Contains(out.String(), "nothing was applied") {
		t.Fatalf("dry run applied something: %s", out.String())
	}
}
