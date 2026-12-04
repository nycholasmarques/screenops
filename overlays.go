package main

import (
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/services"
)

// Extra windows of the app: identify overlays and the
// confirmation window on the primary monitor. Both render the same
// frontend with a ?view= parameter.

// screenFor returns the Wails screen whose physical bounds equal r (both are
// physical desktop pixels from Windows), or nil.
func screenFor(app *application.App, r display.Rect) *application.Screen {
	for _, s := range app.Screen.GetAll() {
		b := s.PhysicalBounds
		if b.X == r.X && b.Y == r.Y && b.Width == r.Width && b.Height == r.Height {
			return s
		}
	}
	return nil
}

// identifyDuration is how long the overlays stay up.
const identifyDuration = 3 * time.Second

// showIdentify opens one click-through overlay per target and returns how
// many it could place.
func showIdentify(app *application.App, log *slog.Logger, targets []services.IdentifyTarget) int {
	placed := 0
	stamp := time.Now().UnixNano()
	for _, t := range targets {
		sc := screenFor(app, t.Bounds)
		if sc == nil {
			log.Warn("identify: no Wails screen with these bounds", "monitor", t.Number, "bounds", t.Bounds)
			continue
		}
		q := url.Values{"view": {"identify"}, "n": {strconv.Itoa(t.Number)}, "name": {t.Name}}
		w := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:              fmt.Sprintf("identify-%d-%d", t.Number, stamp),
			Title:             "ScreenOps — identify",
			Width:             360,
			Height:            260,
			Frameless:         true,
			AlwaysOnTop:       true,
			DisableResize:     true,
			IgnoreMouseEvents: true,
			BackgroundType:    application.BackgroundTypeTransparent,
			Screen:            sc,
			InitialPosition:   application.WindowCentered,
			URL:               "/?" + q.Encode(),
			Windows:           application.WindowsWindow{HiddenOnTaskbar: true},
		})
		time.AfterFunc(identifyDuration, w.Close)
		placed++
	}
	return placed
}

// confirmWindow keeps at most one confirmation window open.
type confirmWindow struct {
	app *application.App
	log *slog.Logger

	mu  sync.Mutex
	win *application.WebviewWindow
}

// confirmDelay gives Wails time to refresh its screen list after the change
// (it does so on WM_DISPLAYCHANGE) before the window is placed.
const confirmDelay = 300 * time.Millisecond

// open shows "Keep these display settings?" centered on the primary monitor.
// The Go timer reverts regardless of this window.
func (c *confirmWindow) open() {
	time.AfterFunc(confirmDelay, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.win != nil {
			return
		}
		var primary *application.Screen
		for _, s := range c.app.Screen.GetAll() {
			if s.PhysicalBounds.X == 0 && s.PhysicalBounds.Y == 0 { // Windows keeps the primary at (0,0)
				primary = s
			}
		}
		if primary == nil {
			primary = c.app.Screen.GetPrimary()
		}
		c.win = c.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:            "confirm",
			Title:           "ScreenOps — keep display settings?",
			Width:           480,
			Height:          320,
			Frameless:       true,
			AlwaysOnTop:     true,
			DisableResize:   true,
			Screen:          primary,
			InitialPosition: application.WindowCentered,
			URL:             "/?view=confirm",
			Windows:         application.WindowsWindow{BackdropType: application.Mica},
		})
		c.win.Focus()
		c.log.Info("confirmation window opened", "screen", screenName(primary))
	})
}

// close removes the window once the change ended.
func (c *confirmWindow) close() {
	time.AfterFunc(confirmDelay, func() { // after a pending open
		c.mu.Lock()
		w := c.win
		c.win = nil
		c.mu.Unlock()
		if w != nil {
			w.Close()
		}
	})
}

func screenName(s *application.Screen) string {
	if s == nil {
		return "none"
	}
	return s.Name
}
