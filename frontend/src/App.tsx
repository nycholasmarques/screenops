import { useEffect, useRef, useState } from "react";
import { Board20Regular, Desktop20Regular, Layer20Regular, Settings20Regular } from "@fluentui/react-icons";
import { Events } from "@wailsio/runtime";
import { TooltipProvider } from "@/components/ui/tooltip";
import { AppMark } from "@/components/AppMark";
import { Notice } from "@/components/Notice";
import type { ChangeNotice } from "@/hooks/useDisplayChange";
import { fromInfo } from "@/lib/errors";
import type { ErrorInfo } from "../bindings/github.com/nycholasmarques/screenops/services/models";
import { Dashboard } from "@/pages/Dashboard";
import { Displays } from "@/pages/Displays";
import { Profiles } from "@/pages/Profiles";
import { ProfileEditor } from "@/pages/ProfileEditor";
import { DisplayService, SettingsService } from "../bindings/github.com/nycholasmarques/screenops/services";
import { Welcome } from "@/components/Welcome";
import { errorNotice } from "@/hooks/useDisplayChange";
import { useLanguage } from "@/hooks/useLanguage";
import { useT } from "@/i18n";
import { useTheme } from "@/hooks/useTheme";
import { Settings } from "@/pages/Settings";

function useVersion() {
  const [v, setV] = useState<string>();
  useEffect(() => {
    DisplayService.Version()
      .then((info) => setV(info.version === "dev" && info.commit ? `dev · ${info.commit}` : info.version))
      .catch(() => setV(undefined));
  }, []);
  return v;
}

const PAGES = [
  { id: "dashboard", label: "nav.dashboard", Icon: Board20Regular },
  { id: "displays", label: "nav.displays", Icon: Desktop20Regular },
  { id: "profiles", label: "nav.profiles", Icon: Layer20Regular },
  { id: "settings", label: "nav.settings", Icon: Settings20Regular },
] as const;
type Page = (typeof PAGES)[number]["id"];

/** services.EventShowPage: the window was brought up from the tray or a second launch. */
const EVENT_SHOW_PAGE = "app:show-page";
type ShowPage = { page?: Page; error?: string; detail?: ErrorInfo | null };

export default function App() {
  useTheme();
  useLanguage();
  const t = useT();
  const [page, setPageState] = useState<Page>("dashboard");
  const [editing, setEditing] = useState<string>(); // profile id open in the offline editor
  const [saved, setSaved] = useState<string>();
  const setPage = (p: Page) => {
    setEditing(undefined);
    setPageState(p);
  };
  const version = useVersion();
  const [notice, setNotice] = useState<ChangeNotice>();
  // Welcome screen: opens by itself until it is closed once; Settings reopens it.
  const [welcome, setWelcome] = useState<{ timeout: number; switcher: string }>();
  const openWelcome = (onlyFirstTime: boolean) =>
    SettingsService.GetSettings()
      .then((v) => {
        if (!onlyFirstTime || !v.welcomeSeen) setWelcome({ timeout: v.confirmTimeoutSeconds, switcher: v.switcherHotkey });
      })
      .catch((err: unknown) => setNotice(errorNotice(err, t("error.readSettings"))));
  useEffect(() => {
    void openWelcome(true);
  }, []);
  const closeWelcome = () => {
    setWelcome(undefined);
    SettingsService.SetWelcomeSeen(true).catch((err: unknown) => setNotice(errorNotice(err, t("error.saveWelcome"))));
  };
  useEffect(
    () =>
      Events.On(EVENT_SHOW_PAGE, (ev) => {
        const p = ev.data as ShowPage;
        if (p.page && PAGES.some((x) => x.id === p.page)) setPage(p.page);
        // A profile that needs a choice is not an error: the Profiles screen is where to make it.
        const detail = p.error ? fromInfo(p.error, p.detail) : undefined;
        setNotice(detail ? { kind: p.page === "profiles" ? "info" : "error", text: detail.what, detail } : undefined);
      }),
    [],
  );
  // After switching pages, move keyboard focus to the new content.
  const mainRef = useRef<HTMLElement>(null);
  const firstRender = useRef(true);
  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false;
      return;
    }
    mainRef.current?.focus();
  }, [page, editing]);

  return (
    <TooltipProvider delayDuration={300}>
      {welcome && <Welcome timeout={welcome.timeout} switcher={welcome.switcher} onClose={closeWelcome} />}
      <div className="flex h-full">
        <nav aria-label={t("nav.label")} className="flex w-52 shrink-0 flex-col gap-1 p-2 pt-4">
          <div className="mb-3 flex items-center gap-2 px-3 font-display text-base font-semibold">
            <AppMark className="size-5 shrink-0" />
            ScreenOps
          </div>
          {PAGES.map(({ id, label, Icon }) => (
            <button
              key={id}
              type="button"
              aria-current={page === id ? "page" : undefined}
              onClick={() => setPage(id)}
              className={`relative flex h-9 items-center gap-3 rounded-sm px-3 text-left text-sm hover:bg-surface-hover ${
                page === id ? "bg-surface-strong before:absolute before:top-2.5 before:left-0 before:h-4 before:w-[3px] before:rounded-full before:bg-accent" : ""
              }`}
            >
              <Icon aria-hidden />
              {t(label)}
            </button>
          ))}
          <div className="mt-auto px-3 pb-1 text-[11px] text-text-subtle">{version && t("nav.version", { version })}</div>
        </nav>
        <main
          ref={mainRef}
          tabIndex={-1}
          aria-label={t(PAGES.find((x) => x.id === page)!.label)}
          className="flex-1 focus:outline-none overflow-y-auto rounded-tl-lg border-t border-l border-border bg-content"
        >
          {notice && (
            <div className="mx-auto max-w-6xl px-6 pt-6">
              <Notice notice={notice} onDismiss={() => setNotice(undefined)} />
            </div>
          )}
          {page === "dashboard" ? (
            <Dashboard onOpenProfiles={() => setPage("profiles")} />
          ) : page === "displays" ? (
            <Displays />
          ) : page === "settings" ? (
            <Settings onShowWelcome={() => void openWelcome(false)} />
          ) : editing ? (
            <ProfileEditor
              id={editing}
              onClose={(name) => {
                setEditing(undefined);
                setSaved(name);
              }}
            />
          ) : (
            <Profiles
              saved={saved}
              onOpenDisplays={() => setPage("displays")}
              onEdit={(id) => {
                setSaved(undefined);
                setEditing(id);
              }}
            />
          )}
        </main>
      </div>
    </TooltipProvider>
  );
}
