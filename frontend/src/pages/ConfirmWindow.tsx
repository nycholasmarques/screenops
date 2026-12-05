import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { Button } from "@/components/ui/button";
import { useSecondsLeft } from "@/components/ConfirmCountdown";
import { ErrorDetails } from "@/components/ErrorDetails";
import { describeError, type ErrorDetail } from "@/lib/errors";
import { describeChanges } from "@/lib/describe";
import { useLanguage } from "@/hooks/useLanguage";
import { useTheme } from "@/hooks/useTheme";
import { rich, useT } from "@/i18n";
import { ChangeService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { PendingChange } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

/**
 * "Keep these display settings?" in its own window, centered on the primary
 * monitor. The countdown runs in Go; this only shows it.
 * Esc reverts. The window closes when the change ends.
 */
export function ConfirmWindow() {
  useTheme();
  useLanguage();
  const t = useT();
  const [pending, setPending] = useState<PendingChange | null>();
  const [state, setState] = useState<"waiting" | "sending" | "done">("waiting");
  const [error, setError] = useState<ErrorDetail>();
  const left = useSecondsLeft(pending?.deadlineUnixMs ?? 0, !!pending && state !== "done");

  useEffect(() => {
    ChangeService.CurrentPending()
      .then(setPending)
      .catch((err: unknown) => setError(describeError(err)));
    return Events.On("display:change-finished", () => setState("done"));
  }, []);

  const finish = (keep: boolean) => {
    if (state !== "waiting") return;
    setState("sending");
    (keep ? ChangeService.ConfirmChange() : ChangeService.RevertChange()).catch((err: unknown) => {
      setError(describeError(err));
      setState("done");
    });
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") finish(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const total = pending?.timeoutSeconds ?? 0;
  const pct = total > 0 ? (left / total) * 100 : 0;
  return (
    <div role="alertdialog" aria-labelledby="confirm-title" aria-describedby="confirm-desc" className="flex h-full flex-col gap-3 bg-layer p-6">
      <h1 id="confirm-title" className="font-display text-xl font-semibold" style={{ ["--wails-draggable" as string]: "drag" }}>
        {t("confirm.title")}
      </h1>
      {pending === undefined && !error ? (
        <p className="text-text-muted">{t("common.loading")}</p>
      ) : pending === null ? (
        <p className="text-text-muted">{t("confirm.nothingPending")}</p>
      ) : (
        <>
          <p id="confirm-desc" className="text-text-muted" aria-live="polite">
            {state === "done" ? (
              t("confirm.done")
            ) : (
              rich("confirm.countdown", { count: left, n: <span className="font-semibold text-text tabular-nums">{left}</span> })
            )}
          </p>
          <div className="h-1 overflow-hidden rounded-full bg-surface-strong" aria-hidden>
            <div className="h-full bg-accent transition-[width] duration-200 ease-linear" style={{ width: `${pct}%` }} />
          </div>
          <ul className="min-h-0 flex-1 space-y-1 overflow-y-auto text-[13px] text-text-muted">
            {describeChanges(pending?.items, pending?.inputs).map((c, i) => (
              <li key={i}>· {c}</li>
            ))}
          </ul>
        </>
      )}
      {error && (
        <p role="alert" className="text-sm text-danger">
          {error.what}
          <ErrorDetails detail={error} />
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button autoFocus onClick={() => finish(false)} disabled={!pending || state !== "waiting"}>
          {t("confirm.revert")}
        </Button>
        <Button variant="accent" onClick={() => finish(true)} disabled={!pending || state !== "waiting"}>
          {t("confirm.keep")}
        </Button>
      </div>
    </div>
  );
}
