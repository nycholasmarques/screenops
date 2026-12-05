package services

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/jsonfile"
	"github.com/nycholasmarques/screenops/internal/settings"
	"github.com/nycholasmarques/screenops/internal/version"
)

// EventSettingsChanged is emitted with the new SettingsView after a change.
const EventSettingsChanged = "settings:changed"

// EventThemeChanged is emitted with a ThemeState when the theme in effect may
// have changed (setting changed, or Windows switched theme or accent color).
const EventThemeChanged = "theme:changed"

// ThemeHooks connect the theme to the window. Both may be nil (tests).
type ThemeHooks struct {
	SystemDark  func() bool     // Windows app theme is dark
	ApplyWindow func(dark bool) // frame + Mica variant of the main window
}

// ThemeState is the theme setting and what it resolves to now.
type ThemeState struct {
	Setting   string `json:"setting"`   // dark | light | system
	Effective string `json:"effective"` // dark | light
}

// SettingsView is the Settings screen: the values plus a load problem, if
// the file could not be used (the defaults are in effect then, and saving
// replaces the bad file; its previous content stays in settings.json.bak).
type SettingsView struct {
	settings.Settings
	LoadError         string `json:"loadError,omitempty"`
	MinConfirmTimeout int    `json:"minConfirmTimeout"`
	MaxConfirmTimeout int    `json:"maxConfirmTimeout"`
	File              string `json:"file"`
	// HotkeyErrors lists the saved hotkeys Windows refused (hotkey → reason).
	HotkeyErrors map[string]string `json:"hotkeyErrors,omitempty"`
}

// SettingsService exposes app preferences.
type SettingsService struct {
	store    settings.Store
	mgr      *display.Manager
	changes  *ChangeService
	log      *slog.Logger
	emit     func(string, any)
	logsDir  func() (string, error)
	openPath func(string) error
	pickSave func(defaultName string) (string, error) // "" = cancelled
	theme    ThemeHooks

	mu         sync.Mutex
	current    settings.Settings
	loadErr    error
	registrar  HotkeyRegistrar
	hotkeyErrs map[string]string
	autostart  AutostartHooks
	// displayLanguage reads the Windows display language (nil in tests).
	displayLanguage func() (string, error)

	hotkeyMu sync.Mutex // one hotkey change at a time (register, then save)
}

// NewSettingsService loads settings.json and applies the confirmation timeout
// to changes. A load error is logged and shown on the Settings screen.
func NewSettingsService(store settings.Store, mgr *display.Manager, changes *ChangeService, log *slog.Logger, emit func(string, any),
	logsDir func() (string, error), openPath func(string) error, pickSave func(string) (string, error), theme ThemeHooks) *SettingsService {
	s := &SettingsService{store: store, mgr: mgr, changes: changes, log: log, emit: emit, logsDir: logsDir, openPath: openPath, pickSave: pickSave, theme: theme}
	s.current, s.loadErr = store.Load()
	if s.loadErr != nil {
		log.Warn("settings unusable; using defaults until they are saved again", "err", s.loadErr)
	}
	changes.setTimeout(s.current.ConfirmTimeout())
	return s
}

// Current returns a copy of the settings in effect.
func (s *SettingsService) Current() settings.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.current
	v.Favorites = slices.Clone(v.Favorites)
	v.ProfileHotkeys = maps.Clone(v.ProfileHotkeys)
	return v
}

// GetSettings returns the settings in effect.
func (s *SettingsService) GetSettings() SettingsView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.viewLocked()
}

func (s *SettingsService) viewLocked() SettingsView {
	v := SettingsView{Settings: s.current, MinConfirmTimeout: settings.MinConfirmTimeout, MaxConfirmTimeout: settings.MaxConfirmTimeout, File: s.store.Path()}
	v.Favorites = slices.Clone(v.Favorites)
	v.ProfileHotkeys = maps.Clone(v.ProfileHotkeys)
	if len(s.hotkeyErrs) > 0 {
		v.HotkeyErrors = maps.Clone(s.hotkeyErrs)
	}
	if s.loadErr != nil {
		v.LoadError = s.loadErr.Error()
	}
	return v
}

// update applies fn to a copy, saves it and only then makes it current.
func (s *SettingsService) update(fn func(*settings.Settings)) (SettingsView, error) {
	s.mu.Lock()
	next := s.current
	next.Favorites = slices.Clone(next.Favorites)
	next.ProfileHotkeys = maps.Clone(next.ProfileHotkeys)
	fn(&next)
	if err := s.store.Save(next); err != nil {
		s.mu.Unlock()
		return SettingsView{}, err
	}
	themeChanged := s.current.Theme != next.Theme
	languageChanged := s.current.Language != next.Language
	s.current, s.loadErr = next, nil
	view := s.viewLocked()
	s.mu.Unlock()
	s.changes.setTimeout(next.ConfirmTimeout())
	if s.emit != nil {
		s.emit(EventSettingsChanged, view)
	}
	if themeChanged {
		s.applyTheme()
	}
	if languageChanged && s.emit != nil {
		s.emit(EventLanguageChanged, s.Language())
	}
	return view, nil
}

// Theme returns the theme setting and what it resolves to now.
func (s *SettingsService) Theme() ThemeState {
	setting := s.Current().Theme
	eff := setting
	if setting == settings.ThemeSystem {
		eff = settings.ThemeLight
		if s.theme.SystemDark == nil || s.theme.SystemDark() {
			eff = settings.ThemeDark
		}
	}
	return ThemeState{Setting: string(setting), Effective: string(eff)}
}

// SystemThemeChanged is called by main.go when Windows reports a theme or
// accent-color change.
func (s *SettingsService) SystemThemeChanged() { s.applyTheme() }

// applyTheme updates the window and tells the UI.
func (s *SettingsService) applyTheme() {
	t := s.Theme()
	if s.theme.ApplyWindow != nil {
		s.theme.ApplyWindow(t.Effective == string(settings.ThemeDark))
	}
	if s.emit != nil {
		s.emit(EventThemeChanged, t)
	}
}

// SetTheme saves the theme: dark, light or system.
func (s *SettingsService) SetTheme(theme string) (SettingsView, error) {
	return s.update(func(v *settings.Settings) { v.Theme = settings.Theme(theme) })
}

// SetConfirmTimeout saves the confirmation window in seconds. It applies to
// the next change, not to one already waiting.
func (s *SettingsService) SetConfirmTimeout(seconds int) (SettingsView, error) {
	return s.update(func(v *settings.Settings) { v.ConfirmTimeoutSeconds = seconds })
}

// SetQuitOnClose chooses what the window's close button does: quit the app
// (true) or hide the window and keep running in the notification area.
func (s *SettingsService) SetQuitOnClose(quit bool) (SettingsView, error) {
	return s.update(func(v *settings.Settings) { v.QuitOnClose = quit })
}

// SetExperimentalInputSwitching turns the experimental DDC/CI input
// switching on or off.
func (s *SettingsService) SetExperimentalInputSwitching(on bool) (SettingsView, error) {
	return s.update(func(v *settings.Settings) { v.ExperimentalInputSwitching = on })
}

// SetWelcomeSeen records that the welcome screen was closed (true), or asks
// for it again (false). While settings.json could not be read, the value is
// kept in memory only: closing the welcome screen must not replace the
// unreadable file, whose problem the Settings screen still reports.
func (s *SettingsService) SetWelcomeSeen(seen bool) (SettingsView, error) {
	s.mu.Lock()
	if s.loadErr != nil {
		s.current.WelcomeSeen = seen
		view := s.viewLocked()
		s.mu.Unlock()
		return view, nil
	}
	s.mu.Unlock()
	return s.update(func(v *settings.Settings) { v.WelcomeSeen = seen })
}

// SetFavorite adds or removes a profile from the Dashboard quick-apply list.
func (s *SettingsService) SetFavorite(profileID string, favorite bool) (SettingsView, error) {
	if profileID == "" {
		return SettingsView{}, fmt.Errorf("%w: empty profile id", settings.ErrInvalid)
	}
	return s.update(func(v *settings.Settings) {
		v.Favorites = slices.DeleteFunc(v.Favorites, func(id string) bool { return id == profileID })
		if favorite {
			v.Favorites = append(v.Favorites, profileID)
		}
	})
}

// forgetProfile drops a deleted profile from the favorites and its hotkey
// (nothing is saved if it had neither).
func (s *SettingsService) forgetProfile(profileID string) {
	cur := s.Current()
	if slices.Contains(cur.Favorites, profileID) {
		if _, err := s.SetFavorite(profileID, false); err != nil {
			s.log.Warn("could not remove deleted profile from favorites", "profile", profileID, "err", err)
		}
	}
	if cur.ProfileHotkeys[profileID] != "" {
		if _, err := s.SetProfileHotkey(profileID, ""); err != nil {
			s.log.Warn("could not remove the hotkey of a deleted profile", "profile", profileID, "err", err)
		}
	}
}

// OpenLogsFolder opens the log directory in Explorer.
func (s *SettingsService) OpenLogsFolder() error {
	dir, err := s.logsDir()
	if err != nil {
		return fmt.Errorf("find the logs folder: %w", err)
	}
	if err := s.openPath(dir); err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	return nil
}

// Diagnostics is the file written by ExportDiagnostics: build info and the
// current topology, without monitor serial numbers.
type Diagnostics struct {
	Kind       string           `json:"kind"`
	ExportedAt time.Time        `json:"exportedAt"`
	Version    version.Info     `json:"version"`
	Snapshot   display.Snapshot `json:"snapshot"`
	Note       string           `json:"note"`
}

// BuildDiagnostics captures the topology and removes serial numbers.
func BuildDiagnostics(snap display.Snapshot, now time.Time) Diagnostics {
	snap.Monitors = slices.Clone(snap.Monitors)
	for i := range snap.Monitors {
		snap.Monitors[i].Identity.SerialNumber = 0
		snap.Monitors[i].Identity.SerialString = ""
	}
	return Diagnostics{
		Kind:       "screenops-diagnostics",
		ExportedAt: now.UTC(),
		Version:    version.Get(),
		Snapshot:   snap,
		Note:       "Monitor serial numbers are removed. Monitor ids are hashes and device paths identify hardware ports, not people.",
	}
}

// ExportDiagnostics asks where to save and writes the diagnostics file. It
// returns the path, or "" when the user cancelled.
func (s *SettingsService) ExportDiagnostics(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	snap, err := s.mgr.Snapshot(ctx)
	if err != nil {
		return "", fmt.Errorf("read the display topology: %w", err)
	}
	path, err := s.pickSave("screenops-diagnostics-" + time.Now().Format("20060102-150405") + ".json")
	if err != nil || path == "" {
		return "", err
	}
	if err := jsonfile.Write(path, BuildDiagnostics(snap, time.Now())); err != nil {
		return "", err
	}
	s.log.Info("diagnostics exported", "path", path)
	return path, nil
}
