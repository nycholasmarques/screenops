import type { Change } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import type { Difference, MatchReason, ModeProblem } from "../../bindings/github.com/nycholasmarques/screenops/internal/profiles/models";
import type { InputNote, InputsReason } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import { t, type Key } from "@/i18n";
import { formatHz } from "@/i18n/format";
import { orientationText, sizeText } from "@/lib/monitor";

// Go sends what a change, a difference or a match reason is as data
// (services and internal/profiles); the sentences are built here, in the UI
// language. Go keeps an English line of each for the CLI and the log.

/** One planned display change. */
export function describeChange(c: Change): string {
  const monitor = c.monitor || c.monitorId;
  switch (c.kind) {
    case "enable":
      return t("change.enable", { monitor });
    case "disable":
      return t("change.disable", { monitor });
    case "primary":
      return t("change.primary", { monitor });
    case "resolution":
      return t("change.resolution", { monitor, from: c.fromSize ? sizeText(c.fromSize) : "?", to: c.toSize ? sizeText(c.toSize) : "?" });
    case "refresh":
      return t("change.refresh", {
        monitor,
        from: c.fromHz != null ? formatHz(c.fromHz) : t("change.refreshUnknown"),
        to: c.toHz != null ? formatHz(c.toHz) : "?",
      });
    case "orientation":
      return t("change.orientation", { monitor, from: orientationText(Number(c.fromOrientation)), to: orientationText(Number(c.toOrientation)) });
    case "position":
      return t("change.position", { monitor, x: c.toPosition?.x ?? 0, y: c.toPosition?.y ?? 0 });
  }
  return `${monitor}: ${c.kind}`;
}

const SKIP: Record<string, Key> = {
  "not-connected": "inputSkip.notConnected",
  "already-off": "inputSkip.alreadyOff",
  hidden: "inputSkip.hidden",
};

/** One input step of a profile apply. */
export function describeInputNote(n: InputNote): string {
  if (n.skip === "inputs-off") return t("inputNote.off");
  const hex = `0x${n.value.toString(16).toUpperCase().padStart(2, "0")}`;
  const input = n.input ? `${n.input} (${hex})` : hex;
  const monitor = n.monitor ?? "";
  if (n.skip) return t("inputNote.skipped", { monitor, input, reason: SKIP[n.skip] ? t(SKIP[n.skip]!) : n.skip });
  if (n.when === "before-apply") return t("inputNote.before", { monitor, input });
  if (n.when === "after-apply") return t("inputNote.after", { monitor, input });
  return t("inputNote.confirm", { monitor, input });
}

/** The lines of a pending or interrupted change: layout changes, then input steps. */
export function describeChanges(items: (Change | null)[] | null | undefined, inputs?: (InputNote | null)[] | null): string[] {
  return [...(items ?? []).flatMap((c) => (c ? [describeChange(c)] : [])), ...(inputs ?? []).flatMap((n) => (n ? [describeInputNote(n)] : []))];
}

const pointText = (p?: { x: number; y: number } | null) => (p ? `${p.x}, ${p.y}` : "?");

/** One way the connected monitors differ from a profile. */
export function describeDifference(d: Difference): string {
  const monitor = d.monitor || d.monitorId;
  switch (d.kind) {
    case "not-connected":
      return t("diff.notConnected", { monitor });
    case "unconfirmed":
      return t(d.status === "ambiguous" ? "diff.ambiguous" : "diff.probable", { monitor });
    case "enabled":
      return t(d.now ? "diff.onNow" : "diff.offNow", { monitor });
    case "primary":
      return t(d.now ? "diff.primaryNow" : "diff.notPrimaryNow", { monitor });
    case "resolution":
      return t("diff.resolution", { monitor, size: d.size ? sizeText(d.size) : "?" });
    case "refresh":
      return t("diff.refresh", { monitor, hz: d.hz != null ? formatHz(d.hz) : "?" });
    case "orientation":
      return t("diff.orientation", { monitor, orientation: orientationText(Number(d.orientation)) });
    case "position":
      return t("diff.position", { monitor, at: pointText(d.at), want: pointText(d.want) });
    case "unlisted-active":
      return t("diff.unlisted", { monitor });
  }
  return `${monitor}: ${d.kind}`;
}

const REASON: Record<string, Key> = {
  identical: "reason.identical",
  "twin-no-serial": "reason.twinNoSerial",
  "not-connected": "reason.notConnected",
  "same-model": "reason.sameModel",
  "same-model-no-serial": "reason.sameModelNoSerial",
};

/** Why a saved monitor is not an exact match. */
export function describeReason(r: MatchReason | null | undefined): string | undefined {
  if (!r?.kind) return undefined;
  const base = r.kind === "candidates" ? t("reason.candidates", { count: r.count ?? 0 }) : REASON[r.kind] ? t(REASON[r.kind]!) : r.kind;
  if (r.savedNative && r.nowNative) return t("reason.nativeDiffers", { reason: base, saved: sizeText(r.savedNative), now: sizeText(r.nowNative) });
  return base;
}

/** A saved mode the monitor does not list. */
export function describeProblem(p: ModeProblem): string {
  const monitor = p.monitor || p.monitorId;
  const size = sizeText(p.size);
  return p.hz != null ? t("problem.refresh", { monitor, hz: formatHz(p.hz), size }) : t("problem.resolution", { monitor, size });
}

const INPUTS_REASON: Record<string, Key> = {
  "not-active": "inputsReason.notActive",
  "no-answer": "inputsReason.noAnswer",
  "no-capabilities": "inputsReason.noCapabilities",
  "bad-capabilities": "inputsReason.badCapabilities",
  "no-input-source": "inputsReason.noInputSource",
  "no-input-values": "inputsReason.noInputValues",
};

/** Why a monitor's inputs cannot be listed; `fallback` is Go's English sentence. */
export function describeInputsReason(code: InputsReason | string | undefined, fallback: string): string {
  return code && INPUTS_REASON[code] ? t(INPUTS_REASON[code]!) : fallback;
}

/** A saved mode ("2560 × 1440 @ 144 Hz"). */
export function modeText(size?: { width: number; height: number } | null, hz?: number | null): string | undefined {
  if (!size) return undefined;
  return hz != null ? `${sizeText(size)} @ ${formatHz(hz)}` : sizeText(size);
}
