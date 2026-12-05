# Architecture

## 1. Overview

```
┌────────────────────────────┐      ┌──────────────────────────┐
│ ScreenOps.exe (Wails, GUI) │      │ screenops-cli.exe        │
│  frontend/ React + TS      │      │  cmd/screenops-cli       │
│        ▲ bindings/events   │      │                          │
│  services/ (thin adapters) │      │                          │
└──────────────┬─────────────┘      └─────────────┬────────────┘
               │                                  │
        ┌──────▼──────────────────────────────────▼──────┐
        │ internal/ (OS-neutral core)                     │
        │  display/    domain types, Manager, PlanChange  │
        │  recovery/   apply pipeline, snapshot, rollback │
        │  profiles/   model, storage, matching           │
        │  templates/  profile templates                  │
        │  settings/   settings.json, hotkeys             │
        │  ddc/        DDC/CI capability parsing          │
        │  edid/  jsonfile/  version/                     │
        └──────────────────────┬─────────────────────────┘
                               │ display.Provider / Changer
        ┌──────────────────────▼─────────────────────────┐
        │ internal/platform   (OS selection, build tags)  │
        ├─────────────────────────────────────────────────┤
        │ internal/platform/windows                       │
        │  CCD topology and apply, EDID, GDI, DDC/CI,     │
        │  apply lock, account check                      │
        │  win32/ raw bindings (x/sys/windows, LazyDLL)   │
        └─────────────────────────────────────────────────┘
```

- `internal/display` owns the domain model: `Monitor`, monitor IDs, `Mode`, `Orientation`, `Snapshot`, `DesiredTopology`, and `PlanChange`, which checks a requested change against ScreenOps' own rules and normalizes the layout.
- `display.Provider` has two implementations: the Windows one and an in-memory fake (`internal/display/displaytest`) used by every unit test, so tests never touch the real display configuration. The demo build (tag `demo`, see `provider_demo.go`) also uses it, to show fictional monitors in recordings.
- `services/` exposes the core to the frontend through Wails v3 bindings and events. No business rules live there.
- The GUI and the CLI are separate programs over the same core. The CLI is a console program, so it can report in the terminal and run from scripts; the GUI is a GUI-subsystem program, so it opens no console window.
- Only `internal/platform/<os>/` imports OS APIs. Entry points get the provider from `internal/platform`, which picks the implementation by build tags; on other systems every call fails with `ErrUnsupported`. CI cross-compiles the core, CLI and GUI for Linux to keep it that way. Only Windows is implemented.

## 2. Windows integration

| Need | API |
|---|---|
| Topology (paths, modes) | `GetDisplayConfigBufferSizes`, `QueryDisplayConfig` (`QDC_ALL_PATHS`, `QDC_ONLY_ACTIVE_PATHS`) |
| Monitor name, device path, EDID IDs, connector | `DisplayConfigGetDeviceInfo` → `DISPLAYCONFIG_TARGET_DEVICE_NAME` |
| GDI device name (`\\.\DISPLAYn`) | `DisplayConfigGetDeviceInfo` → `DISPLAYCONFIG_SOURCE_DEVICE_NAME` |
| Available modes | `EnumDisplaySettingsW` |
| Monitor rectangle, work area, primary | `EnumDisplayMonitors`, `GetMonitorInfoW` |
| EDID serial and name | Registry `HKLM\SYSTEM\CurrentControlSet\Enum\DISPLAY\<id>\<instance>\Device Parameters\EDID` (read-only) |
| Apply | `SetDisplayConfig` (`SDC_VALIDATE`, `SDC_APPLY`, `SDC_USE_SUPPLIED_DISPLAY_CONFIG`, `SDC_SAVE_TO_DATABASE`) |
| Topology change notification | `WM_DISPLAYCHANGE` |
| Global hotkeys | `RegisterHotKey` with `MOD_NOREPEAT` (through the Wails global shortcut manager) |
| Input switching (experimental) | `dxva2.dll` physical monitor handles, `GetCapabilitiesStringLength`/`CapabilitiesRequestAndCapabilitiesReply`, `GetVCPFeatureAndVCPFeatureReply`/`SetVCPFeature`, VCP code `0x60` only |

Binding rules: functions are loaded with `windows.NewLazySystemDLL`; structs mirror the Windows SDK headers exactly and have size and offset tests; unions are byte arrays with typed accessors; CCD functions return `LONG` status codes that are checked directly. The process is Per-Monitor DPI Aware v2.

Behavior observed on real hardware:

- `DISPLAYCONFIG_TARGET_DEVICE_NAME.edidManufactureId` is byte-swapped relative to the big-endian PNP ID in the EDID and is swapped before decoding.
- Source modes are **unrotated**; the desktop rectangle of a 90°/270° monitor is rotated. `EnumDisplaySettings` lists modes in the *current* orientation. See the rotation convention in [cli.md](cli.md#rotation-convention).
- CCD and GDI data are cross-checked on every snapshot; disagreements become `warnings` instead of being resolved silently.

## 3. Monitor identity

Profiles must find "the same physical monitor" after reboots, port changes, driver updates and topology changes. `\\.\DISPLAYn`, array positions, adapter LUIDs and source/target IDs change; the EDID name is not unique; the device path is tied to a port.

- **ID** = `MFG-PROD-<first 8 hex of SHA-256>` over an identity key: EDID manufacturer and product code plus the serial string descriptor, else a plausible numeric serial (not 0, not a known dummy value). With a serial the identity is **strong**. Without one the key uses the device instance or device path, which ties it to the port, and the identity is **weak**. IDs that collide get a `~n` suffix and are flagged ambiguous.
- Profiles and `monitors.json` store the whole fingerprint (manufacturer, product, serials, EDID name, device path and instance, connector), never source/target IDs or LUIDs; those are resolved when applying.
- **Matching** a saved monitor against the connected ones (`internal/profiles/match.go`). Candidates are connected monitors (on or off in Windows) of the same manufacturer and product code:

| Situation | Result |
|---|---|
| Same ID, strong identity | **Exact** |
| Same ID, weak identity, and another weak monitor of the same model is connected | **Ambiguous** (swapped cables would go unnoticed) |
| Same ID flagged ambiguous | **Ambiguous** |
| No same ID, one unclaimed candidate | **Probable** (e.g. a weak monitor moved to another port); the user confirms |
| No same ID, several candidates | **Ambiguous**; the user chooses |
| Strong saved identity vs. strong present identity with another serial | Not a candidate (another unit of the same model) |
| No candidate | **Missing**; blocks a full apply only if the profile turns that monitor on |

Nothing short of an exact match is used without the user's answer. Connected monitors no saved display refers to are "unlisted" and handled by the profile's unlisted policy (leave as they are, or turn off).

## 4. Safe apply and recovery

A wrong change can leave the PC without a usable screen, and the app can crash in the middle. Every change, from the GUI, the CLI, a profile, a hotkey or the notification area, goes through `recovery.Applier`:

```
DesiredTopology ──► display.PlanChange (own rules, layout normalization)   portable
                      │
recovery.Applier ─────┤ lock (in-process + LockFileEx) → no interrupted change?
                      ├─► Changer.Validate (SDC_VALIDATE)                     windows
                      ├─► Changer.Capture → recovery\pending.json (atomic)
                      ├─► Changer.Apply (temporary, not saved to the database)
                      ├─► re-read + display.Verify ── mismatch ──► Restore
                      └─► Pending: Confirm → Persist (SDC_SAVE_TO_DATABASE)
                                   Revert / timeout → Restore
```

- **Own rules** (`PlanChange`): exactly one enabled primary, at (0,0) after normalization; at least one enabled monitor; the primary cannot be turned off; no overlaps or gaps; resolutions and refresh rates from the monitor's mode list.
- **Flags.** Validate: `SDC_VALIDATE | SDC_USE_SUPPLIED_DISPLAY_CONFIG`. Temporary apply and rollback: `SDC_APPLY | SDC_USE_SUPPLIED_DISPLAY_CONFIG`. After confirmation: the same plus `SDC_SAVE_TO_DATABASE`. `SDC_ALLOW_CHANGES` is not used, so Windows cannot change the validated modes ([SetDisplayConfig](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-setdisplayconfig)).
- **Request.** Only active paths are sent, primary first. Monitors that stay on keep their path and timing unless their mode or rotation changes. A monitor being turned on gets a path with a source ID that is free on its adapter. Monitors being turned off are left out.
- **Lock.** A byte-range lock on `%APPDATA%\ScreenOps\recovery\apply.lock` (`LockFileEx`, exclusive, fail at once) plus an in-process mutex serialize changes across all ScreenOps processes. A file lock belongs to the handle, so Windows releases it when the process dies; a named mutex would belong to an OS thread, and goroutines move between threads.
- **Snapshot.** The active path and mode arrays, byte for byte with a versioned header, written atomically to `pending.json` before applying.
- **Timer.** The confirmation countdown runs in Go (`recovery.Pending`), never in the UI. Closing the app or the CLI's console during the countdown reverts.
- **Interrupted change.** A `pending.json` while the lock is free means the applying process died. The CLI warns on every command, the app shows a banner, and `screenops-cli recover` restores it (`--discard` forgets it).
- **Same account only.** The lock, the snapshot and the logs are in the user profile. A process running under another Windows account would not see them, so every change compares the process token's account with the session user and refuses if they differ (CLI exit code 7). Elevation with the same account is fine.
- **Limits.** Adapter LUIDs change at every boot, so a snapshot cannot be restored after a reboot (Windows does not keep an unsaved configuration across a reboot either). If a monitor was unplugged in between, recovery is best effort.

Input switching hooks into the same pipeline: a monitor that the profile turns off is switched before the topology change; one that stays on, after the user confirms. Without confirmation the inputs are switched back.

## 5. Persistence

```
%APPDATA%\ScreenOps\
  settings.json          theme, language, timeout, hotkeys, favorites, close option, input switching (app only)
  monitors.json          known monitors: identity, nickname, named inputs
  profiles\<uuid>.json   one file per profile
  templates\*.json       user templates
  recovery\pending.json  snapshot of an unconfirmed change
  recovery\apply.lock
%LOCALAPPDATA%\ScreenOps\
  logs\screenops-YYYYMMDD.log   JSON lines (log/slog)
```

`internal/jsonfile` writes every file: deterministic JSON, temp file + fsync + rename, a `.bak` of the previous version. Reads refuse files over 8 MiB. Every file has a `schemaVersion`, independent of the app version. A profile with a newer schema is shown read-only and never overwritten; an unreadable file is reported and skipped without hiding the others. An unreadable or newer `settings.json` is reported on the Settings screen and the defaults are used until the user saves; nothing is rewritten silently at startup. The CLI does not read `settings.json`: `--timeout` has its own 15 s default.

`internal/profiles` owns the profile model, the store, matching (`MatchProfile` → `Report`), the user's choices, conversion to a `DesiredTopology` and current-profile detection. Templates (`internal/templates`) describe roles only and hold no monitor identity, mode or position; the built-in ones are embedded with `go:embed`, user files are read from `templates\` (64 KiB each at most, unknown fields refused).

## 6. App

- **Errors.** `main.go` sets `Options.MarshalError = services.MarshalError`, so every failed call reaches the UI as a `services.ErrorInfo`: what happened, the Windows API and code when one failed, and what to do.
- **Extra windows** (`overlays.go`): the identify overlays and the confirmation window load the same frontend with `?view=identify|confirm`. A monitor is matched to a Wails screen by its physical bounds. The confirmation window opens on the primary monitor when a change is pending and only shows the Go timer.
- **Notification area and quick switcher** (`tray.go`, `switcher.go`): a click on the icon opens the switcher window in "tray" mode, anchored above the icon, instead of the native tray menu. The quick switcher opens on the monitor under the mouse.
- **Single instance.** A second launch brings the running window forward; `ScreenOps.exe --quit` asks the running instance to quit (the installer uses it), which reverts an unconfirmed change.
- **Theme.** `settings.json` holds `dark`, `light` or `system`. Wails v3.1.0 cannot change a window's theme after creation, so `SettingsService` sets the frame and Mica variant through `DwmSetWindowAttribute(DWMWA_USE_IMMERSIVE_DARK_MODE)` and emits `theme:changed`. Theme and accent changes in Windows arrive as `WM_SETTINGCHANGE("ImmersiveColorSet")`.
- **Language.** `settings.json` holds `system`, `en` or `pt-BR`. *Automatic* reads the Windows display language (`GetUserPreferredUILanguages`, first entry) and gives pt-BR for any Portuguese variant, English otherwise. The texts live in a typed catalog in `frontend/src/i18n/` (English is the source; a test keeps the other catalogs' keys, placeholders and plural forms in step). Each window reads the language before its first render and follows `language:changed`, so a change applies everywhere at once. The core never builds sentences for the app: a planned change (`display.Change`), a profile difference, a matching reason, a mode problem, an input note and an error (`ErrorInfo.kind`) reach the frontend as data, and `frontend/src/lib/describe.ts` and `lib/errors.ts` word them; each also has an English `String()` for the CLI and the log. The few texts Windows draws (tray tooltip, file-dialog filters, window titles) come from a small catalog in `nativetext.go`.
- **Topology changes.** `main.go` observes `WM_DISPLAYCHANGE` in the Wails window procedure (never consumes it); `DisplayService` debounces it for 500 ms and emits `display:topology-changed`, and the UI reloads. Unplugging a monitor that is already off in Windows does not change the desktop, so no event arrives; the next reload shows it.
- **Frontend.** React, TypeScript (strict), Vite, Tailwind CSS v4 and shadcn/ui; the design is in [DESIGN.md](../DESIGN.md). Canvas geometry (scaling, snapping, guides) is pure TypeScript with unit tests; the backend decides final positions.

## 7. Build and versioning

- Wails v3 Taskfile build (`wails3 task build`); the version comes from `git describe --tags` and is injected with `-ldflags -X .../internal/version.Version=...` into both programs.
- `wails3 task release` builds the portable zip, the per-user NSIS installer and `SHA256SUMS.txt` (see [setup-windows.md](setup-windows.md)).
- CI on GitHub Actions (`windows-latest`): `gofmt`, `go vet`, Go tests, frontend typecheck and tests, build, Linux cross-compile check. A pushed tag `vX.Y.Z` runs the release workflow and creates a draft release.
