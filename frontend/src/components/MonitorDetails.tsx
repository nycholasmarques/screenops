import { useEffect, useState } from "react";
import { Warning16Regular } from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { moveTo, rectOf, refreshRates, resolutions, sameSize, setEnabled, setOrientation, setPrimary, setRefresh, setResolution, type EditMonitor } from "@/lib/editor";
import { snapPosition } from "@/lib/layout";
import { t, useT, type Key } from "@/i18n";
import { formatHz } from "@/i18n/format";

const ORIENTATIONS: { value: number; label: Key }[] = [
  { value: 0, label: "monitor.landscape" },
  { value: 90, label: "monitor.portrait" },
  { value: 180, label: "monitor.landscapeFlipped" },
  { value: 270, label: "monitor.portraitFlipped" },
];

export const fieldClass = "h-8 w-full rounded-sm border border-border bg-surface-strong px-2 text-sm text-text hover:bg-surface-hover disabled:opacity-40 [&>option]:bg-layer";

function Field({ label, htmlFor, children }: { label: string; htmlFor: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={htmlFor} className="text-xs text-text-muted">
        {label}
      </label>
      {children}
    </div>
  );
}

/** X/Y inputs in desktop pixels; committed on Enter or blur, snapped to a valid spot. */
function PositionInputs({ m, all, disabled, onCommit }: { m: EditMonitor; all: EditMonitor[]; disabled: boolean; onCommit: (x: number, y: number, note?: string) => void }) {
  const [x, setX] = useState(String(m.x));
  const [y, setY] = useState(String(m.y));
  useEffect(() => {
    setX(String(m.x));
    setY(String(m.y));
  }, [m.x, m.y]);

  const commit = () => {
    const tx = Number.parseInt(x, 10);
    const ty = Number.parseInt(y, 10);
    if (!Number.isFinite(tx) || !Number.isFinite(ty)) {
      setX(String(m.x));
      setY(String(m.y));
      return;
    }
    if (tx === m.x && ty === m.y) return;
    const r = rectOf(m);
    if (!r) return;
    const others = all.filter((o) => o.enabled && o.id !== m.id).flatMap((o) => rectOf(o) ?? []);
    const p = snapPosition(r, others, { x: tx, y: ty });
    if (!p) {
      onCommit(m.x, m.y, t("details.noValidPosition"));
      return;
    }
    onCommit(p.x, p.y, p.x !== tx || p.y !== ty ? t("details.adjusted", { x: p.x, y: p.y }) : undefined);
  };

  const input = (id: string, label: string, value: string, set: (v: string) => void) => (
    <Field label={label} htmlFor={id}>
      <input
        id={id}
        inputMode="numeric"
        className={fieldClass}
        value={value}
        disabled={disabled}
        onChange={(e) => set(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === "Enter") commit();
        }}
      />
    </Field>
  );
  return (
    <div className="grid grid-cols-2 gap-2">
      {input("pos-x", "X (px)", x, setX)}
      {input("pos-y", "Y (px)", y, setY)}
    </div>
  );
}

const STATUS_TEXT: Record<string, Key> = {
  exact: "details.status.exact",
  probable: "details.status.probable",
  ambiguous: "details.status.ambiguous",
  missing: "details.status.missing",
};

/** Inline nickname editor. */
function NicknameForm({ m, onRename }: { m: EditMonitor; onRename: (nickname: string) => Promise<void> }) {
  const t = useT();
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(m.name);
  const [error, setError] = useState<string>();
  useEffect(() => {
    setEditing(false);
    setError(undefined);
  }, [m.id]);
  if (!editing) {
    return (
      <Button size="sm" variant="subtle" onClick={() => (setValue(m.name), setEditing(true))} aria-label={t("details.renameLabel", { n: m.index })}>
        {t("details.rename")}
      </Button>
    );
  }
  const save = () =>
    onRename(value)
      .then(() => setEditing(false))
      .catch((err: unknown) => setError(err instanceof Error ? err.message : String(err)));
  return (
    <form
      className="flex flex-col gap-1"
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      <label htmlFor="nickname" className="text-xs text-text-muted">
        {t("details.nickname")}
      </label>
      <div className="flex gap-2">
        <input
          id="nickname"
          autoFocus
          className={fieldClass}
          value={value}
          maxLength={40}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => e.key === "Escape" && setEditing(false)}
        />
        <Button type="submit" size="sm" variant="accent">
          {t("common.save")}
        </Button>
      </div>
      {error && <p className="text-xs text-danger">{error}</p>}
    </form>
  );
}

interface DetailsProps {
  m: EditMonitor;
  all: EditMonitor[];
  locked: boolean;
  onChange: (next: EditMonitor[]) => void;
  onNote: (n?: string) => void;
  /** Live editor only: saves a nickname for the connected monitor. */
  onRename?: (nickname: string) => Promise<void>;
}

export function MonitorDetails({ m, all, locked, onChange, onNote, onRename }: DetailsProps) {
  const t = useT();
  const enabledCount = all.filter((x) => x.enabled).length;
  const res = resolutions(m.modes);
  const rates = refreshRates(m.modes, m.resolution);
  const off = locked || m.ambiguous;
  const resKey = (s?: { width: number; height: number }) => (s ? `${s.width}x${s.height}` : "");
  return (
    <Card className="flex flex-col gap-4 p-4" aria-label={t("details.label", { n: m.index })}>
      <div>
        <p className="font-semibold">
          {m.index} · {m.name}
        </p>
        <p className="text-xs text-text-muted">{m.enabled ? (m.primary ? t("details.primary") : t("details.enabled")) : t("details.disabled")}</p>
        {m.status && <p className={`mt-1 text-xs ${m.status === "exact" ? "text-text-muted" : "text-warning"}`}>{STATUS_TEXT[m.status] ? t(STATUS_TEXT[m.status]!) : m.status}</p>}
      </div>
      {onRename && <NicknameForm m={m} onRename={onRename} />}
      {m.ambiguous && (
        <p className="flex gap-2 text-xs text-warning">
          <Warning16Regular className="mt-0.5 shrink-0" aria-hidden />
          {t("details.ambiguous")}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          onClick={() => onChange(setEnabled(all, m.id, !m.enabled))}
          disabled={off || (m.enabled && (m.primary || enabledCount <= 1)) || (!m.enabled && !m.resolution)}
          title={m.enabled && m.primary ? t("details.primaryFirst") : m.enabled && enabledCount <= 1 ? t("details.oneEnabled") : undefined}
        >
          {m.enabled ? t("action.disable") : t("action.enable")}
        </Button>
        <Button onClick={() => onChange(setPrimary(all, m.id))} disabled={off || !m.enabled || m.primary}>
          {t("action.makePrimary")}
        </Button>
      </div>
      {m.enabled && (
        <>
          <Field label={t("monitor.resolution")} htmlFor="res">
            {res.length > 0 ? (
              <select
                id="res"
                className={fieldClass}
                disabled={off}
                value={resKey(res.find((r) => sameSize(r, m.resolution)))}
                onChange={(e) => {
                  const r = res.find((x) => resKey(x) === e.target.value);
                  if (r) onChange(setResolution(all, m.id, r));
                }}
              >
                {!res.some((r) => sameSize(r, m.resolution)) && <option value="">{t("details.currentValue", { value: resKey(m.resolution) || t("details.unknownValue") })}</option>}
                {res.map((r) => (
                  <option key={resKey(r)} value={resKey(r)}>
                    {r.width} × {r.height}
                  </option>
                ))}
              </select>
            ) : (
              <p className="text-sm text-text-muted">{t("details.noModes")}</p>
            )}
          </Field>
          {rates.length > 0 && (
            <Field label={t("monitor.refreshRate")} htmlFor="hz">
              <select
                id="hz"
                className={fieldClass}
                disabled={off}
                value={String(rates.find((r) => m.refreshHz !== undefined && Math.abs(r - m.refreshHz) < 0.5) ?? "")}
                onChange={(e) => onChange(setRefresh(all, m.id, Number(e.target.value)))}
              >
                {!rates.some((r) => m.refreshHz !== undefined && Math.abs(r - m.refreshHz) < 0.5) && <option value="">{t("details.current")}</option>}
                {rates.map((r) => (
                  <option key={r} value={r}>
                    {formatHz(r)}
                  </option>
                ))}
              </select>
            </Field>
          )}
          <Field label={t("monitor.orientation")} htmlFor="orientation">
            <select id="orientation" className={fieldClass} disabled={off} value={m.orientation} onChange={(e) => onChange(setOrientation(all, m.id, Number(e.target.value)))}>
              {ORIENTATIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {t(o.label)}
                </option>
              ))}
            </select>
          </Field>
          <PositionInputs
            m={m}
            all={all}
            disabled={off || m.primary}
            onCommit={(x, y, note) => {
              onChange(moveTo(all, m.id, x, y));
              onNote(note);
            }}
          />
          {m.primary && <p className="text-xs text-text-muted">{t("details.primaryAtOrigin")}</p>}
        </>
      )}
    </Card>
  );
}
