import type { Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import { t } from "@/i18n";
import { formatHz } from "@/i18n/format";

/** Reason a field is unavailable, if the backend reported one. */
export function reasonFor(m: Monitor, field: string): string | undefined {
  return m.unavailable?.find((u) => u.field === field)?.reason;
}

export function formatResolution(m: Monitor): string | undefined {
  return m.resolution ? `${m.resolution.width} × ${m.resolution.height}` : undefined;
}

export function formatRefresh(m: Monitor): string | undefined {
  if (!m.refresh || !m.refreshHz) return undefined;
  return formatHz(m.refreshHz);
}

export function formatOrientation(m: Monitor): string | undefined {
  if (m.orientation == null) return undefined;
  return orientationText(Number(m.orientation));
}

/** A rotation in degrees, named ("Portrait · 90°"). */
export function orientationText(o: number): string {
  const portrait = o === 90 || o === 270;
  const flipped = o === 180 || o === 270;
  const label = t(portrait ? (flipped ? "monitor.portraitFlipped" : "monitor.portrait") : flipped ? "monitor.landscapeFlipped" : "monitor.landscape");
  return `${label} · ${o}°`;
}

/** A resolution, as everywhere in the app ("2560 × 1440"). */
export function sizeText(s: { width: number; height: number }): string {
  return `${s.width} × ${s.height}`;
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
  const parts = [t("monitor.number", { n: index }), m.name || m.id];
  if (m.bounds) parts.push(t("monitor.size", { width: m.bounds.width, height: m.bounds.height }));
  if (m.orientation != null) parts.push(t(isPortrait(m) ? "monitor.a11y.portrait" : "monitor.a11y.landscape"));
  if (m.primary) parts.push(t("monitor.a11y.primary"));
  return parts.join(", ");
}
