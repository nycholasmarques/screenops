import type { ErrorDetail } from "@/lib/errors";
import { rich, useT } from "@/i18n";

/** Inline (span-based, valid inside <p>): the "why" and "what to do" lines under an error message. */
export function ErrorDetails({ detail }: { detail?: ErrorDetail }) {
  const t = useT();
  if (!detail || (!detail.action && !detail.api && !detail.technical)) return null;
  return (
    <span className="mt-1 block space-y-0.5 text-xs text-text-muted">
      {detail.action && <span className="block">{t("error.whatToDo", { action: detail.action })}</span>}
      {detail.technical && <span className="block">{t("error.detail", { what: detail.technical })}</span>}
      {detail.api && (
        <span className="block">
          {rich(detail.code ? "error.apiWithCode" : "error.api", {
            api: <span className="font-mono">{detail.api}</span>,
            code: <span className="font-mono">{detail.code}</span>,
          })}
        </span>
      )}
    </span>
  );
}
