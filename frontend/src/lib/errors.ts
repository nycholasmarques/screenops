import type { ErrorInfo } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import { t, type Key } from "@/i18n";

/** What the UI shows for a failure. */
export interface ErrorDetail {
  /** The message: the translated title of a known error, else Go's text. */
  what: string;
  /** Go's English text when `what` is a translated title (technical detail, as in the log). */
  technical?: string;
  api?: string;
  code?: string;
  action?: string;
}

// One entry per services.ErrorInfo kind except "other", which has no
// translation: its Go text is shown as it is. services/errors_test.go checks
// that every Go kind is listed here.
const KINDS: Record<string, { title: Key; action: Key }> = {
  "wrong-account": { title: "errorKind.wrongAccount.title", action: "errorKind.wrongAccount.action" },
  "inputs-off": { title: "errorKind.inputsOff.title", action: "errorKind.inputsOff.action" },
  "input-test-running": { title: "errorKind.inputTestRunning.title", action: "errorKind.inputTestRunning.action" },
  busy: { title: "errorKind.busy.title", action: "errorKind.busy.action" },
  interrupted: { title: "errorKind.interrupted.title", action: "errorKind.interrupted.action" },
  verify: { title: "errorKind.verify.title", action: "errorKind.verify.action" },
  finished: { title: "errorKind.finished.title", action: "errorKind.finished.action" },
  "topology-changed": { title: "errorKind.topologyChanged.title", action: "errorKind.topologyChanged.action" },
  "invalid-change": { title: "errorKind.invalidChange.title", action: "errorKind.invalidChange.action" },
  "monitor-not-found": { title: "errorKind.monitorNotFound.title", action: "errorKind.monitorNotFound.action" },
  "ambiguous-query": { title: "errorKind.ambiguousQuery.title", action: "errorKind.ambiguousQuery.action" },
  incompatible: { title: "errorKind.incompatible.title", action: "errorKind.incompatible.action" },
  "not-confirmed": { title: "errorKind.notConfirmed.title", action: "errorKind.notConfirmed.action" },
  "needs-profiles-screen": { title: "errorKind.needsProfilesScreen.title", action: "errorKind.needsProfilesScreen.action" },
  "already-current": { title: "errorKind.alreadyCurrent.title", action: "errorKind.alreadyCurrent.action" },
  "read-only": { title: "errorKind.readOnly.title", action: "errorKind.readOnly.action" },
  "profile-not-found": { title: "errorKind.profileNotFound.title", action: "errorKind.profileNotFound.action" },
  "invalid-profile": { title: "errorKind.invalidProfile.title", action: "errorKind.invalidProfile.action" },
  conflict: { title: "errorKind.conflict.title", action: "errorKind.conflict.action" },
  "hotkey-in-use": { title: "errorKind.hotkeyInUse.title", action: "errorKind.hotkeyInUse.action" },
  "invalid-setting": { title: "errorKind.invalidSetting.title", action: "errorKind.invalidSetting.action" },
  "windows-refused": { title: "errorKind.windowsRefused.title", action: "errorKind.windowsRefused.action" },
};

function isInfo(v: unknown): v is ErrorInfo {
  return typeof v === "object" && v !== null && typeof (v as { what?: unknown }).what === "string";
}

function detailOf(info: ErrorInfo, text = ""): ErrorDetail {
  const api = info.api || undefined;
  const code = info.code || undefined;
  const k = KINDS[info.kind];
  if (!k)
    return {
      what: info.what || text,
      api,
      code,
      action: info.action || undefined,
    };
  return {
    what: t(k.title),
    technical: info.what || text || undefined,
    api,
    code,
    action: t(k.action),
  };
}

/**
 * Reads a rejected binding call. Go errors arrive as a RuntimeError whose
 * `cause` is the services.ErrorInfo built by services.MarshalError.
 */
export function describeError(err: unknown): ErrorDetail {
  const cause = (err as { cause?: unknown } | null)?.cause;
  const info = typeof cause === "string" ? safeParse(cause) : cause;
  if (isInfo(info)) return detailOf(info);
  return { what: err instanceof Error ? err.message : String(err) };
}

/** Same, for an ErrorInfo that came inside a result or an event. */
export function fromInfo(text: string, info?: ErrorInfo | null): ErrorDetail {
  return info ? detailOf(info, text) : { what: text };
}

function safeParse(s: string): unknown {
  try {
    return JSON.parse(s);
  } catch {
    return undefined;
  }
}

/** One line for places without room for ErrorDetails: the message, then the technical detail. */
export function errorText(d: ErrorDetail): string {
  return d.technical ? `${d.what} (${d.technical})` : d.what;
}
