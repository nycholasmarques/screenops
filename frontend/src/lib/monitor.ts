import type { Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

export const UNKNOWN = "Unknown";

/** Reason a field is unavailable, if the backend reported one. */
export function reasonFor(m: Monitor, field: string): string | undefined {
  return m.unavailable?.find((u) => u.field === field)?.reason;
}

export function formatResolution(m: Monitor): string | undefined {
  return m.resolution ? `${m.resolution.width} × ${m.resolution.height}` : undefined;
}

export function formatRefresh(m: Monitor): string | undefined {
  if (!m.refresh || !m.refreshHz) return undefined;
  const hz = m.refreshHz;
  return `${Number.isInteger(Math.round(hz * 100) / 100) ? Math.round(hz) : hz.toFixed(2)} Hz`;
}

export function formatOrientation(m: Monitor): string | undefined {
  if (m.orientation == null) return undefined;
  const o = Number(m.orientation);
  const label = o === 90 || o === 270 ? "Portrait" : "Landscape";
  const flipped = o === 180 || o === 270 ? " (flipped)" : "";
  return `${label}${flipped} · ${o}°`;
}

export function formatPosition(m: Monitor): string | undefined {
  return m.bounds ? `${m.bounds.x}, ${m.bounds.y}` : undefined;
}

export function isPortrait(m: Monitor): boolean {
  const o = Number(m.orientation);
  return o === 90 || o === 270;
}

/** Accessible description for a canvas tile (DESIGN.md §9). */
export function describeMonitor(m: Monitor, index: number): string {
  const parts = [`Monitor ${index}`, m.name || m.id];
  if (m.bounds) parts.push(`${m.bounds.width} by ${m.bounds.height}`);
  if (m.orientation != null) parts.push(isPortrait(m) ? "portrait" : "landscape");
  if (m.primary) parts.push("primary");
  return parts.join(", ");
}
