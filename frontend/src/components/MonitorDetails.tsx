import { useEffect, useState } from "react";
import { Warning16Regular } from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { moveTo, rectOf, refreshRates, resolutions, sameSize, setEnabled, setOrientation, setPrimary, setRefresh, setResolution, type EditMonitor } from "@/lib/editor";
import { snapPosition } from "@/lib/layout";

const ORIENTATIONS = [
  { value: 0, label: "Landscape" },
  { value: 90, label: "Portrait" },
  { value: 180, label: "Landscape (flipped)" },
  { value: 270, label: "Portrait (flipped)" },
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
      onCommit(m.x, m.y, "There is no valid position for this monitor that keeps the others connected.");
      return;
    }
    onCommit(p.x, p.y, p.x !== tx || p.y !== ty ? `Adjusted to ${p.x}, ${p.y} so the monitor touches another without overlapping.` : undefined);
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

const STATUS_TEXT: Record<string, string> = {
  exact: "Connected now.",
  probable: "Probably connected (same model, identity not certain); modes come from that monitor.",
  ambiguous: "Several connected monitors could be this one; its mode cannot be changed here.",
  missing: "Not connected now; its mode cannot be changed here, but you can still move it or turn it off.",
};

/** Inline nickname editor. */
function NicknameForm({ m, onRename }: { m: EditMonitor; onRename: (nickname: string) => Promise<void> }) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(m.name);
  const [error, setError] = useState<string>();
  useEffect(() => {
    setEditing(false);
    setError(undefined);
  }, [m.id]);
  if (!editing) {
    return (
      <Button size="sm" variant="subtle" onClick={() => (setValue(m.name), setEditing(true))} aria-label={`Rename monitor ${m.index}`}>
        Rename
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
        Nickname (empty to use the monitor's own name)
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
          Save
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
  const enabledCount = all.filter((x) => x.enabled).length;
  const res = resolutions(m.modes);
  const rates = refreshRates(m.modes, m.resolution);
  const off = locked || m.ambiguous;
  const resKey = (s?: { width: number; height: number }) => (s ? `${s.width}x${s.height}` : "");
  return (
    <Card className="flex flex-col gap-4 p-4" aria-label={`Settings for monitor ${m.index}`}>
      <div>
        <p className="font-semibold">
          {m.index} · {m.name}
        </p>
        <p className="text-xs text-text-muted">{m.enabled ? (m.primary ? "Primary monitor" : "Enabled") : "Disabled — not part of the desktop"}</p>
        {m.status && <p className={`mt-1 text-xs ${m.status === "exact" ? "text-text-muted" : "text-warning"}`}>{STATUS_TEXT[m.status] ?? m.status}</p>}
      </div>
      {onRename && <NicknameForm m={m} onRename={onRename} />}
      {m.ambiguous && (
        <p className="flex gap-2 text-xs text-warning">
          <Warning16Regular className="mt-0.5 shrink-0" aria-hidden />
          Another connected monitor reports the same identity, so ScreenOps cannot tell them apart and will not change this one.
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          onClick={() => onChange(setEnabled(all, m.id, !m.enabled))}
          disabled={off || (m.enabled && (m.primary || enabledCount <= 1)) || (!m.enabled && !m.resolution)}
          title={m.enabled && m.primary ? "Make another monitor primary first" : m.enabled && enabledCount <= 1 ? "At least one monitor must stay enabled" : undefined}
        >
          {m.enabled ? "Disable" : "Enable"}
        </Button>
        <Button onClick={() => onChange(setPrimary(all, m.id))} disabled={off || !m.enabled || m.primary}>
          Make primary
        </Button>
      </div>
      {m.enabled && (
        <>
          <Field label="Resolution" htmlFor="res">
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
                {!res.some((r) => sameSize(r, m.resolution)) && <option value="">Current ({resKey(m.resolution) || "unknown"})</option>}
                {res.map((r) => (
                  <option key={resKey(r)} value={resKey(r)}>
                    {r.width} × {r.height}
                  </option>
                ))}
              </select>
            ) : (
              <p className="text-sm text-text-muted">Windows did not report a mode list for this monitor; the resolution cannot be changed here.</p>
            )}
          </Field>
          {rates.length > 0 && (
            <Field label="Refresh rate" htmlFor="hz">
              <select
                id="hz"
                className={fieldClass}
                disabled={off}
                value={String(rates.find((r) => m.refreshHz !== undefined && Math.abs(r - m.refreshHz) < 0.5) ?? "")}
                onChange={(e) => onChange(setRefresh(all, m.id, Number(e.target.value)))}
              >
                {!rates.some((r) => m.refreshHz !== undefined && Math.abs(r - m.refreshHz) < 0.5) && <option value="">Current</option>}
                {rates.map((r) => (
                  <option key={r} value={r}>
                    {r} Hz
                  </option>
                ))}
              </select>
            </Field>
          )}
          <Field label="Orientation" htmlFor="orientation">
            <select id="orientation" className={fieldClass} disabled={off} value={m.orientation} onChange={(e) => onChange(setOrientation(all, m.id, Number(e.target.value)))}>
              {ORIENTATIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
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
          {m.primary && <p className="text-xs text-text-muted">The primary monitor is always at 0, 0; move the others around it.</p>}
        </>
      )}
    </Card>
  );
}
