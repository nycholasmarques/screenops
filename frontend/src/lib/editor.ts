// Displays editor state. The editor works on a copy of the
// snapshot; nothing reaches Windows until the user applies, and the backend
// validates the resulting DesiredTopology again (internal/display.PlanChange).

import { State, type Mode, type Monitor, type MonitorChange } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import type { DisplayEdit } from "../../bindings/github.com/nycholasmarques/screenops/internal/profiles/models";
import type { InputOption, LayoutMonitor } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import { layoutProblems, normalize, placeNew, snapPosition, type Placed } from "./layout";
import { t } from "@/i18n";

export interface Size {
  width: number;
  height: number;
}

export interface EditMonitor {
  id: string;
  name: string;
  index: number; // 1-based, as on the Dashboard
  ambiguous: boolean;
  enabled: boolean;
  primary: boolean;
  /** Unrotated mode size, as in Windows Settings; undefined if unknown. */
  resolution?: Size;
  refreshHz?: number;
  orientation: number;
  x: number;
  y: number;
  modes: Mode[];
  /** Profile editor only: how the saved display matches the connected monitors. */
  status?: string;
  /** Profile editor only: input (VCP 0x60) to switch to when applying; undefined leaves it alone. */
  inputSource?: number;
  /** Profile editor only: inputs named on the Displays screen. */
  inputOptions?: InputOption[];
}

export const isPortrait = (o: number) => o === 90 || o === 270;

/** Desktop rectangle of an enabled monitor (rotated for portrait). */
export function rectOf(m: EditMonitor): Placed | undefined {
  if (!m.resolution) return undefined;
  const { width, height } = m.resolution;
  return isPortrait(m.orientation) ? { id: m.id, x: m.x, y: m.y, width: height, height: width } : { id: m.id, x: m.x, y: m.y, width, height };
}

/** Editor state for a saved profile (offline editor). */
export function fromLayout(ms: LayoutMonitor[]): EditMonitor[] {
  return ms.map((m, i) => ({
    id: m.monitorId,
    name: m.label,
    index: i + 1,
    ambiguous: false,
    enabled: m.enabled,
    primary: m.enabled && m.primary,
    resolution: m.width > 0 && m.height > 0 ? { width: m.width, height: m.height } : undefined,
    refreshHz: m.refreshHz > 0 ? m.refreshHz : undefined,
    orientation: m.orientation,
    x: m.x,
    y: m.y,
    modes: m.modes ?? [],
    status: m.status,
    inputSource: m.inputSource ?? undefined,
    inputOptions: m.inputOptions ?? [],
  }));
}

/** Profile editor / "save as profile": the full state of every monitor. */
export function toEdits(ms: EditMonitor[]): DisplayEdit[] {
  return ms.map((m) => ({
    monitorId: m.id,
    enabled: m.enabled,
    primary: m.enabled && m.primary,
    width: m.resolution?.width ?? 0,
    height: m.resolution?.height ?? 0,
    refreshHz: m.refreshHz ?? 0,
    orientation: m.orientation,
    x: m.x,
    y: m.y,
    ...(m.inputSource !== undefined && { inputSource: m.inputSource }),
  }));
}

export function fromSnapshot(monitors: Monitor[], nicknames: Record<string, string> = {}): EditMonitor[] {
  return monitors.map((m, i) => {
    const active = m.state === State.StateActive;
    const largest = resolutions(m.availableModes ?? [])[0];
    const resolution = active && m.resolution ? { ...m.resolution } : m.nativeResolution ? { ...m.nativeResolution } : largest;
    return {
      id: m.id,
      name: nicknames[m.id] || m.name || m.id,
      index: i + 1,
      ambiguous: m.ambiguous,
      enabled: active,
      primary: active && m.primary,
      resolution,
      refreshHz: active ? m.refreshHz || undefined : undefined,
      orientation: active ? Number(m.orientation ?? 0) : 0,
      x: active && m.bounds ? m.bounds.x : 0,
      y: active && m.bounds ? m.bounds.y : 0,
      modes: m.availableModes ?? [],
    };
  });
}

/** Distinct resolutions, largest first. */
export function resolutions(modes: Mode[]): Size[] {
  const seen = new Map<string, Size>();
  for (const m of modes) seen.set(`${m.width}x${m.height}`, { width: m.width, height: m.height });
  return [...seen.values()].sort((a, b) => b.width * b.height - a.width * a.height || b.width - a.width);
}

/** Refresh rates available at a resolution, highest first. */
export function refreshRates(modes: Mode[], size?: Size): number[] {
  if (!size) return [];
  const rates = new Set(modes.filter((m) => m.width === size.width && m.height === size.height).map((m) => m.refreshHz));
  return [...rates].sort((a, b) => b - a);
}

export const sameSize = (a?: Size, b?: Size) => !!a && !!b && a.width === b.width && a.height === b.height;
const sameHz = (a?: number, b?: number) => a === b || (a !== undefined && b !== undefined && Math.abs(a - b) < 0.5);

export const enabledRects = (ms: EditMonitor[], except?: string) =>
  ms
    .filter((m) => m.enabled && m.id !== except)
    .flatMap((m) => {
      const r = rectOf(m);
      return r ? [r] : [];
    });

function renormalize(ms: EditMonitor[]): EditMonitor[] {
  const primary = ms.find((m) => m.enabled && m.primary);
  if (!primary) return ms;
  const moved = new Map(
    normalize(
      ms.filter((m) => m.enabled),
      primary.id,
    ).map((m) => [m.id, m]),
  );
  return ms.map((m) => moved.get(m.id) ?? m);
}

function update(ms: EditMonitor[], id: string, fn: (m: EditMonitor) => EditMonitor): EditMonitor[] {
  return ms.map((m) => (m.id === id ? fn(m) : m));
}

/** Moves a monitor to a position (already snapped by the caller) and renormalizes. */
export function moveTo(ms: EditMonitor[], id: string, x: number, y: number): EditMonitor[] {
  return renormalize(update(ms, id, (m) => ({ ...m, x, y })));
}

/**
 * After a size change (resolution or orientation) keep the top-left corner if
 * the layout stays valid, otherwise move the monitor to the closest valid spot.
 */
function refit(ms: EditMonitor[], id: string): EditMonitor[] {
  const m = ms.find((x) => x.id === id)!;
  const r = rectOf(m);
  if (!m.enabled || !r) return ms;
  const others = enabledRects(ms, id);
  if (layoutProblems([...others, r]).length === 0) return renormalize(ms);
  const p = snapPosition(r, others, r);
  return p ? moveTo(ms, id, p.x, p.y) : ms;
}

export function setResolution(ms: EditMonitor[], id: string, size: Size): EditMonitor[] {
  const next = update(ms, id, (m) => {
    const rates = refreshRates(m.modes, size);
    const keep = rates.find((r) => sameHz(r, m.refreshHz));
    return { ...m, resolution: size, refreshHz: keep ?? rates[0] };
  });
  return refit(next, id);
}

export function setRefresh(ms: EditMonitor[], id: string, hz: number): EditMonitor[] {
  return update(ms, id, (m) => ({ ...m, refreshHz: hz }));
}

export function setOrientation(ms: EditMonitor[], id: string, orientation: number): EditMonitor[] {
  return refit(
    update(ms, id, (m) => ({ ...m, orientation })),
    id,
  );
}

export function setPrimary(ms: EditMonitor[], id: string): EditMonitor[] {
  return renormalize(ms.map((m) => ({ ...m, primary: m.id === id })));
}

/** Enables (placed next to the others) or disables a monitor. The primary cannot be disabled. */
export function setEnabled(ms: EditMonitor[], id: string, enabled: boolean): EditMonitor[] {
  const m = ms.find((x) => x.id === id)!;
  if (!enabled) {
    if (m.primary) return ms;
    return renormalize(update(ms, id, (x) => ({ ...x, enabled: false })));
  }
  const r = rectOf({ ...m, enabled: true });
  if (!r) return ms;
  const primary = ms.find((x) => x.enabled && x.primary);
  const p = placeNew(r, enabledRects(ms, id), primary?.id);
  const next = update(ms, id, (x) => ({ ...x, enabled: true, refreshHz: x.refreshHz ?? refreshRates(x.modes, x.resolution)[0], x: p?.x ?? 0, y: p?.y ?? 0 }));
  return renormalize(next);
}

/** Why the edited layout cannot be applied; empty when it can. */
export function problems(ms: EditMonitor[]): string[] {
  const enabled = ms.filter((m) => m.enabled);
  if (enabled.length === 0) return [t("editor.problem.oneEnabled")];
  const out: string[] = [];
  if (enabled.filter((m) => m.primary).length !== 1) out.push(t("editor.problem.onePrimary"));
  for (const m of enabled) if (!m.resolution) out.push(t("editor.problem.noResolution", { name: m.name }));
  const names = new Map(ms.map((m) => [m.id, m.name]));
  out.push(...layoutProblems(enabledRects(ms), (id) => names.get(id) ?? id));
  return out;
}

/**
 * The DesiredTopology entries for everything that differs from the snapshot.
 * Enabled monitors that changed get their full state (resolution and refresh
 * together, explicit position) so the backend does not re-anchor them.
 */
export function toChanges(original: EditMonitor[], edited: EditMonitor[]): MonitorChange[] {
  const before = new Map(original.map((m) => [m.id, m]));
  const out: MonitorChange[] = [];
  for (const e of edited) {
    const o = before.get(e.id);
    if (!o) continue;
    const c: MonitorChange = { id: e.id };
    let changed = false;
    if (e.enabled !== o.enabled) {
      c.enabled = e.enabled;
      changed = true;
    }
    if (e.enabled) {
      if (e.primary && !o.primary) {
        c.primary = true;
        changed = true;
      }
      const resChanged = !sameSize(e.resolution, o.resolution) || !o.enabled;
      if (resChanged && e.resolution) {
        c.resolution = { ...e.resolution };
        changed = true;
      }
      if ((resChanged || !sameHz(e.refreshHz, o.refreshHz)) && e.refreshHz !== undefined) {
        c.refreshHz = e.refreshHz;
        changed = true;
      }
      if (e.orientation !== o.orientation || !o.enabled) {
        c.orientation = e.orientation;
        changed = e.orientation !== o.orientation || changed;
      }
      if (e.x !== o.x || e.y !== o.y || !o.enabled) {
        c.position = { x: e.x, y: e.y };
        changed = true;
      }
    }
    if (changed) out.push(c);
  }
  return out;
}

/** Sets (or clears, with undefined) the input a profile switches a monitor to. */
export function setInput(ms: EditMonitor[], id: string, value: number | undefined): EditMonitor[] {
  return ms.map((m) => (m.id === id ? { ...m, inputSource: value } : m));
}
