# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Settings → *Language*: Automatic (follows the Windows display language), English or Português (Brasil). The choice applies at once in every window and is saved as `language` in `settings.json`; a file without it reads as Automatic, and 1.0 still reads a file that has it. Every screen of the app is translated into Brazilian Portuguese; numbers, refresh rates, dates and times follow the chosen language. Messages that come from the core (the list of changes, profile differences, errors) are still in English.

## [1.0.0] - 2026-12-04

First public release.

### Added

- Monitor discovery: active and connected-but-off monitors with mode, refresh rate, rotation, position, primary, work area, available modes and EDID data. Stable monitor IDs from the EDID identity (manufacturer, product, serial), never `DISPLAY1/2/3`.
- Safe display changes: ScreenOps' own rules, validation by Windows, a recovery snapshot saved to disk, a temporary apply that is checked after it is made, and a confirmation countdown (5–60 s, 15 s by default) that reverts by itself. Changes are serialized across processes, and an interrupted change is detected and recovered with `screenops-cli recover`.
- Dashboard with the monitors drawn to scale, numbered, with *Identify* on the monitors themselves and nicknames.
- Displays screen: drag-and-snap layout editor with alignment guides and keyboard moves, on/off, primary, resolution, refresh rate and rotation, applied only after Windows validates the layout.
- Profiles: save the current layout or create one from a template (Desktop, Work, Console, Hybrid for 3 monitors; Desktop, Work, Console for 2) by choosing which monitor plays each part; edit offline, duplicate, rename, export and import; favorites on the Dashboard; a plain-language summary of what each profile does. Monitors are matched by identity; anything uncertain is asked, and a missing monitor can be left out.
- Your own templates in `%APPDATA%\ScreenOps\templates`, and *Save as template* from a profile (roles only, no monitor identity).
- Notification-area panel with the profiles, quick switcher (`Ctrl+Alt+M`), a hotkey per profile, start with Windows, and single instance. `ScreenOps.exe --quit` closes a running copy.
- Experimental input switching over DDC/CI (off by default): name and test a monitor's inputs, and let a profile switch them; inputs are switched back if the change is not confirmed.
- `screenops-cli`: list and inspect monitors, change the configuration with confirmation in the terminal, profiles, templates, DDC/CI read and input switch, recovery; table or JSON output.
- Light and dark themes (or follow Windows) with the Windows accent color; welcome tour on first start; clear error messages with the Windows API and code when one failed; diagnostics export with serial numbers removed.
- Portable zip and a per-user installer (no admin rights). The uninstaller removes the *Start with Windows* entry and asks whether to delete profiles, settings and logs.

### Known limitations

- Windows 11 x64 only. The executables are not code-signed: SmartScreen warns on first run, and Smart App Control blocks them.
- Display scaling (DPI) is not stored in profiles.
- Input switching depends on the monitor's firmware; `screenops-cli recover` restores the layout but not the inputs, and the CLI does not switch inputs.
- Built-in templates cover 2 and 3 monitors.

[Unreleased]: https://github.com/nycholasmarques/screenops/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/nycholasmarques/screenops/releases/tag/v1.0.0
