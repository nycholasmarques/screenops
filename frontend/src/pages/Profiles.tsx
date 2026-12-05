import { useCallback, useEffect, useState } from "react";
import { Add20Regular, ArrowClockwise20Regular, ArrowDownload20Regular, ArrowUpload20Regular, Warning16Regular } from "@fluentui/react-icons";
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogTitle } from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmCountdown } from "@/components/ConfirmCountdown";
import { LayoutPreview } from "@/components/LayoutPreview";
import { Notice } from "@/components/Notice";
import { ProfileCard } from "@/components/ProfileCard";
import { NewProfile } from "@/pages/NewProfile";
import { useTopologyChanged } from "@/hooks/useTopologyChanged";
import { useDisplayChange, errorNotice } from "@/hooks/useDisplayChange";
import { applyPlan, choicesComplete, takenElsewhere, type Assignments } from "@/lib/profiles";
import { unlistedSummary } from "@/lib/wizard";
import { describeReason } from "@/lib/describe";
import { rich, t, useT } from "@/i18n";
import { ProfileService, SettingsService, TemplateService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { DisplayView, ImportPreview, ProfileView, ProfilesView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

type NameDialog = { mode: "create" } | { mode: "rename" | "duplicate"; profile: ProfileView };
type ApplyDialog = { profile: ProfileView; missing: string[]; choices: DisplayView[] };

const inputClass = "h-8 w-full rounded-sm border border-border-strong bg-surface px-2 text-sm text-text placeholder:text-text-subtle focus:border-accent focus:outline-none";

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="mt-4 block text-sm">
      <span className="mb-1 block text-text-muted">{label}</span>
      {children}
    </label>
  );
}

function NameForm({ dialog, onCancel, onSubmit }: { dialog: NameDialog; onCancel: () => void; onSubmit: (name: string, description: string, unlisted: string) => void }) {
  useT();
  const initial = dialog.mode === "rename" ? dialog.profile.name : dialog.mode === "duplicate" ? t("profiles.copyName", { name: dialog.profile.name }) : "";
  const [name, setName] = useState(initial);
  const [description, setDescription] = useState("");
  const [unlisted, setUnlisted] = useState("preserve");
  const title = dialog.mode === "create" ? t("profiles.form.createTitle") : dialog.mode === "rename" ? t("profiles.form.renameTitle") : t("profiles.form.duplicateTitle");
  return (
    <AlertDialog open onOpenChange={(o) => !o && onCancel()}>
      <AlertDialogContent>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim()) onSubmit(name.trim(), description.trim(), unlisted);
          }}
        >
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>
            {dialog.mode === "create"
              ? t("profiles.form.createBody")
              : t("profiles.form.unique")}
          </AlertDialogDescription>
          <Field label={t("common.name")}>
            <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} autoFocus maxLength={80} placeholder={t("profiles.form.namePlaceholder")} />
          </Field>
          {dialog.mode === "create" && (
            <>
              <Field label={t("profiles.form.description")}>
                <input className={inputClass} value={description} onChange={(e) => setDescription(e.target.value)} maxLength={200} />
              </Field>
              <Field label={t("profiles.form.unlisted")}>
                <select className={inputClass} value={unlisted} onChange={(e) => setUnlisted(e.target.value)}>
                  <option value="preserve">{t("profiles.form.preserve")}</option>
                  <option value="disable">{t("profiles.form.disable")}</option>
                </select>
              </Field>
              <p className="mt-1 text-xs text-text-muted">{t("profiles.form.unlistedHint", { what: unlistedSummary(unlisted) })}</p>
            </>
          )}
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button type="button">{t("common.cancel")}</Button>
            </AlertDialogCancel>
            <Button type="submit" variant="accent" disabled={!name.trim()}>
              {t("common.save")}
            </Button>
          </div>
        </form>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function TemplateForm({ profile, onCancel, onSubmit }: { profile: ProfileView; onCancel: () => void; onSubmit: (name: string, description: string) => void }) {
  useT();
  const [name, setName] = useState(profile.name.slice(0, 40));
  const [description, setDescription] = useState((profile.description ?? "").slice(0, 200));
  return (
    <AlertDialog open onOpenChange={(o) => !o && onCancel()}>
      <AlertDialogContent>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim()) onSubmit(name.trim(), description.trim());
          }}
        >
          <AlertDialogTitle>{t("profiles.template.title", { name: profile.name })}</AlertDialogTitle>
          <AlertDialogDescription>
            {rich("profiles.template.body", { newProfile: <em>{t("welcome.newProfile")}</em> })}
          </AlertDialogDescription>
          <Field label={t("profiles.template.name")}>
            <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} autoFocus maxLength={40} />
          </Field>
          <Field label={t("profiles.form.description")}>
            <input className={inputClass} value={description} onChange={(e) => setDescription(e.target.value)} maxLength={200} />
          </Field>
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button type="button">{t("common.cancel")}</Button>
            </AlertDialogCancel>
            <Button type="submit" variant="accent" disabled={!name.trim()}>
              {t("profiles.template.save")}
            </Button>
          </div>
        </form>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function ApplyChoices({ dialog, onCancel, onApply }: { dialog: ApplyDialog; onCancel: () => void; onApply: (a: Assignments, allowPartial: boolean) => void }) {
  useT();
  const [a, setA] = useState<Assignments>({});
  const ready = choicesComplete(dialog.choices, a);
  return (
    <AlertDialog open onOpenChange={(o) => !o && onCancel()}>
      <AlertDialogContent className="w-[min(560px,calc(100vw-32px))]">
        <AlertDialogTitle>{t("profiles.apply.title", { name: dialog.profile.name })}</AlertDialogTitle>
        <AlertDialogDescription>{t("profiles.apply.body")}</AlertDialogDescription>
        <LayoutPreview className="mt-4" displays={dialog.profile.displays ?? []} />

        {dialog.missing.length > 0 && (
          <div className="mt-4 rounded-md border border-warning/40 p-3 text-sm">
            <p className="flex items-center gap-2 font-semibold">
              <Warning16Regular className="text-warning" aria-hidden />
              {t("profiles.status.missing")}
            </p>
            <p className="mt-1 text-text-muted">
              {t("profiles.apply.missing", { count: dialog.missing.length, monitors: dialog.missing.join(", ") })}
            </p>
          </div>
        )}

        {dialog.choices.map((d) => (
          <fieldset key={d.monitorId} className="mt-4 text-sm">
            <legend className="font-semibold">
              {d.label}: {d.status === "probable" ? t("profiles.apply.same") : t("profiles.apply.which")}
            </legend>
            <p className="mt-0.5 text-xs text-text-muted">{describeReason(d.why)}</p>
            <div className="mt-2 flex flex-col gap-1">
              {(d.candidates ?? []).map((c) => {
                const taken = takenElsewhere(a, d.monitorId, c.id);
                return (
                  <label key={c.id} className={`flex items-center gap-2 rounded-sm px-2 py-1.5 hover:bg-surface-hover ${taken ? "opacity-40" : ""}`}>
                    <input
                      type="radio"
                      name={`choice-${d.monitorId}`}
                      checked={a[d.monitorId] === c.id}
                      disabled={taken}
                      onChange={() => setA((prev) => ({ ...prev, [d.monitorId]: c.id }))}
                    />
                    <span>
                      {c.name}{" "}
                      <span className="text-text-muted">
                        · {c.id} · {c.state}
                      </span>
                      {c.devicePath && <span className="block truncate font-mono text-[11px] text-text-subtle">{c.devicePath}</span>}
                    </span>
                  </label>
                );
              })}
            </div>
          </fieldset>
        ))}

        <div className="mt-6 flex justify-end gap-2">
          <AlertDialogCancel asChild>
            <Button>{t("common.cancel")}</Button>
          </AlertDialogCancel>
          <Button variant="accent" disabled={!ready} onClick={() => onApply(a, dialog.missing.length > 0)}>
            {dialog.missing.length > 0 ? t("profiles.apply.without", { count: dialog.missing.length }) : t("common.apply")}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export function Profiles({ onEdit, onOpenDisplays, saved }: { onEdit: (id: string) => void; onOpenDisplays: () => void; saved?: string }) {
  useT();
  const [wizard, setWizard] = useState(false);
  const [data, setData] = useState<ProfilesView>();
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string>();
  const [nameDialog, setNameDialog] = useState<NameDialog>();
  const [applyDialog, setApplyDialog] = useState<ApplyDialog>();
  const [deleteTarget, setDeleteTarget] = useState<ProfileView>();
  const [templateTarget, setTemplateTarget] = useState<ProfileView>();
  const [importPreview, setImportPreview] = useState<ImportPreview>();

  const load = useCallback(() => {
    setLoading(true);
    ProfileService.ListProfiles()
      .then((v) => {
        setData(v);
        setLoadError(undefined);
      })
      .catch((err: unknown) => setLoadError(message(err)))
      .finally(() => setLoading(false));
  }, []);
  useEffect(load, [load]);
  useTopologyChanged(load);
  useEffect(() => {
    if (saved) change.notify({ kind: "success", text: t("profiles.saved", { name: saved }) });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per save
  }, [saved]);

  const change = useDisplayChange(load);
  const cs = change.state;
  const busy = cs.status !== "idle" || !!change.interrupted;
  const ok = (text: string) => change.notify({ kind: "success", text });
  const fail = (err: unknown) => change.notify(errorNotice(err));

  const startApply = (p: ProfileView, a: Assignments, allowPartial: boolean) => {
    setApplyDialog(undefined);
    change.run(() => ProfileService.ApplyProfile(p.id, a, allowPartial), t("profiles.applying", { name: p.name }));
  };
  const onApply = (p: ProfileView) => {
    const plan = applyPlan(p);
    if (plan.kind === "ask") setApplyDialog({ profile: p, missing: plan.missing, choices: plan.choices });
    else if (plan.kind === "ready") startApply(p, {}, false);
  };

  const submitName = (name: string, description: string, unlisted: string) => {
    const d = nameDialog;
    if (!d) return;
    const op =
      d.mode === "create"
        ? ProfileService.CreateFromCurrent(name, description, unlisted).then(() => t("profiles.saved", { name }))
        : d.mode === "rename"
          ? ProfileService.RenameProfile(d.profile.id, name).then(() => t("profiles.renamed", { name }))
          : ProfileService.DuplicateProfile(d.profile.id, name).then(() => t("profiles.copied", { name }));
    op.then((text) => {
      setNameDialog(undefined);
      ok(text);
      load();
    }).catch(fail);
  };

  const saveTemplate = (name: string, description: string) => {
    const p = templateTarget;
    if (!p) return;
    TemplateService.SaveFromProfile(p.id, name, description)
      .then((tpl) => {
        setTemplateTarget(undefined);
        ok(t("profiles.template.saved", { name: tpl.name, path: tpl.path }));
      })
      .catch(fail);
  };

  const exportProfiles = (ids: string[]) => {
    ProfileService.ExportProfiles(ids)
      .then((path) => path && ok(t("profiles.exported", { path })))
      .catch(fail);
  };

  const pickImport = () => {
    ProfileService.PickImportFile()
      .then((pv) => {
        if (!pv.path) return;
        if ((pv.conflicts ?? []).length > 0) setImportPreview(pv);
        else runImport(pv.path, "");
      })
      .catch(fail);
  };
  const runImport = (path: string, policy: string) => {
    setImportPreview(undefined);
    ProfileService.ImportFile(path, policy)
      .then((res) => {
        const r = res ?? [];
        const counts = r.reduce<Record<string, number>>((acc, x) => ({ ...acc, [x.action]: (acc[x.action] ?? 0) + 1 }), {});
        const parts = (["added", "replaced", "renamed", "skipped"] as const).filter((k) => counts[k]).map((k) => t(`profiles.import.${k}`, { count: counts[k]! }));
        ok(t("profiles.import.done", { result: parts.join(", ") || t("profiles.import.nothing") }));
        load();
      })
      .catch(fail);
  };

  const profiles = data?.profiles ?? [];

  if (wizard)
    return (
      <NewProfile
        taken={profiles.map((p) => p.name)}
        onClose={() => setWizard(false)}
        onSaved={(p, apply, warning) => {
          setWizard(false);
          load();
          // A hotkey problem must stay visible: the apply's own notices would replace it.
          if (warning) change.notify({ kind: "info", text: [t("profiles.saved", { name: p.name }), warning, apply ? t("profiles.notApplied") : ""].filter(Boolean).join(" ") });
          else if (apply) onApply(p);
          else ok(t("profiles.saved", { name: p.name }));
        }}
        onCurrentLayout={() => {
          setWizard(false);
          setNameDialog({ mode: "create" });
        }}
        onEditor={onOpenDisplays}
      />
    );

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-5 p-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-display text-[28px] leading-9 font-semibold">{t("nav.profiles")}</h1>
          <p className="text-text-muted" aria-live="polite">
            {cs.status === "applying" ? cs.label : loading && !data ? t("profiles.reading") : t("profiles.count", { count: profiles.length })}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button onClick={load} disabled={loading} aria-label={t("profiles.refreshLabel")}>
            <ArrowClockwise20Regular aria-hidden className={loading ? "animate-spin" : undefined} />
            {t("dashboard.refresh")}
          </Button>
          <Button onClick={pickImport} disabled={busy}>
            <ArrowUpload20Regular aria-hidden />
            {t("profiles.import")}
          </Button>
          <Button onClick={() => exportProfiles([])} disabled={busy || profiles.length === 0}>
            <ArrowDownload20Regular aria-hidden />
            {t("profiles.exportAll")}
          </Button>
          <Button variant="accent" onClick={() => setWizard(true)} disabled={busy}>
            <Add20Regular aria-hidden />
            {t("welcome.newProfile")}
          </Button>
        </div>
      </header>

      {change.blocked && (
        <Card role="status" className="flex items-start gap-3 border-warning/40 p-4 text-sm">
          <Warning16Regular className="mt-0.5 text-warning" aria-hidden />
          <p>{change.blocked}</p>
        </Card>
      )}
      {change.interrupted && (
        <Card role="alert" className="border-warning/40 p-4 text-sm">
          {t("profiles.interrupted")}
        </Card>
      )}
      {change.notice && <Notice notice={change.notice} onDismiss={change.dismissNotice} />}
      {loadError && (
        <Card role="alert" className="border-danger/40 p-4 text-sm">
          <p className="font-semibold">{t("profiles.readError")}</p>
          <p className="mt-1 font-mono text-xs text-text-muted">{loadError}</p>
        </Card>
      )}
      {(data?.unreadable ?? []).map((u) => (
        <Card key={u} role="alert" className="flex items-start gap-2 border-warning/40 px-4 py-2 text-sm">
          <Warning16Regular className="mt-0.5 text-warning" aria-hidden />
          <span>
            {rich("profiles.unreadable", { bak: <code>.bak</code>, file: <span className="font-mono text-xs">{u}</span> })}
          </span>
        </Card>
      ))}

      {loading && !data ? (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-56 animate-pulse rounded-md border border-border bg-surface" aria-hidden />
          ))}
        </div>
      ) : profiles.length === 0 && !loadError ? (
        <Card className="p-8 text-center">
          <p className="font-semibold">{t("profiles.empty")}</p>
          <p className="mt-1 text-sm text-text-muted">{t("profiles.emptyHelp")}</p>
          <Button className="mt-4" variant="accent" onClick={() => setWizard(true)} disabled={busy}>
            <Add20Regular aria-hidden />
            {t("welcome.newProfile")}
          </Button>
        </Card>
      ) : (
        <section aria-label={t("nav.profiles")} className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {profiles.map((p) => (
            <ProfileCard
              key={p.id}
              profile={p}
              disabled={busy || loading}
              blockedReason={change.blocked}
              onApply={() => onApply(p)}
              onRename={() => setNameDialog({ mode: "rename", profile: p })}
              onDuplicate={() => setNameDialog({ mode: "duplicate", profile: p })}
              onExport={() => exportProfiles([p.id])}
              onDelete={() => setDeleteTarget(p)}
              onEdit={() => onEdit(p.id)}
              onSaveTemplate={() => setTemplateTarget(p)}
              onToggleFavorite={() => SettingsService.SetFavorite(p.id, !p.favorite).then(load).catch(fail)}
            />
          ))}
        </section>
      )}

      {nameDialog && <NameForm key={nameDialog.mode} dialog={nameDialog} onCancel={() => setNameDialog(undefined)} onSubmit={submitName} />}
      {templateTarget && <TemplateForm profile={templateTarget} onCancel={() => setTemplateTarget(undefined)} onSubmit={saveTemplate} />}
      {applyDialog && <ApplyChoices dialog={applyDialog} onCancel={() => setApplyDialog(undefined)} onApply={(a, partial) => startApply(applyDialog.profile, a, partial)} />}

      <AlertDialog open={!!deleteTarget} onOpenChange={(o) => !o && setDeleteTarget(undefined)}>
        <AlertDialogContent>
          <AlertDialogTitle>{t("profiles.delete.title", { name: deleteTarget?.name ?? "" })}</AlertDialogTitle>
          <AlertDialogDescription>{t("profiles.delete.body")}</AlertDialogDescription>
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button autoFocus>{t("common.cancel")}</Button>
            </AlertDialogCancel>
            <Button
              variant="danger"
              onClick={() => {
                const p = deleteTarget;
                setDeleteTarget(undefined);
                if (p)
                  ProfileService.DeleteProfile(p.id)
                    .then(() => {
                      ok(t("profiles.deleted", { name: p.name }));
                      load();
                    })
                    .catch(fail);
              }}
            >
              {t("common.delete")}
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={!!importPreview} onOpenChange={(o) => !o && setImportPreview(undefined)}>
        <AlertDialogContent className="w-[min(520px,calc(100vw-32px))]">
          <AlertDialogTitle>{t("profiles.conflict.title")}</AlertDialogTitle>
          <AlertDialogDescription>{t("profiles.conflict.body", { names: importPreview?.conflicts?.join("; ") ?? "" })}</AlertDialogDescription>
          <div className="mt-6 flex flex-wrap justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button>{t("common.cancel")}</Button>
            </AlertDialogCancel>
            <Button onClick={() => importPreview && runImport(importPreview.path, "skip")}>{t("profiles.conflict.keep")}</Button>
            <Button onClick={() => importPreview && runImport(importPreview.path, "replace")}>{t("profiles.conflict.replace")}</Button>
            <Button variant="accent" onClick={() => importPreview && runImport(importPreview.path, "rename")}>
              {t("profiles.conflict.copies")}
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>

      <ConfirmCountdown
        open={cs.status === "pending" || cs.status === "finishing"}
        changes={cs.status === "pending" || cs.status === "finishing" ? cs.changes : []}
        deadline={cs.status === "pending" || cs.status === "finishing" ? cs.deadline : 0}
        total={cs.status === "pending" || cs.status === "finishing" ? cs.total : 0}
        busy={cs.status === "finishing"}
        onKeep={change.confirm}
        onRevert={change.revert}
      />
    </div>
  );
}
