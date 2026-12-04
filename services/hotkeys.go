package services

import (
	"errors"
	"fmt"
	"maps"

	"github.com/nycholasmarques/screenops/internal/settings"
)

// ErrHotkeyInUse means Windows refused to register a hotkey, usually because
// another program already uses it.
var ErrHotkeyInUse = errors.New("Windows refused the hotkey; another program probably uses it")

// HotkeyRegistrar replaces every registered global hotkey with those of s
// and returns the ones Windows refused (hotkey → error). main.go implements
// it with the Wails GlobalShortcut manager.
type HotkeyRegistrar func(s settings.Settings) map[string]error

// ConnectHotkeys gives s the global-hotkey registrar; call RegisterHotkeys
// once the app runs. (Package functions, not methods, so Wails does not bind
// them for the frontend.)
func ConnectHotkeys(s *SettingsService, r HotkeyRegistrar) {
	s.mu.Lock()
	s.registrar = r
	s.mu.Unlock()
}

// RegisterHotkeys registers the saved hotkeys (app start). Refused ones are
// logged and listed on the Settings screen.
func RegisterHotkeys(s *SettingsService) {
	s.hotkeyMu.Lock()
	defer s.hotkeyMu.Unlock()
	cur := s.Current()
	failed := s.register(cur)
	for hk, err := range failed {
		s.log.Warn("hotkey not registered", "hotkey", hk, "for", cur.AllHotkeys()[hk], "err", err)
	}
	s.emitView()
}

// SetSwitcherHotkey sets the hotkey that opens the quick switcher ("" = none).
func (s *SettingsService) SetSwitcherHotkey(hotkey string) (SettingsView, error) {
	return s.changeHotkey(settings.HotkeySwitcher, hotkey)
}

// SetProfileHotkey sets the hotkey that applies a profile ("" = none).
func (s *SettingsService) SetProfileHotkey(profileID, hotkey string) (SettingsView, error) {
	if profileID == "" || profileID == settings.HotkeySwitcher {
		return SettingsView{}, fmt.Errorf("%w: profile id %q", settings.ErrInvalid, profileID)
	}
	return s.changeHotkey(profileID, hotkey)
}

// changeHotkey assigns hotkey to owner (HotkeySwitcher or a profile id). A
// hotkey Windows refuses is not saved and the previous hotkeys stay
// registered.
func (s *SettingsService) changeHotkey(owner, hotkey string) (SettingsView, error) {
	if hotkey != "" {
		n, err := settings.NormalizeHotkey(hotkey)
		if err != nil {
			return SettingsView{}, err
		}
		hotkey = n
	}
	s.hotkeyMu.Lock()
	defer s.hotkeyMu.Unlock()
	cur := s.Current()
	if other, used := cur.AllHotkeys()[hotkey]; hotkey != "" && used && other != owner {
		what := "another profile"
		if other == settings.HotkeySwitcher {
			what = "the quick switcher"
		}
		return SettingsView{}, fmt.Errorf("%w: %s is already assigned to %s", settings.ErrInvalid, hotkey, what)
	}
	next := cur
	next.ProfileHotkeys = maps.Clone(cur.ProfileHotkeys)
	setHotkey(&next, owner, hotkey)
	if err := next.Validate(); err != nil {
		return SettingsView{}, err
	}
	failed := s.register(next)
	if err, refused := failed[hotkey]; hotkey != "" && refused {
		s.register(cur) // put the previous hotkeys back
		s.emitView()
		return SettingsView{}, fmt.Errorf("%w: %s (%v)", ErrHotkeyInUse, hotkey, err)
	}
	view, err := s.update(func(v *settings.Settings) { setHotkey(v, owner, hotkey) })
	if err != nil {
		s.register(cur)
		s.emitView()
		return SettingsView{}, err
	}
	return view, nil
}

func setHotkey(v *settings.Settings, owner, hotkey string) {
	if owner == settings.HotkeySwitcher {
		v.SwitcherHotkey = hotkey
		return
	}
	if v.ProfileHotkeys == nil {
		v.ProfileHotkeys = map[string]string{}
	}
	if hotkey == "" {
		delete(v.ProfileHotkeys, owner)
	} else {
		v.ProfileHotkeys[owner] = hotkey
	}
}

// register runs the registrar (if any) and records what Windows refused.
// Callers hold hotkeyMu.
func (s *SettingsService) register(v settings.Settings) map[string]error {
	s.mu.Lock()
	r := s.registrar
	s.mu.Unlock()
	if r == nil {
		return nil
	}
	failed := r(v)
	errs := map[string]string{}
	for hk, err := range failed {
		errs[hk] = err.Error()
	}
	s.mu.Lock()
	s.hotkeyErrs = errs
	s.mu.Unlock()
	return failed
}

func (s *SettingsService) emitView() {
	if s.emit != nil {
		s.emit(EventSettingsChanged, s.GetSettings())
	}
}
