import { PlugConnected20Regular } from "@fluentui/react-icons";
import { Card } from "@/components/ui/card";
import { fieldClass } from "@/components/MonitorDetails";
import { setInput, type EditMonitor } from "@/lib/editor";

const hex = (v: number) => `0x${v.toString(16).toUpperCase().padStart(2, "0")}`;

/**
 * The input a profile switches one monitor to when it is applied (experimental). Only inputs named on the Displays screen are
 * offered; the backend checks the monitor declares the value before sending.
 */
export function ProfileInput({ m, all, locked, onChange }: { m: EditMonitor; all: EditMonitor[]; locked: boolean; onChange: (ms: EditMonitor[]) => void }) {
  const options = m.inputOptions ?? [];
  const unknown = m.inputSource !== undefined && !options.some((o) => o.value === m.inputSource);
  const when = m.enabled
    ? "Switched after you confirm the new layout (or, if Windows turns the monitor on, right after it does)."
    : "Switched before Windows turns the monitor off. If you do not confirm, the layout and the input go back.";

  return (
    <Card className="flex flex-col gap-2 p-4">
      <div className="flex items-center gap-2">
        <PlugConnected20Regular className="text-text-muted" aria-hidden />
        <h3 className="font-semibold">Input</h3>
        <span className="rounded-xs border border-border px-1.5 text-[11px] text-text-muted">Experimental</span>
      </div>
      {options.length === 0 && !unknown ? (
        <p className="text-xs text-text-subtle">To switch this monitor's input with the profile, name its inputs first on the Displays screen (Inputs card).</p>
      ) : (
        <>
          <label htmlFor="profile-input" className="text-xs text-text-muted">
            When the profile is applied
          </label>
          <select
            id="profile-input"
            className={fieldClass}
            disabled={locked}
            value={m.inputSource === undefined ? "" : String(m.inputSource)}
            onChange={(e) => onChange(setInput(all, m.id, e.target.value === "" ? undefined : Number(e.target.value)))}
          >
            <option value="">Leave the input as it is</option>
            {options.map((o) => (
              <option key={o.value} value={o.value}>
                {o.name} ({hex(o.value)})
              </option>
            ))}
            {unknown && <option value={m.inputSource}>{hex(m.inputSource!)} (not named)</option>}
          </select>
          {m.inputSource !== undefined && <p className="text-xs text-text-subtle">{when}</p>}
        </>
      )}
    </Card>
  );
}
