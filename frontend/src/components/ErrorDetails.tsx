import type { ErrorDetail } from "@/lib/errors";

/** Inline (span-based, valid inside <p>): the "why" and "what to do" lines under an error message. */
export function ErrorDetails({ detail }: { detail?: ErrorDetail }) {
  if (!detail || (!detail.action && !detail.api)) return null;
  return (
    <span className="mt-1 block space-y-0.5 text-xs text-text-muted">
      {detail.action && <span className="block">What to do: {detail.action}</span>}
      {detail.api && (
        <span className="block">
          Windows API: <span className="font-mono">{detail.api}</span>
          {detail.code && (
            <>
              {" "}
              · code <span className="font-mono">{detail.code}</span>
            </>
          )}
        </span>
      )}
    </span>
  );
}
