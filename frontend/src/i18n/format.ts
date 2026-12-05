import { language, type Language } from "./index";

// Numbers, rates and dates in the format of the UI language (RF-11-10), not of
// the Windows region: a person who chose English sees "239.999 Hz", one who
// chose Portuguese sees "239,999 Hz". Resolutions stay "2560 × 1440".

/** A number with at most `digits` decimals. */
export function formatNumber(n: number, digits = 0, lang: Language = language()): string {
  return new Intl.NumberFormat(lang, { maximumFractionDigits: digits, useGrouping: false }).format(n);
}

/** A refresh rate: whole when it is (60 Hz), two decimals otherwise (59,94 Hz). */
export function formatHz(hz: number, lang: Language = language()): string {
  return `${formatNumber(Math.round(hz * 100) / 100, 2, lang)} Hz`;
}

/** A clock time (14:05:09 / 2:05:09 PM). */
export function formatTime(d: Date, lang: Language = language()): string {
  return d.toLocaleTimeString(lang);
}

/** A date and time. */
export function formatDateTime(d: Date, lang: Language = language()): string {
  return d.toLocaleString(lang, { dateStyle: "short", timeStyle: "medium" });
}
