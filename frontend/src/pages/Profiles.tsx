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
  const initial = dialog.mode === "rename" ? dialog.profile.name : dialog.mode === "duplicate" ? `${dialog.profile.name} copy` : "";
  const [name, setName] = useState(initial);
  const [description, setDescription] = useState("");
  const [unlisted, setUnlisted] = useState("preserve");
  const title = dialog.mode === "create" ? "Save current layout as a profile" : dialog.mode === "rename" ? "Rename profile" : "Duplicate profile";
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
              ? "Stores every connected monitor's state: on/off, primary, resolution, refresh rate, orientation and position. Display scaling is not stored."
              : "Names are unique (case does not matter)."}
          </AlertDialogDescription>
          <Field label="Name">
            <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} autoFocus maxLength={80} placeholder="Desktop" />
          </Field>
          {dialog.mode === "create" && (
            <>
              <Field label="Description (optional)">
                <input className={inputClass} value={description} onChange={(e) => setDescription(e.target.value)} maxLength={200} />
              </Field>
              <Field label="Monitors not in this profile (for example one you connect later)">
                <select className={inputClass} value={unlisted} onChange={(e) => setUnlisted(e.target.value)}>
                  <option value="preserve">Leave them as they are</option>
                  <option value="disable">Turn them off</option>
                </select>
              </Field>
              <p className="mt-1 text-xs text-text-muted">When the profile is applied they are {unlistedSummary(unlisted)}</p>
            </>
          )}
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button type="button">Cancel</Button>
            </AlertDialogCancel>
            <Button type="submit" variant="accent" disabled={!name.trim()}>
              Save
            </Button>
          </div>
        </form>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function TemplateForm({ profile, onCancel, onSubmit }: { profile: ProfileView; onCancel: () => void; onSubmit: (name: string, description: string) => void }) {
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
          <AlertDialogTitle>Save “{profile.name}” as a template</AlertDialogTitle>
          <AlertDialogDescription>
            The template keeps which monitors are on, which one is primary and what the others show. It does not keep monitor models, resolutions or positions, so you can share the
            file. It appears under <em>New profile</em>.
          </AlertDialogDescription>
          <Field label="Template name">
            <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} autoFocus maxLength={40} />
          </Field>
          <Field label="Description (optional)">
            <input className={inputClass} value={description} onChange={(e) => setDescription(e.target.value)} maxLength={200} />
          </Field>
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button type="button">Cancel</Button>
            </AlertDialogCancel>
            <Button type="submit" variant="accent" disabled={!name.trim()}>
              Save template
            </Button>
          </div>
        </form>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function ApplyChoices({ dialog, onCancel, onApply }: { dialog: ApplyDialog; onCancel: () => void; onApply: (a: Assignments, allowPartial: boolean) => void }) {
  const [a, setA] = useState<Assignments>({});
  const ready = choicesComplete(dialog.choices, a);
  return (
    <AlertDialog open onOpenChange={(o) => !o && onCancel()}>
      <AlertDialogContent className="w-[min(560px,calc(100vw-32px))]">
        <AlertDialogTitle>Apply “{dialog.profile.name}”?</AlertDialogTitle>
        <AlertDialogDescription>ScreenOps never guesses which monitor is which. Check the points below.</AlertDialogDescription>
        <LayoutPreview className="mt-4" displays={dialog.profile.displays ?? []} />

        {dialog.missing.length > 0 && (
          <div className="mt-4 rounded-md border border-warning/40 p-3 text-sm">
            <p className="flex items-center gap-2 font-semibold">
              <Warning16Regular className="text-warning" aria-hidden />
              Not connected
            </p>
            <p className="mt-1 text-text-muted">
              {dialog.missing.join(", ")} {dialog.missing.length === 1 ? "is" : "are"} not connected, or {dialog.missing.length === 1 ? "is" : "are"} showing another device. If you
              apply anyway, the other monitors are set as the profile says and {dialog.missing.length === 1 ? "this one is" : "these are"} not touched.
            </p>
          </div>
        )}

        {dialog.choices.map((d) => (
          <fieldset key={d.monitorId} className="mt-4 text-sm">
            <legend className="font-semibold">
              {d.label}: {d.status === "probable" ? "is this the same monitor?" : "which one is it?"}
            </legend>
            <p className="mt-0.5 text-xs text-text-muted">{d.reason}</p>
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
            <Button>Cancel</Button>
          </AlertDialogCancel>
          <Button variant="accent" disabled={!ready} onClick={() => onApply(a, dialog.missing.length > 0)}>
            {dialog.missing.length > 0 ? `Apply without ${dialog.missing.length === 1 ? "it" : "them"}` : "Apply"}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export function Profiles({ onEdit, onOpenDisplays, saved }: { onEdit: (id: string) => void; onOpenDisplays: () => void; saved?: string }) {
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
    if (saved) change.notify({ kind: "success", text: `Profile "${saved}" saved.` });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per save
  }, [saved]);

  const change = useDisplayChange(load);
  const cs = change.state;
  const busy = cs.status !== "idle" || !!change.interrupted;
  const ok = (text: string) => change.notify({ kind: "success", text });
  const fail = (err: unknown) => change.notify(errorNotice(err));

  const startApply = (p: ProfileView, a: Assignments, allowPartial: boolean) => {
    setApplyDialog(undefined);
    change.run(() => ProfileService.ApplyProfile(p.id, a, allowPartial), `Applying ${p.name}…`);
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
        ? ProfileService.CreateFromCurrent(name, description, unlisted).then(() => `Saved profile “${name}”.`)
        : d.mode === "rename"
          ? ProfileService.RenameProfile(d.profile.id, name).then(() => `Renamed to “${name}”.`)
          : ProfileService.DuplicateProfile(d.profile.id, name).then(() => `Copied to “${name}”.`);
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
      .then((t) => {
        setTemplateTarget(undefined);
        ok(`Template “${t.name}” saved to ${t.path}. It appears under New profile.`);
      })
      .catch(fail);
  };

  const exportProfiles = (ids: string[]) => {
    ProfileService.ExportProfiles(ids)
      .then((path) => path && ok(`Exported to ${path}`))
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
        ok(
          `Import done: ${
            Object.entries(counts)
              .map(([k, n]) => `${n} ${k}`)
              .join(", ") || "nothing to import"
          }.`,
        );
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
          if (warning) change.notify({ kind: "info", text: `Saved profile “${p.name}”. ${warning}${apply ? " Not applied yet: apply it from its card." : ""}` });
          else if (apply) onApply(p);
          else ok(`Saved profile “${p.name}”.`);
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
          <h1 className="font-display text-[28px] leading-9 font-semibold">Profiles</h1>
          <p className="text-text-muted" aria-live="polite">
            {cs.status === "applying" ? cs.label : loading && !data ? "Reading profiles…" : `${profiles.length} profile${profiles.length === 1 ? "" : "s"}`}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button onClick={load} disabled={loading} aria-label="Refresh profiles">
            <ArrowClockwise20Regular aria-hidden className={loading ? "animate-spin" : undefined} />
            Refresh
          </Button>
          <Button onClick={pickImport} disabled={busy}>
            <ArrowUpload20Regular aria-hidden />
            Import…
          </Button>
          <Button onClick={() => exportProfiles([])} disabled={busy || profiles.length === 0}>
            <ArrowDownload20Regular aria-hidden />
            Export all…
          </Button>
          <Button variant="accent" onClick={() => setWizard(true)} disabled={busy}>
            <Add20Regular aria-hidden />
            New profile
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
          A display change was never confirmed. Resolve it on the Dashboard before applying a profile.
        </Card>
      )}
      {change.notice && <Notice notice={change.notice} onDismiss={change.dismissNotice} />}
      {loadError && (
        <Card role="alert" className="border-danger/40 p-4 text-sm">
          <p className="font-semibold">Could not read the profiles</p>
          <p className="mt-1 font-mono text-xs text-text-muted">{loadError}</p>
        </Card>
      )}
      {(data?.unreadable ?? []).map((u) => (
        <Card key={u} role="alert" className="flex items-start gap-2 border-warning/40 px-4 py-2 text-sm">
          <Warning16Regular className="mt-0.5 text-warning" aria-hidden />
          <span>
            Skipped an unreadable profile file (its <code>.bak</code> backup is untouched): <span className="font-mono text-xs">{u}</span>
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
          <p className="font-semibold">No profiles yet</p>
          <p className="mt-1 text-sm text-text-muted">Start from a template (Desktop, Work, Console…) or from your current layout.</p>
          <Button className="mt-4" variant="accent" onClick={() => setWizard(true)} disabled={busy}>
            <Add20Regular aria-hidden />
            New profile
          </Button>
        </Card>
      ) : (
        <section aria-label="Profiles" className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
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
          <AlertDialogTitle>Delete “{deleteTarget?.name}”?</AlertDialogTitle>
          <AlertDialogDescription>The profile file and its backup are removed. Export it first if you may want it back.</AlertDialogDescription>
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button autoFocus>Cancel</Button>
            </AlertDialogCancel>
            <Button
              variant="danger"
              onClick={() => {
                const p = deleteTarget;
                setDeleteTarget(undefined);
                if (p)
                  ProfileService.DeleteProfile(p.id)
                    .then(() => {
                      ok(`Deleted “${p.name}”.`);
                      load();
                    })
                    .catch(fail);
              }}
            >
              Delete
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={!!importPreview} onOpenChange={(o) => !o && setImportPreview(undefined)}>
        <AlertDialogContent className="w-[min(520px,calc(100vw-32px))]">
          <AlertDialogTitle>Some profiles already exist</AlertDialogTitle>
          <AlertDialogDescription>{importPreview?.conflicts?.join("; ")}. Choose what to do with them; the other profiles in the file are added.</AlertDialogDescription>
          <div className="mt-6 flex flex-wrap justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button>Cancel</Button>
            </AlertDialogCancel>
            <Button onClick={() => importPreview && runImport(importPreview.path, "skip")}>Keep mine</Button>
            <Button onClick={() => importPreview && runImport(importPreview.path, "replace")}>Replace mine</Button>
            <Button variant="accent" onClick={() => importPreview && runImport(importPreview.path, "rename")}>
              Import as copies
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
