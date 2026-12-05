import { useLanguage } from "@/hooks/useLanguage";
import { useTheme } from "@/hooks/useTheme";
import { useT } from "@/i18n";

/**
 * Content of the click-through overlay shown on each physical monitor for 3 s.
 * The Go side places and closes the window.
 */
export function IdentifyOverlay({ number, name }: { number: string; name: string }) {
  useTheme();
  useLanguage();
  const t = useT();
  return (
    <div className="flex h-full items-center justify-center p-3">
      <div
        role="status"
        aria-label={`${t("monitor.number", { n: number })}, ${name}`}
        className="flex h-full w-full flex-col items-center justify-center gap-2 rounded-lg border-2 border-accent bg-layer shadow-2xl"
      >
        <span className="font-display text-[120px] leading-none font-semibold text-accent">{number}</span>
        <span className="max-w-full truncate px-4 text-lg font-semibold">{name}</span>
      </div>
    </div>
  );
}
