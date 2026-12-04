package main

import (
	"context"
	_ "embed"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/nycholasmarques/screenops/services"
)

// Notification-area icon (the app icon, also used for the executable).
//
//go:embed build/windows/icon.ico
var trayIcon []byte

// tray is the notification-area icon.
//
// Any click opens the tray panel: the switcher window in "tray" mode,
// anchored above the icon, with the profiles, Open, Identify and Quit, so profiles switch from the tray itself. It
// replaces the native Win32 menu of the Wails tray: on a test machine that menu
// closed within a millisecond of every click once ScreenOps had no visible
// window (logs of build a49e2f2), so Quit was unreachable. Our own window
// gets the focus like the quick switcher, which did open from tray clicks.
type tray struct {
	app      *application.App
	win      *application.WebviewWindow
	log      *slog.Logger
	profiles *services.ProfileService
	displays *services.DisplayService
	switcher *switcher

	icon *application.SystemTray
	mu   sync.Mutex // tooltip refreshes run one at a time
}

// start creates the icon; call it before app.Run.
func (t *tray) start() {
	t.icon = t.app.SystemTray.New()
	t.icon.SetIcon(trayIcon)
	t.icon.SetTooltip("ScreenOps")
	click := func() { go t.switcher.toggle(modeTray) }
	t.icon.OnClick(click)
	t.icon.OnRightClick(click)
	// No refresh on hover: Wails maps OnMouseEnter to NIN_POPUPOPEN, which
	// Windows does not send while the standard tooltip is shown (NIF_SHOWTIP);
	// on a test machine it never fired. The tooltip is refreshed at start
	// and after every change or topology event instead (main.go).
}

// refresh updates the tooltip with the current profile, or says that the
// layout matches none of the saved profiles.
func (t *tray) refresh() {
	t.mu.Lock() // the last refresh wins: none is skipped
	defer t.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	list, err := t.profiles.ListProfiles(ctx)
	if err != nil {
		t.log.Warn("tray: could not list profiles", "err", err)
		t.icon.SetTooltip("ScreenOps")
		return
	}
	tooltip := "ScreenOps — no saved profile matches the layout"
	for _, p := range list.Profiles {
		if p.Current {
			tooltip = "ScreenOps — " + p.Name
		}
	}
	t.icon.SetTooltip(tooltip) // marshals to the UI thread itself
}

func (t *tray) identify() {
	nicknames, err := t.profiles.MonitorNicknames()
	if err != nil {
		t.log.Warn("tray: nicknames unavailable", "err", err)
	}
	if err := t.displays.Identify(context.Background(), nicknames); err != nil {
		t.log.Warn("tray: identify failed", "err", err)
		t.showMain(services.ShowPageForError("", err))
	}
}

// showMain brings the main window back (from the tray or minimized) and
// tells the UI which page and message to show.
func (t *tray) showMain(p services.ShowPage) {
	application.InvokeAsync(func() {
		if t.win.IsMinimised() {
			t.win.UnMinimise()
		}
		t.win.Show()
		t.win.Focus()
	})
	if p != (services.ShowPage{}) {
		t.app.Event.Emit(services.EventShowPage, p)
	}
}
