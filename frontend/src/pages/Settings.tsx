import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { DocumentArrowDown20Regular, Folder20Regular, Warning16Regular } from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Notice } from "@/components/Notice";
import { HotkeyInput } from "@/components/HotkeyInput";
import { errorNotice, type ChangeNotice } from "@/hooks/useDisplayChange";
import { effectiveLanguage } from "@/hooks/useLanguage";
import { LANGUAGE_NAMES, setLanguage, useT, type Key } from "@/i18n";
import { cn } from "@/lib/utils";
import { ProfileService, SettingsService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { LanguageState, ProfileView, SettingsView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

const THEMES: { value: string; label: Key }[] = [
  { value: "dark", label: "settings.theme.dark" },
  { value: "light", label: "settings.theme.light" },
  { value: "system", label: "settings.theme.system" },
];

/** A row of buttons that behaves as a radio group: one tab stop, arrow keys move and select. */
function ChoiceGroup({
  label,
  options,
  value,
  onChange,
}: {
  label: string;
  options: { value: string; label: string; lang?: string }[];
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="flex flex-wrap gap-2"
      onKeyDown={(e) => {
        const step = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
        if (!step) return;
        e.preventDefault();
        const i = options.findIndex((o) => o.value === value);
        const next = options[(i + step + options.length) % options.length]!;
        onChange(next.value);
        (e.currentTarget.querySelector(`[data-value="${next.value}"]`) as HTMLElement | null)?.focus();
      }}
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          lang={o.lang}
          data-value={o.value}
          tabIndex={value === o.value ? 0 : -1}
          aria-checked={value === o.value}
          onClick={() => value !== o.value && onChange(o.value)}
          className={cn("h-8 rounded-sm border px-3 text-sm hover:bg-surface-hover", value === o.value ? "border-accent bg-surface-strong" : "border-border")}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

function Section({ title, description, children }: { title: string; description?: string; children: React.ReactNode }) {
  return (
    <Card className="flex flex-col gap-3 p-4">
      <div>
        <h2 className="font-semibold">{title}</h2>
        {description && <p className="text-sm text-text-muted">{description}</p>}
      </div>
      {children}
    </Card>
  );
}

/** Settings screen: confirmation timeout, theme, hotkeys, start with Windows, closing the window, input switching. */
export function Settings({ onShowWelcome }: { onShowWelcome: () => void }) {
  const [view, setView] = useState<SettingsView>();
  const [loadError, setLoadError] = useState<string>();
  const [notice, setNotice] = useState<ChangeNotice>();
  const [timeout, setTimeoutText] = useState("");
  const [working, setWorking] = useState(false);
  const [profiles, setProfiles] = useState<ProfileView[]>([]);
  const [hotkeyBusy, setHotkeyBusy] = useState(false);
  const [autostart, setAutostart] = useState<boolean>();
  const [lang, setLang] = useState<LanguageState>();
  const t = useT();

  useEffect(() => {
    SettingsService.GetSettings()
      .then((v) => {
        setView(v);
        setTimeoutText(String(v.confirmTimeoutSeconds));
      })
      .catch((err: unknown) => setLoadError(message(err)));
    SettingsService.Language()
      .then(setLang)
      .catch((err: unknown) => setNotice(errorNotice(err)));
    SettingsService.Autostart()
      .then(setAutostart)
      .catch((err: unknown) => setNotice(errorNotice(err, "Could not read the start-with-Windows setting")));
    ProfileService.ListProfiles()
      .then((v) => setProfiles(v.profiles ?? []))
      .catch((err: unknown) => setNotice(errorNotice(err, "Could not list the profiles")));
    // Hotkeys are registered after start-up; refused ones arrive here.
    return Events.On("settings:changed", (ev) => setView(ev.data as SettingsView));
  }, []);

  const setHotkey = (p: Promise<SettingsView>) => {
    setHotkeyBusy(true);
    setNotice(undefined);
    void save(p).finally(() => setHotkeyBusy(false));
  };
  const hotkeyErrors = Object.entries(view?.hotkeyErrors ?? {}).filter((e): e is [string, string] => !!e[1]);

  const save = (p: Promise<SettingsView>) =>
    p
      .then((v) => {
        setView(v);
        setTimeoutText(String(v.confirmTimeoutSeconds));
      })
      .catch((err: unknown) => setNotice(errorNotice(err)));

  const changeLanguage = (value: string) => {
    setNotice(undefined);
    SettingsService.SetLanguage(value)
      .then((v) => {
        setView(v);
        return SettingsService.Language();
      })
      .then((s) => {
        // Switch here too: the "language:changed" event may arrive after the reply.
        setLang(s);
        setLanguage(effectiveLanguage(s));
        setNotice({ kind: "success", text: t("settings.language.changed") });
      })
      .catch((err: unknown) => setNotice(errorNotice(err)));
  };

  const commitTimeout = () => {
    if (!view) return;
    const n = Number.parseInt(timeout, 10);
    if (!Number.isFinite(n) || n === view.confirmTimeoutSeconds) {
      setTimeoutText(String(view.confirmTimeoutSeconds));
      return;
    }
    void save(SettingsService.SetConfirmTimeout(n));
  };

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-5 p-6">
      <header>
        <h1 className="font-display text-[28px] leading-9 font-semibold">Settings</h1>
        {view && <p className="truncate font-mono text-xs text-text-subtle">{view.file}</p>}
      </header>

      {loadError && <Notice notice={{ kind: "error", text: `Could not read the settings: ${loadError}` }} onDismiss={() => setLoadError(undefined)} />}
      {view?.loadError && (
        <Card role="alert" className="flex items-start gap-3 border-warning/40 p-4">
          <Warning16Regular className="mt-1 text-warning" aria-hidden />
          <div className="flex-1 text-sm">
            <p className="font-semibold">The settings file could not be used; the defaults are in effect.</p>
            <p className="mt-1 font-mono text-xs text-text-muted">{view.loadError}</p>
            <p className="mt-1 text-text-muted">Changing any setting below saves a new file (the old one is kept as settings.json.bak).</p>
          </div>
        </Card>
      )}
      {notice && <Notice notice={notice} onDismiss={() => setNotice(undefined)} />}

      {view && (
        <>
          <Section title={t("settings.theme.title")}>
            <ChoiceGroup
              label={t("settings.theme.title")}
              options={THEMES.map((o) => ({ value: o.value, label: t(o.label) }))}
              value={view.theme}
              onChange={(v) => void save(SettingsService.SetTheme(v))}
            />
          </Section>

          <Section title={t("settings.language.title")} description={t("settings.language.description")}>
            <ChoiceGroup
              label={t("settings.language.title")}
              options={[
                { value: "system", label: t("settings.language.system", { language: LANGUAGE_NAMES[lang?.system === "pt-BR" ? "pt-BR" : "en"] }) },
                { value: "en", label: LANGUAGE_NAMES.en, lang: "en" },
                { value: "pt-BR", label: LANGUAGE_NAMES["pt-BR"], lang: "pt-BR" },
              ]}
              value={view.language}
              onChange={changeLanguage}
            />
          </Section>

          <Section
            title="Confirmation timeout"
            description="After a display change, how long ScreenOps waits for you to keep it before restoring the previous settings. Applies to the next change; the command-line tool keeps its own --timeout."
          >
            <div className="flex items-center gap-2">
              <input
                id="timeout"
                type="number"
                min={view.minConfirmTimeout}
                max={view.maxConfirmTimeout}
                aria-label={`Confirmation timeout in seconds, ${view.minConfirmTimeout} to ${view.maxConfirmTimeout}`}
                className="h-8 w-24 rounded-sm border border-border bg-surface-strong px-2 text-sm text-text"
                value={timeout}
                onChange={(e) => setTimeoutText(e.target.value)}
                onBlur={commitTimeout}
                onKeyDown={(e) => e.key === "Enter" && commitTimeout()}
              />
              <span className="text-sm text-text-muted">
                seconds ({view.minConfirmTimeout}–{view.maxConfirmTimeout})
              </span>
            </div>
          </Section>

          <Section
            title="Hotkeys"
            description="Work from any app, also with the window closed. They do not work while an app running as administrator, or the sign-in screen, has the focus."
          >
            {hotkeyErrors.length > 0 && (
              <div role="alert" className="flex items-start gap-2 rounded-sm border border-warning/40 p-3 text-sm">
                <Warning16Regular className="mt-0.5 text-warning" aria-hidden />
                <div>
                  <p>
                    Windows refused {hotkeyErrors.length === 1 ? "this saved hotkey" : "these saved hotkeys"}; another program probably uses{" "}
                    {hotkeyErrors.length === 1 ? "it" : "them"}:
                  </p>
                  <ul className="mt-1 font-mono text-xs text-text-muted">
                    {hotkeyErrors.map(([hk, why]) => (
                      <li key={hk}>
                        {hk} — {why}
                      </li>
                    ))}
                  </ul>
                </div>
              </div>
            )}
            <div className="grid grid-cols-[1fr_auto] items-center gap-x-4 gap-y-2 text-sm">
              <span>Open the quick switcher</span>
              <HotkeyInput label="Quick switcher" value={view.switcherHotkey} disabled={hotkeyBusy} onChange={(hk) => setHotkey(SettingsService.SetSwitcherHotkey(hk))} />
              {profiles.map((p) => (
                <div key={p.id} className="contents">
                  <span className="truncate">Apply “{p.name}”</span>
                  <HotkeyInput
                    label={`Apply ${p.name}`}
                    value={view.profileHotkeys?.[p.id] ?? ""}
                    disabled={hotkeyBusy}
                    onChange={(hk) => setHotkey(SettingsService.SetProfileHotkey(p.id, hk))}
                  />
                </div>
              ))}
            </div>
            <p className="text-xs text-text-subtle">Click a field and press the combination (Ctrl, Alt or Win plus a letter, digit or F1–F24). Backspace removes it.</p>
          </Section>

          <Section
            title="Start with Windows"
            description="ScreenOps starts in the notification area when you sign in, so the hotkeys work right away. Moving ScreenOps.exe to another folder removes the effect; turn it on again from there."
          >
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                className="size-4 accent-[var(--color-accent)]"
                disabled={autostart === undefined}
                checked={!!autostart}
                onChange={(e) =>
                  SettingsService.SetAutostart(e.target.checked)
                    .then(setAutostart)
                    .catch((err: unknown) => setNotice(errorNotice(err)))
                }
              />
              Start ScreenOps when I sign in to Windows
            </label>
          </Section>

          <Section title="Closing the window" description="ScreenOps can keep running in the notification area, so the tray menu keeps working with the window closed.">
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                className="size-4 accent-[var(--color-accent)]"
                checked={!view.quitOnClose}
                onChange={(e) => void save(SettingsService.SetQuitOnClose(!e.target.checked))}
              />
              Keep ScreenOps running in the notification area when the window is closed
            </label>
            <p className="text-xs text-text-subtle">To quit, right-click the ScreenOps icon in the notification area and choose Quit.</p>
          </Section>

          <Section
            title="Input switching (experimental)"
            description="Switch a monitor between its inputs (PC, console, notebook) over DDC/CI, from the Displays screen. Many monitors do not support it or ignore the command; ScreenOps only sends values the monitor declares."
          >
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                className="size-4 accent-[var(--color-accent)]"
                checked={view.experimentalInputSwitching}
                onChange={(e) => void save(SettingsService.SetExperimentalInputSwitching(e.target.checked))}
              />
              Show monitor inputs on the Displays screen
            </label>
          </Section>

          <Section title="Help" description="A short tour of the screens, profiles, undo and hotkeys.">
            <div>
              <Button onClick={onShowWelcome}>Show welcome screen</Button>
            </div>
          </Section>

          <Section
            title="Troubleshooting"
            description="Logs stay on this computer. The diagnostics file holds the display topology and the app version, without monitor serial numbers."
          >
            <div className="flex flex-wrap gap-2">
              <Button onClick={() => SettingsService.OpenLogsFolder().catch((err: unknown) => setNotice(errorNotice(err)))}>
                <Folder20Regular aria-hidden />
                Open logs folder
              </Button>
              <Button
                disabled={working}
                onClick={() => {
                  setWorking(true);
                  SettingsService.ExportDiagnostics()
                    .then((path) => path && setNotice({ kind: "success", text: `Diagnostics saved to ${path}` }))
                    .catch((err: unknown) => setNotice(errorNotice(err)))
                    .finally(() => setWorking(false));
                }}
              >
                <DocumentArrowDown20Regular aria-hidden />
                Export diagnostics…
              </Button>
            </div>
          </Section>
        </>
      )}
    </div>
  );
}
