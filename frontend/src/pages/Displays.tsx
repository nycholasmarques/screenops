import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowClockwise20Regular, ErrorCircle20Regular, Warning16Regular } from "@fluentui/react-icons";
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogTitle } from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmCountdown } from "@/components/ConfirmCountdown";
import { LayoutEditor } from "@/components/LayoutEditor";
import { ErrorDetails } from "@/components/ErrorDetails";
import { describeError, fromInfo, type ErrorDetail } from "@/lib/errors";
import { MonitorDetails } from "@/components/MonitorDetails";
import { MonitorInputs } from "@/components/MonitorInputs";
import { useExperimentalInputs } from "@/hooks/useExperimentalInputs";
import { Notice } from "@/components/Notice";
import { useSnapshot } from "@/hooks/useSnapshot";
import { useDisplayChange, errorNotice } from "@/hooks/useDisplayChange";
import { fromSnapshot, moveTo, problems, toChanges, toEdits, type EditMonitor } from "@/lib/editor";
import { useNicknames } from "@/hooks/useNicknames";
import { ChangeService, DisplayService, ProfileService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { Preview } from "../../bindings/github.com/nycholasmarques/screenops/services/models";


export function Displays() {
  const { state, refresh } = useSnapshot();
  const change = useDisplayChange(refresh);
  const snapshot = state.snapshot;
  const nick = useNicknames();
  const inputsOn = useExperimentalInputs();
  const original = useMemo(() => fromSnapshot(snapshot?.monitors ?? []), [snapshot]);
  const [saveAs, setSaveAs] = useState<{ name: string; busy?: boolean; error?: ErrorDetail }>();
  const [edited, setEdited] = useState<EditMonitor[]>([]);
  const [selectedId, setSelectedId] = useState<string>();
  const [note, setNote] = useState<string>();
  const [preview, setPreview] = useState<{ loading: boolean; result?: Preview; error?: ErrorDetail }>();
  const applying = useRef(false);

  const changes = useMemo(() => toChanges(original, edited), [original, edited]);
  const dirty = changes.length > 0;
  const issues = useMemo(() => (dirty ? problems(edited) : []), [dirty, edited]);
  const cs = change.state;
  const busy = cs.status !== "idle" || !!change.interrupted;
  const locked = busy || !!change.blocked;

  // A new snapshot replaces the edits. If the user had unapplied edits and
  // the change came from Windows (not from our own apply), say so.
  const dirtyRef = useRef(false);
  dirtyRef.current = dirty;
  useEffect(() => {
    if (dirtyRef.current && !applying.current) {
      change.notify({ kind: "info", text: "Windows reported a display change, so the layout was reloaded and your unapplied edits were discarded." });
    }
    applying.current = false;
    setEdited(original);
    setNote(undefined);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- reset only when the snapshot changes
  }, [original]);

  useEffect(() => {
    if (!selectedId || !edited.some((m) => m.id === selectedId)) setSelectedId(edited.find((m) => m.primary)?.id ?? edited[0]?.id);
  }, [edited, selectedId]);

  // Nicknames are only a display overlay, so renaming never resets the edits.
  const shown = useMemo(() => edited.map((m) => (nick.names[m.id] ? { ...m, name: nick.names[m.id]! } : m)), [edited, nick.names]);
  const selected = shown.find((m) => m.id === selectedId);

  const openPreview = () => {
    setPreview({ loading: true });
    ChangeService.PreviewTopology({ schemaVersion: 1, monitors: changes })
      .then((result) => setPreview({ loading: false, result }))
      .catch((err: unknown) => setPreview({ loading: false, error: describeError(err) }));
  };

  const apply = () => {
    setPreview(undefined);
    applying.current = true;
    change.run(() => ChangeService.ApplyTopology({ schemaVersion: 1, monitors: changes }), "Applying the new layout…");
  };

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-5 p-6 pb-24">
      <header className="flex items-end justify-between gap-4">
        <div>
          <h1 className="font-display text-[28px] leading-9 font-semibold">Displays</h1>
          <p className="text-text-muted" aria-live="polite">
            {cs.status === "applying" ? cs.label : "Drag the monitors, or select one and change its settings. Nothing changes in Windows until you apply."}
          </p>
        </div>
        <div className="flex gap-2">
        <Button
          onClick={() => DisplayService.Identify(nick.names).catch((err: unknown) => change.notify(errorNotice(err)))}
          disabled={!snapshot}
          title="Show each monitor's number on the monitor itself for 3 seconds"
        >
          Identify
        </Button>
        <Button onClick={() => setSaveAs({ name: "" })} disabled={!snapshot || busy || problems(edited).length > 0} title="Save this layout (applied or not) as a profile">
          Save as profile…
        </Button>
        <Button onClick={refresh} disabled={state.status === "loading" || busy} aria-label="Reload the current layout">
          <ArrowClockwise20Regular aria-hidden className={state.status === "loading" ? "animate-spin" : undefined} />
          Reload
        </Button>
        </div>
      </header>
      {nick.error && <p className="text-sm text-warning">{nick.error}</p>}

      {change.interrupted && (
        <Card role="alert" className="flex items-start gap-3 border-warning/40 p-4">
          <Warning16Regular className="mt-1 text-warning" aria-hidden />
          <p className="flex-1 text-sm">A previous display change was never confirmed. Resolve it on the Dashboard before editing the layout.</p>
        </Card>
      )}
      {change.blocked && (
        <Card role="status" className="flex items-start gap-3 border-warning/40 p-4">
          <Warning16Regular className="mt-1 text-warning" aria-hidden />
          <div className="flex-1">
            <p className="font-semibold">Display changes are disabled in this window</p>
            <p className="mt-1 text-sm text-text-muted">{change.blocked}</p>
          </div>
        </Card>
      )}
      {change.notice && <Notice notice={change.notice} onDismiss={change.dismissNotice} />}
      {state.status === "error" && (
        <Card role="alert" className="flex items-start gap-3 border-danger/40 p-4">
          <ErrorCircle20Regular className="mt-0.5 text-danger" aria-hidden />
          <div className="flex-1">
            <p className="font-semibold">Could not read the display configuration</p>
            <p className="mt-1 font-mono text-xs text-text-muted">{state.error}</p>
          </div>
          <Button onClick={refresh}>Try again</Button>
        </Card>
      )}

      {state.status === "loading" && !snapshot ? (
        <div className="h-80 animate-pulse rounded-md border border-border bg-surface" aria-hidden />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[1fr_18rem]">
          <LayoutEditor
            monitors={shown}
            selectedId={selectedId}
            onSelect={setSelectedId}
            disabled={locked}
            onMove={(id, x, y) => {
              setEdited((ms) => moveTo(ms, id, x, y));
              setNote(undefined);
            }}
          />
          {selected && (
            <MonitorDetails
              m={selected}
              all={shown}
              locked={locked}
              onChange={setEdited}
              onNote={setNote}
              onRename={
                selected.ambiguous
                  ? undefined
                  : async (nickname) => {
                      await ProfileService.RenameMonitor(selected.id, nickname);
                      nick.reload();
                    }
              }
            />
          )}
          {selected && inputsOn && !selected.ambiguous && <MonitorInputs monitorId={selected.id} />}
        </div>
      )}
      {note && (
        <p role="status" className="text-sm text-text-muted">
          {note}
        </p>
      )}

      {dirty && (
        <div role="region" aria-label="Pending changes" className="fixed right-6 bottom-4 left-[14.5rem] z-20">
          <Card className="flex flex-wrap items-center gap-3 bg-layer px-4 py-3 shadow-lg">
            <div className="min-w-60 flex-1">
              <p className="font-semibold">
                Pending changes · {changes.length} monitor{changes.length === 1 ? "" : "s"}
              </p>
              {issues.length > 0 ? (
                <ul className="mt-0.5 text-xs text-warning">
                  {issues.map((i) => (
                    <li key={i}>{i}</li>
                  ))}
                </ul>
              ) : (
                <p className="text-xs text-text-muted">Nothing has been changed in Windows yet.</p>
              )}
            </div>
            <Button onClick={() => setEdited(original)} disabled={busy}>
              Discard
            </Button>
            <Button variant="accent" onClick={openPreview} disabled={locked || issues.length > 0}>
              Apply…
            </Button>
          </Card>
        </div>
      )}

      <AlertDialog open={!!preview} onOpenChange={(open) => !open && setPreview(undefined)}>
        <AlertDialogContent>
          <AlertDialogTitle>Apply this layout?</AlertDialogTitle>
          <AlertDialogDescription>
            {preview?.loading
              ? "Checking the layout with Windows (validate only, nothing is applied)…"
              : preview?.error
                ? "The layout could not be checked."
                : preview?.result?.error
                  ? "Windows or ScreenOps rejected this layout. Nothing was changed."
                  : "Windows accepted this layout. You will have to confirm it, otherwise the current settings come back automatically."}
          </AlertDialogDescription>
          {(preview?.result?.changes?.length ?? 0) > 0 && (
            <ul className="mt-4 space-y-1 text-[13px] text-text-muted">
              {preview!.result!.changes!.map((c) => (
                <li key={c}>· {c}</li>
              ))}
            </ul>
          )}
          {(preview?.error || preview?.result?.error) && (
            <p role="alert" className="mt-4 flex gap-2 text-sm text-danger">
              <ErrorCircle20Regular className="mt-0.5 shrink-0" aria-hidden />
              <span>
                {preview?.error?.what ?? preview?.result?.error}
                <ErrorDetails detail={preview?.error ?? (preview?.result?.error ? fromInfo(preview.result.error, preview.result.detail) : undefined)} />
              </span>
            </p>
          )}
          <div className="mt-6 flex justify-end gap-2">
            <AlertDialogCancel asChild>
              <Button>Cancel</Button>
            </AlertDialogCancel>
            <Button variant="accent" onClick={apply} disabled={!preview || preview.loading || !!preview.error || !!preview.result?.error || locked}>
              Apply
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={!!saveAs} onOpenChange={(open) => !open && setSaveAs(undefined)}>
        <AlertDialogContent>
          <AlertDialogTitle>Save layout as a profile</AlertDialogTitle>
          <AlertDialogDescription>
            Saves the layout shown in the editor{dirty ? ", including the changes you have not applied" : ""}. Windows is not changed.
          </AlertDialogDescription>
          <form
            className="mt-4 flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (!saveAs?.name.trim()) return;
              setSaveAs({ ...saveAs, busy: true, error: undefined });
              ProfileService.CreateFromLayout(saveAs.name, "", "", toEdits(edited))
                .then((p) => {
                  setSaveAs(undefined);
                  change.notify({ kind: "success", text: `Profile "${p.name}" saved.` });
                })
                .catch((err: unknown) => setSaveAs((s) => s && { ...s, busy: false, error: describeError(err) }));
            }}
          >
            <label htmlFor="profile-name" className="text-xs text-text-muted">
              Name
            </label>
            <input
              id="profile-name"
              autoFocus
              maxLength={60}
              className="h-8 w-full rounded-sm border border-border-strong bg-surface px-2 text-sm text-text focus:border-accent focus:outline-none"
              value={saveAs?.name ?? ""}
              onChange={(e) => setSaveAs((s) => s && { ...s, name: e.target.value })}
            />
            {saveAs?.error && (
              <p role="alert" className="text-sm text-danger">
                {saveAs.error.what}
                <ErrorDetails detail={saveAs.error} />
              </p>
            )}
            <div className="mt-4 flex justify-end gap-2">
              <AlertDialogCancel asChild>
                <Button type="button">Cancel</Button>
              </AlertDialogCancel>
              <Button type="submit" variant="accent" disabled={!saveAs?.name.trim() || saveAs.busy}>
                Save
              </Button>
            </div>
          </form>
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
