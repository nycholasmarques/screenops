import { useEffect, useMemo, useState } from "react";
import {
  ArrowClockwise20Regular,
  ErrorCircle20Regular,
  History20Regular,
  Warning16Regular,
} from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmCountdown } from "@/components/ConfirmCountdown";
import { Notice } from "@/components/Notice";
import { MonitorCanvas } from "@/components/MonitorCanvas";
import { MonitorCard } from "@/components/MonitorCard";
import { useSnapshot } from "@/hooks/useSnapshot";
import { useNicknames } from "@/hooks/useNicknames";
import { applyPlan } from "@/lib/profiles";
import { describeChanges } from "@/lib/describe";
import { errorNotice, useDisplayChange } from "@/hooks/useDisplayChange";
import { actionsFor, type ActionKind } from "@/lib/actions";
import { t, useT } from "@/i18n";
import { formatDateTime, formatTime } from "@/i18n/format";
import { DisplayService, ProfileService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";
import type { ProfileView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

function changeFor(kind: ActionKind, m: Monitor) {
  switch (kind) {
    case "enable":
      return { change: { id: m.id, enabled: true }, label: t("dashboard.enabling", { name: m.name || m.id }) };
    case "disable":
      return { change: { id: m.id, enabled: false }, label: t("dashboard.disabling", { name: m.name || m.id }) };
    case "primary":
      return { change: { id: m.id, primary: true }, label: t("dashboard.makingPrimary", { name: m.name || m.id }) };
  }
}

export function Dashboard({ onOpenProfiles }: { onOpenProfiles: () => void }) {
  useT();
  const { state, refresh } = useSnapshot();
  const change = useDisplayChange(refresh);
  const snapshot = state.snapshot;
  const nick = useNicknames();
  const monitors = useMemo(
    () => (snapshot?.monitors ?? []).map((m) => (nick.names[m.id] ? { ...m, name: nick.names[m.id]! } : m)),
    [snapshot, nick.names],
  );
  const [selectedId, setSelectedId] = useState<string | undefined>();

  useEffect(() => {
    if (!selectedId && monitors[0]) setSelectedId(monitors[0].id);
  }, [monitors, selectedId]);

  const active = monitors.filter((m) => m.state === "active").length;
  const captured = snapshot?.capturedAt ? formatTime(new Date(snapshot.capturedAt)) : undefined;
  const cs = change.state;
  const [profileList, setProfileList] = useState<ProfileView[]>();
  useEffect(() => {
    if (!snapshot) return;
    ProfileService.ListProfiles()
      .then((v) => setProfileList(v.profiles ?? []))
      .catch(() => setProfileList(undefined)); // informational here; the Profiles page reports errors
  }, [snapshot]);
  const currentProfile = profileList?.filter((p) => p.current).map((p) => p.name).join(", ");
  const favorites = profileList?.filter((p) => p.favorite) ?? [];
  const busy = cs.status !== "idle" || !!change.interrupted;

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-5 p-6">
      <header className="flex items-end justify-between gap-4">
        <div>
          <h1 className="font-display text-[28px] leading-9 font-semibold">{t("nav.dashboard")}</h1>
          <p className="text-text-muted" aria-live="polite">
            {cs.status === "applying"
              ? cs.label
              : state.status === "loading" && !snapshot
                ? t("dashboard.reading")
                : [
                    t("dashboard.detected", { count: monitors.length }),
                    t("dashboard.active", { count: active }),
                    captured && t("dashboard.updated", { time: captured }),
                    currentProfile === undefined ? undefined : currentProfile ? t("dashboard.profile", { name: currentProfile }) : t("dashboard.noProfile"),
                  ]
                    .filter(Boolean)
                    .join(" · ")}
          </p>
        </div>
        <div className="flex gap-2">
        <Button
          onClick={() => DisplayService.Identify(nick.names).catch((err: unknown) => change.notify(errorNotice(err)))}
          disabled={!snapshot}
          title={t("dashboard.identifyHelp")}
        >
          {t("welcome.identify")}
        </Button>
        <Button onClick={refresh} disabled={state.status === "loading"} aria-label={t("dashboard.refreshLabel")}>
          <ArrowClockwise20Regular aria-hidden className={state.status === "loading" ? "animate-spin" : undefined} />
          {t("dashboard.refresh")}
        </Button>
        </div>
      </header>

      {change.interrupted && (
        <Card role="alert" className="flex flex-wrap items-start gap-3 border-warning/40 p-4">
          <History20Regular className="mt-0.5 text-warning" aria-hidden />
          <div className="min-w-60 flex-1">
            <p className="font-semibold">{t("dashboard.interrupted")}</p>
            <p className="mt-1 text-sm text-text-muted">
              {formatDateTime(new Date(change.interrupted.createdAt))} · {(change.interrupted.items ? describeChanges(change.interrupted.items) : (change.interrupted.changes ?? [])).join("; ")}
            </p>
          </div>
          <div className="flex gap-2">
            <Button onClick={() => change.recover(false)} disabled={!!change.blocked}>
              {t("dashboard.keepCurrent")}
            </Button>
            <Button variant="accent" onClick={() => change.recover(true)} disabled={!!change.blocked}>
              {t("dashboard.restorePrevious")}
            </Button>
          </div>
        </Card>
      )}

      {change.blocked && (
        <Card role="status" className="flex items-start gap-3 border-warning/40 p-4">
          <Warning16Regular className="mt-1 text-warning" aria-hidden />
          <div className="flex-1">
            <p className="font-semibold">{t("dashboard.blocked")}</p>
            <p className="mt-1 text-sm text-text-muted">{change.blocked}</p>
          </div>
        </Card>
      )}

      {change.notice && <Notice notice={change.notice} onDismiss={change.dismissNotice} />}

      {state.status === "error" && (
        <Card role="alert" className="flex items-start gap-3 border-danger/40 p-4">
          <ErrorCircle20Regular className="mt-0.5 text-danger" aria-hidden />
          <div className="flex-1">
            <p className="font-semibold">{t("dashboard.readError")}</p>
            <p className="mt-1 font-mono text-xs text-text-muted">{state.error}</p>
          </div>
          <Button onClick={refresh}>{t("common.tryAgain")}</Button>
        </Card>
      )}

      {snapshot?.warnings?.map((w) => (
        <Card key={w} className="flex items-center gap-2 border-warning/40 px-4 py-2 text-sm">
          <Warning16Regular className="text-warning" aria-hidden />
          {w}
        </Card>
      ))}

      {favorites.length > 0 && (
        <section aria-label={t("dashboard.favorites")} className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-text-muted">{t("dashboard.quickApply")}</span>
          {favorites.map((p) => {
            const plan = applyPlan(p);
            const label = p.current ? t("dashboard.currentProfile", { name: p.name }) : p.name;
            if (plan.kind === "ask" || plan.kind === "blocked") {
              return (
                <Button key={p.id} onClick={onOpenProfiles} title={plan.kind === "blocked" ? plan.reason : t("dashboard.needsChoice")}>
                  {p.name}…
                </Button>
              );
            }
            return (
              <Button
                key={p.id}
                variant={p.current ? "standard" : "accent"}
                disabled={p.current || busy || !!change.blocked}
                onClick={() => change.run(() => ProfileService.ApplyProfile(p.id, {}, false), t("profiles.applying", { name: p.name }))}
              >
                {label}
              </Button>
            );
          })}
        </section>
      )}

      {state.status === "loading" && !snapshot ? (
        <div className="h-72 animate-pulse rounded-md border border-border bg-surface" aria-hidden />
      ) : (
        <MonitorCanvas monitors={monitors} selectedId={selectedId} onSelect={setSelectedId} />
      )}

      <section aria-label={t("dashboard.monitors")} className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
        {state.status === "loading" && !snapshot
          ? [0, 1, 2].map((i) => <div key={i} className="h-56 animate-pulse rounded-md border border-border bg-surface" aria-hidden />)
          : monitors.map((m, i) => (
              <MonitorCard
                key={m.id}
                monitor={m}
                index={i + 1}
                selected={m.id === selectedId}
                onSelect={() => setSelectedId(m.id)}
                actions={actionsFor(m, monitors, change.blocked)}
                actionsDisabled={busy || state.status === "loading"}
                onAction={(kind) => {
                  const { change: c, label } = changeFor(kind, m);
                  change.apply(c, label);
                }}
              />
            ))}
      </section>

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
