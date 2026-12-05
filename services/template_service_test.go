package services

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/display/displaytest"
	"github.com/nycholasmarques/screenops/internal/profiles"
)

func TestTemplateCatalog(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewTemplateService(dir, profiles.Store{Dir: t.TempDir()}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c, err := s.Catalog(2)
	if err != nil {
		t.Fatal(err)
	}
	if c.Templates[0].ID != "desktop-2" || c.Templates[3].ID != "desktop-3" || len(c.Problems) != 1 || c.Folder != dir {
		t.Fatalf("%+v", c)
	}
	if c3, _ := s.Catalog(3); c3.Templates[0].ID != "desktop-3" {
		t.Fatalf("3 monitors first: %s", c3.Templates[0].ID)
	}
	w := c.Templates[1] // work-2
	if w.Slots[1].ThisPC || w.Slots[1].Enabled || w.Slots[1].Device != "Work computer" || !w.Slots[0].ThisPC {
		t.Fatalf("%+v", w.Slots)
	}
}

func TestTemplateNamedInputs(t *testing.T) {
	ctx := context.Background()
	store := profiles.Store{Dir: t.TempDir()}
	snap, err := display.NewManager(&displaytest.Provider{Snap: display.Snapshot{Monitors: displaytest.ReferenceSetup()}}).Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := store.LoadRegistry()
	reg.Observe(snap, time.Now())
	alpha, gamma := snap.Monitors[0].ID, snap.Monitors[2].ID
	if err := reg.SetInputName(alpha, 0x11, "Game"); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetInputName(gamma, 0x11, "Notebook"); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetInputsUnsupported(gamma, true); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	prefs, _, _ := newTestSettings(t)
	s := NewTemplateService(t.TempDir(), store, prefs, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if m, err := s.NamedInputs(ctx); err != nil || len(m) != 0 {
		t.Fatalf("off in Settings: %v %v", m, err)
	}
	if _, err := prefs.SetExperimentalInputSwitching(true); err != nil {
		t.Fatal(err)
	}
	m, err := s.NamedInputs(ctx)
	if err != nil || len(m) != 1 || len(m[alpha]) != 1 || m[alpha][0].Name != "Game" {
		t.Fatalf("%v %v", m, err)
	}
}

// "Save as template" keeps roles only, no monitor identity.
func TestSaveFromProfileHasNoIdentity(t *testing.T) {
	ctx := context.Background()
	ps := newTestProfiles(t)
	desk, err := ps.CreateFromCurrent(ctx, "Desktop", "", "")
	if err != nil {
		t.Fatal(err)
	}
	l, err := ps.ProfileLayout(ctx, desk.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Console: the first monitor shows the Game, the second is primary, the third is off.
	game := uint8(0x11)
	edits := editsFrom(l)
	edits[0].Enabled, edits[0].Primary, edits[0].InputSource = false, false, &game
	edits[1].Primary = true
	edits[2].Enabled, edits[2].Primary = false, false
	v, err := ps.CreateFromTemplate(ctx, "Console", "", "disable", edits)
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := ps.store.LoadRegistry()
	if err := reg.SetInputName(l.Monitors[0].MonitorID, 0x11, "Game"); err != nil {
		t.Fatal(err)
	}
	if err := ps.store.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s := NewTemplateService(dir, ps.store, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	saved, err := s.SaveFromProfile(v.ID, "My console", "Game on the big one")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(saved.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range l.Monitors {
		for _, word := range []string{m.MonitorID, m.Label, `"x"`, `"width"`, "identity"} {
			if word != "" && strings.Contains(string(data), word) {
				t.Fatalf("template contains %q:\n%s", word, data)
			}
		}
	}
	c, err := s.Catalog(3)
	if err != nil || len(c.Problems) != 0 {
		t.Fatalf("%+v %v", c, err)
	}
	var got TemplateView
	for _, x := range c.Templates {
		if x.Source == "user" {
			got = x
		}
	}
	sl := got.Slots
	if got.Name != "My console" || got.UnlistedPolicy != "disable" || len(sl) != 3 ||
		sl[0].Role != "main" || !sl[0].Primary || sl[1].Device != "Game" || sl[1].Enabled || !sl[2].ThisPC || sl[2].Enabled {
		t.Fatalf("%+v", got)
	}
	if _, err := s.SaveFromProfile(v.ID, "my CONSOLE", ""); err == nil {
		t.Fatal("same name must be refused")
	}
}

func TestTemplatesInPortuguese(t *testing.T) {
	ctx := context.Background()
	prefs, _, _ := newTestSettings(t)
	if _, err := prefs.SetLanguage("pt-BR"); err != nil {
		t.Fatal(err)
	}
	ps := newTestProfiles(t)
	s := NewTemplateService(t.TempDir(), ps.store, prefs, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c, err := s.Catalog(3)
	if err != nil {
		t.Fatal(err)
	}
	var work TemplateView
	for _, x := range c.Templates {
		if x.ID == "work-3" {
			work = x
		}
	}
	if work.Name != "Trabalho" || work.Slots[0].Label != "Monitor principal" ||
		work.Slots[1].Device != "Computador do trabalho" || work.Slots[1].DeviceOriginal != "Work computer" || work.Slots[0].DeviceOriginal != "" {
		t.Fatalf("%+v", work)
	}

	// "Save as template" writes the text as the user sees it.
	desk, err := ps.CreateFromCurrent(ctx, "Mesa", "", "")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.SaveFromProfile(desk.ID, "Minha mesa", "")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(saved.Path)
	if err != nil || !strings.Contains(string(data), `"Monitor principal"`) || strings.Contains(string(data), "translations") {
		t.Fatalf("%s %v", data, err)
	}
}
