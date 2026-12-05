# screenops-cli

The command-line tool of ScreenOps, installed next to `ScreenOps.exe`. It uses the same code as the app: the same monitor identity, profile matching, validation, confirmation and rollback.

```
screenops-cli list                 table of all known monitors
screenops-cli inspect <monitor>    full details of one monitor
screenops-cli topology [--all]     raw CCD paths and modes (active only, or all paths)
screenops-cli version              version, commit, build date
screenops-cli ddc list             experimental: DDC/CI capabilities and current
                                   input source of each active monitor; read-only
screenops-cli ddc set-input <monitor> <hex value> [--yes]
                                   experimental: CHANGES the monitor's input (VCP 0x60);
                                   only values the monitor declares; retype to confirm

screenops-cli set <monitor> [--enable|--disable] [--primary] [--mode WxH[@Hz]]
                  [--orientation 0|90|180|270] [--position X,Y] [--dry-run] [--timeout 15s]
screenops-cli apply --file desired.json [--dry-run] [--timeout 15s]
screenops-cli recover [--discard]

Global flags (anywhere on the line):
  --json             machine-readable output (schema below)
  --log-level LEVEL  debug | info | warn | error (default info)
  --verbose          also mirror logs to stderr
```

`<monitor>` is an exact ID, a unique ID prefix (`DEL`), or a unique name prefix (`u27` → "U2723QE"), case-insensitive. Several matches are an error.

## Changing displays

`set` / `apply` plan the change, check ScreenOps' own rules, ask Windows to validate it, save a recovery snapshot, apply it **temporarily**, re-read the state and compare, then wait for confirmation in the terminal: **Enter** or **y** keeps it (and saves it for the next boot), **n**, **Ctrl+C** or closing the console window reverts, no answer within `--timeout` reverts. `--dry-run` stops after Windows' validation and changes nothing.

Rules: exactly one enabled primary at (0,0) after normalization; at least one enabled monitor; the primary cannot be disabled (make another one primary first); no overlaps; the desktop must stay connected; resolutions/refresh rates must be in the monitor's mode list. A newly enabled monitor without `--position` is placed next to the existing ones, closest to the primary. A monitor that changes size keeps the edge it shares with its neighbours.

If a process dies while waiting, every later command warns; `recover` restores the saved configuration, `recover --discard` forgets it.

`apply --file` takes a desired topology (monitors not listed are kept as they are):

```json
{
  "schemaVersion": 1,
  "monitors": [
    { "id": "DEL-A1B2-1a2b3c4d", "primary": true },
    { "id": "GSM-C3D4-5e6f7a8b", "enabled": false },
    { "id": "AUS-E5F6-9c0d1e2f", "resolution": { "width": 2560, "height": 1440 }, "refreshHz": 144, "orientation": 0, "position": { "x": 3440, "y": 0 } }
  ]
}
```

Exit codes: `0` ok (confirmed, or dry run accepted) · `1` runtime error (including Windows rejecting or not applying the change — previous configuration restored) · `2` usage error · `3` monitor not found / ambiguous query · `4` change breaks a ScreenOps rule · `5` not confirmed, reverted · `6` another change in progress, or an interrupted change must be recovered first · `7` the process runs under a different Windows account than the signed-in user (changes, `recover` and `recover --discard` are refused; read-only commands and `--dry-run` still work — use a normal terminal opened by the signed-in user) · `8` profile does not fit the connected monitors (a monitor it enables is not connected, or a probable/ambiguous monitor was not confirmed).

Logs go to `%LOCALAPPDATA%\ScreenOps\logs\screenops-YYYYMMDD.log` (JSON lines).

## Profiles

```
screenops-cli profile create --from-current --name "Desktop" [--description "..."] [--unlisted preserve|disable]
screenops-cli profile list                 # * marks the profile that matches the current configuration
screenops-cli profile show Desktop         # saved state + how each monitor matches now
screenops-cli profile apply Desktop [--allow-partial] [--dry-run] [--timeout 15s]
screenops-cli profile match
screenops-cli profile rename Desktop "Desk" · profile duplicate Desk "Desk 2" · profile delete "Desk 2" [--yes]
screenops-cli profile export profiles.json [Desktop Work]   # all profiles if none named
screenops-cli profile import profiles.json [--on-conflict rename|replace|skip]
screenops-cli monitors list                # known monitors, nicknames, connected or not
screenops-cli monitors rename DEL-A1B2-1a2b3c4d Vertical
```

Profiles are addressed by name (case-insensitive), full id or unique id prefix. A profile stores, per monitor, its identity fingerprint, enabled, primary, unrotated resolution, exact refresh rate, orientation and position (absolute, primary at 0,0). Monitors the profile does not list are left alone (`--unlisted preserve`, default) or disabled (`disable`). Display scaling (DPI) is **not** stored: it can only be changed through undocumented Windows APIs.

Before applying, each saved monitor is matched against the connected ones: **exact** is used as is; **probable** (same model without serial on another port) asks `[y/N]`; **ambiguous** (identical twins) lists the candidates and asks for a number; **missing** refuses the apply if the profile enables that monitor — `--allow-partial` applies the rest, except when the profile's primary is missing (positions are relative to it). Without an interactive answer nothing is picked. Monitors whose saved mode is not in their mode list are warned about; Windows still validates. The apply itself is the same as `set`: validation, temporary apply, confirmation, rollback. If the profile already matches, nothing is applied. A profile can also hold a per-monitor `inputSource` (experimental): the app switches those inputs; the CLI does not, and prints each one as `skipped:`.

Files: `%APPDATA%\ScreenOps\profiles\<id>.json` (one per profile, previous version kept as `.bak`) and `%APPDATA%\ScreenOps\monitors.json`. Export files (`"kind": "screenops-profiles"`) contain the profiles plus the known monitors they refer to (with nicknames). Import validates the whole file first; if a profile id or name already exists it stops without writing anything unless `--on-conflict` says to `rename` (import as "Name (2)" with a new id), `replace` or `skip`. Existing nicknames are kept. A profile with a newer `schemaVersion` is shown read-only and never overwritten; an unreadable file is reported and skipped without hiding the others.

## Profile templates

```
screenops-cli template list [--json]
```

Lists the profile templates: the built-in ones (Desktop, Work, Console, Hybrid for 3 monitors; Desktop, Work, Console for 2) and yours, from `%APPDATA%\ScreenOps\templates\*.json`. A template describes roles ("Main monitor", "Second monitor"…), whether each is on in Windows, which one is primary, and what each monitor shows (this PC, or another device that you name). It holds no monitor identity, mode or position, so it can be shared. Files that cannot be used are listed after the table with the reason (`not used: <file> — <reason>`). The built-in templates also carry a `translations` object with their text in Portuguese (Brazil), which the app shows when that is its language; the CLI shows the English text. Your own templates cannot have `translations` (a file with it is not used, so that ScreenOps 1.0 can still read every template you write). Creating a profile from a template is done in the app.

Template file (`"kind": "screenops-template"`, `"schemaVersion": 1`, at most 64 KiB; unknown fields are refused):

```json
{
  "kind": "screenops-template", "schemaVersion": 1,
  "id": "gaming-2", "name": "Gaming", "description": "Optional, up to 200 characters.",
  "icon": "console", "unlistedPolicy": "preserve",
  "slots": [
    { "role": "main", "label": "Main monitor", "enabled": false, "device": "Console" },
    { "role": "second", "label": "Second monitor", "enabled": true, "primary": true, "device": "this-pc" }
  ]
}
```

Rules: `id` and each `role` use `a-z`, `0-9` and `-`; ids are unique across the catalog; exactly one slot is primary, and it is on; a slot that shows another device (`device` other than `this-pc`) must be off in Windows; `icon` is `desktop`, `work`, `console`, `hybrid` or empty; `unlistedPolicy` is `preserve` or `disable`.

## JSON schema (`schemaVersion: 1`)

The schema version is independent of the app version and bumps on any breaking change.

`list --json` → `Snapshot`; `inspect --json` → one `Monitor`.

### Snapshot

| Field | Type | Notes |
|---|---|---|
| `schemaVersion` | int | `1` |
| `capturedAt` | RFC 3339 string | UTC |
| `monitors` | `Monitor[]` | active first, then primary, then by position |
| `warnings` | string[] | omitted when empty; CCD/GDI disagreements and partial failures |

### Monitor

| Field | Type | Notes |
|---|---|---|
| `id` | string | Stable ID `MFG-PROD-<8 hex>`: EDID manufacturer and product code plus a hash of the identity. Collisions get `~n` and `ambiguous: true`. |
| `identityStrength` | `"strong"` \| `"weak"` | `strong` = based on a plausible EDID serial; `weak` = bound to the port/device instance |
| `ambiguous` | bool | |
| `name` | string | EDID monitor name, falling back to the CCD friendly name |
| `connection` | string | e.g. `DisplayPort`, `HDMI`, `Internal` |
| `state` | `"active"` \| `"detected-disabled"` | monitors Windows does not see are not listed |
| `primary` | bool | |
| `bounds` | Rect | desktop rectangle, **rotated** (portrait → tall) |
| `workArea` | Rect | bounds minus taskbar |
| `resolution` | Size | source mode, **unrotated** (a portrait 3440×1440 monitor → 3440×1440) |
| `refresh` | `{numerator, denominator}` | exact rational from CCD |
| `refreshHz` | number | rounded to 3 decimals |
| `orientation` | `0` \| `90` \| `180` \| `270` | degrees |
| `gdiDeviceName` | string | `\\.\DISPLAYn` — **volatile**, diagnostics only |
| `nativeResolution` | Size | preferred mode from the monitor |
| `diagonalInches` | number | from EDID physical size |
| `availableModes` | `{width, height, refreshHz, bitsPerPixel}[]` | unrotated; active monitors only |
| `identity` | Identity | fingerprint (below) |
| `volatile` | `{adapterLuid, sourceId, targetId}` | valid only for the current boot/topology; never use as identity |
| `unavailable` | `{field, reason}[]` | every field that could not be read, with the reason (no invented values) |

Rect = `{x, y, width, height}`; Size = `{width, height}`. Fields listed in `unavailable` are omitted.

### Identity

`manufacturerId` (PNP, 3 letters), `productCode` (4 hex), `serialNumber` (EDID numeric), `serialString` (EDID 0xFF descriptor), `edidName`, `manufactureYear`, `devicePath`, `deviceInstance`, `connectorInstance`, `adapterDevicePath`, `edidAvailable`.

### Rotation convention

`resolution` and `availableModes` are always **unrotated** (the panel's native orientation, as CCD source modes are). `bounds`/`workArea` are the actual desktop rectangles and are rotated for 90°/270°. Observed on real hardware: a 3440×1440 ultrawide in portrait reports source mode 3440×1440 and desktop rect 1440×3440; `EnumDisplaySettings` returns modes in the current orientation, so ScreenOps swaps them back.
