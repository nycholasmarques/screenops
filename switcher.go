package main

import (
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/nycholasmarques/screenops/internal/platform"
	"github.com/nycholasmarques/screenops/internal/settings"
	"github.com/nycholasmarques/screenops/services"
)

// eventSwitcherOpened tells the switcher page to reload, reset its search and
// which mode it is in (data: "center" or "tray").
const eventSwitcherOpened = "switcher:opened"

// Switcher window modes.
const (
	modeCenter = "center" // quick switcher hotkey: centered on the monitor under the cursor
	modeTray   = "tray"   // tray click: small panel anchored above the tray icon
)

// Window sizes in DIPs per mode. The tray panel's height is only the first
// guess: the page reports the height of its content (fit) and the panel
// shrinks or grows to it, between trayMinHeight and trayMaxHeight.
var switcherSize = map[string][2]int{modeCenter: {560, 420}, modeTray: {340, 260}}

const (
	trayMinHeight = 140
	trayMaxHeight = 480
)

// switcher is the quick switcher and the tray panel. One
// frameless, topmost window is created hidden at start and only shown and
// moved afterwards, so it opens without waiting for a new WebView.
type switcher struct {
	app      *application.App
	log      *slog.Logger
	quitting *atomic.Bool
	win      *application.WebviewWindow

	mu       sync.Mutex
	mode     string
	hiddenAt time.Time // when focus loss last hid it
	// Tray panel anchor (the cursor on the tray icon) and fitted height.
	screen *application.Screen
	cx, cy int
	trayH  int
}

// Opaque background of the switcher page (DESIGN.md --color-layer), shown
// before the page paints.
var (
	layerDark  = application.NewRGB(0x2c, 0x2c, 0x2c)
	layerLight = application.NewRGB(0xf9, 0xf9, 0xf9)
)

func layerColour(dark bool) application.RGBA {
	if dark {
		return layerDark
	}
	return layerLight
}

// create builds the hidden window; call it before app.Run. theme and dark
// are the starting theme, like the main window's.
func (s *switcher) create(theme application.Theme, dark bool) {
	size := switcherSize[modeCenter]
	s.win = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "switcher",
		Title:            text(textSwitcherTitle),
		Width:            size[0],
		Height:           size[1],
		Hidden:           true,
		Frameless:        true,
		AlwaysOnTop:      true,
		DisableResize:    true,
		URL:              "/?view=switcher",
		BackgroundColour: layerColour(dark),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true, Theme: theme},
	})
	// Clicking elsewhere closes it, like the Windows flyouts.
	s.win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		s.mu.Lock()
		s.hiddenAt = time.Now()
		s.mu.Unlock()
		s.hide()
	})
	// Alt+F4 hides it instead of destroying it (the app keeps one instance).
	s.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if s.quitting.Load() {
			return
		}
		e.Cancel()
		s.hide()
	})
}

// show opens the window in the given mode on the monitor under the cursor
// and focuses it.
func (s *switcher) show(mode string) {
	x, y, err := platform.CursorPos()
	var screen *application.Screen
	if err != nil {
		s.log.Warn("switcher: cursor position unavailable; using the primary monitor", "err", err)
	} else {
		screen = s.app.Screen.ScreenNearestPhysicalPoint(application.Point{X: x, Y: y})
	}
	if screen == nil {
		screen = s.app.Screen.GetPrimary()
		mode = modeCenter // no cursor: no anchor for the tray panel
	}
	size := switcherSize[mode]
	s.mu.Lock()
	s.mode = mode
	if mode == modeTray {
		s.screen, s.cx, s.cy = screen, x, y
		if s.trayH > 0 {
			size[1] = s.trayH
		}
	}
	s.mu.Unlock()
	s.app.Event.Emit(eventSwitcherOpened, mode)
	if mode == modeTray {
		s.win.SetPhysicalBounds(trayPanelBounds(screen, x, y, size[0], size[1]))
	} else {
		s.win.SetSize(size[0], size[1])
		s.win.SetScreen(screen)
	}
	s.win.Show()
	s.win.Focus()
}

// trayPanelBounds places a w×h DIP panel next to the cursor (on the tray
// icon), inside the work area of its screen: above a bottom taskbar, below
// a top one. All values are physical pixels.
func trayPanelBounds(screen *application.Screen, cx, cy, w, h int) application.Rect {
	scale := float64(screen.ScaleFactor)
	if scale <= 0 {
		scale = 1
	}
	pw, ph, gap := int(float64(w)*scale), int(float64(h)*scale), int(8*scale)
	wa := screen.PhysicalWorkArea
	x := clamp(cx-pw/2, wa.X+gap, wa.X+wa.Width-pw-gap)
	y := clamp(cy-ph-gap, wa.Y+gap, wa.Y+wa.Height-ph-gap)
	return application.Rect{X: x, Y: y, Width: pw, Height: ph}
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return max(lo, min(v, hi))
}

// applyTheme follows a theme change in Settings: the frame (border) and the
// background shown before the page paints. Call it on the UI thread.
func (s *switcher) applyTheme(dark bool) {
	if s.win == nil {
		return
	}
	if err := platform.SetWindowDarkMode(uintptr(s.win.NativeWindow()), dark); err != nil {
		s.log.Warn("switcher: could not switch the window theme", "err", err)
	}
	s.win.SetBackgroundColour(layerColour(dark))
}

// fit resizes the tray panel to the height (DIPs) of its content, keeping it
// anchored at the tray icon. The center switcher keeps its fixed size.
func (s *switcher) fit(height int) {
	h := clamp(height, trayMinHeight, trayMaxHeight)
	s.mu.Lock()
	changed := s.trayH != h
	s.trayH = h
	place := changed && s.mode == modeTray && s.screen != nil
	screen, x, y := s.screen, s.cx, s.cy
	s.mu.Unlock()
	if place && s.win.IsVisible() {
		s.win.SetPhysicalBounds(trayPanelBounds(screen, x, y, switcherSize[modeTray][0], h))
	}
}

func (s *switcher) hide() { s.win.Hide() }

// toggle opens the window in mode, or closes it if it is open in that mode.
// A click on the tray icon first takes the focus away from an open panel,
// which hides it; that click must not reopen it.
func (s *switcher) toggle(mode string) {
	s.mu.Lock()
	justHidden := time.Since(s.hiddenAt) < 300*time.Millisecond
	same := s.mode == mode
	s.mu.Unlock()
	if s.win.IsVisible() && same {
		s.hide()
		return
	}
	if justHidden && same {
		return
	}
	s.show(mode)
}

// hotkeyRegistrar registers the global hotkeys with the Wails GlobalShortcut
// manager (Win32 RegisterHotKey with MOD_NOREPEAT). It replaces
// every registration each time, so the registered set always equals the
// settings passed in.
func hotkeyRegistrar(app *application.App, log *slog.Logger, onSwitcher func(), onProfile func(id string)) services.HotkeyRegistrar {
	return func(s settings.Settings) map[string]error {
		if err := app.GlobalShortcut.UnregisterAll(); err != nil {
			log.Warn("could not unregister hotkeys", "err", err)
		}
		failed := map[string]error{}
		for hk, owner := range s.AllHotkeys() {
			cb := func() { onProfile(owner) }
			if owner == settings.HotkeySwitcher {
				cb = onSwitcher
			}
			if err := app.GlobalShortcut.Register(wailsAccelerator(hk), cb); err != nil {
				failed[hk] = err
			}
		}
		return failed
	}
}

// wailsAccelerator converts a canonical ScreenOps hotkey ("Ctrl+Win+1") to
// the Wails accelerator syntax, which names the Windows key "super".
func wailsAccelerator(hotkey string) string {
	parts := strings.Split(hotkey, "+")
	for i, p := range parts[:len(parts)-1] {
		if p == "Win" {
			parts[i] = "super"
		}
	}
	return strings.Join(parts, "+")
}

// retitle renames the window after a language change (taskbar, Alt+Tab).
func (s *switcher) retitle() {
	if s.win != nil {
		s.win.SetTitle(text(textSwitcherTitle))
	}
}
