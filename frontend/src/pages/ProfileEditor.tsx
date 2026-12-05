import { useEffect, useMemo, useState } from "react";
import { ArrowLeft20Regular, ErrorCircle20Regular } from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ErrorDetails } from "@/components/ErrorDetails";
import { describeError, type ErrorDetail } from "@/lib/errors";
import { LayoutEditor } from "@/components/LayoutEditor";
import { MonitorDetails } from "@/components/MonitorDetails";
import { ProfileInput } from "@/components/ProfileInput";
import { ProfileSummary } from "@/components/ProfileSummary";
import { useT } from "@/i18n";
import { useExperimentalInputs } from "@/hooks/useExperimentalInputs";
import { fromLayout, moveTo, problems, toEdits, type EditMonitor } from "@/lib/editor";
import { ProfileService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { ProfileLayout } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

/**
 * Offline profile editor: the same
 * canvas as Displays, filled from a saved profile. Saving only writes the
 * profile file; Windows is not touched.
 */
export function ProfileEditor({ id, onClose }: { id: string; onClose: (saved?: string) => void }) {
  const t = useT();
  const [layout, setLayout] = useState<ProfileLayout>();
  const [loadError, setLoadError] = useState<ErrorDetail>();
  const [original, setOriginal] = useState<EditMonitor[]>([]);
  const [edited, setEdited] = useState<EditMonitor[]>([]);
  const [selectedId, setSelectedId] = useState<string>();
  const [note, setNote] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<ErrorDetail>();

  useEffect(() => {
    ProfileService.ProfileLayout(id)
      .then((l) => {
        const ms = fromLayout(l.monitors ?? []);
        setLayout(l);
        setOriginal(ms);
        setEdited(ms);
        setSelectedId(ms.find((m) => m.primary)?.id ?? ms[0]?.id);
      })
      .catch((err: unknown) => setLoadError(describeError(err)));
  }, [id]);

  const dirty = useMemo(() => JSON.stringify(toEdits(original)) !== JSON.stringify(toEdits(edited)), [original, edited]);
  const issues = useMemo(() => problems(edited), [edited]);
  const selected = edited.find((m) => m.id === selectedId);
  const readOnly = !!layout?.readOnly;
  const inputsOn = useExperimentalInputs();

  const save = () => {
    setSaving(true);
    setSaveError(undefined);
    ProfileService.SaveProfileLayout(id, toEdits(edited))
      .then(() => onClose(layout?.name))
      .catch((err: unknown) => {
        setSaving(false);
        setSaveError(describeError(err));
      });
  };

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-5 p-6 pb-24">
      <header className="flex items-end justify-between gap-4">
        <div>
          <Button variant="subtle" size="sm" onClick={() => onClose()} className="-ml-2 mb-1">
            <ArrowLeft20Regular aria-hidden />
            {t("nav.profiles")}
          </Button>
          <h1 className="font-display text-[28px] leading-9 font-semibold">{layout ? t("editorPage.title", { name: layout.name }) : t("editorPage.titleEmpty")}</h1>
          <p className="text-text-muted">{t("editorPage.subtitle")}</p>
        </div>
      </header>

      {loadError && (
        <Card role="alert" className="flex items-start gap-3 border-danger/40 p-4">
          <ErrorCircle20Regular className="mt-0.5 text-danger" aria-hidden />
          <div className="flex-1 text-sm">
            <p>{t("editorPage.openError", { error: loadError.what })}</p>
            <ErrorDetails detail={loadError} />
          </div>
        </Card>
      )}
      {readOnly && <p className="text-sm text-warning">{t("editorPage.readOnly")}</p>}

      {layout && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[1fr_18rem]">
          <LayoutEditor
            monitors={edited}
            selectedId={selectedId}
            onSelect={setSelectedId}
            disabled={readOnly || saving}
            onMove={(mid, x, y) => {
              setEdited((ms) => moveTo(ms, mid, x, y));
              setNote(undefined);
            }}
          />
          {selected && (
            <div className="flex flex-col gap-4">
              <MonitorDetails m={selected} all={edited} locked={readOnly || saving} onChange={setEdited} onNote={setNote} />
              {(inputsOn || selected.inputSource !== undefined) && <ProfileInput m={selected} all={edited} locked={readOnly || saving} onChange={setEdited} />}
            </div>
          )}
        </div>
      )}
      {note && (
        <p role="status" className="text-sm text-text-muted">
          {note}
        </p>
      )}
      {layout && edited.length > 0 && <ProfileSummary rows={edited.map((m) => ({ key: m.id, title: m.name, m }))} unlistedPolicy={layout.unlistedPolicy} />}

      {layout && (
        <div role="region" aria-label={t("editorPage.save")} className="fixed right-6 bottom-4 left-[14.5rem] z-20">
          <Card className="flex flex-wrap items-center gap-3 bg-layer px-4 py-3 shadow-lg">
            <div className="min-w-60 flex-1">
              <p className="font-semibold">{dirty ? t("editorPage.unsaved") : t("editorPage.noChanges")}</p>
              {saveError ? (
                <p role="alert" className="text-xs text-danger">
                  {saveError.what}
                  <ErrorDetails detail={saveError} />
                </p>
              ) : issues.length > 0 ? (
                <ul className="text-xs text-warning">
                  {issues.map((i) => (
                    <li key={i}>{i}</li>
                  ))}
                </ul>
              ) : (
                <p className="text-xs text-text-muted">{t("editorPage.valid")}</p>
              )}
            </div>
            <Button onClick={() => onClose()} disabled={saving}>
              {t("common.cancel")}
            </Button>
            <Button variant="accent" onClick={save} disabled={!dirty || readOnly || saving || issues.length > 0}>
              {t("editorPage.save")}
            </Button>
          </Card>
        </div>
      )}
    </div>
  );
}
