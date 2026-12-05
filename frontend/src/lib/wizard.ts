// New-profile wizard: pure helpers for the "which monitor
// is which" and "what each monitor shows" steps. Templates describe roles;
// the user binds each role to one of the connected monitors.

import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import type { InputOption, SavedLayout, TemplateSlotView, TemplateView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import { enabledRects, rectOf, refreshRates, sameSize, setEnabled, setPrimary, type EditMonitor } from "./editor";
import { layoutProblems, snapPosition } from "./layout";
import { t as tr } from "@/i18n";

/** A connected monitor the user can bind to a role. */
export interface WizardMonitor {
  id: string;
  /** Same number as the Dashboard and the Identify overlay. */
  number: number;
  name: string;
  /** On the desktop now (only these can show the Identify number). */
  active: boolean;
  primary: boolean;
  /** Identical twin: a profile cannot refer to it safely. */
  ambiguous: boolean;
}

/** Connected monitors (on the desktop or detected but off), numbered like the Dashboard. */
export function wizardMonitors(ms: Monitor[], nicknames: Record<string, string> = {}): WizardMonitor[] {
  return ms
    .map((m, i) => ({ m, number: i + 1 }))
    .filter(({ m }) => m.state === State.StateActive || m.state === State.StateDetectedDisabled)
    .map(({ m, number }) => ({
      id: m.id,
      number,
      name: nicknames[m.id] || m.name || m.id,
      active: m.state === State.StateActive,
      primary: m.state === State.StateActive && m.primary,
      ambiguous: m.ambiguous,
    }));
}

/** role → monitor id ("" = not chosen yet). */
export type Assignment = Record<string, string>;

/** Why a template cannot be used with these monitors, or undefined. */
export function templateBlock(t: TemplateView, monitors: WizardMonitor[]): string | undefined {
  const usable = monitors.filter((m) => !m.ambiguous).length;
  const need = t.slots?.length ?? 0;
  if (need > usable) return tr(usable < monitors.length ? "wizard.needsMonitorsDistinct" : "wizard.needsMonitors", { count: need, need, usable });
  return undefined;
}

/**
 * A first guess the user then checks: the role marked "main" (or the first
 * role) gets the current primary monitor, the others follow in Dashboard
 * order. Ambiguous monitors are never picked.
 */
export function defaultAssignment(slots: TemplateSlotView[], monitors: WizardMonitor[]): Assignment {
  const free = monitors.filter((m) => !m.ambiguous);
  const out: Assignment = {};
  const take = (id: string) => {
    const i = free.findIndex((m) => m.id === id);
    if (i >= 0) free.splice(i, 1);
    return id;
  };
  const mainRole = (slots.find((s) => s.role === "main") ?? slots[0])?.role;
  const primary = free.find((m) => m.primary);
  if (mainRole && primary) out[mainRole] = take(primary.id);
  for (const s of slots) {
    if (out[s.role]) continue;
    const next = free[0];
    out[s.role] = next ? take(next.id) : "";
  }
  return out;
}

/** What still stops the "which monitor is which" step. */
export function assignmentProblems(slots: TemplateSlotView[], a: Assignment, monitors: WizardMonitor[]): string[] {
  const out: string[] = [];
  const seen = new Map<string, string>();
  for (const s of slots) {
    const id = a[s.role];
    if (!id) {
      out.push(tr("wizard.chooseMonitor", { role: s.label }));
      continue;
    }
    const m = monitors.find((x) => x.id === id);
    if (!m) out.push(tr("wizard.chosenGone", { role: s.label }));
    else if (m.ambiguous) out.push(tr("wizard.ambiguous", { name: m.name }));
    const other = seen.get(id);
    if (other) out.push(tr("wizard.sameMonitor", { a: other, b: s.label }));
    seen.set(id, s.label);
  }
  return out;
}

/** Connected monitors no role uses: the template's unlisted policy applies to them. */
export function unassigned(a: Assignment, monitors: WizardMonitor[]): WizardMonitor[] {
  const used = new Set(Object.values(a));
  return monitors.filter((m) => !used.has(m.id));
}

/** Plain-language description of what a role does in the profile. */
export function slotSummary(s: TemplateSlotView): string {
  if (!s.enabled) return s.thisPC ? tr("profileCard.offInWindows") : tr("wizard.slot.offShows", { device: s.device.toLowerCase() });
  return s.primary ? tr("wizard.slot.onPrimaryThisPC") : tr("wizard.slot.onThisPC");
}

/** What happens to monitors the profile does not list. */
export function unlistedSummary(policy: string): string {
  return policy === "disable" ? tr("wizard.unlisted.disable") : tr("wizard.unlisted.leave");
}

/** Roles whose monitor shows another device (the "what each monitor shows" step). */
export const deviceSlots = (slots: TemplateSlotView[]) => slots.filter((s) => !s.thisPC);

/** role → input value to switch to, or null: the user switches it with the monitor's buttons. */
export type Devices = Record<string, number | null>;

/**
 * Pre-selects the named input whose name looks like the device (an input
 * named after the console model is not matched to "Console" — only a name that contains the device word, or
 * the device word that contains the name). A translated device also matches its English name, so an input
 * named "Work" fits "Computador do trabalho". Otherwise the user switches it.
 */
export function defaultDevices(slots: TemplateSlotView[], a: Assignment, inputs: Record<string, InputOption[]>): Devices {
  const out: Devices = {};
  for (const s of deviceSlots(slots)) {
    const opts = inputs[a[s.role] ?? ""] ?? [];
    const devs = [s.device, s.deviceOriginal].filter((d): d is string => !!d).map((d) => d.toLowerCase());
    const hit = opts.find((o) => {
      const n = o.name.toLowerCase();
      return devs.some((dev) => n.includes(dev) || dev.includes(n));
    });
    out[s.role] = hit ? hit.value : null;
  }
  return out;
}

export const hexInput = (v: number) => `0x${v.toString(16).toUpperCase().padStart(2, "0")}`;

/** The wizard's starting layout plus what the user should know about it. */
export interface BuiltLayout {
  monitors: EditMonitor[];
  /** Plain-language notes on how monitors that are off now were placed. */
  notes: string[];
}

/**
 * The layout a template produces with the user's choices. Only the monitors bound to a role are kept: the others are not
 * part of the profile. Monitors on now that stay on keep their place. A
 * monitor that is off now but turned on by the profile goes where a saved
 * profile had it, next to a monitor already placed; otherwise to the right
 * of the others. The user then adjusts it on the canvas.
 */
export function buildLayout(all: EditMonitor[], slots: TemplateSlotView[], a: Assignment, devices: Devices, saved: SavedLayout[]): BuiltLayout {
  const roleOf = new Map(slots.map((s) => [a[s.role] ?? "", s]));
  let ms: EditMonitor[] = all
    .filter((m) => roleOf.has(m.id))
    .map((m) => {
      const s = roleOf.get(m.id)!;
      const d = devices[s.role];
      return {
        ...m,
        enabled: m.enabled && s.enabled,
        primary: false,
        inputSource: !s.enabled && !s.thisPC && d !== null && d !== undefined ? d : undefined,
      };
    });
  const notes: string[] = [];
  // Place the primary first, so the others can be placed relative to it.
  const order = slots.filter((s) => s.enabled).sort((x, y) => Number(y.primary) - Number(x.primary));
  for (const s of order) {
    const id = a[s.role] ?? "";
    const m = ms.find((x) => x.id === id);
    if (!m || m.enabled) continue;
    const from = fromSaved(ms, m, saved);
    if (from) {
      ms = from.ms;
      notes.push(tr("wizard.placedFromProfile", { name: m.name, profile: from.profile }));
    } else {
      ms = setEnabled(ms, id, true);
      notes.push(tr("wizard.placedRight", { name: m.name }));
    }
  }
  const primary = slots.find((s) => s.enabled && s.primary) ?? slots.find((s) => s.enabled);
  if (primary) ms = setPrimary(ms, a[primary.role] ?? "");
  return { monitors: ms, notes };
}

/** m placed from a saved profile relative to a monitor already on, or undefined. */
function fromSaved(ms: EditMonitor[], m: EditMonitor, saved: SavedLayout[]): { ms: EditMonitor[]; profile: string } | undefined {
  const on = ms.filter((x) => x.enabled);
  for (const l of saved) {
    const places = l.monitors ?? [];
    const mine = places.find((p) => p.monitorId === m.id);
    if (!mine) continue;
    const size = { width: mine.width, height: mine.height };
    if (!m.modes.some((x) => sameSize(x, size))) continue;
    const refreshHz = refreshRates(m.modes, size).find((r) => Math.abs(r - mine.refreshHz) < 0.5) ?? refreshRates(m.modes, size)[0];
    const placed = { ...m, enabled: true, resolution: size, refreshHz, orientation: mine.orientation };
    let x = mine.x;
    let y = mine.y;
    if (on.length > 0) {
      const ref = on.map((o) => ({ o, p: places.find((p) => p.monitorId === o.id) })).find((r) => r.p);
      if (!ref?.p) continue;
      x = ref.o.x + (mine.x - ref.p.x);
      y = ref.o.y + (mine.y - ref.p.y);
    }
    const r = rectOf({ ...placed, x, y })!;
    const others = enabledRects(ms, m.id);
    const p = layoutProblems([...others, r]).length === 0 ? { x, y } : snapPosition(r, others, { x, y });
    if (!p) continue;
    return { ms: ms.map((o) => (o.id === m.id ? { ...placed, x: p.x, y: p.y } : o)), profile: l.profile };
  }
  return undefined;
}

/** base, or "base 2", "base 3"… if a profile already has that name (case ignored, as the store does). */
export function uniqueName(base: string, taken: string[]): string {
  const used = new Set(taken.map((n) => n.trim().toLowerCase()));
  if (!used.has(base.toLowerCase())) return base;
  for (let i = 2; ; i++) if (!used.has(`${base} ${i}`.toLowerCase())) return `${base} ${i}`;
}

/**
 * One plain-language line for a monitor of a profile, shared by the wizard's
 * review and the profile editor. device is
 * what a template role says the monitor shows, when it is not this PC.
 */
export function monitorSentence(m: EditMonitor, device?: string): string {
  const parts: string[] = [];
  if (m.enabled) {
    parts.push(m.primary ? tr("wizard.onPrimary") : tr("wizard.on"));
    if (m.resolution) parts.push(`${m.resolution.width}×${m.resolution.height}${m.refreshHz ? ` @ ${Math.round(m.refreshHz)} Hz` : ""}`);
    if (m.orientation === 90 || m.orientation === 270) parts.push(tr("monitor.a11y.portrait"));
  } else parts.push(tr("profileCard.offInWindows"));
  if (m.inputSource !== undefined) {
    const name = (m.inputOptions ?? []).find((o) => o.value === m.inputSource)?.name;
    const input = name ? `${name} (${hexInput(m.inputSource)})` : hexInput(m.inputSource);
    parts.push(device ? tr("wizard.switchesInputFor", { input, device: device.toLowerCase() }) : tr("profileCard.switchesInput", { input }));
  } else if (device) parts.push(tr("wizard.youSwitch", { device: device.toLowerCase() }));
  return parts.join(" · ");
}
