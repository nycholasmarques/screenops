<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="build/logo/logo-dark.png">
    <img src="build/logo/logo-light.png" alt="ScreenOps" width="480">
  </picture>
</p>

# ScreenOps

Display profiles for Windows 11. Save how your monitors are arranged (which ones are on, which is primary, resolution, refresh rate, rotation, position) and switch between those setups from the app, the notification area or a hotkey. Every change is checked by Windows first, and it is reverted by itself unless you confirm it.

It is meant for desks where monitors have different sizes and orientations, or are shared with another computer or a console: one profile for the PC alone, one for working with a laptop on the second monitor, one for playing on the main monitor.

Free and open source (MIT). No account, no network access, no telemetry. No admin rights needed. In English and Brazilian Portuguese (O app está disponível em português do Brasil).

![Moving a monitor on the Displays screen, applying, and keeping the change](docs/media/displays.gif)

<sub>Recorded with the demo build, which shows three fictional monitors (`wails3 task build:demo`).</sub>

## Install

Download from the [releases page](../../releases):

- `ScreenOps-<version>-windows-amd64-setup.exe`: installs for the current user in `%LOCALAPPDATA%\Programs\ScreenOps`, with a Start menu shortcut. No admin rights.
- `ScreenOps-<version>-windows-amd64.zip`: portable. Extract anywhere and run `ScreenOps.exe`.

Both include `screenops-cli.exe`, the command-line tool. `SHA256SUMS.txt` lists the checksums:

```powershell
Get-FileHash .\ScreenOps-1.0.0-windows-amd64-setup.exe -Algorithm SHA256
```

Requirements: Windows 11 x64 and the WebView2 Runtime (included in Windows 11; the installer adds it if it is missing).

### Unsigned executables

The executables are not code-signed. On first run Windows SmartScreen shows "Windows protected your PC"; choose *More info* → *Run anyway*. On a PC with **Smart App Control** turned on, Windows blocks unsigned programs and ScreenOps does not start. There is no per-program exception: it runs only where Smart App Control is off or in evaluation mode. You can build it from source instead (see [Build from source](#build-from-source)).

### Uninstall

*Settings → Apps → Installed apps → ScreenOps → Uninstall.* The uninstaller closes ScreenOps (reverting an unconfirmed change), removes the *Start with Windows* entry if it points to the installed copy, and asks whether to delete your profiles, settings and logs. The default is to keep them.

## Using ScreenOps

- **Dashboard:** your monitors drawn to scale (portrait monitors tall, ultrawides wide), numbered. *Identify* shows each number on the monitor itself. The profile that matches the current layout is shown, and favorite profiles get a button.
- **Displays:** edit the layout. Drag monitors (they snap to each other's edges; Windows does not allow gaps or overlaps), turn them on or off, choose the primary, resolution, refresh rate and rotation. Nothing changes until *Apply*. Monitors can have nicknames.
- **Profiles:** *New profile* starts from a template (Desktop, Work, Console, Hybrid; in Portuguese: Desktop, Trabalho, Console, Híbrido) and asks which of your monitors plays each part, or saves the current layout. Profiles can be edited without touching Windows, duplicated, exported and imported.
- **Settings:** theme, language (follows Windows, or English or Português (Brasil)), confirmation timeout, hotkeys, start with Windows, what closing the window does, experimental input switching, the welcome tour, and under *Troubleshooting* the logs folder and a diagnostics file.

Creating a profile from the Console template:

![New profile from a template](docs/media/new-profile.gif)

### Every change can be undone

Before a change, ScreenOps asks Windows to validate it and saves the current configuration to disk. After it, "Keep these display settings?" appears on the primary monitor. If you do not answer within the timeout (15 seconds by default), the previous layout comes back. Esc reverts at once.

If a screen stays dark, wait for the countdown. If ScreenOps was closed or crashed in the middle of a change, run:

```powershell
screenops-cli recover
```

### Notification area and hotkeys

- Closing the window keeps ScreenOps in the notification area (change it in Settings → *Closing the window*). A click on its icon opens a panel with your profiles, *Open ScreenOps*, *Identify* and *Quit*.
- `Ctrl+Alt+M` (by default) opens the quick switcher on the monitor under the mouse: type to filter, `Enter` applies, `Esc` closes.
- Each profile can have its own hotkey (Settings → *Hotkeys*): Ctrl, Alt or Win plus a letter, digit or F1–F24. A combination another program already uses is refused.
- *Start with Windows* adds a per-user entry (`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`) that starts ScreenOps in the notification area. It points to the current `ScreenOps.exe`; after moving the file, turn it on again.

Changes made from the notification area, a hotkey or the switcher show the same confirmation and revert the same way.

![Quick switcher: filter, Enter, keep](docs/media/quick-switcher.gif)

### Monitors that are not connected

A profile names its monitors by their identity (EDID manufacturer, product and serial number), not by `DISPLAY1/2/3`. When a monitor in a profile is not connected, the profile says which one and offers *Apply without it*; the monitors that are there change, the missing one is left out. When ScreenOps cannot tell two monitors apart (same model without a serial number), it asks which is which and never guesses.

Monitors that a profile does not list are either left as they are or turned off, as chosen in the profile.

### Input switching (experimental)

Off by default (Settings → *Input switching (experimental)*). ScreenOps can switch a monitor's input (HDMI, DisplayPort…) over DDC/CI, so a profile can turn the main monitor over to a console or a laptop. On the Displays screen you name the inputs a monitor reports and test them; a tested input switches back after 10 seconds unless you keep it. Many monitors do not support this or ignore the command; those can be hidden.

### Command line

`screenops-cli` lists and inspects monitors, changes the display configuration with the same validation and confirmation (in the terminal), manages profiles and recovers an interrupted change. Output is a table or JSON (`--json`). See [docs/cli.md](docs/cli.md).

## Files

```
%APPDATA%\ScreenOps\
  settings.json           app preferences and hotkeys (start with Windows is a registry entry)
  monitors.json           monitors seen so far, with nicknames and named inputs
  profiles\<id>.json      one file per profile (.bak keeps the previous version)
  templates\*.json        your profile templates
  recovery\pending.json   the configuration to restore if a change is interrupted
%LOCALAPPDATA%\ScreenOps\
  logs\screenops-YYYYMMDD.log
```

All files are plain JSON written atomically. Nothing leaves your PC. The diagnostics file (Settings → *Troubleshooting*) contains the monitor layout and the app version, with serial numbers removed.

## Limitations

- Windows 11 x64 only.
- Display scaling (DPI) is not stored in profiles: Windows exposes per-monitor scaling only through undocumented APIs.
- A monitor switched to another device's input usually disappears from Windows. ScreenOps cannot read its state until it comes back.
- Input switching depends on the monitor's firmware: some do not answer DDC/CI, some accept the command and do nothing. `screenops-cli recover` restores the layout but not the inputs, and the command-line tool does not switch inputs.
- Built-in templates exist for 2 and 3 monitors. For other counts, start from the current layout or save your own template from a profile.
- Global hotkeys do not work while a program running as administrator, or the sign-in or UAC screen, has the focus (a `RegisterHotKey` limitation).
- Changes are refused when ScreenOps runs under a different Windows account than the one signed in (for example from an elevated prompt of another user), because the recovery data is per user.
- Tested on one desk with three monitors. Other graphics drivers and monitors can behave differently; the diagnostics file helps when reporting a problem.

## Build from source

Windows 11, Go 1.27, Wails CLI v3.1.0, Node.js 24 and npm. No C compiler. Details, including the installer build, are in [docs/setup-windows.md](docs/setup-windows.md).

```powershell
cd frontend; npm ci; cd ..
wails3 task build          # bin\screenops.exe and bin\screenops-cli.exe
wails3 task check          # gofmt, go vet, Go tests, frontend typecheck and tests
```

The unit tests use an in-memory display provider and never change your display configuration.

## Documentation

- [docs/cli.md](docs/cli.md): command-line tool and JSON formats
- [docs/architecture.md](docs/architecture.md): how the code is organized and how a change is applied
- [docs/setup-windows.md](docs/setup-windows.md): development setup and release build
- [DESIGN.md](DESIGN.md): user interface design
- [AGENTS.md](AGENTS.md): rules for contributors and coding assistants
- [CHANGELOG.md](CHANGELOG.md)

## License

[MIT](LICENSE)
