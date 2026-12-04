import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { describeError, fromInfo, type ErrorDetail } from "@/lib/errors";
import { ChangeService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { ChangeResult, InterruptedChange, PendingChange } from "../../bindings/github.com/nycholasmarques/screenops/services/models";
import type { MonitorChange } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

const EVENT_FINISHED = "display:change-finished";

export type ChangeState =
  | { status: "idle" }
  | { status: "applying"; label: string }
  | { status: "pending"; changes: string[]; deadline: number; total: number }
  | { status: "finishing"; changes: string[]; deadline: number; total: number };

export interface ChangeNotice {
  kind: "success" | "info" | "error";
  text: string;
  /** For errors: Windows API/code and suggested action. */
  detail?: ErrorDetail;
}

/** Notice for a failed call; prefix says what was being attempted. */
export function errorNotice(err: unknown, prefix?: string): ChangeNotice {
  const detail = describeError(err);
  return { kind: "error", text: prefix ? `${prefix}: ${detail.what}` : detail.what, detail };
}

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

function noticeFor(r: ChangeResult): ChangeNotice {
  if (r.error) return { kind: "error", text: r.error, detail: fromInfo(r.error, r.detail) };
  switch (r.outcome) {
    case "confirmed":
      return { kind: "success", text: "Display settings kept." };
    case "reverted-timeout":
      return { kind: "info", text: "No confirmation received — previous display settings restored." };
    default:
      return { kind: "info", text: "Previous display settings restored." };
  }
}

/**
 * Drives the safe apply flow. The countdown is only displayed here;
 * the Go core owns the timer and reverts even if this UI is not visible.
 */
export function useDisplayChange(onSettled: () => void) {
  const [state, setState] = useState<ChangeState>({ status: "idle" });
  const [notice, setNotice] = useState<ChangeNotice>();
  const [interrupted, setInterrupted] = useState<InterruptedChange | null>(null);
  const [blocked, setBlocked] = useState<string>();
  const settled = useRef(onSettled);
  settled.current = onSettled;

  const checkInterrupted = useCallback(() => {
    ChangeService.InterruptedChange()
      .then(setInterrupted)
      .catch((err: unknown) => setNotice(errorNotice(err, "Could not check for an interrupted change")));
  }, []);

  useEffect(() => {
    ChangeService.ChangeBlockedReason()
      .then((r) => setBlocked(r || undefined))
      .catch((err: unknown) => setBlocked(`Could not check whether display changes are allowed: ${message(err)}`));
    checkInterrupted();
    return Events.On(EVENT_FINISHED, (ev) => {
      setState({ status: "idle" });
      setNotice(noticeFor(ev.data as ChangeResult));
      settled.current();
    });
  }, [checkInterrupted]);

  /** Starts any change that returns a PendingChange (monitor action or profile). */
  const run = useCallback((start: () => Promise<PendingChange>, label: string) => {
    setNotice(undefined);
    setState({ status: "applying", label });
    start()
      .then((p) => {
        setState({ status: "pending", changes: p.changes ?? [], deadline: p.deadlineUnixMs, total: p.timeoutSeconds });
        settled.current();
      })
      .catch((err: unknown) => {
        setState({ status: "idle" });
        setNotice(errorNotice(err));
        settled.current();
      });
  }, []);

  const apply = useCallback((change: MonitorChange, label: string) => run(() => ChangeService.ApplyChange(change), label), [run]);

  const finish = useCallback((keep: boolean) => {
    setState((s) => (s.status === "pending" ? { ...s, status: "finishing" } : s));
    (keep ? ChangeService.ConfirmChange() : ChangeService.RevertChange()).catch((err: unknown) => {
      // The change already ended (e.g. timeout raced the click); the event updates the UI.
      setNotice(errorNotice(err));
    });
  }, []);

  const recover = useCallback((restore: boolean) => {
    (restore ? ChangeService.RecoverInterrupted() : ChangeService.DiscardInterrupted())
      .then(() => {
        setNotice({ kind: "success", text: restore ? "Previous display settings restored." : "Kept the current display settings." });
        setInterrupted(null);
        settled.current();
      })
      .catch((err: unknown) => setNotice(errorNotice(err)));
  }, []);

  return {
    state,
    notice,
    dismissNotice: () => setNotice(undefined),
    interrupted,
    /** Why this process may not change displays at all, or undefined. */
    blocked,
    apply,
    run,
    /** Shows a message from another flow (e.g. profile save) in the same notice area. */
    notify: setNotice,
    confirm: () => finish(true),
    revert: () => finish(false),
    recover,
  };
}
