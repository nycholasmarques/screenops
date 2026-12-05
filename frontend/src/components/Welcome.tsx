import { useState } from "react";
import { ArrowUndo20Regular, Board20Regular, Keyboard20Regular, Layer20Regular } from "@fluentui/react-icons";
import type { FluentIcon } from "@fluentui/react-icons";
import { AlertDialog, AlertDialogContent, AlertDialogDescription, AlertDialogTitle } from "@/components/ui/alert-dialog";
import { AppMark } from "@/components/AppMark";
import { Button } from "@/components/ui/button";
import { rich, t, useT, type Key } from "@/i18n";

interface Step {
  Icon: FluentIcon;
  title: Key;
  body: (o: { timeout: number; switcher: string }) => React.ReactNode;
}

const kbd = (k: string) => <kbd className="rounded-sm border border-border-strong px-1 font-mono text-xs">{k}</kbd>;

const STEPS: Step[] = [
  {
    Icon: Board20Regular,
    title: "welcome.glance.title",
    body: () => (
      <>
        <p>{rich("welcome.glance.p1", { identify: <em>{t("welcome.identify")}</em> })}</p>
        <p>{t("welcome.glance.p2")}</p>
      </>
    ),
  },
  {
    Icon: Layer20Regular,
    title: "welcome.profiles.title",
    body: () => (
      <>
        <p>{t("welcome.profiles.p1")}</p>
        <p>{rich("welcome.profiles.p2", { newProfile: <em>{t("welcome.newProfile")}</em> })}</p>
      </>
    ),
  },
  {
    Icon: ArrowUndo20Regular,
    title: "welcome.undo.title",
    body: ({ timeout }) => (
      <>
        <p>{t("welcome.undo.p1", { count: timeout })}</p>
        <p>{rich("welcome.undo.p2", { command: <code className="rounded-sm bg-surface-strong px-1 font-mono text-xs">screenops-cli recover</code> })}</p>
      </>
    ),
  },
  {
    Icon: Keyboard20Regular,
    title: "welcome.keys.title",
    body: ({ switcher }) => (
      <>
        <p>{t("welcome.keys.p1")}</p>
        <p>
          {switcher ? <>{rich("welcome.keys.switcher", { key: kbd(switcher) })} </> : null}
          {t("welcome.keys.hotkeys")}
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
  useT();
  const [i, setI] = useState(0);
  const step = STEPS[i]!;
  const last = i === STEPS.length - 1;
  return (
    <AlertDialog open onOpenChange={(o) => !o && onClose()}>
      <AlertDialogContent className="w-[min(520px,calc(100vw-32px))]">
        <div className="flex items-center gap-2">
          <AppMark className="size-6 shrink-0" />
          <p className="text-xs text-text-subtle" aria-live="polite">
            {t("welcome.step", { n: i + 1, total: STEPS.length })}
          </p>
        </div>
        <div className="mt-3 flex items-start gap-3">
          <step.Icon className="mt-1 shrink-0 text-accent" aria-hidden />
          <div className="min-w-0">
            <AlertDialogTitle>{t(step.title)}</AlertDialogTitle>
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
            {t("welcome.skip")}
          </Button>
          <div className="flex gap-2">
            {i > 0 && <Button onClick={() => setI(i - 1)}>{t("common.back")}</Button>}
            <Button variant="accent" autoFocus onClick={() => (last ? onClose() : setI(i + 1))}>
              {last ? t("welcome.start") : t("common.next")}
            </Button>
          </div>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
