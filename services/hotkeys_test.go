package services

import (
	"errors"
	"io"
	"log/slog"
	"maps"
	"testing"

	"github.com/nycholasmarques/screenops/internal/settings"
)

// fakeRegistrar refuses the hotkeys in taken, like Windows does for hotkeys
// owned by another program, and remembers what is registered.
type fakeRegistrar struct {
	taken      map[string]bool
	registered map[string]string
}

func (f *fakeRegistrar) register(s settings.Settings) map[string]error {
	f.registered = map[string]string{}
	failed := map[string]error{}
	for hk, owner := range s.AllHotkeys() {
		if f.taken[hk] {
			failed[hk] = errors.New("already registered")
			continue
		}
		f.registered[hk] = owner
	}
	return failed
}

func TestHotkeyChangesRegisterBeforeSaving(t *testing.T) {
	s, _, _ := newTestSettings(t)
	reg := &fakeRegistrar{taken: map[string]bool{"Ctrl+Alt+9": true}}
	ConnectHotkeys(s, reg.register)
	RegisterHotkeys(s)
	if reg.registered["Ctrl+Alt+M"] != settings.HotkeySwitcher {
		t.Fatalf("default switcher hotkey not registered: %v", reg.registered)
	}

	v, err := s.SetProfileHotkey("work", "alt+ctrl+1")
	if err != nil || v.ProfileHotkeys["work"] != "Ctrl+Alt+1" || reg.registered["Ctrl+Alt+1"] != "work" {
		t.Fatalf("set: %v %v %v", v.ProfileHotkeys, reg.registered, err)
	}

	// A hotkey another program owns is refused, nothing is saved and
	// the previous hotkeys are registered again.
	before := s.Current()
	if _, err := s.SetProfileHotkey("console", "Ctrl+Alt+9"); !errors.Is(err, ErrHotkeyInUse) {
		t.Fatalf("taken hotkey: %v", err)
	}
	if after := s.Current(); !maps.Equal(after.ProfileHotkeys, before.ProfileHotkeys) {
		t.Fatalf("refused hotkey was saved: %v", after.ProfileHotkeys)
	}
	if reg.registered["Ctrl+Alt+1"] != "work" || reg.registered["Ctrl+Alt+M"] != settings.HotkeySwitcher {
		t.Fatalf("previous hotkeys not restored: %v", reg.registered)
	}

	// Duplicates inside ScreenOps are refused before Windows is asked.
	if _, err := s.SetProfileHotkey("console", "Ctrl+Alt+M"); !errors.Is(err, settings.ErrInvalid) {
		t.Fatalf("switcher hotkey reused: %v", err)
	}
	// Re-assigning a profile's own hotkey is fine; clearing removes it.
	if _, err := s.SetProfileHotkey("work", "Ctrl+Alt+1"); err != nil {
		t.Fatal(err)
	}
	s.forgetProfile("work")
	if _, ok := s.Current().ProfileHotkeys["work"]; ok || reg.registered["Ctrl+Alt+1"] != "" {
		t.Fatalf("deleted profile keeps its hotkey: %v %v", s.Current().ProfileHotkeys, reg.registered)
	}
	if _, err := s.SetSwitcherHotkey(""); err != nil || s.Current().SwitcherHotkey != "" {
		t.Fatalf("switcher hotkey off: %v", err)
	}
	if _, err := s.SetSwitcherHotkey("M"); !errors.Is(err, settings.ErrInvalid) {
		t.Fatalf("hotkey without modifier: %v", err)
	}
}

func TestStartupHotkeyFailuresAreReported(t *testing.T) {
	s, _, _ := newTestSettings(t)
	reg := &fakeRegistrar{taken: map[string]bool{"Ctrl+Alt+M": true}}
	ConnectHotkeys(s, reg.register)
	RegisterHotkeys(s)
	if got := s.GetSettings().HotkeyErrors["Ctrl+Alt+M"]; got == "" {
		t.Fatal("a refused saved hotkey must be shown on the Settings screen")
	}
}

func TestAppServiceQuickApplyOpensMainWindowOnError(t *testing.T) {
	var shown []ShowPage
	a := NewAppService(newTestProfiles(t), slog.New(slog.NewTextHandler(io.Discard, nil)), AppHooks{ShowMain: func(p ShowPage) { shown = append(shown, p) }})
	a.QuickApply("missing-profile")
	if len(shown) != 1 || shown[0].Error == "" || shown[0].Detail == nil {
		t.Fatalf("failure must bring up the main window with the reason: %+v", shown)
	}
}
