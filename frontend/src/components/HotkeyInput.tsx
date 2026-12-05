import { useState } from "react";
import { Dismiss16Regular } from "@fluentui/react-icons";
import { useT } from "@/i18n";
import { cn } from "@/lib/utils";

/**
 * Turns a key press into a ScreenOps hotkey ("Ctrl+Alt+M"), or undefined
 * while only modifiers are held or the key is not allowed (A–Z, 0–9,
 * F1–F24; Go's settings.NormalizeHotkey has the final word).
 */
export function hotkeyFromEvent(e: Pick<KeyboardEvent, "code" | "ctrlKey" | "altKey" | "shiftKey" | "metaKey">): string | undefined {
  let key: string | undefined;
  const m = /^(?:Key([A-Z])|Digit([0-9])|(F(?:[1-9]|1[0-9]|2[0-4])))$/.exec(e.code);
  if (m) key = m[1] ?? m[2] ?? m[3];
  if (!key) return undefined;
  const mods = [e.ctrlKey && "Ctrl", e.altKey && "Alt", e.shiftKey && "Shift", e.metaKey && "Win"].filter(Boolean);
  if (!e.ctrlKey && !e.altKey && !e.metaKey) return undefined;
  return [...mods, key].join("+");
}

/**
 * Hotkey field: focus it and press the combination. Backspace or Delete
 * clears it, Esc leaves it unchanged. Note: a combination ScreenOps already
 * registered is delivered to its action, not to this field.
 */
export function HotkeyInput({
  value,
  label,
  disabled,
  onChange,
}: {
  value: string;
  label: string;
  disabled?: boolean;
  onChange: (hotkey: string) => void;
}) {
  const t = useT();
  const [recording, setRecording] = useState(false);
  return (
    <div className="flex items-center gap-1">
      <button
        type="button"
        aria-label={t("hotkey.label", { label, value: value || t("hotkey.none") })}
        disabled={disabled}
        onFocus={() => setRecording(true)}
        onBlur={() => setRecording(false)}
        onKeyDown={(e) => {
          if (e.key === "Tab") return;
          e.preventDefault();
          if (e.key === "Escape") {
            e.currentTarget.blur();
            return;
          }
          if (e.key === "Backspace" || e.key === "Delete") {
            if (value) onChange("");
            e.currentTarget.blur();
            return;
          }
          const hk = hotkeyFromEvent(e.nativeEvent);
          if (hk) {
            onChange(hk);
            e.currentTarget.blur();
          }
        }}
        className={cn(
          "h-8 min-w-40 rounded-sm border bg-surface-strong px-2 text-left font-mono text-xs",
          recording ? "border-accent text-text-muted" : "border-border text-text",
          disabled && "opacity-50",
        )}
      >
        {recording ? t("hotkey.recording") : value || <span className="font-sans text-text-subtle">{t("hotkey.none")}</span>}
      </button>
      {value && !recording && (
        <button type="button" aria-label={t("hotkey.remove", { label })} disabled={disabled} onClick={() => onChange("")} className="rounded-sm p-1 text-text-muted hover:bg-surface-hover">
          <Dismiss16Regular aria-hidden />
        </button>
      )}
    </div>
  );
}
