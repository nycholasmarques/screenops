import { useEffect, useState } from "react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";

interface Props {
  open: boolean;
  changes: string[];
  deadline: number; // unix ms
  total: number; // seconds
  busy: boolean;
  onKeep: () => void;
  onRevert: () => void;
}

export function useSecondsLeft(deadline: number, active: boolean) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const t = window.setInterval(() => setNow(Date.now()), 250);
    return () => window.clearInterval(t);
  }, [active]);
  return Math.max(0, Math.ceil((deadline - now) / 1000));
}

/** DESIGN.md `ConfirmCountdown`: Keep (accent) / Revert (standard), Esc reverts. */
export function ConfirmCountdown({ open, changes, deadline, total, busy, onKeep, onRevert }: Props) {
  const left = useSecondsLeft(deadline, open);
  const pct = total > 0 ? (left / total) * 100 : 0;
  return (
    <AlertDialog open={open}>
      <AlertDialogContent
        onEscapeKeyDown={(e) => {
          e.preventDefault();
          if (!busy) onRevert();
        }}
      >
        <AlertDialogTitle>Keep these display settings?</AlertDialogTitle>
        <AlertDialogDescription>
          Reverting to the previous settings in <span className="font-semibold text-text tabular-nums">{left}</span> second
          {left === 1 ? "" : "s"}.
        </AlertDialogDescription>
        <div className="mt-3 h-1 overflow-hidden rounded-full bg-surface-strong" aria-hidden>
          <div className="h-full bg-accent transition-[width] duration-200 ease-linear" style={{ width: `${pct}%` }} />
        </div>
        {changes.length > 0 && (
          <ul className="mt-4 space-y-1 text-[13px] text-text-muted">
            {changes.map((c) => (
              <li key={c}>· {c}</li>
            ))}
          </ul>
        )}
        <div className="mt-6 flex justify-end gap-2">
          <AlertDialogCancel asChild>
            <Button onClick={onRevert} disabled={busy}>
              Revert
            </Button>
          </AlertDialogCancel>
          <AlertDialogAction asChild>
            <Button variant="accent" onClick={onKeep} disabled={busy}>
              Keep changes
            </Button>
          </AlertDialogAction>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
