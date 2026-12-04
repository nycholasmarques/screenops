package services

import (
	"errors"
	"fmt"
)

// StartInTrayArg is the command-line argument of the "start with Windows"
// entry: the app starts with its window hidden, in the notification area
// .
const StartInTrayArg = "--tray"

// AutostartHooks reach the per-user "Run" registration (main.go implements
// them with the Wails Autostart manager, which writes
// HKCU\Software\Microsoft\Windows\CurrentVersion\Run; no admin rights).
type AutostartHooks struct {
	Enabled func() (bool, error)
	Enable  func() error
	Disable func() error
}

// ConnectAutostart gives s the autostart hooks. (A package function so Wails
// does not bind it for the frontend.)
func ConnectAutostart(s *SettingsService, h AutostartHooks) {
	s.mu.Lock()
	s.autostart = h
	s.mu.Unlock()
}

// Autostart reports whether ScreenOps starts with Windows. The registry is
// the source of truth, not settings.json, so a change made elsewhere (Task
// Manager → Startup apps) shows up here.
func (s *SettingsService) Autostart() (bool, error) {
	h := s.autostartHooks()
	if h.Enabled == nil {
		return false, errors.ErrUnsupported
	}
	on, err := h.Enabled()
	if err != nil {
		return false, fmt.Errorf("read the start-with-Windows entry: %w", err)
	}
	return on, nil
}

// SetAutostart adds or removes the start-with-Windows entry and returns the
// state read back afterwards.
func (s *SettingsService) SetAutostart(on bool) (bool, error) {
	h := s.autostartHooks()
	if h.Enable == nil || h.Disable == nil {
		return false, errors.ErrUnsupported
	}
	var err error
	if on {
		err = h.Enable()
	} else {
		err = h.Disable()
	}
	if err != nil {
		return false, fmt.Errorf("change the start-with-Windows entry: %w", err)
	}
	s.log.Info("start with Windows changed", "enabled", on)
	return s.Autostart()
}

func (s *SettingsService) autostartHooks() AutostartHooks {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.autostart
}
