import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { Checkmark16Regular, Desktop20Regular, DesktopMac20Regular, Power20Regular, Search20Regular, Warning16Regular, Window20Regular } from "@fluentui/react-icons";
import { useLanguage } from "@/hooks/useLanguage";
import { useTheme } from "@/hooks/useTheme";
import { applyPlan } from "@/lib/profiles";
import { fuzzyFilter } from "@/lib/fuzzy";
import { describeError } from "@/lib/errors";
import { cn } from "@/lib/utils";
import { AppService, ChangeService, ProfileService, SettingsService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { ProfileView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

/** Go event (switcher.go) sent each time the window is shown, with its mode. */
const EVENT_SWITCHER_OPENED = "switcher:opened";
type Mode = "center" | "tray";

/**
 * Quick switcher: type to filter the
 * profiles, arrows to move, Enter applies, Esc closes. Applying goes through
 * the usual confirmation window; profiles that need a choice open the
 * Profiles screen in the main window.
 *
 * The same window is the tray panel (mode "tray", opened by a click on the
 * tray icon): the profiles plus Open ScreenOps, Identify and Quit.
 */
export function QuickSwitcher() {
  useTheme();
  useLanguage();
  const [profiles, setProfiles] = useState<ProfileView[]>();
  const [hotkeys, setHotkeys] = useState<Record<string, string>>({});
  const [error, setError] = useState<string>();
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const [mode, setMode] = useState<Mode>("center");
  const [interrupted, setInterrupted] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLUListElement>(null);

  const load = useCallback((m: Mode) => {
    setMode(m);
    setQuery("");
    setActive(0);
    setError(undefined);
    // After React renders the mode: the search box (center) or the list (tray).
    setTimeout(() => (m === "tray" ? panel.current : input.current)?.focus(), 0);
    ChangeService.InterruptedChange()
      .then((c) => setInterrupted(!!c))
      .catch(() => setInterrupted(false));
    ProfileService.ListProfiles()
      .then((v) => setProfiles(v.profiles ?? []))
      .catch((err: unknown) => setError(describeError(err).what));
    SettingsService.GetSettings()
      .then((s) => setHotkeys(Object.fromEntries(Object.entries(s.profileHotkeys ?? {}).filter((e): e is [string, string] => !!e[1]))))
      .catch(() => setHotkeys({}));
  }, []);

  useEffect(() => {
    load("center");
    return Events.On(EVENT_SWITCHER_OPENED, (ev) => load(ev.data === "tray" ? "tray" : "center"));
  }, [load]);

  const shown = useMemo(() => fuzzyFilter(profiles ?? [], query, (p) => p.name), [profiles, query]);
  const current = Math.min(active, Math.max(shown.length - 1, 0));

  const choose = (p: ProfileView | undefined) => {
    void AppService.CloseSwitcher();
    if (p && !p.current) void AppService.QuickApply(p.id);
  };
  const action = (run: () => unknown) => {
    void AppService.CloseSwitcher();
    run();
  };
  const tray = mode === "tray";
  const currentName = profiles?.find((p) => p.current)?.name;

  // The tray panel takes the height of its content (switcher.go fit): every
  // child with its margins, the list at its full (unscrolled) height.
  useLayoutEffect(() => {
    const root = panel.current;
    const ul = list.current;
    if (!tray || !root || !ul) return;
    let h = 0;
    for (const c of Array.from(root.children) as HTMLElement[]) {
      const st = getComputedStyle(c);
      if (st.display === "none") continue;
      h += (c === ul ? ul.scrollHeight : c.offsetHeight) + parseFloat(st.marginTop) + parseFloat(st.marginBottom);
    }
    void AppService.FitSwitcher(Math.ceil(h));
  }, [tray, profiles, shown, interrupted, error, hotkeys]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Escape") {
      e.preventDefault();
      choose(undefined);
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const n = shown.length;
      if (n > 0) setActive((current + (e.key === "ArrowDown" ? 1 : -1) + n) % n);
    } else if (e.key === "Enter") {
      e.preventDefault();
      choose(shown[current]);
    }
  };

  return (
    <div ref={panel} tabIndex={-1} className="flex h-full flex-col bg-layer outline-none" onKeyDown={onKeyDown}>
      {tray && (
        <div className="px-4 pb-1 pt-3">
          <p className="font-display text-base font-semibold">Display profiles</p>
          <p className="truncate text-xs text-text-muted">{currentName ? `Current: ${currentName}` : "The current layout is not a saved profile"}</p>
        </div>
      )}
      {tray && interrupted && (
        <button
          type="button"
          onClick={() => action(() => AppService.OpenMain("dashboard"))}
          className="mx-2 mt-2 flex items-start gap-2 rounded-md border border-border bg-surface px-3 py-2 text-left text-xs text-warning hover:bg-surface-hover"
        >
          <Warning16Regular className="mt-px shrink-0" aria-hidden />A display change was interrupted — open ScreenOps to restore or keep it
        </button>
      )}
      <div className={cn("flex items-center gap-2 border-b border-border px-4 py-3", tray && "hidden")}>
        <Search20Regular className="text-text-muted" aria-hidden />
        <input
          ref={input}
          autoFocus
          role="combobox"
          aria-expanded
          aria-controls="switcher-list"
          aria-activedescendant={shown[current] ? `switcher-${shown[current].id}` : undefined}
          aria-label="Switch to profile"
          placeholder="Switch to profile…"
          className="flex-1 bg-transparent text-base text-text outline-none placeholder:text-text-subtle"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setActive(0);
          }}
        />
      </div>
      <ul ref={list} id="switcher-list" role="listbox" aria-label="Profiles" className={cn("min-h-0 overflow-y-auto p-2", !tray && "flex-1")}>
        {error && <li className="px-3 py-2 text-sm text-danger">{error}</li>}
        {profiles === undefined && !error && <li className="px-3 py-2 text-sm text-text-muted">Loading…</li>}
        {profiles?.length === 0 && <li className="px-3 py-2 text-sm text-text-muted">No profiles yet. Save one on the Profiles screen.</li>}
        {profiles && profiles.length > 0 && shown.length === 0 && <li className="px-3 py-2 text-sm text-text-muted">No profile matches “{query}”.</li>}
        {shown.map((p, i) => {
          const plan = applyPlan(p);
          const monitors = (p.displays ?? []).filter((d) => d.enabled).length;
          const note =
            plan.kind === "current"
              ? "Current"
              : plan.kind === "ask"
                ? "Opens Profiles to choose monitors"
                : plan.kind === "blocked"
                  ? plan.reason
                  : `${monitors} ${monitors === 1 ? "monitor" : "monitors"}`;
          return (
            <li
              key={p.id}
              id={`switcher-${p.id}`}
              role="option"
              aria-selected={i === current}
              onMouseEnter={() => setActive(i)}
              onClick={() => choose(p)}
              className={cn("relative flex cursor-default items-center gap-3 rounded-md px-3 py-2 transition-colors duration-100", i === current && "bg-surface-hover")}
            >
              {p.current && <span aria-hidden className="absolute left-0 top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-full bg-accent" />}
              <span aria-hidden className={cn("grid size-9 shrink-0 place-items-center rounded-md border border-border bg-surface", p.current ? "text-accent" : "text-text-muted")}>
                <DesktopMac20Regular />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-semibold">{p.name}</span>
                <span className={cn("block truncate text-xs", plan.kind === "blocked" ? "text-warning" : "text-text-muted")}>{note}</span>
              </span>
              {hotkeys[p.id] && <kbd className="shrink-0 rounded-sm border border-border bg-surface px-1.5 py-0.5 font-mono text-[11px] text-text-muted">{hotkeys[p.id]}</kbd>}
              {p.current && <Checkmark16Regular className="shrink-0 text-accent" aria-hidden />}
            </li>
          );
        })}
      </ul>
      {tray ? (
        <div className="flex items-center gap-1 border-t border-border bg-bg px-2 py-2">
          <button type="button" onClick={() => action(() => AppService.OpenMain(""))} className={footerButton}>
            <Window20Regular aria-hidden />
            Open ScreenOps
          </button>
          <button
            type="button"
            onClick={() => action(() => AppService.Identify())}
            className={cn(footerButton, "ml-auto")}
            title="Identify monitors"
            aria-label="Identify monitors"
          >
            <Desktop20Regular aria-hidden />
          </button>
          <button
            type="button"
            onClick={() => void AppService.Quit()}
            className={footerButton}
            title="Quit ScreenOps (an unconfirmed display change is reverted)"
            aria-label="Quit ScreenOps"
          >
            <Power20Regular aria-hidden />
          </button>
        </div>
      ) : (
        <p className="border-t border-border px-4 py-2 text-[11px] text-text-subtle">↑↓ to move · Enter to apply · Esc to close</p>
      )}
    </div>
  );
}

const footerButton =
  "flex h-8 min-w-8 items-center justify-center gap-2 rounded-sm px-2 text-sm hover:bg-surface-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";
