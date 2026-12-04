import { useId } from "react";

/**
 * The ScreenOps app icon (same drawing as build/logo/mark-32.svg, made for
 * small sizes): a portrait monitor, a monitor above, and the primary monitor
 * below it. Decorative: the name is always shown next to it.
 */
export function AppMark({ className }: { className?: string }) {
  const tile = useId();
  return (
    <svg viewBox="0 0 32 32" className={className} aria-hidden focusable="false">
      <defs>
        <linearGradient id={tile} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#1F2A3B" />
          <stop offset="1" stopColor="#111824" />
        </linearGradient>
      </defs>
      <rect width="32" height="32" rx="7" fill={`url(#${tile})`} />
      <g fill="none" strokeWidth="2">
        <rect x="5" y="6" width="5" height="20" stroke="#A3AFC2" />
        <rect x="15" y="6" width="12" height="6" stroke="#A3AFC2" />
        <rect x="15" y="16" width="12" height="6" stroke="#4BA3FF" fill="#4BA3FF" fillOpacity="0.3" />
      </g>
      <rect x="20" y="23" width="2" height="2" fill="#4BA3FF" />
      <rect x="17" y="25" width="8" height="2" fill="#4BA3FF" />
    </svg>
  );
}
