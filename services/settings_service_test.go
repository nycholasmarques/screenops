package services

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/settings"
)

func newTestSettings(t *testing.T) (*SettingsService, *ChangeService, *[]string) {
	t.Helper()
	changes := &ChangeService{}
	var events []string
	emit := func(name string, _ any) { events = append(events, name) }
	s := NewSettingsService(settings.Store{Dir: t.TempDir()}, nil, changes, slog.New(slog.NewTextHandler(io.Discard, nil)), emit, nil, nil, nil, ThemeHooks{})
	return s, changes, &events
}

func TestSettingsServiceUpdatesTimeoutAndFavorites(t *testing.T) {
	s, changes, events := newTestSettings(t)
	if changes.timeout != 15*time.Second {
		t.Fatalf("startup timeout %v", changes.timeout)
	}
	if _, err := s.SetConfirmTimeout(30); err != nil {
		t.Fatal(err)
	}
	if changes.timeout != 30*time.Second {
		t.Fatalf("timeout not applied: %v", changes.timeout)
	}
	if _, err := s.SetConfirmTimeout(2); err == nil {
		t.Fatal("2 s must be refused")
	}
	if s.GetSettings().ConfirmTimeoutSeconds != 30 || changes.timeout != 30*time.Second {
		t.Fatal("a refused value must not change anything")
	}
	s.SetFavorite("a", true)
	s.SetFavorite("b", true)
	s.SetFavorite("a", true) // no duplicate
	if v := s.GetSettings(); len(v.Favorites) != 2 {
		t.Fatalf("favorites %v", v.Favorites)
	}
	s.forgetProfile("a")
	s.forgetProfile("zzz") // not a favorite: no save, no event
	if v := s.GetSettings(); len(v.Favorites) != 1 || v.Favorites[0] != "b" {
		t.Fatalf("favorites %v", v.Favorites)
	}
	if len(*events) != 5 { // timeout, a, b, a again, forget a (no theme change)
		t.Fatalf("events %v", *events)
	}
	if _, err := s.SetTheme("neon"); err == nil {
		t.Fatal("unknown theme must be refused")
	}
}

func TestBuildDiagnosticsRemovesSerials(t *testing.T) {
	snap := display.Snapshot{Monitors: []display.Monitor{{Name: "Alpha", Identity: display.Identity{ManufacturerID: "ALP", SerialNumber: 1234, SerialString: "SN1"}}}}
	d := BuildDiagnostics(snap, time.Now())
	m := d.Snapshot.Monitors[0]
	if m.Identity.SerialNumber != 0 || m.Identity.SerialString != "" || m.Identity.ManufacturerID != "ALP" {
		t.Fatalf("diagnostics identity %+v", m.Identity)
	}
	if snap.Monitors[0].Identity.SerialString != "SN1" {
		t.Fatal("the caller's snapshot must not be modified")
	}
}

func TestThemeResolvesSystemAndAppliesWindow(t *testing.T) {
	dark := true
	var applied []bool
	var events []string
	s := NewSettingsService(settings.Store{Dir: t.TempDir()}, nil, &ChangeService{}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		func(name string, _ any) { events = append(events, name) }, nil, nil, nil,
		ThemeHooks{SystemDark: func() bool { return dark }, ApplyWindow: func(d bool) { applied = append(applied, d) }})
	if th := s.Theme(); th.Setting != "dark" || th.Effective != "dark" {
		t.Fatalf("default %+v", th)
	}
	if _, err := s.SetTheme("light"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetTheme("system"); err != nil {
		t.Fatal(err)
	}
	dark = false
	s.SystemThemeChanged()
	if th := s.Theme(); th.Effective != "light" {
		t.Fatalf("system light: %+v", th)
	}
	if len(applied) != 3 || applied[0] || !applied[1] || applied[2] {
		t.Fatalf("window theme calls %v", applied)
	}
	if _, err := s.SetConfirmTimeout(20); err != nil || len(applied) != 3 {
		t.Fatal("a non-theme change must not touch the window theme")
	}
	_ = events
}

func TestWelcomeSeen(t *testing.T) {
	s, _, _ := newTestSettings(t)
	if s.GetSettings().WelcomeSeen {
		t.Fatal("a new install must show the welcome screen")
	}
	if v, err := s.SetWelcomeSeen(true); err != nil || !v.WelcomeSeen {
		t.Fatalf("%+v %v", v, err)
	}
	if got, _ := s.store.Load(); !got.WelcomeSeen {
		t.Fatal("not saved")
	}

	// An unreadable settings.json is not replaced by closing the welcome screen.
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := NewSettingsService(settings.Store{Dir: dir}, nil, &ChangeService{}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil, nil, nil, ThemeHooks{})
	v, err := b.SetWelcomeSeen(true)
	if err != nil || !v.WelcomeSeen || v.LoadError == "" {
		t.Fatalf("%+v %v", v, err)
	}
	if data, _ := os.ReadFile(path); string(data) != "{broken" {
		t.Fatalf("file replaced: %s", data)
	}
}

func TestLanguageResolvesSystemAndEmits(t *testing.T) {
	s, _, events := newTestSettings(t)
	if got := s.Language(); got != (LanguageState{Setting: "system", Effective: "en", System: "en"}) {
		t.Fatalf("without a display-language reader: %+v", got)
	}
	ConnectDisplayLanguage(s, func() (string, error) { return "pt-BR", nil })
	if got := s.Language(); got.Effective != "pt-BR" {
		t.Fatalf("Windows in Portuguese: %+v", got)
	}
	ConnectDisplayLanguage(s, func() (string, error) { return "", os.ErrNotExist })
	if got := s.Language(); got.Effective != "en" {
		t.Fatalf("a read failure resolves to English: %+v", got)
	}
	ConnectDisplayLanguage(s, func() (string, error) { return "pt-BR", nil })
	if _, err := s.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	if got := s.Language(); got != (LanguageState{Setting: "en", Effective: "en", System: "pt-BR"}) {
		t.Fatalf("explicit English: %+v", got)
	}
	if n := len(*events); n != 2 || (*events)[1] != EventLanguageChanged {
		t.Fatalf("events %v", *events)
	}
	if _, err := s.SetLanguage("fr"); err == nil {
		t.Fatal("unknown language must be refused")
	}
	s.SetConfirmTimeout(20) // no language change, no language event
	for _, e := range (*events)[2:] {
		if e == EventLanguageChanged {
			t.Fatalf("events %v", *events)
		}
	}
}
