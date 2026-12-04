// Layout-editor geometry (DESIGN.md §6). Pure functions in
// desktop pixels, no DOM, unit-tested. The rules mirror internal/display
// (layout.go): no overlaps, every monitor shares an edge segment of positive
// length with the group (corners do not count). The backend re-validates
// everything before applying; this only keeps the proposal valid while editing.

export interface Point {
  x: number;
  y: number;
}

export interface Rect extends Point {
  width: number;
  height: number;
}

export interface Placed extends Rect {
  id: string;
}

export type Direction = "left" | "right" | "up" | "down";

const right = (r: Rect) => r.x + r.width;
const bottom = (r: Rect) => r.y + r.height;

export function overlaps(a: Rect, b: Rect): boolean {
  return a.x < right(b) && b.x < right(a) && a.y < bottom(b) && b.y < bottom(a);
}

export function touches(a: Rect, b: Rect): boolean {
  const vertical = (right(a) === b.x || right(b) === a.x) && a.y < bottom(b) && b.y < bottom(a);
  const horizontal = (bottom(a) === b.y || bottom(b) === a.y) && a.x < right(b) && b.x < right(a);
  return vertical || horizontal;
}

export function connected(rs: Rect[]): boolean {
  if (rs.length <= 1) return true;
  const seen = new Set<number>([0]);
  const stack = [0];
  while (stack.length > 0) {
    const i = stack.pop()!;
    rs.forEach((r, j) => {
      if (!seen.has(j) && touches(rs[i]!, r)) {
        seen.add(j);
        stack.push(j);
      }
    });
  }
  return seen.size === rs.length;
}

/** Problems of a complete layout; empty means valid. */
export function layoutProblems(rs: Placed[], name: (id: string) => string = (id) => id): string[] {
  const out: string[] = [];
  for (let i = 0; i < rs.length; i++) {
    for (let j = i + 1; j < rs.length; j++) {
      if (overlaps(rs[i]!, rs[j]!)) out.push(`${name(rs[i]!.id)} and ${name(rs[j]!.id)} overlap.`);
    }
  }
  if (out.length === 0 && !connected(rs)) out.push("There is a gap between the monitors: every monitor must share an edge with another.");
  return out;
}

function clamp(v: number, lo: number, hi: number) {
  return Math.min(hi, Math.max(lo, v));
}

/**
 * Every position where a w×h rectangle touches one of `others` along an edge,
 * for a drop near `target`: on each side the free coordinate is the target
 * clamped to the edge, plus the values that line up with an edge or a center
 * of any other monitor (so alignment is reachable). Positions are not yet
 * checked for overlaps.
 */
function candidates(size: { width: number; height: number }, others: Rect[], target: Point): { p: Point; aligned: boolean }[] {
  const { width: w, height: h } = size;
  const alignX = new Set<number>();
  const alignY = new Set<number>();
  for (const o of others) {
    for (const x of [o.x, right(o) - w, Math.round(o.x + (o.width - w) / 2), right(o), o.x - w]) alignX.add(x);
    for (const y of [o.y, bottom(o) - h, Math.round(o.y + (o.height - h) / 2), bottom(o), o.y - h]) alignY.add(y);
  }
  const out: { p: Point; aligned: boolean }[] = [];
  for (const o of others) {
    // Ranges with a shared edge of positive length.
    const yLo = o.y - h + 1;
    const yHi = bottom(o) - 1;
    const xLo = o.x - w + 1;
    const xHi = right(o) - 1;
    for (const x of [right(o), o.x - w]) {
      out.push({ p: { x, y: clamp(Math.round(target.y), yLo, yHi) }, aligned: false });
      for (const y of alignY) if (y >= yLo && y <= yHi) out.push({ p: { x, y }, aligned: true });
    }
    for (const y of [bottom(o), o.y - h]) {
      out.push({ p: { x: clamp(Math.round(target.x), xLo, xHi), y }, aligned: false });
      for (const x of alignX) if (x >= xLo && x <= xHi) out.push({ p: { x, y }, aligned: true });
    }
  }
  return out;
}

function valid(moving: Placed, at: Point, others: Placed[]): boolean {
  const r = { ...moving, ...at };
  if (others.some((o) => overlaps(r, o))) return false;
  return connected([...others, r]);
}

/**
 * The valid position closest to `target` for `moving` among `others` (the
 * rest of the enabled monitors). Positions that line up with another monitor
 * win when they are within `threshold` desktop pixels of the best one. With
 * no other monitor the target itself is valid. Returns undefined when no
 * valid position exists (e.g. moving it would disconnect the others).
 */
export function snapPosition(moving: Placed, others: Placed[], target: Point, threshold = 0): Point | undefined {
  if (others.length === 0) return { x: Math.round(target.x), y: Math.round(target.y) };
  let best: { p: Point; d: number } | undefined;
  for (const c of candidates(moving, others, target)) {
    if (!valid(moving, c.p, others)) continue;
    const d = Math.hypot(c.p.x - target.x, c.p.y - target.y) - (c.aligned ? threshold : 0);
    if (!best || d < best.d || (d === best.d && c.aligned)) best = { p: c.p, d };
  }
  return best?.p;
}

const unit: Record<Direction, Point> = { left: { x: -1, y: 0 }, right: { x: 1, y: 0 }, up: { x: 0, y: -1 }, down: { x: 0, y: 1 } };

/** Arrow key: move by `step` desktop pixels, then back to the nearest valid position. */
export function nudge(moving: Placed, others: Placed[], dir: Direction, step: number): Point {
  const u = unit[dir];
  const target = { x: moving.x + u.x * step, y: moving.y + u.y * step };
  return snapPosition(moving, others, target) ?? { x: moving.x, y: moving.y };
}

/**
 * Shift+arrow: jump to the next valid aligned position in that direction
 * (the closest one ahead, preferring small sideways movement). Stays put when
 * there is none.
 */
export function nextSnap(moving: Placed, others: Placed[], dir: Direction): Point {
  const u = unit[dir];
  let best: { p: Point; d: number } | undefined;
  for (const c of candidates(moving, others, moving)) {
    if (!c.aligned || !valid(moving, c.p, others)) continue;
    const along = (c.p.x - moving.x) * u.x + (c.p.y - moving.y) * u.y;
    if (along <= 0) continue;
    const side = Math.abs((c.p.x - moving.x) * u.y) + Math.abs((c.p.y - moving.y) * u.x);
    const d = along + side * 2;
    if (!best || d < best.d) best = { p: c.p, d };
  }
  return best?.p ?? { x: moving.x, y: moving.y };
}

export interface Guide {
  axis: "x" | "y"; // x: vertical line at x = value; y: horizontal line at y = value
  value: number;
  from: number;
  to: number;
}

/** Lines where an edge or the center of r lines up exactly with another monitor. */
export function guidesFor(r: Rect, others: Rect[]): Guide[] {
  const out: Guide[] = [];
  const seen = new Set<string>();
  const add = (g: Guide) => {
    const k = `${g.axis}:${g.value}`;
    if (seen.has(k)) return;
    seen.add(k);
    out.push(g);
  };
  const xs = (q: Rect) => [q.x, q.x + q.width / 2, right(q)];
  const ys = (q: Rect) => [q.y, q.y + q.height / 2, bottom(q)];
  for (const o of others) {
    for (const a of xs(r)) {
      if (xs(o).includes(a)) add({ axis: "x", value: a, from: Math.min(r.y, o.y), to: Math.max(bottom(r), bottom(o)) });
    }
    for (const a of ys(r)) {
      if (ys(o).includes(a)) add({ axis: "y", value: a, from: Math.min(r.x, o.x), to: Math.max(right(r), right(o)) });
    }
  }
  return out;
}

/** Shifts every rectangle so the one with primaryId sits at (0,0) (Windows rule). */
export function normalize<T extends Point & { id: string }>(rs: T[], primaryId: string): T[] {
  const p = rs.find((r) => r.id === primaryId);
  if (!p || (p.x === 0 && p.y === 0)) return rs;
  const { x: dx, y: dy } = p;
  return rs.map((r) => ({ ...r, x: r.x - dx, y: r.y - dy }));
}

/** Where to put a monitor that is being enabled: right of the group, top-aligned with the primary. */
export function placeNew(moving: Placed, others: Placed[], primaryId?: string): Point | undefined {
  if (others.length === 0) return { x: 0, y: 0 };
  const maxRight = Math.max(...others.map(right));
  const primary = others.find((o) => o.id === primaryId) ?? others[0]!;
  return snapPosition(moving, others, { x: maxRight, y: primary.y });
}

export interface ViewTransform {
  scale: number;
  ox: number;
  oy: number;
}

/** Desktop → canvas transform that fits rs into the viewport (uniform scale). */
export function viewTransform(rs: Rect[], viewWidth: number, viewHeight: number, padding = 24): ViewTransform {
  if (rs.length === 0 || viewWidth <= 0 || viewHeight <= 0) return { scale: 0, ox: 0, oy: 0 };
  const minX = Math.min(...rs.map((r) => r.x));
  const minY = Math.min(...rs.map((r) => r.y));
  const boxW = Math.max(...rs.map(right)) - minX;
  const boxH = Math.max(...rs.map(bottom)) - minY;
  const scale = Math.min(Math.max(viewWidth - padding * 2, 1) / boxW, Math.max(viewHeight - padding * 2, 1) / boxH);
  return { scale, ox: (viewWidth - boxW * scale) / 2 - minX * scale, oy: (viewHeight - boxH * scale) / 2 - minY * scale };
}
