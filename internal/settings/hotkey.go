package settings

import (
	"fmt"
	"strconv"
	"strings"
)

// DefaultSwitcherHotkey opens the quick switcher.
const DefaultSwitcherHotkey = "Ctrl+Alt+M"

// Hotkey modifiers in canonical order.
var hotkeyModifiers = []string{"Ctrl", "Alt", "Shift", "Win"}

var modifierAliases = map[string]string{
	"ctrl": "Ctrl", "control": "Ctrl",
	"alt":   "Alt",
	"shift": "Shift",
	"win":   "Win", "windows": "Win", "super": "Win",
}

// NormalizeHotkey checks a global hotkey and returns it in canonical form
// ("Ctrl+Alt+M"). Allowed keys: A–Z, 0–9, F1–F24, with at least Ctrl, Alt or
// Win (Shift alone would steal ordinary typing). All of these keys are in the
// Wails v3.1.0 global-shortcut key table for Windows.
func NormalizeHotkey(s string) (string, error) {
	parts := strings.Split(s, "+")
	if len(parts) < 2 {
		return "", fmt.Errorf("%w: hotkey %q needs a modifier (Ctrl, Alt or Win) and a key", ErrInvalid, s)
	}
	mods := map[string]bool{}
	for _, p := range parts[:len(parts)-1] {
		name := strings.TrimSpace(p)
		m, ok := modifierAliases[strings.ToLower(name)]
		if !ok {
			return "", fmt.Errorf("%w: hotkey %q: %q is not Ctrl, Alt, Shift or Win", ErrInvalid, s, name)
		}
		if mods[m] {
			return "", fmt.Errorf("%w: hotkey %q repeats %s", ErrInvalid, s, m)
		}
		mods[m] = true
	}
	if !mods["Ctrl"] && !mods["Alt"] && !mods["Win"] {
		return "", fmt.Errorf("%w: hotkey %q needs Ctrl, Alt or Win", ErrInvalid, s)
	}
	key := strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))
	if !validHotkeyKey(key) {
		return "", fmt.Errorf("%w: hotkey %q: key %q is not a letter, a digit or F1–F24", ErrInvalid, s, key)
	}
	var out []string
	for _, m := range hotkeyModifiers {
		if mods[m] {
			out = append(out, m)
		}
	}
	return strings.Join(append(out, key), "+"), nil
}

func validHotkeyKey(k string) bool {
	if len(k) == 1 {
		c := k[0]
		return (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	if rest, ok := strings.CutPrefix(k, "F"); ok {
		n, err := strconv.Atoi(rest)
		return err == nil && n >= 1 && n <= 24 && strconv.Itoa(n) == rest
	}
	return false
}

// HotkeySwitcher is what AllHotkeys reports for the quick-switcher hotkey.
const HotkeySwitcher = "switcher"

// AllHotkeys maps every configured hotkey to what it does: HotkeySwitcher or
// a profile id.
func (s Settings) AllHotkeys() map[string]string {
	out := map[string]string{}
	if s.SwitcherHotkey != "" {
		out[s.SwitcherHotkey] = HotkeySwitcher
	}
	for id, hk := range s.ProfileHotkeys {
		out[hk] = id
	}
	return out
}

func (s Settings) validateHotkeys() error {
	seen := map[string]string{}
	check := func(owner, hk string) error {
		n, err := NormalizeHotkey(hk)
		if err != nil {
			return err
		}
		if n != hk {
			return fmt.Errorf("%w: hotkey %q is not in canonical form (%q)", ErrInvalid, hk, n)
		}
		if other, dup := seen[hk]; dup {
			return fmt.Errorf("%w: %s is used twice (%s and %s)", ErrInvalid, hk, other, owner)
		}
		seen[hk] = owner
		return nil
	}
	if s.SwitcherHotkey != "" {
		if err := check("the quick switcher", s.SwitcherHotkey); err != nil {
			return err
		}
	}
	for id, hk := range s.ProfileHotkeys {
		if id == "" {
			return fmt.Errorf("%w: hotkey %q for an empty profile id", ErrInvalid, hk)
		}
		if err := check("profile "+id, hk); err != nil {
			return err
		}
	}
	return nil
}
