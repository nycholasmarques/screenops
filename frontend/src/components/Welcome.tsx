import { useState } from "react";
import { ArrowUndo20Regular, Board20Regular, Keyboard20Regular, Layer20Regular } from "@fluentui/react-icons";
import type { FluentIcon } from "@fluentui/react-icons";
import { AlertDialog, AlertDialogContent, AlertDialogDescription, AlertDialogTitle } from "@/components/ui/alert-dialog";
import { AppMark } from "@/components/AppMark";
import { Button } from "@/components/ui/button";

interface Step {
  Icon: FluentIcon;
  title: string;
  body: (o: { timeout: number; switcher: string }) => React.ReactNode;
}

const STEPS: Step[] = [
  {
    Icon: Board20Regular,
    title: "Your monitors at a glance",
    body: () => (
      <>
        <p>
          The Dashboard shows every connected monitor, numbered. <em>Identify</em> shows the same number on each screen, so you always know which one is which.
        </p>
        <p>Profiles you mark as favorites get a button there.</p>
      </>
    ),
  },
  {
    Icon: Layer20Regular,
    title: "Profiles switch your whole setup",
    body: () => (
      <>
        <p>A profile remembers which monitors are on, which one is primary, their resolution, refresh rate, rotation and position.</p>
        <p>
          On Profiles, <em>New profile</em> starts from a ready-made setup (Desktop, Work, Console, Hybrid) or from your current layout. You choose which monitor plays each part.
        </p>
      </>
    ),
  },
  {
    Icon: ArrowUndo20Regular,
    title: "Every change can be undone",
    body: ({ timeout }) => (
      <>
        <p>After a change, ScreenOps asks whether to keep it. If you do not answer within {timeout} seconds, the previous layout comes back by itself.</p>
        <p>
          If a screen stays dark, wait for the countdown, or run <code className="rounded-sm bg-surface-strong px-1 font-mono text-xs">screenops-cli recover</code> from a terminal.
        </p>
      </>
    ),
  },
  {
    Icon: Keyboard20Regular,
    title: "Always one key away",
    body: ({ switcher }) => (
      <>
        <p>Closing the window keeps ScreenOps in the notification area, where its menu applies profiles.</p>
        <p>
          {switcher ? (
            <>
              Press <kbd className="rounded-sm border border-border-strong px-1 font-mono text-xs">{switcher}</kbd> anywhere to open the quick switcher.{" "}
            </>
          ) : null}
          You can give each profile its own hotkey in Settings.
        </p>
      </>
    ),
  },
];

/**
 * Welcome screen shown on first start (and from Settings): four short steps.
 * Skip, Esc and "Get started" all close it.
 */
export function Welcome({ timeout, switcher, onClose }: { timeout: number; switcher: string; onClose: () => void }) {
  const [i, setI] = useState(0);
  const step = STEPS[i]!;
  const last = i === STEPS.length - 1;
  return (
    <AlertDialog open onOpenChange={(o) => !o && onClose()}>
      <AlertDialogContent className="w-[min(520px,calc(100vw-32px))]">
        <div className="flex items-center gap-2">
          <AppMark className="size-6 shrink-0" />
          <p className="text-xs text-text-subtle" aria-live="polite">
            Welcome to ScreenOps · step {i + 1} of {STEPS.length}
          </p>
        </div>
        <div className="mt-3 flex items-start gap-3">
          <step.Icon className="mt-1 shrink-0 text-accent" aria-hidden />
          <div className="min-w-0">
            <AlertDialogTitle>{step.title}</AlertDialogTitle>
            <AlertDialogDescription asChild>
              <div className="flex flex-col gap-2">{step.body({ timeout, switcher })}</div>
            </AlertDialogDescription>
          </div>
        </div>
        <div className="mt-5 flex justify-center gap-1.5" aria-hidden>
          {STEPS.map((s, n) => (
            <span key={s.title} className={`h-1.5 w-1.5 rounded-full ${n === i ? "bg-accent" : "bg-border-strong"}`} />
          ))}
        </div>
        <div className="mt-5 flex items-center justify-between gap-2">
          <Button variant="subtle" onClick={onClose}>
            Skip
          </Button>
          <div className="flex gap-2">
            {i > 0 && <Button onClick={() => setI(i - 1)}>Back</Button>}
            <Button variant="accent" autoFocus onClick={() => (last ? onClose() : setI(i + 1))}>
              {last ? "Get started" : "Next"}
            </Button>
          </div>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
