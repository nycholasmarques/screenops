import { PlugConnected20Regular } from "@fluentui/react-icons";
import { Card } from "@/components/ui/card";
import { fieldClass } from "@/components/MonitorDetails";
import { setInput, type EditMonitor } from "@/lib/editor";
import { useT } from "@/i18n";

const hex = (v: number) => `0x${v.toString(16).toUpperCase().padStart(2, "0")}`;

/**
 * The input a profile switches one monitor to when it is applied (experimental). Only inputs named on the Displays screen are
 * offered; the backend checks the monitor declares the value before sending.
 */
export function ProfileInput({ m, all, locked, onChange }: { m: EditMonitor; all: EditMonitor[]; locked: boolean; onChange: (ms: EditMonitor[]) => void }) {
  const t = useT();
  const options = m.inputOptions ?? [];
  const unknown = m.inputSource !== undefined && !options.some((o) => o.value === m.inputSource);
  const when = m.enabled
    ? t("profileInput.whenOn")
    : t("profileInput.whenOff");

  return (
    <Card className="flex flex-col gap-2 p-4">
      <div className="flex items-center gap-2">
        <PlugConnected20Regular className="text-text-muted" aria-hidden />
        <h3 className="font-semibold">{t("profileInput.title")}</h3>
        <span className="rounded-xs border border-border px-1.5 text-[11px] text-text-muted">{t("common.experimental")}</span>
      </div>
      {options.length === 0 && !unknown ? (
        <p className="text-xs text-text-subtle">{t("profileInput.nameFirst")}</p>
      ) : (
        <>
          <label htmlFor="profile-input" className="text-xs text-text-muted">
            {t("profileInput.label")}
          </label>
          <select
            id="profile-input"
            className={fieldClass}
            disabled={locked}
            value={m.inputSource === undefined ? "" : String(m.inputSource)}
            onChange={(e) => onChange(setInput(all, m.id, e.target.value === "" ? undefined : Number(e.target.value)))}
          >
            <option value="">{t("profileInput.leave")}</option>
            {options.map((o) => (
              <option key={o.value} value={o.value}>
                {o.name} ({hex(o.value)})
              </option>
            ))}
            {unknown && <option value={m.inputSource}>{t("profileInput.unnamed", { value: hex(m.inputSource!) })}</option>}
          </select>
          {m.inputSource !== undefined && <p className="text-xs text-text-subtle">{when}</p>}
        </>
      )}
    </Card>
  );
}
