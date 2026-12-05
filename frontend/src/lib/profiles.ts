import type { DisplayView, ProfileView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import { t } from "@/i18n";

/** What clicking "Apply" on a profile leads to. Mirrors the Go rules; the backend still decides. */
export type ApplyPlan = { kind: "current" } | { kind: "blocked"; reason: string } | { kind: "ask"; missing: string[]; choices: DisplayView[] } | { kind: "ready" };

export function applyPlan(p: ProfileView): ApplyPlan {
  if (p.readOnly) return { kind: "blocked", reason: p.warning || t("profiles.newerVersion") };
  if (p.current) return { kind: "current" };
  if (p.missingPrimary) {
    return { kind: "blocked", reason: t("profiles.primaryMissing") };
  }
  const choices = (p.displays ?? []).filter((d) => d.status === "probable" || d.status === "ambiguous");
  const missing = p.missingEnabled ?? [];
  if (choices.length > 0 || missing.length > 0) return { kind: "ask", missing, choices };
  return { kind: "ready" };
}

/** Saved monitor ID → chosen connected monitor ID. Nothing is preselected: the user decides. */
export type Assignments = Record<string, string>;

export function choicesComplete(choices: DisplayView[], a: Assignments): boolean {
  return choices.every((d) => !!a[d.monitorId] && (d.candidates ?? []).some((c) => c.id === a[d.monitorId]));
}

/** A connected monitor may be picked for one saved display only. */
export function takenElsewhere(a: Assignments, monitorId: string, candidateId: string): boolean {
  return Object.entries(a).some(([k, v]) => k !== monitorId && v === candidateId);
}

export function statusLabel(d: DisplayView): string {
  switch (d.status) {
    case "exact":
      return t("profiles.status.exact");
    case "probable":
      return t("profiles.status.probable");
    case "ambiguous":
      return t("state.ambiguous");
    default:
      return d.enabled ? t("profiles.status.missing") : t("profiles.status.missingOff");
  }
}
