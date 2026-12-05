import { useEffect, useMemo, useState } from "react";
import {
  ArrowLeft20Regular,
  ArrowRight20Regular,
  Briefcase20Regular,
  Desktop20Regular,
  DesktopMac20Regular,
  Edit20Regular,
  Games20Regular,
  LayoutColumnThree20Regular,
  NumberSymbolSquare20Regular,
  ScreenSearch20Regular,
  Warning16Regular,
} from "@fluentui/react-icons";
import type { FluentIcon } from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { fieldClass, MonitorDetails } from "@/components/MonitorDetails";
import { LayoutEditor } from "@/components/LayoutEditor";
import { ProfileInput } from "@/components/ProfileInput";
import { HotkeyInput } from "@/components/HotkeyInput";
import { ProfileSummary } from "@/components/ProfileSummary";
import { ErrorDetails } from "@/components/ErrorDetails";
import { describeError, errorText, type ErrorDetail } from "@/lib/errors";
import { fromSnapshot, moveTo, problems, toEdits, type EditMonitor } from "@/lib/editor";
import { useSnapshot } from "@/hooks/useSnapshot";
import { useNicknames } from "@/hooks/useNicknames";
import { rich, t as tr, useT, type Key } from "@/i18n";
import {
  assignmentProblems,
  buildLayout,
  defaultAssignment,
  defaultDevices,
  deviceSlots,
  hexInput,
  slotSummary,
  templateBlock,
  unassigned,
  uniqueName,
  unlistedSummary,
  wizardMonitors,
  type Assignment,
  type Devices,
  type WizardMonitor,
} from "@/lib/wizard";
import { DisplayService, ProfileService, SettingsService, TemplateService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { InputOption, ProfileView, SavedLayout, TemplateCatalogView, TemplateView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

const ICONS: Record<string, FluentIcon> = {
  desktop: Desktop20Regular,
  work: Briefcase20Regular,
  console: Games20Regular,
  hybrid: LayoutColumnThree20Regular,
};

type Step = "source" | "monitors" | "devices" | "layout";
const STEPS: { id: Step; label: Key }[] = [
  { id: "source", label: "wizard.step.source" },
  { id: "monitors", label: "wizard.step.monitors" },
  { id: "devices", label: "wizard.step.devices" },
  { id: "layout", label: "wizard.step.layout" },
];

function Stepper({ step, skipDevices }: { step: Step; skipDevices: boolean }) {
  useT();
  const steps = STEPS.filter((s) => !(skipDevices && s.id === "devices"));
  const at = steps.findIndex((s) => s.id === step);
  return (
    <ol className="flex flex-wrap gap-x-4 gap-y-1 text-sm" aria-label={tr("wizard.steps")}>
      {steps.map((s, i) => (
        <li key={s.id} aria-current={i === at ? "step" : undefined} className={i === at ? "font-semibold text-text" : i < at ? "text-text-muted" : "text-text-subtle"}>
          <span
            className={`mr-1.5 inline-flex size-5 items-center justify-center rounded-full border text-[11px] ${i === at ? "border-accent text-accent" : "border-border-strong"}`}
          >
            {i + 1}
          </span>
          {tr(s.label)}
        </li>
      ))}
    </ol>
  );
}

function TemplateCard({ t, block, onPick }: { t: TemplateView; block?: string; onPick: () => void }) {
  useT();
  const Icon = ICONS[t.icon ?? ""] ?? DesktopMac20Regular;
  const slots = t.slots ?? [];
  return (
    <button
      type="button"
      onClick={onPick}
      disabled={!!block}
      aria-describedby={`tpl-${t.id}`}
      className="flex flex-col gap-2 rounded-md border border-border bg-surface p-4 text-left hover:bg-surface-hover disabled:opacity-60 disabled:hover:bg-surface"
    >
      <span className="flex items-center gap-2">
        <Icon className="text-accent" aria-hidden />
        <span className="font-semibold">{t.name}</span>
        <span className="ml-auto text-xs text-text-muted">
          {tr("switcher.monitors", { count: slots.length })}
          {t.source === "user" ? ` · ${tr("wizard.yours")}` : ""}
        </span>
      </span>
      {t.description && <span className="text-sm text-text-muted">{t.description}</span>}
      <ul id={`tpl-${t.id}`} className="text-xs text-text-subtle">
        {slots.map((s) => (
          <li key={s.role}>
            {s.label}: {slotSummary(s)}
          </li>
        ))}
      </ul>
      {block && <span className="text-xs text-warning">{block}</span>}
    </button>
  );
}

function SourceStep({
  catalog,
  monitors,
  onTemplate,
  onCurrent,
  onEditor,
}: {
  catalog: TemplateCatalogView;
  monitors: WizardMonitor[];
  onTemplate: (t: TemplateView) => void;
  onCurrent: () => void;
  onEditor: () => void;
}) {
  useT();
  const n = monitors.length;
  const templates = catalog.templates ?? [];
  const fit = templates.filter((t) => (t.slots?.length ?? 0) === n);
  const other = templates.filter((t) => (t.slots?.length ?? 0) !== n);
  const grid = (list: TemplateView[]) => (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
      {list.map((t) => (
        <TemplateCard key={t.id} t={t} block={templateBlock(t, monitors)} onPick={() => onTemplate(t)} />
      ))}
    </div>
  );
  return (
    <div className="flex flex-col gap-5">
      <section className="flex flex-col gap-2" aria-labelledby="tpl-fit">
        <h2 id="tpl-fit" className="font-semibold">
          {tr("wizard.templatesFor", { count: n })}
        </h2>
        {fit.length > 0 ? grid(fit) : <p className="text-sm text-text-muted">{tr("wizard.noTemplate", { count: n })}</p>}
      </section>

      <section className="flex flex-col gap-2" aria-labelledby="tpl-other-sources">
        <h2 id="tpl-other-sources" className="font-semibold">
          {tr("wizard.orStartFrom")}
        </h2>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <button type="button" onClick={onCurrent} className="flex items-start gap-3 rounded-md border border-border bg-surface p-4 text-left hover:bg-surface-hover">
            <ScreenSearch20Regular className="mt-0.5 text-accent" aria-hidden />
            <span>
              <span className="block font-semibold">{tr("wizard.current")}</span>
              <span className="text-sm text-text-muted">{tr("wizard.currentHelp")}</span>
            </span>
          </button>
          <button type="button" onClick={onEditor} className="flex items-start gap-3 rounded-md border border-border bg-surface p-4 text-left hover:bg-surface-hover">
            <Edit20Regular className="mt-0.5 text-accent" aria-hidden />
            <span>
              <span className="block font-semibold">{tr("wizard.editor")}</span>
              <span className="text-sm text-text-muted">{tr("wizard.editorHelp")}</span>
            </span>
          </button>
        </div>
      </section>

      {other.length > 0 && (
        <section className="flex flex-col gap-2" aria-labelledby="tpl-other">
          <h2 id="tpl-other" className="font-semibold">
            {tr("wizard.otherTemplates")}
          </h2>
          {grid(other)}
        </section>
      )}

      <p className="text-xs text-text-subtle">
        {rich("wizard.ownTemplates", { folder: <span className="font-mono">{catalog.folder}</span> })}
      </p>
      {(catalog.problems ?? []).map((p) => (
        <p key={p.path} role="alert" className="flex items-start gap-2 text-xs text-warning">
          <Warning16Regular className="mt-0.5 shrink-0" aria-hidden />
          <span>
            {rich("wizard.notUsed", { path: <span className="font-mono">{p.path}</span>, reason: p.reason })}
          </span>
        </p>
      ))}
    </div>
  );
}

function MonitorsStep({
  t,
  monitors,
  assignment,
  onChange,
  nicknames,
}: {
  t: TemplateView;
  monitors: WizardMonitor[];
  assignment: Assignment;
  onChange: (a: Assignment) => void;
  nicknames: Record<string, string>;
}) {
  useT();
  const [identifyError, setIdentifyError] = useState<string>();
  const slots = t.slots ?? [];
  const rest = unassigned(assignment, monitors);
  const label = (m: WizardMonitor) => `${m.number} · ${m.name}${m.active ? "" : ` (${tr("wizard.offNow")})`}${m.ambiguous ? ` — ${tr("wizard.cannotTell")}` : ""}`;
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="max-w-2xl text-sm text-text-muted">
          {rich("wizard.monitorsHelp", { name: t.name, identify: <em>{tr("welcome.identify")}</em> })}
        </p>
        <Button
          onClick={() =>
            DisplayService.Identify(nicknames)
              .then(() => setIdentifyError(undefined))
              .catch((err: unknown) => setIdentifyError(errorText(describeError(err))))
          }
        >
          <NumberSymbolSquare20Regular aria-hidden />
          {tr("welcome.identify")}
        </Button>
      </div>
      {identifyError && (
        <p role="alert" className="text-sm text-danger">
          {identifyError}
        </p>
      )}
      <ul className="flex flex-col gap-3">
        {slots.map((s) => (
          <li key={s.role}>
            <Card className="grid grid-cols-1 items-center gap-3 p-4 md:grid-cols-[1fr_20rem]">
              <div>
                <p className="font-semibold">{s.label}</p>
                <p className="text-sm text-text-muted">{slotSummary(s)}</p>
              </div>
              <label className="flex flex-col gap-1 text-xs text-text-muted">
                {tr("wizard.monitor")}
                <select
                  className={fieldClass}
                  value={assignment[s.role] ?? ""}
                  onChange={(e) => onChange({ ...assignment, [s.role]: e.target.value })}
                  aria-label={tr("wizard.monitorFor", { role: s.label })}
                >
                  <option value="">{tr("wizard.choose")}</option>
                  {monitors.map((m) => (
                    <option key={m.id} value={m.id} disabled={m.ambiguous}>
                      {label(m)}
                    </option>
                  ))}
                </select>
              </label>
            </Card>
          </li>
        ))}
      </ul>
      {rest.length > 0 && (
        <Card className="p-4 text-sm">
          <p className="font-semibold">{tr("wizard.otherMonitors", { monitors: rest.map((m) => `${m.number} · ${m.name}`).join(", ") })}</p>
          <p className="text-text-muted">{tr("profiles.form.unlistedHint", { what: unlistedSummary(t.unlistedPolicy) })}</p>
        </Card>
      )}
    </div>
  );
}

function DevicesStep({
  t,
  monitors,
  assignment,
  inputs,
  inputsOn,
  devices,
  onChange,
}: {
  t: TemplateView;
  monitors: WizardMonitor[];
  assignment: Assignment;
  inputs: Record<string, InputOption[]>;
  inputsOn: boolean;
  devices: Devices;
  onChange: (d: Devices) => void;
}) {
  useT();
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-2xl text-sm text-text-muted">{tr("wizard.devicesHelp")}</p>
      <ul className="flex flex-col gap-3">
        {deviceSlots(t.slots ?? []).map((s) => {
          const m = monitors.find((x) => x.id === assignment[s.role]);
          const opts = inputs[assignment[s.role] ?? ""] ?? [];
          const value = devices[s.role];
          return (
            <li key={s.role}>
              <Card className="grid grid-cols-1 items-center gap-3 p-4 md:grid-cols-[1fr_20rem]">
                <div>
                  <p className="font-semibold">
                    {tr("wizard.shows", { monitor: m ? `${m.number} · ${m.name}` : s.label, device: s.device.toLowerCase() })}
                  </p>
                  <p className="text-sm text-text-muted">
                    {opts.length > 0
                      ? tr("wizard.chooseInput")
                      : !inputsOn
                        ? tr("wizard.inputsOff")
                        : tr("wizard.noNamedInputs")}
                  </p>
                </div>
                <label className="flex flex-col gap-1 text-xs text-text-muted">
                  {tr("wizard.switching")}
                  <select
                    className={fieldClass}
                    value={value === null || value === undefined ? "" : String(value)}
                    onChange={(e) => onChange({ ...devices, [s.role]: e.target.value === "" ? null : Number(e.target.value) })}
                    aria-label={tr("wizard.inputFor", { role: s.label })}
                  >
                    <option value="">{tr("wizard.manual")}</option>
                    {opts.map((o) => (
                      <option key={o.value} value={o.value}>
                        {tr("wizard.auto", { input: `${o.name} (${hexInput(o.value)})` })}
                      </option>
                    ))}
                  </select>
                </label>
              </Card>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** What the wizard saves: the layout plus name, description and hotkey. */
interface Draft {
  monitors: EditMonitor[];
  notes: string[];
  name: string;
  description: string;
  hotkey: string;
}

function LayoutStep({
  t,
  monitors,
  assignment,
  draft,
  locked,
  onChange,
}: {
  t: TemplateView;
  monitors: WizardMonitor[];
  assignment: Assignment;
  draft: Draft;
  locked: boolean;
  onChange: (d: Draft) => void;
}) {
  useT();
  const [selectedId, setSelectedId] = useState(() => draft.monitors.find((m) => m.primary)?.id ?? draft.monitors[0]?.id);
  const [note, setNote] = useState<string>();
  const ms = draft.monitors;
  const setMs = (fn: EditMonitor[] | ((ms: EditMonitor[]) => EditMonitor[])) => onChange({ ...draft, monitors: typeof fn === "function" ? fn(ms) : fn });
  const selected = ms.find((m) => m.id === selectedId);
  const others = unassigned(assignment, monitors);
  const slots = t.slots ?? [];
  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-text-muted">
        {tr("wizard.layoutHelp")}
      </p>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[1fr_18rem]">
        <LayoutEditor
          monitors={ms}
          selectedId={selectedId}
          onSelect={setSelectedId}
          disabled={locked}
          onMove={(id, x, y) => {
            setMs((cur) => moveTo(cur, id, x, y));
            setNote(undefined);
          }}
        />
        {selected && (
          <div className="flex flex-col gap-4">
            <MonitorDetails m={selected} all={ms} locked={locked} onChange={setMs} onNote={setNote} />
            {((selected.inputOptions ?? []).length > 0 || selected.inputSource !== undefined) && <ProfileInput m={selected} all={ms} locked={locked} onChange={setMs} />}
          </div>
        )}
      </div>
      {(note || draft.notes.length > 0) && (
        <div role="status" className="flex flex-col gap-1 text-sm text-text-muted">
          {note && <p>{note}</p>}
          {draft.notes.map((n) => (
            <p key={n}>{n}</p>
          ))}
        </div>
      )}

      <ProfileSummary
        rows={slots.flatMap((s) => {
          const m = ms.find((x) => x.id === assignment[s.role]);
          return m ? [{ key: s.role, title: s.label, m, device: s.thisPC ? undefined : s.device }] : [];
        })}
        unlistedPolicy={t.unlistedPolicy}
        others={others.map((m) => m.name)}
      />

      <Card className="grid grid-cols-1 gap-3 p-4 text-sm sm:grid-cols-[10rem_1fr] sm:items-center">
        <label htmlFor="np-name" className="font-semibold">
          {tr("common.name")}
        </label>
        <input id="np-name" className={fieldClass} value={draft.name} maxLength={80} disabled={locked} onChange={(e) => onChange({ ...draft, name: e.target.value })} />
        <label htmlFor="np-desc" className="font-semibold">
          {tr("wizard.description")} <span className="font-normal text-text-subtle">{tr("wizard.optional")}</span>
        </label>
        <input
          id="np-desc"
          className={fieldClass}
          value={draft.description}
          maxLength={200}
          disabled={locked}
          onChange={(e) => onChange({ ...draft, description: e.target.value })}
        />
        <span className="font-semibold">
          {tr("wizard.hotkey")} <span className="font-normal text-text-subtle">{tr("wizard.optional")}</span>
        </span>
        <div className="flex flex-wrap items-center gap-3">
          <HotkeyInput label={tr("wizard.hotkeyLabel")} value={draft.hotkey} disabled={locked} onChange={(hk) => onChange({ ...draft, hotkey: hk })} />
          <span className="text-xs text-text-subtle">{tr("wizard.hotkeyHelp")}</span>
        </div>
      </Card>
    </div>
  );
}

/**
 * New-profile wizard: choose the start, which monitor is
 * which, what each monitor shows, then check the layout and save. Saving
 * never touches Windows; "Save and apply" hands the new profile to the
 * Profiles screen, which applies it the usual safe way.
 */
export function NewProfile({
  taken,
  onClose,
  onSaved,
  onCurrentLayout,
  onEditor,
}: {
  /** Names of the existing profiles, for a default name that is free. */
  taken: string[];
  onClose: () => void;
  onSaved: (p: ProfileView, apply: boolean, warning?: string) => void;
  onCurrentLayout: () => void;
  onEditor: () => void;
}) {
  useT();
  const { state: snap } = useSnapshot();
  const nick = useNicknames();
  const monitors = useMemo(() => wizardMonitors(snap.snapshot?.monitors ?? [], nick.names), [snap.snapshot, nick.names]);
  const [catalog, setCatalog] = useState<TemplateCatalogView>();
  const [inputs, setInputs] = useState<Record<string, InputOption[]>>({});
  const [loadError, setLoadError] = useState<string>();
  const [step, setStep] = useState<Step>("source");
  const [template, setTemplate] = useState<TemplateView>();
  const [assignment, setAssignment] = useState<Assignment>({});
  const [devices, setDevices] = useState<Devices>({});
  const [draft, setDraft] = useState<Draft>();
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<ErrorDetail>();

  const count = monitors.length;
  const ready = !!snap.snapshot;
  useEffect(() => {
    if (!ready) return;
    TemplateService.Catalog(count)
      .then((c) => {
        setCatalog(c);
        setLoadError(undefined);
      })
      .catch((err: unknown) => setLoadError(errorText(describeError(err))));
    TemplateService.NamedInputs()
      .then((m) => setInputs(Object.fromEntries(Object.entries(m ?? {}).map(([k, v]) => [k, v ?? []]))))
      .catch((err: unknown) => setLoadError(errorText(describeError(err))));
  }, [ready, count]);

  const slots = template?.slots ?? [];
  const needsDevices = deviceSlots(slots).length > 0;
  const issues = template ? assignmentProblems(slots, assignment, monitors) : [];
  const inputsOn = Object.keys(inputs).length > 0;

  const pick = (t: TemplateView) => {
    setTemplate(t);
    setAssignment(defaultAssignment(t.slots ?? [], monitors));
    setStep("monitors");
  };
  const enterLayout = (d: Devices) => {
    if (!template) return;
    setStep("layout");
    setDraft(undefined);
    setSaveError(undefined);
    const all = fromSnapshot(snap.snapshot?.monitors ?? [], nick.names).map((m) => ({ ...m, inputOptions: inputs[m.id] ?? [] }));
    const build = (saved: SavedLayout[], extra: string[]) => {
      const b = buildLayout(all, slots, assignment, d, saved);
      setDraft(
        (cur) => cur ?? { monitors: b.monitors, notes: [...extra, ...b.notes], name: uniqueName(template.name, taken), description: template.description ?? "", hotkey: "" },
      );
    };
    ProfileService.SavedLayouts()
      .then((saved) => build(saved ?? [], []))
      .catch((err: unknown) => build([], [tr("wizard.savedLayoutsError", { error: errorText(describeError(err)) })]));
  };
  const next = () => {
    if (step === "monitors") {
      const d = defaultDevices(slots, assignment, inputs);
      setDevices(d);
      if (needsDevices) setStep("devices");
      else enterLayout(d);
    } else if (step === "devices") enterLayout(devices);
  };
  const layoutIssues = draft ? [...problems(draft.monitors), ...(draft.name.trim() ? [] : [tr("wizard.needName")])] : [];
  const save = async (apply: boolean) => {
    if (!template || !draft) return;
    setSaving(true);
    setSaveError(undefined);
    let p: ProfileView;
    try {
      p = await ProfileService.CreateFromTemplate(draft.name.trim(), draft.description.trim(), template.unlistedPolicy, toEdits(draft.monitors));
    } catch (err: unknown) {
      setSaving(false);
      setSaveError(describeError(err));
      return;
    }
    // The profile is saved; a hotkey problem is reported, not hidden.
    let warning: string | undefined;
    if (draft.hotkey) {
      try {
        const v = await SettingsService.SetProfileHotkey(p.id, draft.hotkey);
        const why = v.hotkeyErrors?.[draft.hotkey];
        if (why) warning = tr("wizard.hotkeyRefused", { hotkey: draft.hotkey, why });
      } catch (err: unknown) {
        warning = tr("wizard.hotkeyFailed", { error: errorText(describeError(err)) });
      }
    }
    onSaved(p, apply, warning);
  };
  const back = () => setStep(step === "layout" ? (needsDevices ? "devices" : "monitors") : step === "devices" ? "monitors" : "source");

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-5 p-6">
      <header className="flex flex-col gap-3">
        <Button variant="subtle" size="sm" onClick={onClose} className="-ml-2 self-start">
          <ArrowLeft20Regular aria-hidden />
          {tr("nav.profiles")}
        </Button>
        <h1 className="font-display text-[28px] leading-9 font-semibold">{template ? tr("wizard.title", { name: template.name }) : tr("welcome.newProfile")}</h1>
        <Stepper step={step} skipDevices={!!template && !needsDevices} />
      </header>

      {(loadError || snap.status === "error") && (
        <Card role="alert" className="border-danger/40 p-4 text-sm">
          {loadError ?? (snap.status === "error" ? tr("wizard.readMonitorsError", { error: snap.error ?? "" }) : "")}
        </Card>
      )}
      {!catalog && !loadError && <div className="h-48 animate-pulse rounded-md border border-border bg-surface" aria-hidden />}

      {catalog && step === "source" && <SourceStep catalog={catalog} monitors={monitors} onTemplate={pick} onCurrent={onCurrentLayout} onEditor={onEditor} />}
      {template && step === "monitors" && <MonitorsStep t={template} monitors={monitors} assignment={assignment} onChange={setAssignment} nicknames={nick.names} />}
      {template && step === "devices" && (
        <DevicesStep t={template} monitors={monitors} assignment={assignment} inputs={inputs} inputsOn={inputsOn} devices={devices} onChange={setDevices} />
      )}
      {template && step === "layout" && !draft && <div className="h-64 animate-pulse rounded-md border border-border bg-surface" aria-hidden />}
      {template && step === "layout" && draft && <LayoutStep t={template} monitors={monitors} assignment={assignment} draft={draft} locked={saving} onChange={setDraft} />}

      {step !== "source" && (
        <footer className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
          <div className="text-xs text-warning" aria-live="polite">
            {step === "monitors" && issues.map((i) => <p key={i}>{i}</p>)}
            {step === "layout" && layoutIssues.map((i) => <p key={i}>{i}</p>)}
            {step === "layout" && saveError && (
              <div role="alert" className="text-danger">
                <p>{tr("wizard.saveError", { error: saveError.what })}</p>
                <ErrorDetails detail={saveError} />
              </div>
            )}
          </div>
          <div className="flex gap-2">
            <Button onClick={back} disabled={saving}>
              <ArrowLeft20Regular aria-hidden />
              {tr("common.back")}
            </Button>
            {step !== "layout" && (
              <Button variant="accent" onClick={next} disabled={step === "monitors" && issues.length > 0}>
                {tr("common.next")}
                <ArrowRight20Regular aria-hidden />
              </Button>
            )}
            {step === "layout" && (
              <>
                <Button onClick={() => void save(false)} disabled={!draft || saving || layoutIssues.length > 0}>
                  {tr("common.save")}
                </Button>
                <Button variant="accent" onClick={() => void save(true)} disabled={!draft || saving || layoutIssues.length > 0}>
                  {saving ? tr("wizard.saving") : tr("wizard.saveApply")}
                </Button>
              </>
            )}
          </div>
        </footer>
      )}
    </div>
  );
}
