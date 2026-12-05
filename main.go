// Command screenops is the ScreenOps desktop app (Wails v3, GUI subsystem).
package main

import (
	"embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/nycholasmarques/screenops/internal/display"
	"github.com/nycholasmarques/screenops/internal/logging"
	"github.com/nycholasmarques/screenops/internal/platform"
	"github.com/nycholasmarques/screenops/internal/profiles"
	"github.com/nycholasmarques/screenops/internal/recovery"
	"github.com/nycholasmarques/screenops/internal/settings"
	"github.com/nycholasmarques/screenops/internal/templates"
	"github.com/nycholasmarques/screenops/internal/version"
	"github.com/nycholasmarques/screenops/services"
)

// Frontend build output embedded into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	level := slog.LevelInfo
	if v := os.Getenv("SCREENOPS_LOG_LEVEL"); v != "" {
		if l, err := logging.ParseLevel(v); err == nil {
			level = l
		}
	}
	// GUI subsystem: there is no console to report a log-file failure to; the
	// app keeps working with a discarding logger in that case.
	log, closer, _ := logging.Open("app", level, nil)
	defer closer.Close()
	// Started by the "start with Windows" entry: stay in the notification
	// area.
	startInTray := slices.Contains(os.Args[1:], services.StartInTrayArg)
	// --quit (used by the installer and uninstaller) asks a running instance
	// to quit the normal way, which reverts an unconfirmed change. Started
	// with no other instance, this process quits as soon as it is up.
	quitOnly := slices.Contains(os.Args[1:], quitArg)
	startInTray = startInTray || quitOnly
	log.Info("app start", "version", version.Get().String(), "inTray", startInTray, "quitOnly", quitOnly)

	platform.Init(log)
	prov := newProvider(log)
	mgr := display.NewManager(prov)

	recoveryDir, err := recovery.DefaultDir()
	if err != nil {
		log.Error("recovery directory unavailable; refusing to start without rollback support", "err", err)
		os.Exit(1)
	}
	applier := recovery.NewApplier(mgr, prov, recovery.Store{Dir: recoveryDir}, platform.AcquireApplyLock, log, "screenops")
	applier.SetGuard(platform.CheckSessionUser)
	if err := applier.CheckGuard(); err != nil {
		log.Warn("display changes are disabled", "err", err)
	}

	profileDir, err := profiles.DefaultDir()
	if err != nil {
		log.Error("profile directory unavailable", "err", err)
		os.Exit(1)
	}

	var app *application.App
	var confirm *confirmWindow
	var tr *tray
	var sw *switcher
	emit := func(name string, data any) {
		if app == nil {
			return
		}
		app.Event.Emit(name, data)
		switch name {
		case services.EventChangePending:
			confirm.open()
		case services.EventChangeFinished:
			confirm.close()
		}
		switch name {
		case services.EventChangeFinished, services.EventTopologyChanged, services.EventLanguageChanged:
			if tr != nil {
				go tr.refresh() // current profile mark and tooltip
			}
		}
		if name == services.EventLanguageChanged && sw != nil {
			sw.retitle()
		}
	}

	identify := func(t []services.IdentifyTarget) int { return showIdentify(app, log, t) }
	displays := services.NewDisplayService(mgr, log, platform.AccentColor, emit, identify)
	changes := services.NewChangeService(applier, log, emit)
	// File dialogs for profile export/import (Wails v3.1.0 DialogManager).
	pickSave := func(defaultName string) (string, error) {
		return app.Dialog.SaveFile().SetFilename(defaultName).AddFilter(text(textProfilesFilter), "*.json").PromptForSingleSelection()
	}
	pickOpen := func() (string, error) {
		return app.Dialog.OpenFile().CanChooseFiles(true).AddFilter(text(textProfilesFilter), "*.json").PromptForSingleSelection()
	}
	pickSaveDiagnostics := func(defaultName string) (string, error) {
		return app.Dialog.SaveFile().SetFilename(defaultName).AddFilter(text(textJSONFilter), "*.json").PromptForSingleSelection()
	}
	// Wails v3.1.0 Browser.OpenFile hands the path to the shell
	// (rundll32 url.dll,FileProtocolHandler), which opens folders in Explorer.
	openPath := func(path string) error { return app.Browser.OpenFile(path) }
	var win *application.WebviewWindow
	themeHooks := services.ThemeHooks{
		SystemDark: func() bool { return app.Env.IsDarkMode() },
		// Wails v3.1.0 has no public way to change a window's theme after
		// creation, so the frame/Mica variant is switched with DWM directly.
		ApplyWindow: func(dark bool) {
			application.InvokeAsync(func() {
				if win == nil {
					return
				}
				if err := platform.SetWindowDarkMode(uintptr(win.NativeWindow()), dark); err != nil {
					log.Warn("could not switch the window theme", "err", err)
				}
				if dark {
					win.SetBackgroundColour(application.NewRGB(32, 32, 32))
				} else {
					win.SetBackgroundColour(application.NewRGB(243, 243, 243))
				}
				if sw != nil {
					sw.applyTheme(dark)
				}
			})
		},
	}
	prefs := services.NewSettingsService(settings.Store{Dir: profileDir}, mgr, changes, log, emit, logging.Dir, openPath, pickSaveDiagnostics, themeHooks)
	profileSvc := services.NewProfileService(profiles.Store{Dir: profileDir}, mgr, changes, prefs, log, pickSave, pickOpen)
	inputs := services.NewInputService(profiles.Store{Dir: profileDir}, mgr, prefs, log, emit, services.InputHooks{
		Read:      platform.ReadDDCDevice,
		ReadInput: platform.ReadDDCInput,
		Set:       platform.SetDDCInput,
		Lock: func() (func() error, error) {
			return platform.AcquireApplyLock(recovery.Store{Dir: recoveryDir}.LockPath())
		},
	})
	services.LinkInputs(profileSvc, inputs)
	templateSvc := services.NewTemplateService(filepath.Join(profileDir, templates.DirName), profiles.Store{Dir: profileDir}, prefs, log)
	var q *quitter
	appSvc := services.NewAppService(profileSvc, log, services.AppHooks{
		ShowMain:     func(p services.ShowPage) { tr.showMain(p) },
		HideSwitcher: func() { sw.hide() },
		FitSwitcher:  func(h int) { sw.fit(h) },
		Identify:     func() { tr.identify() },
		Quit:         func() { q.quit("tray") },
	})

	app = application.New(application.Options{
		Name:        "ScreenOps",
		Description: "Multi-monitor management and display profiles for Windows",
		Services: []application.Service{
			application.NewService(displays),
			application.NewService(changes),
			application.NewService(profileSvc),
			application.NewService(prefs),
			application.NewService(appSvc),
			application.NewService(inputs),
			application.NewService(templateSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Logger: log,
		// A second launch exits and brings the running instance forward.
		// The CLI is a separate program and is not
		// affected; apply operations stay serialized by the apply lock.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: singleInstanceID,
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				if slices.Contains(d.Args, quitArg) {
					if q != nil {
						go q.quit("second launch with " + quitArg)
					}
					return
				}
				// A second start from the Run entry must not pop the window up.
				if tr != nil && !slices.Contains(d.Args, services.StartInTrayArg) {
					tr.showMain(services.ShowPage{})
				}
			},
		},
		// Every bound-method error reaches the UI with what happened, the
		// Windows API and code if any, and a suggested action.
		MarshalError: services.MarshalError,
		Windows: application.WindowsOptions{
			// WM_DISPLAYCHANGE reaches Wails' hidden main-thread window; we
			// only observe it (never consume it) and refresh the UI.
			WndProcInterceptor: func(_ uintptr, msg uint32, _, lParam uintptr) (uintptr, bool) {
				if platform.IsDisplayChangeMessage(msg) {
					displays.DisplayChanged()
				}
				if platform.IsColorSetChangeMessage(msg, lParam) {
					// Wails updates its cached dark-mode flag after this hook
					// runs; read the new state a moment later.
					time.AfterFunc(300*time.Millisecond, prefs.SystemThemeChanged)
				}
				return 0, false
			},
		},
	})

	// The initial theme comes from settings.json; "system" is left to Wails,
	// which follows Windows from the first frame.
	windowTheme := application.SystemDefault
	switch prefs.Current().Theme {
	case settings.ThemeDark:
		windowTheme = application.Dark
	case settings.ThemeLight:
		windowTheme = application.Light
	}
	bg := application.NewRGB(32, 32, 32)
	if prefs.Current().Theme == settings.ThemeLight {
		bg = application.NewRGB(243, 243, 243)
	}
	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "ScreenOps",
		Width:            1100,
		Height:           720,
		MinWidth:         860,
		MinHeight:        560,
		Hidden:           startInTray,
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: bg,
		Windows: application.WindowsWindow{
			BackdropType: application.Mica,
			Theme:        windowTheme,
		},
		URL: "/",
	})

	confirm = &confirmWindow{app: app, log: log}
	var quitting atomic.Bool
	sw = &switcher{app: app, log: log, quitting: &quitting}
	sw.create(windowTheme, prefs.Current().Theme == settings.ThemeDark ||
		(prefs.Current().Theme != settings.ThemeLight && app.Env.IsDarkMode()))
	q = &quitter{app: app, log: log, changes: changes, inputs: inputs, quitting: &quitting}
	tr = &tray{app: app, win: win, log: log, profiles: profileSvc, displays: displays, switcher: sw}
	tr.start()
	// Wails v3.1.0 Autostart: a value under
	// HKCU\Software\Microsoft\Windows\CurrentVersion\Run pointing at this
	// executable (no admin rights).
	services.ConnectDisplayLanguage(prefs, platform.DisplayLanguage)
	uiLanguage = func() string { return prefs.Language().Effective }
	services.ConnectAutostart(prefs, services.AutostartHooks{
		Enabled: app.Autostart.IsEnabled,
		Enable: func() error {
			return app.Autostart.EnableWithOptions(application.AutostartOptions{Identifier: "ScreenOps", Arguments: []string{services.StartInTrayArg}})
		},
		Disable: app.Autostart.Disable,
	})
	services.ConnectHotkeys(prefs, hotkeyRegistrar(app, log, func() { sw.toggle(modeCenter) }, appSvc.QuickApply))
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		log.Info("application started")
		if quitOnly {
			go q.quit(quitArg)
			return
		}
		go tr.refresh()
		go watchUIThread(log, q)
		go services.RegisterHotkeys(prefs) // global hotkeys need the running app (Wails GlobalShortcut)
	})
	// Closing the main window hides it to the notification area unless the
	// user chose "quit on close". Quitting (tray Quit or
	// the setting) reverts an unconfirmed change in
	// ChangeService.ServiceShutdown.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		if prefs.Current().QuitOnClose {
			e.Cancel() // the quitter closes everything
			q.quit("window")
			return
		}
		e.Cancel()
		win.Hide()
		// Profiles may have been saved, renamed or deleted in the window.
		go tr.refresh()
	})

	if err := app.Run(); err != nil {
		log.Error("app exited with error", "err", err)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log.Info("app exit")
}
