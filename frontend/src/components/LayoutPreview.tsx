import { useMemo } from "react";
import { useElementSize } from "@/hooks/useElementSize";
import { Star12Filled } from "@fluentui/react-icons";
import { useT } from "@/i18n";
import { cn } from "@/lib/utils";
import { fitToViewport } from "@/lib/geometry";
import { modeText } from "@/lib/describe";
import type { DisplayView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

/**
 * Read-only drawing of a profile's saved layout, at the same uniform scale
 * rules as the Dashboard canvas (DESIGN.md §6). Monitors that are not
 * connected now are drawn dashed; monitors the profile turns off are listed
 * below, never inside the desktop.
 */
const PADDING = 12;
const MIN_HEIGHT = 144;
const MAX_HEIGHT = 240;

export function LayoutPreview({ displays, className }: { displays: DisplayView[]; className?: string }) {
  const t = useT();
  const [ref, size] = useElementSize<HTMLDivElement>();
  const on = displays.filter((d) => d.enabled && d.bounds);
  const off = displays.filter((d) => !d.enabled);
  const layout = useMemo(
    () => fitToViewport(on.map((d) => ({ id: d.monitorId, x: d.bounds!.x, y: d.bounds!.y, width: d.bounds!.width, height: d.bounds!.height })), size.width, size.height, PADDING),
    [on, size.width, size.height],
  );
  // The height follows the layout's shape (within limits) so tall layouts,
  // such as one with a portrait monitor, are not squeezed into a short strip.
  const height = useMemo(() => {
    if (on.length === 0 || size.width <= 0) return MIN_HEIGHT;
    const minX = Math.min(...on.map((d) => d.bounds!.x));
    const maxX = Math.max(...on.map((d) => d.bounds!.x + d.bounds!.width));
    const minY = Math.min(...on.map((d) => d.bounds!.y));
    const maxY = Math.max(...on.map((d) => d.bounds!.y + d.bounds!.height));
    const fit = ((size.width - PADDING * 2) * (maxY - minY)) / (maxX - minX) + PADDING * 2;
    return Math.round(Math.min(MAX_HEIGHT, Math.max(MIN_HEIGHT, fit)));
  }, [on, size.width]);
  const described = on.map((d) => `${d.label}${d.primary ? ` (${t("monitor.a11y.primary")})` : ""}${d.status === "missing" ? `, ${t("preview.notConnected")}` : ""}`).join("; ");

  return (
    <div className={className}>
      <div ref={ref} style={{ height }} className="relative overflow-hidden rounded-md border border-border bg-canvas" role="img" aria-label={t("preview.label", { monitors: described || t("preview.noneOn") })}>
        {layout.tiles.map((tile) => {
          const d = on.find((x) => x.monitorId === tile.id)!;
          const missing = d.status === "missing";
          const number = displays.indexOf(d) + 1; // same order as the list below the preview
          // Narrow, tall tiles (a portrait monitor) get the name written vertically.
          const vertical = tile.width < 60 && tile.height >= tile.width * 1.5;
          return (
            <div
              key={d.monitorId}
              className={cn(
                "absolute flex flex-col items-center justify-center gap-0.5 overflow-hidden rounded-sm border text-center",
                missing ? "border-dashed border-warning/70 bg-warning/5" : "border-border-strong bg-surface-strong",
              )}
              style={{ left: tile.left, top: tile.top, width: tile.width, height: tile.height }}
              title={`${d.label}${modeText(d.resolution, d.refreshHz) ? ` · ${modeText(d.resolution, d.refreshHz)}` : ""}${missing ? ` · ${t("preview.notConnected")}` : ""}`}
            >
              <span className="flex items-center gap-0.5 font-display text-sm leading-none font-semibold">
                {number}
                {d.primary && <Star12Filled className="text-accent" aria-hidden />}
              </span>
              {vertical
                ? tile.height >= 56 && (
                    <span className="max-h-full min-h-0 truncate py-1 text-[11px] leading-tight font-medium [writing-mode:vertical-rl]">{d.label}</span>
                  )
                : tile.width >= 44 && tile.height >= 36 && <span className="max-w-full truncate px-1 text-[11px] leading-tight font-medium">{d.label}</span>}
              {missing && tile.height >= 44 && <span className="text-[10px] text-warning">{t("preview.missing")}</span>}
            </div>
          );
        })}
        {on.length === 0 && <p className="absolute inset-0 flex items-center justify-center text-xs text-text-muted">{t("preview.noMonitorOn")}</p>}
      </div>
      {off.length > 0 && <p className="mt-1.5 text-xs text-text-subtle">{t("preview.off", { monitors: off.map((d) => d.label).join(", ") })}</p>}
    </div>
  );
}
