import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

export type ActionKind = "enable" | "disable" | "primary";

export interface MonitorAction {
  kind: ActionKind;
  label: string;
  /** Why the action is unavailable; undefined = available. */
  disabledReason?: string;
}

/**
 * Quick actions for a monitor card. These mirror the Go
 * rules so buttons can explain themselves; the backend still validates.
 */
export function actionsFor(m: Monitor, all: Monitor[], blocked?: string): MonitorAction[] {
  const out = rulesFor(m, all);
  // Changes refused for this process (e.g. another Windows account): every
  // action shows the same reason.
  return blocked ? out.map((a) => ({ ...a, disabledReason: blocked })) : out;
}

function rulesFor(m: Monitor, all: Monitor[]): MonitorAction[] {
  const ambiguous = m.ambiguous ? "ScreenOps cannot tell this monitor apart from another identical one." : undefined;
  if (m.state !== State.StateActive) {
    return [{ kind: "enable", label: "Enable", disabledReason: ambiguous }];
  }
  const activeCount = all.filter((x) => x.state === State.StateActive).length;
  let disableReason = ambiguous;
  if (!disableReason && activeCount <= 1) disableReason = "This is the only active monitor.";
  if (!disableReason && m.primary) disableReason = "Make another monitor primary before disabling this one.";
  const out: MonitorAction[] = [{ kind: "disable", label: "Disable", disabledReason: disableReason }];
  if (!m.primary) out.push({ kind: "primary", label: "Make primary", disabledReason: ambiguous });
  return out;
}
