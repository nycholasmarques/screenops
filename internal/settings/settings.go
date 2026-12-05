// Package settings holds the app preferences stored in
// %APPDATA%\ScreenOps\settings.json. It is
// OS-neutral; the file is written with internal/jsonfile.
package settings

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nycholasmarques/screenops/internal/jsonfile"
)

// SchemaVersion versions settings.json.
const SchemaVersion = 1

// Theme is the UI theme.
type Theme string

const (
	ThemeDark   Theme = "dark"
	ThemeLight  Theme = "light"
	ThemeSystem Theme = "system"
)

// Language is the UI language setting.
type Language string

const (
	// LanguageSystem follows the Windows display language.
	LanguageSystem       Language = "system"
	LanguageEnglish      Language = "en"
	LanguagePortugueseBR Language = "pt-BR"
)

// ResolveLanguage returns the language used for the setting l. For
// LanguageSystem it looks at the Windows display language, a BCP 47 name
// such as "pt-BR" ("" when unknown): any Portuguese variant gives pt-BR, the
// only Portuguese translation; everything else gives English, the source
// language.
func ResolveLanguage(l Language, displayLanguage string) Language {
	if l != LanguageSystem {
		return l
	}
	primary, _, _ := strings.Cut(strings.ToLower(displayLanguage), "-")
	if primary == "pt" {
		return LanguagePortugueseBR
	}
	return LanguageEnglish
}

// Confirmation timeout bounds, in seconds. Below 5 s a person cannot read the
// dialog; above 60 s a broken configuration stays on screen too long.
const (
	MinConfirmTimeout     = 5
	MaxConfirmTimeout     = 60
	DefaultConfirmTimeout = 15
)

// ErrInvalid marks a settings value outside its allowed range.
var ErrInvalid = errors.New("invalid settings")

// Settings is the content of settings.json.
type Settings struct {
	SchemaVersion int   `json:"schemaVersion"`
	Theme         Theme `json:"theme"`
	// Language is the UI language. A file written before this field existed
	// has none and reads as LanguageSystem.
	Language              Language `json:"language"`
	ConfirmTimeoutSeconds int      `json:"confirmTimeoutSeconds"`
	Favorites             []string `json:"favorites"` // profile ids, in display order
	// QuitOnClose makes the window's close button quit the app; by default
	// it hides the window and the app keeps running in the notification
	// area.
	QuitOnClose bool `json:"quitOnClose"`
	// SwitcherHotkey opens the quick switcher ("" = none). ProfileHotkeys
	// maps a profile id to its hotkey. Hotkeys belong to this machine and are
	// not exported with profiles. Canonical form, see
	// NormalizeHotkey.
	SwitcherHotkey string            `json:"switcherHotkey"`
	ProfileHotkeys map[string]string `json:"profileHotkeys"`
	// ExperimentalInputSwitching shows input switching over DDC/CI. Off by default.
	ExperimentalInputSwitching bool `json:"experimentalInputSwitching"`
	// WelcomeSeen: the welcome screen was closed once; it does not open by
	// itself again. A file written before this field existed reads as false,
	// so an upgraded install shows the welcome once.
	WelcomeSeen bool `json:"welcomeSeen"`
}

// Default returns the settings used when no file exists.
func Default() Settings {
	return Settings{SchemaVersion: SchemaVersion, Theme: ThemeDark, Language: LanguageSystem, ConfirmTimeoutSeconds: DefaultConfirmTimeout, Favorites: []string{}, SwitcherHotkey: DefaultSwitcherHotkey, ProfileHotkeys: map[string]string{}}
}

// ConfirmTimeout returns the confirmation window as a duration.
func (s Settings) ConfirmTimeout() time.Duration {
	return time.Duration(s.ConfirmTimeoutSeconds) * time.Second
}

// Validate checks every field.
func (s Settings) Validate() error {
	switch s.Theme {
	case ThemeDark, ThemeLight, ThemeSystem:
	default:
		return fmt.Errorf("%w: theme %q (want dark, light or system)", ErrInvalid, s.Theme)
	}
	switch s.Language {
	case LanguageSystem, LanguageEnglish, LanguagePortugueseBR:
	default:
		return fmt.Errorf("%w: language %q (want system, en or pt-BR)", ErrInvalid, s.Language)
	}
	if s.ConfirmTimeoutSeconds < MinConfirmTimeout || s.ConfirmTimeoutSeconds > MaxConfirmTimeout {
		return fmt.Errorf("%w: confirmation timeout %d s (allowed %d–%d s)", ErrInvalid, s.ConfirmTimeoutSeconds, MinConfirmTimeout, MaxConfirmTimeout)
	}
	seen := map[string]bool{}
	for _, id := range s.Favorites {
		if id == "" || seen[id] {
			return fmt.Errorf("%w: favorite profile id %q is empty or repeated", ErrInvalid, id)
		}
		seen[id] = true
	}
	return s.validateHotkeys()
}

// Store reads and writes settings.json in Dir (%APPDATA%\ScreenOps).
type Store struct{ Dir string }

// Path is the settings file.
func (s Store) Path() string { return filepath.Join(s.Dir, "settings.json") }

// Load returns the saved settings, or Default when the file does not exist.
// A file that cannot be read, is from a newer schema or holds invalid values
// is an error: the caller shows it instead of silently using defaults.
func (s Store) Load() (Settings, error) {
	v := Default()
	err := jsonfile.Read(s.Path(), &v)
	if errors.Is(err, jsonfile.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	if v.SchemaVersion != SchemaVersion {
		return Default(), fmt.Errorf("%s has schema version %d, this build understands %d", s.Path(), v.SchemaVersion, SchemaVersion)
	}
	if v.Favorites == nil {
		v.Favorites = []string{}
	}
	if v.Language == "" {
		v.Language = LanguageSystem
	}
	if v.ProfileHotkeys == nil {
		v.ProfileHotkeys = map[string]string{}
	}
	if err := v.Validate(); err != nil {
		return Default(), fmt.Errorf("%s: %w", s.Path(), err)
	}
	return v, nil
}

// Save validates and writes v.
func (s Store) Save(v Settings) error {
	v.SchemaVersion = SchemaVersion
	if v.Favorites == nil {
		v.Favorites = []string{}
	}
	if v.Language == "" {
		v.Language = LanguageSystem
	}
	if err := v.Validate(); err != nil {
		return err
	}
	return jsonfile.Write(s.Path(), v)
}

// WithoutMissing drops favorites and hotkeys whose profile no longer
// exists. It reports whether anything was removed.
func (s *Settings) WithoutMissing(exists func(id string) bool) bool {
	before := len(s.Favorites) + len(s.ProfileHotkeys)
	s.Favorites = slices.DeleteFunc(s.Favorites, func(id string) bool { return !exists(id) })
	maps.DeleteFunc(s.ProfileHotkeys, func(id, _ string) bool { return !exists(id) })
	return len(s.Favorites)+len(s.ProfileHotkeys) != before
}
