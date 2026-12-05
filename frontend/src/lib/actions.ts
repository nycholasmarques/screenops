import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import { t } from "@/i18n";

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
  const ambiguous = m.ambiguous ? t("action.ambiguous") : undefined;
  if (m.state !== State.StateActive) {
    return [{ kind: "enable", label: t("action.enable"), disabledReason: ambiguous }];
  }
  const activeCount = all.filter((x) => x.state === State.StateActive).length;
  let disableReason = ambiguous;
  if (!disableReason && activeCount <= 1) disableReason = t("action.onlyActive");
  if (!disableReason && m.primary) disableReason = t("action.primaryFirst");
  const out: MonitorAction[] = [{ kind: "disable", label: t("action.disable"), disabledReason: disableReason }];
  if (!m.primary) out.push({ kind: "primary", label: t("action.makePrimary"), disabledReason: ambiguous });
  return out;
}
