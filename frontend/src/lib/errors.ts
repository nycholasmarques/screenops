import type { ErrorInfo } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

/** What the UI shows for a failure. */
export interface ErrorDetail {
  what: string;
  api?: string;
  code?: string;
  action?: string;
}

function isInfo(v: unknown): v is ErrorInfo {
  return typeof v === "object" && v !== null && typeof (v as { what?: unknown }).what === "string";
}

/**
 * Reads a rejected binding call. Go errors arrive as a RuntimeError whose
 * `cause` is the services.ErrorInfo built by services.MarshalError.
 */
export function describeError(err: unknown): ErrorDetail {
  const cause = (err as { cause?: unknown } | null)?.cause;
  const info = typeof cause === "string" ? safeParse(cause) : cause;
  if (isInfo(info)) return { what: info.what, api: info.api || undefined, code: info.code || undefined, action: info.action || undefined };
  return { what: err instanceof Error ? err.message : String(err) };
}

/** Same, for an ErrorInfo that came inside a result or an event. */
export function fromInfo(text: string, info?: ErrorInfo | null): ErrorDetail {
  return info ? { what: info.what || text, api: info.api || undefined, code: info.code || undefined, action: info.action || undefined } : { what: text };
}

function safeParse(s: string): unknown {
  try {
    return JSON.parse(s);
  } catch {
    return undefined;
  }
}
