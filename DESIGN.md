# DESIGN.md — ScreenOps design system

Visual direction: **Fluent / Windows 11 native feel**. The app should look like it belongs next to Windows Settings, not like a web page. Dark theme is the default; the light theme uses the same tokens, and *Use Windows setting* follows the Windows app theme.

Stack: React + TypeScript + Tailwind CSS v4 (`@theme` tokens) + shadcn/ui (Radix primitives), restyled to Fluent proportions. Icons: **Fluent UI System Icons** (`@fluentui/react-icons`) — fall back to `lucide-react` only if an icon is missing.

## 0. Brand

- **Symbol:** three monitors of a mixed desk: a portrait monitor on the left, one monitor above, and the primary monitor below it, drawn in blue with a stand. The app icon puts it on a dark rounded tile (`#1F2A3B` → `#111824`), so it reads on light and dark taskbars.
- **Colors:** outline gray `#A3AFC2`, brand blue `#4BA3FF` (`#1F7AE0` on light backgrounds). These are fixed brand colors, used only in the logo; the UI keeps using the tokens below.
- **Sources:** `build/logo/*.svg`. `mark.svg` (large sizes), `mark-32.svg` and `mark-16.svg` (drawn on the pixel grid for 16-32 px), `logo-dark.svg` / `logo-light.svg` (symbol, wordmark "Screen" + "Ops" in blue, tagline "Your displays. Your rules."). `build/logo/render.ps1` renders them to `build/appicon.png`, `build/windows/icon.ico` and the README PNGs.
- **In the app:** the `AppMark` component (32-px drawing) next to the name in the navigation rail and on the welcome screen. Decorative (`aria-hidden`); the name is always next to it.

## 1. Principles

1. **Clarity over decoration.** Every pixel explains the monitor setup. No decorative charts, no gratuitous animation.
2. **Real data only.** Never render placeholder monitors as if they were real. Unknown values are shown as "Unknown" with a reason tooltip.
3. **Safe by default.** Destructive or risky actions are visually distinct and always go through the confirmation flow.
4. **Few interactions.** Common tasks (apply a profile) take ≤2 clicks or 1 hotkey.
5. **Keyboard first-class.** Everything reachable and operable by keyboard, visible focus ring.

## 2. Window & materials

- Wails v3 window with **Mica** backdrop (`BackdropType: Mica`) on Windows 11; solid fallback color when Mica is unavailable.
- Standard Windows title bar and caption buttons; the overlays, the confirmation window and the quick switcher are frameless.
- Default size 1100×720, minimum 860×560.
- Layout: left **navigation rail** (Dashboard, Displays, Profiles, Settings) + content area.

## 3. Tokens

Defined once in `frontend/src/styles/tokens.css` via Tailwind v4 `@theme`. Names are semantic; components never use raw hex.

| Token | Dark | Light | Use |
|---|---|---|---|
| `--color-bg` | `#202020` (Mica fallback) | `#F3F3F3` | Window background |
| `--color-surface` | `rgba(255,255,255,0.05)` | `rgba(255,255,255,0.7)` | Cards / panels |
| `--color-surface-hover` | `rgba(255,255,255,0.08)` | `rgba(0,0,0,0.04)` | Hover |
| `--color-layer` | `#2C2C2C` | `#F9F9F9` | Opaque flyouts and dialogs |
| `--color-border` | `rgba(255,255,255,0.08)` | `rgba(0,0,0,0.08)` | Card stroke |
| `--color-text` | `#FFFFFF` | `#1A1A1A` | Primary text |
| `--color-text-muted` | `rgba(255,255,255,0.62)` | `rgba(0,0,0,0.62)` | Secondary text |
| `--color-accent` | system accent (light variant) | system accent | Primary actions, selection |
| `--color-success` | `#6CCB5F` | `#0F7B0F` | Applied / matched |
| `--color-warning` | `#FCE100` | `#9D5D00` | Pending, partial, ambiguous |
| `--color-danger` | `#FF99A4` | `#C42B1C` | Errors, destructive |
| `--color-danger-fg` | `#000000` | `#FFFFFF` | Text on danger buttons |
| `--color-canvas` | `rgba(0,0,0,0.2)` | `rgba(0,0,0,0.04)` | Monitor canvas well |
| `--color-content` | `rgba(0,0,0,0.1)` | `rgba(255,255,255,0.5)` | Content area over Mica |

**System accent color:** read from Windows by the Go backend (`UISettings`/registry `AccentColor`) and pushed to the frontend as a CSS variable at startup and on change. Fallback `#4CC2FF` (dark) / `#005FB8` (light).

Radii: `--radius-sm 4px` (controls), `--radius-md 8px` (cards), `--radius-lg 12px` (dialogs).
Spacing: 4 px scale (4, 8, 12, 16, 24, 32, 48).
Elevation: flyouts/dialogs use a subtle shadow + 1 px border; cards are flat with border.
Motion: 150 ms standard, 250 ms for dialogs, `cubic-bezier(0, 0, 0, 1)` (Fluent decelerate). Respect `prefers-reduced-motion`.

## 4. Typography

Font stack: `"Segoe UI Variable Text", "Segoe UI", system-ui, sans-serif`; display sizes use `"Segoe UI Variable Display"`. Monospace (IDs, device paths): `"Cascadia Mono", Consolas, monospace`.

| Style | Size / line | Weight |
|---|---|---|
| Title | 28 / 36 | 600 |
| Subtitle | 20 / 28 | 600 |
| Body strong | 14 / 20 | 600 |
| Body | 14 / 20 | 400 |
| Caption | 12 / 16 | 400 |

## 5. Components (shadcn/ui, Fluent-styled)

Button (accent / standard / subtle / danger), Card, Dialog, AlertDialog, DropdownMenu, Select, Switch, Tabs, Tooltip, Toast (Sonner), Input, Badge, Separator, ScrollArea, Command (for the quick switcher).

Domain components:
- `MonitorCanvas` — the layout editor/viewer (section 6).
- `MonitorTile` — a monitor inside the canvas.
- `MonitorCard` — details list item (name, resolution@Hz, orientation, state badge).
- `StateBadge` — Active · Detected (disabled) · Unavailable · Known only (from history/profile) · Ambiguous.
- `ConfirmCountdown` — "Keep these display settings?" with countdown and auto-revert.
- `ProfileCard` — name, description, compatibility status, Apply button, hotkey.

## 6. Monitor canvas

The core visual of the app; used read-only on the Dashboard and editable on Displays/Profiles.

- **Geometry:** tiles are drawn from the real virtual-desktop rectangle of each source (position + size *after* rotation), scaled uniformly to fit the canvas with padding. Portrait monitors appear tall; ultrawide appear wide. Aspect ratio is never distorted.
- **Tile content:** large index number, friendly name, resolution, refresh rate, orientation icon, star for primary. Disabled monitors render as dashed outlines in a separate "Disabled" tray below the canvas, never inside the desktop space.
- **Selection:** click/Tab selects; selected tile gets accent border; details panel shows its properties.
- **Drag (edit mode only):** pointer-event based dragging (dnd-kit only if it simplifies). On drop, the tile **snaps to the nearest edge** of another monitor so the layout has **no gaps or overlaps** (Windows requirement). While dragging, show **alignment guides** (top/center/bottom or left/center/right) when edges or centers line up within a threshold (8 px canvas).
- **Numeric editing:** details panel exposes X/Y in real desktop pixels; editing updates the canvas.
- **Keyboard:** arrow keys move the selected tile by one snap step; Shift+arrow moves to the next snap position; Enter/Space toggles selection; Esc cancels drag.
- **Primary monitor** is always at (0,0) in Windows coordinates; the canvas renormalizes positions when primary changes.
- **Identify:** shows each monitor's number and nickname in a large overlay on the physical monitor for 3 seconds.
- **Pending changes:** edited state shows a "Pending changes" bar with *Discard* and *Apply…*; nothing touches Windows until Apply.

## 7. Screens

- **Dashboard:** read-only canvas, list of monitor cards, current matching profile (or "No matching profile"), quick-apply buttons for favorite profiles, Identify.
- **Displays:** editable canvas + details panel (enable/disable, primary, resolution, refresh rate, orientation). Pending-changes bar. Apply → validation → `ConfirmCountdown`.
- **Profiles:** grid/list of `ProfileCard`s; create from current, duplicate, rename, delete, import/export; compatibility shown before apply (missing monitors listed explicitly).
- **Settings:** theme, language (Automatic · English · Português (Brasil), right after theme; applies at once with a short "language changed" notice), confirmation timeout, hotkeys (with conflict detection), start with Windows, closing the window (keep in the notification area or quit), experimental input switching, help (welcome tour), troubleshooting (logs folder, diagnostics export).
- **Quick switcher:** frameless, topmost, centered on the monitor under the cursor; Command-style list of profiles with fuzzy search; Enter applies, Esc closes; shows compatibility state per profile.

## 8. States & feedback

- Loading: skeletons for cards, spinner only for <1 s actions inside buttons.
- Errors: inline message with what happened, why (Win32 API + code when relevant), and what to do. Never just "Something went wrong".
- Applying: global non-blocking progress indicator; all apply buttons disabled while an apply is in flight (operations are serialized).
- Confirmation: `ConfirmCountdown` dialog appears on the new primary monitor, default 15 s, "Keep changes" (accent) and "Revert" (standard). Revert is also triggered by Esc.

## 9. Accessibility

WCAG 2.1 AA contrast for text, focus ring 2 px accent with 2 px offset, all controls labeled (`aria-label` on icon buttons), canvas tiles have `role="button"` + descriptive labels ("Monitor 2, U2723QE, 1440 by 2560, portrait, primary"), live region announcing apply/rollback results.

## 10. Language

The app is in English and Brazilian Portuguese (`frontend/src/i18n/`; how translation works is in [docs/architecture.md](docs/architecture.md)).

- Every visible text is a catalog key with both languages, written as a whole sentence. Never build a sentence from translated pieces: word order and agreement differ.
- Portuguese runs about 20–30 % longer. Text wraps; it is never cut, except names (monitor, profile), which truncate with the full name in `title`. Buttons keep their width to their label; check every screen at the minimum window size in both languages.
- Numbers, refresh rates, dates and times use the UI language's format (`59,94 Hz` in Portuguese); resolutions stay `2560 × 1440`.
- The technical detail of an error (message, Windows API and code) stays in English on a smaller line below the translated title and action, labeled as technical detail.

Portuguese glossary (use these terms everywhere):

| English | Português |
|---|---|
| Dashboard · Displays · Profiles · Settings | Painel · Monitores · Perfis · Configurações |
| Profile · Template | Perfil · Modelo |
| Layout (the arrangement of monitors) | Disposição |
| Display change | Mudança de vídeo |
| Primary monitor | Monitor principal |
| Apply · Keep · Revert | Aplicar · Manter · Reverter |
| Refresh rate · Rotation · Position | Taxa de atualização · Rotação · Posição |
| Input · Input switching | Entrada · Troca de entrada |
| Notification area | Área de notificação |
| Quick switcher | Troca rápida |
| Identify | Identificar |
| Nickname · Hotkey | Apelido · Atalho |
| This PC | Este PC |
