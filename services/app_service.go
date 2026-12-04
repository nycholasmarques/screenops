package services

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// AppHooks are the window operations main.go provides to AppService.
type AppHooks struct {
	// ShowMain brings the main window forward and emits EventShowPage.
	ShowMain func(ShowPage)
	// HideSwitcher hides the quick switcher window.
	HideSwitcher func()
	// FitSwitcher sets the tray panel's height (DIPs) to its content.
	FitSwitcher func(height int)
	// Identify shows the monitor numbers (tray panel).
	Identify func()
	// Quit ends the app; an unconfirmed change is reverted (tray panel).
	Quit func()
}

// AppService applies profiles from outside the main window (tray, global
// hotkeys, quick switcher) and opens the main window when the user
// has to decide something.
type AppService struct {
	profiles *ProfileService
	log      *slog.Logger
	hooks    AppHooks
}

// NewAppService builds the service.
func NewAppService(profiles *ProfileService, log *slog.Logger, hooks AppHooks) *AppService {
	return &AppService{profiles: profiles, log: log, hooks: hooks}
}

// QuickApply applies a profile without asking anything. The usual
// confirmation window opens on the primary monitor. A profile that needs a
// choice, or a failure, brings up the main window with the reason; applying
// the current profile does nothing.
func (a *AppService) QuickApply(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := a.profiles.QuickApply(ctx, id)
	switch {
	case err == nil, errors.Is(err, ErrAlreadyCurrent):
	case errors.Is(err, ErrNeedsProfilesScreen):
		a.OpenMainWith(ShowPageForError("profiles", err))
	default:
		a.log.Warn("quick apply failed", "profile", id, "err", err)
		a.OpenMainWith(ShowPageForError("", err))
	}
}

// OpenMain brings the main window forward on page ("" keeps the page).
func (a *AppService) OpenMain(page string) { a.OpenMainWith(ShowPage{Page: page}) }

// OpenMainWith brings the main window forward with a page and a message.
func (a *AppService) OpenMainWith(p ShowPage) {
	if a.hooks.ShowMain != nil {
		a.hooks.ShowMain(p)
	}
}

// Identify shows each monitor's number on the monitor itself.
func (a *AppService) Identify() {
	if a.hooks.Identify != nil {
		go a.hooks.Identify()
	}
}

// Quit ends ScreenOps; an unconfirmed change is reverted first.
func (a *AppService) Quit() {
	if a.hooks.Quit != nil {
		a.hooks.Quit()
	}
}

// CloseSwitcher hides the quick switcher (Esc, or after choosing).
func (a *AppService) CloseSwitcher() {
	if a.hooks.HideSwitcher != nil {
		a.hooks.HideSwitcher()
	}
}

// FitSwitcher sizes the tray panel to its content (height in DIPs).
func (a *AppService) FitSwitcher(height int) {
	if a.hooks.FitSwitcher != nil {
		a.hooks.FitSwitcher(height)
	}
}
