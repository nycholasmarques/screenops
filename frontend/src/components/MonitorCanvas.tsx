import { useMemo } from "react";
import { useElementSize } from "@/hooks/useElementSize";
import { Star12Filled } from "@fluentui/react-icons";
import { cn } from "@/lib/utils";
import { fitToViewport } from "@/lib/geometry";
import { useT } from "@/i18n";
import { describeMonitor, formatRefresh, formatResolution } from "@/lib/monitor";
import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

interface Props {
  monitors: Monitor[];
  selectedId?: string;
  onSelect?: (id: string) => void;
}

/**
 * Read-only monitor canvas. Draws active monitors from their real
 * desktop rectangles at a uniform scale; disabled monitors are listed in a
 * separate tray below (DESIGN.md §6). The Displays screen edits with LayoutEditor.
 */
export function MonitorCanvas({ monitors, selectedId, onSelect }: Props) {
  const t = useT();
  const [ref, size] = useElementSize<HTMLDivElement>();
  const indexById = useMemo(() => new Map(monitors.map((m, i) => [m.id, i + 1])), [monitors]);
  const active = monitors.filter((m) => m.state === State.StateActive && m.bounds);
  const disabled = monitors.filter((m) => m.state !== State.StateActive);

  const layout = useMemo(
    () =>
      fitToViewport(
        active.map((m) => ({ id: m.id, x: m.bounds!.x, y: m.bounds!.y, width: m.bounds!.width, height: m.bounds!.height })),
        size.width,
        size.height,
        28,
      ),
    [active, size.width, size.height],
  );

  return (
    <div className="flex flex-col gap-3">
      <div ref={ref} className="relative h-72 overflow-hidden rounded-md border border-border bg-canvas" role="group" aria-label={t("canvas.label")}>
        {layout.tiles.map((tile) => {
          const m = active.find((x) => x.id === tile.id)!;
          const idx = indexById.get(m.id) ?? 0;
          const selected = m.id === selectedId;
          const compact = tile.width < 120 || tile.height < 70;
          return (
            <button
              key={m.id}
              type="button"
              aria-label={describeMonitor(m, idx)}
              aria-pressed={selected}
              onClick={() => onSelect?.(m.id)}
              className={cn(
                "absolute flex flex-col items-center justify-center gap-0.5 rounded-md border bg-surface-strong text-center transition-colors duration-150 ease-fluent hover:bg-surface-hover",
                selected ? "border-2 border-accent" : "border-border-strong",
              )}
              style={{ left: tile.left, top: tile.top, width: tile.width, height: tile.height }}
            >
              <span className="flex items-center gap-1 font-display text-2xl leading-none font-semibold">
                {idx}
                {m.primary && <Star12Filled className="text-accent" aria-hidden />}
              </span>
              {(!compact || tile.height >= 70) && <span className="max-w-full truncate px-2 text-xs font-medium">{m.name || m.id}</span>}
              {!compact && (
                <>
                  <span className="text-[11px] text-text-muted">
                    {formatResolution(m)} · {formatRefresh(m)}
                  </span>
                </>
              )}
            </button>
          );
        })}
        {active.length === 0 && <p className="absolute inset-0 flex items-center justify-center text-text-muted">{t("canvas.noActive")}</p>}
      </div>

      {disabled.length > 0 && (
        <div className="flex flex-wrap items-center gap-2" aria-label={t("canvas.offDesktopLabel")}>
          <span className="text-xs text-text-muted">{t("canvas.offDesktop")}</span>
          {disabled.map((m) => (
            <button
              key={m.id}
              type="button"
              onClick={() => onSelect?.(m.id)}
              aria-label={t("canvas.disabledMonitor", { n: indexById.get(m.id) ?? 0, name: m.name || m.id })}
              aria-pressed={m.id === selectedId}
              className={cn(
                "rounded-md border border-dashed px-3 py-1.5 text-xs text-text-muted hover:bg-surface-hover",
                m.id === selectedId ? "border-accent text-text" : "border-border-strong",
              )}
            >
              {indexById.get(m.id)} · {m.name || m.id}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
