import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { Star12Filled } from "@fluentui/react-icons";
import { t as translate, useT } from "@/i18n";
import { cn } from "@/lib/utils";
import { useElementSize } from "@/hooks/useElementSize";
import { isPortrait, rectOf, type EditMonitor } from "@/lib/editor";
import { guidesFor, nextSnap, nudge, snapPosition, viewTransform, type Direction, type Placed, type Point, type ViewTransform } from "@/lib/layout";

interface Props {
  monitors: EditMonitor[];
  selectedId?: string;
  onSelect: (id: string) => void;
  /** Called with an already valid (snapped) position. */
  onMove: (id: string, x: number, y: number) => void;
  disabled?: boolean;
}

/** Desktop pixels moved by an arrow key (DESIGN.md §6: "one snap step"). */
export const KEY_STEP = 10;
/** Alignment snap distance on screen (DESIGN.md §6). */
const GUIDE_PX = 8;
const DRAG_START_PX = 3;

const KEYS: Record<string, Direction> = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" };

interface Drag {
  id: string;
  pointerId: number;
  start: { px: number; py: number };
  origin: Point;
  t: ViewTransform; // frozen while dragging so the canvas does not rescale under the pointer
  moved: boolean;
  raw: Point;
  snapped?: Point;
}

export function describeEdit(m: EditMonitor): string {
  const parts = [translate("monitor.number", { n: m.index }), m.name];
  if (m.resolution) parts.push(translate("monitor.size", { width: m.resolution.width, height: m.resolution.height }));
  parts.push(translate(isPortrait(m.orientation) ? "monitor.a11y.portrait" : "monitor.a11y.landscape"));
  if (m.primary) parts.push(translate("monitor.a11y.primary"));
  parts.push(translate("monitor.a11y.position", { x: m.x, y: m.y }));
  return parts.join(", ");
}

/**
 * Editable monitor canvas (DESIGN.md §6). Tiles follow the pointer while
 * dragging; the dashed outline shows where the monitor will land (touching
 * another monitor, no overlap, no gap) and guides show alignments. Arrow keys
 * move the selected monitor by KEY_STEP pixels, Shift+arrow jumps to the next
 * aligned position, Esc cancels a drag.
 */
export function LayoutEditor({ monitors, selectedId, onSelect, onMove, disabled }: Props) {
  const tr = useT(); // "t" is the view transform in this component
  const [ref, size] = useElementSize<HTMLDivElement>();
  const [drag, setDrag] = useState<Drag>();
  const dragRef = useRef<Drag>(undefined);
  dragRef.current = drag;

  const rects = useMemo(
    () =>
      monitors.flatMap((m) => {
        const r = m.enabled ? rectOf(m) : undefined;
        return r ? [{ m, r }] : [];
      }),
    [monitors],
  );
  const liveT = useMemo(() => viewTransform(rects.map((x) => x.r), size.width, size.height, 32), [rects, size.width, size.height]);
  const t = drag?.t ?? liveT;
  const off = monitors.filter((m) => !m.enabled);

  useEffect(() => {
    if (!drag) return;
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key === "Escape") setDrag(undefined);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [drag]);

  const others = (id: string): Placed[] => rects.filter((x) => x.m.id !== id).map((x) => x.r);

  const down = (e: PointerEvent<HTMLButtonElement>, m: EditMonitor, r: Placed) => {
    onSelect(m.id);
    if (disabled || e.button !== 0 || rects.length < 2) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    setDrag({ id: m.id, pointerId: e.pointerId, start: { px: e.clientX, py: e.clientY }, origin: { x: r.x, y: r.y }, t: liveT, moved: false, raw: { x: r.x, y: r.y } });
  };

  const move = (e: PointerEvent<HTMLButtonElement>, r: Placed) => {
    const d = dragRef.current;
    if (!d || d.pointerId !== e.pointerId || d.t.scale <= 0) return;
    const dx = e.clientX - d.start.px;
    const dy = e.clientY - d.start.py;
    if (!d.moved && Math.hypot(dx, dy) < DRAG_START_PX) return;
    const raw = { x: d.origin.x + dx / d.t.scale, y: d.origin.y + dy / d.t.scale };
    const snapped = snapPosition(r, others(d.id), raw, GUIDE_PX / d.t.scale);
    setDrag({ ...d, moved: true, raw, snapped });
  };

  const up = (e: PointerEvent<HTMLButtonElement>) => {
    const d = dragRef.current;
    if (!d || d.pointerId !== e.pointerId) return;
    setDrag(undefined);
    if (d.moved && d.snapped && (d.snapped.x !== d.origin.x || d.snapped.y !== d.origin.y)) onMove(d.id, d.snapped.x, d.snapped.y);
  };

  const key = (e: KeyboardEvent<HTMLButtonElement>, m: EditMonitor, r: Placed) => {
    const dir = KEYS[e.key];
    if (!dir || disabled) return;
    e.preventDefault();
    if (rects.length < 2) return;
    const p = e.shiftKey ? nextSnap(r, others(m.id), dir) : nudge(r, others(m.id), dir, KEY_STEP);
    if (p.x !== r.x || p.y !== r.y) onMove(m.id, p.x, p.y);
  };

  const box = (r: { x: number; y: number; width: number; height: number }) => ({
    left: t.ox + r.x * t.scale,
    top: t.oy + r.y * t.scale,
    width: r.width * t.scale,
    height: r.height * t.scale,
  });

  const dragged = drag?.moved ? rects.find((x) => x.m.id === drag.id) : undefined;
  const ghost = dragged && drag?.snapped ? { ...dragged.r, ...drag.snapped } : undefined;
  const guides = ghost ? guidesFor(ghost, others(ghost.id)) : [];

  return (
    <div className="flex flex-col gap-3">
      <div
        ref={ref}
        className="relative h-80 touch-none overflow-hidden rounded-md border border-border bg-canvas"
        role="group"
        aria-label={tr("editor.canvasLabel")}
      >
        {rects.map(({ m, r }) => {
          const isDragged = drag?.moved && drag.id === m.id;
          const pos = isDragged ? box({ ...r, ...drag.raw }) : box(r);
          const selected = m.id === selectedId;
          const compact = pos.width < 120 || pos.height < 70;
          return (
            <button
              key={m.id}
              type="button"
              aria-label={describeEdit(m)}
              aria-pressed={selected}
              onPointerDown={(e) => down(e, m, r)}
              onPointerMove={(e) => move(e, r)}
              onPointerUp={up}
              onPointerCancel={() => setDrag(undefined)}
              onKeyDown={(e) => key(e, m, r)}
              onFocus={() => onSelect(m.id)}
              className={cn(
                "absolute flex flex-col items-center justify-center gap-0.5 rounded-md border bg-surface-strong text-center hover:bg-surface-hover",
                selected ? "border-2 border-accent" : "border-border-strong",
                isDragged ? "z-10 opacity-70" : "transition-[left,top,width,height] duration-150 ease-fluent",
                !disabled && rects.length > 1 && "cursor-grab active:cursor-grabbing",
              )}
              style={pos}
            >
              <span className="flex items-center gap-1 font-display text-2xl leading-none font-semibold">
                {m.index}
                {m.primary && <Star12Filled className="text-accent" aria-hidden />}
              </span>
              {pos.height >= 70 && <span className="max-w-full truncate px-2 text-xs font-medium">{m.name}</span>}
              {!compact && m.resolution && (
                <span className="text-[11px] text-text-muted">
                  {m.resolution.width} × {m.resolution.height}
                  {m.refreshHz ? ` · ${Math.round(m.refreshHz)} Hz` : ""}
                </span>
              )}
            </button>
          );
        })}
        {ghost && <div aria-hidden className="pointer-events-none absolute rounded-md border-2 border-dashed border-accent" style={box(ghost)} />}
        {guides.map((g) => (
          <div
            key={`${g.axis}${g.value}`}
            aria-hidden
            className="pointer-events-none absolute bg-accent/70"
            style={
              g.axis === "x"
                ? { left: t.ox + g.value * t.scale, top: t.oy + g.from * t.scale - 8, width: 1, height: (g.to - g.from) * t.scale + 16 }
                : { top: t.oy + g.value * t.scale, left: t.ox + g.from * t.scale - 8, height: 1, width: (g.to - g.from) * t.scale + 16 }
            }
          />
        ))}
        {drag?.moved && !drag.snapped && (
          <p role="status" className="absolute bottom-2 left-1/2 -translate-x-1/2 rounded-sm bg-layer px-3 py-1 text-xs text-warning">
            {tr("editor.noValidPosition")}
          </p>
        )}
        {rects.length === 0 && <p className="absolute inset-0 flex items-center justify-center text-text-muted">{tr("editor.noEnabled")}</p>}
      </div>

      {off.length > 0 && (
        <div className="flex flex-wrap items-center gap-2" aria-label={tr("editor.disabledLabel")}>
          <span className="text-xs text-text-muted">{tr("editor.disabled")}</span>
          {off.map((m) => (
            <button
              key={m.id}
              type="button"
              onClick={() => onSelect(m.id)}
              aria-label={tr("editor.disabledMonitor", { n: m.index, name: m.name })}
              aria-pressed={m.id === selectedId}
              className={cn(
                "rounded-md border border-dashed px-3 py-1.5 text-xs text-text-muted hover:bg-surface-hover",
                m.id === selectedId ? "border-accent text-text" : "border-border-strong",
              )}
            >
              {m.index} · {m.name}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
