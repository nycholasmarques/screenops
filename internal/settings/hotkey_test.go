package settings

import (
	"errors"
	"os"
	"testing"
)

func TestNormalizeHotkey(t *testing.T) {
	ok := map[string]string{
		"ctrl+alt+m":        "Ctrl+Alt+M",
		"Alt + Ctrl + 1":    "Ctrl+Alt+1",
		"win+shift+f12":     "Shift+Win+F12",
		"Control+F24":       "Ctrl+F24",
		"Super+Alt+Shift+z": "Alt+Shift+Win+Z",
	}
	for in, want := range ok {
		got, err := NormalizeHotkey(in)
		if err != nil || got != want {
			t.Errorf("%q → %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "M", "Shift+M", "Ctrl+Ctrl+M", "Ctrl+Space", "Ctrl+F25", "Ctrl+F0", "Ctrl+F01", "Hyper+M", "Ctrl+"} {
		if _, err := NormalizeHotkey(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q must be refused, got %v", bad, err)
		}
	}
}

func TestHotkeysValidatedAndDroppedWithProfile(t *testing.T) {
	s := Default()
	if s.SwitcherHotkey != DefaultSwitcherHotkey {
		t.Fatalf("default switcher hotkey %q", s.SwitcherHotkey)
	}
	s.ProfileHotkeys = map[string]string{"a": "Ctrl+Alt+1", "b": "Ctrl+Alt+M"}
	if err := s.Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a profile reusing the switcher hotkey must be refused: %v", err)
	}
	s.ProfileHotkeys = map[string]string{"a": "ctrl+alt+1"}
	if err := s.Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-canonical hotkeys must be refused: %v", err)
	}
	s.ProfileHotkeys = map[string]string{"a": "Ctrl+Alt+1", "b": "Ctrl+Alt+2"}
	s.Favorites = []string{"a"}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if !s.WithoutMissing(func(id string) bool { return id == "a" }) || len(s.ProfileHotkeys) != 1 || s.ProfileHotkeys["a"] == "" {
		t.Fatalf("the hotkey of a deleted profile must go: %v", s.ProfileHotkeys)
	}
	if got := s.AllHotkeys(); got["Ctrl+Alt+M"] != HotkeySwitcher || got["Ctrl+Alt+1"] != "a" {
		t.Fatalf("AllHotkeys %v", got)
	}
}

func TestV04SettingsFileGetsDefaultSwitcherHotkey(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	if err := os.WriteFile(st.Path(), []byte(`{"schemaVersion":1,"theme":"dark","confirmTimeoutSeconds":15,"favorites":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := st.Load()
	if err != nil || v.SwitcherHotkey != DefaultSwitcherHotkey || v.ProfileHotkeys == nil {
		t.Fatalf("v0.4 file: %+v %v", v, err)
	}
}
