package services

import (
	"github.com/nycholasmarques/screenops/internal/settings"
)

// EventLanguageChanged is emitted with a LanguageState when the language
// setting changes. Every window listens and switches its text at once.
const EventLanguageChanged = "language:changed"

// LanguageState is the language setting and what it resolves to now.
type LanguageState struct {
	Setting   string `json:"setting"`   // system | en | pt-BR
	Effective string `json:"effective"` // en | pt-BR
	// System is what the automatic setting resolves to (en | pt-BR), shown
	// next to that choice in Settings.
	System string `json:"system"`
}

// ConnectDisplayLanguage gives s the function that reads the Windows display
// language (platform.DisplayLanguage in main.go). Without it, or when it
// fails, the automatic setting resolves to English and the failure is
// logged. (A package function so Wails does not bind it for the frontend.)
func ConnectDisplayLanguage(s *SettingsService, fn func() (string, error)) {
	s.mu.Lock()
	s.displayLanguage = fn
	s.mu.Unlock()
}

// Language returns the language setting and what it resolves to now.
func (s *SettingsService) Language() LanguageState {
	s.mu.Lock()
	setting, read := s.current.Language, s.displayLanguage
	s.mu.Unlock()
	var display string
	if read != nil {
		var err error
		if display, err = read(); err != nil {
			s.log.Warn("could not read the Windows display language; automatic means English", "err", err)
		}
	}
	return LanguageState{
		Setting:   string(setting),
		Effective: string(settings.ResolveLanguage(setting, display)),
		System:    string(settings.ResolveLanguage(settings.LanguageSystem, display)),
	}
}

// SetLanguage saves the UI language: system, en or pt-BR.
func (s *SettingsService) SetLanguage(language string) (SettingsView, error) {
	return s.update(func(v *settings.Settings) { v.Language = settings.Language(language) })
}
