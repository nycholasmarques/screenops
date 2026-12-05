import type { ReactNode } from "react";
import { Info16Regular, Star12Filled } from "@fluentui/react-icons";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { ActionKind, MonitorAction } from "@/lib/actions";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { StateBadge } from "@/components/StateBadge";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n";
import {
  formatOrientation,
  formatPosition,
  formatRefresh,
  formatResolution,
  reasonFor,
} from "@/lib/monitor";
import { IdentityStrength, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

function Field({ label, value, reason }: { label: string; value?: string; reason?: string }) {
  const t = useT();
  let content: ReactNode = value;
  if (!value) {
    content = (
      <Tooltip>
        <TooltipTrigger className="inline-flex items-center gap-1 text-text-subtle">
          {t("common.unknown")}
          <Info16Regular aria-hidden />
        </TooltipTrigger>
        <TooltipContent>{reason ?? t("monitor.notReported")}</TooltipContent>
      </Tooltip>
    );
  }
  return (
    <div className="flex items-baseline justify-between gap-3 py-1">
      <dt className="text-text-muted">{label}</dt>
      <dd className="text-right">{content}</dd>
    </div>
  );
}

interface Props {
  monitor: Monitor;
  index: number;
  selected: boolean;
  onSelect: () => void;
  actions: MonitorAction[];
  actionsDisabled: boolean;
  onAction: (kind: ActionKind) => void;
}

function ActionButton({ action, disabled, onClick }: { action: MonitorAction; disabled: boolean; onClick: () => void }) {
  const button = (
    <Button
      size="sm"
      variant={action.kind === "disable" ? "subtle" : "standard"}
      disabled={disabled || !!action.disabledReason}
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
    >
      {action.label}
    </Button>
  );
  if (!action.disabledReason) return button;
  // Disabled buttons do not fire pointer events; the wrapper carries the tooltip.
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span tabIndex={0} aria-label={`${action.label}: ${action.disabledReason}`}>
          {button}
        </span>
      </TooltipTrigger>
      <TooltipContent>{action.disabledReason}</TooltipContent>
    </Tooltip>
  );
}

export function MonitorCard({ monitor: m, index, selected, onSelect, actions, actionsDisabled, onAction }: Props) {
  const t = useT();
  return (
    <Card
      aria-label={`${t("monitor.number", { n: index })}, ${m.name || m.id}`}
      onClick={onSelect}
      className={cn(
        "flex cursor-default flex-col p-4 transition-colors duration-150 ease-fluent hover:bg-surface-hover",
        selected && "border-accent",
      )}
    >
      <div className="mb-2 flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="font-display text-lg leading-6 font-semibold">{index}</span>
            <span className="truncate font-semibold">{m.name || m.id}</span>
          </div>
          <div className="mt-0.5 text-xs text-text-muted">
            {[m.identity.manufacturerId, m.diagonalInches ? `${m.diagonalInches}"` : null, m.connection].filter(Boolean).join(" · ")}
          </div>
        </div>
        <div className="flex shrink-0 flex-col items-end gap-1">
          <StateBadge monitor={m} />
          {m.primary && (
            <Badge variant="accent">
              <Star12Filled aria-hidden /> {t("monitor.primary")}
            </Badge>
          )}
        </div>
      </div>
      <dl className="divide-y divide-border text-[13px]">
        <Field label={t("monitor.resolution")} value={formatResolution(m)} reason={reasonFor(m, "resolution")} />
        <Field label={t("monitor.refreshRate")} value={formatRefresh(m)} reason={reasonFor(m, "refresh")} />
        <Field label={t("monitor.orientation")} value={formatOrientation(m)} reason={reasonFor(m, "orientation")} />
        <Field label={t("monitor.position")} value={formatPosition(m)} reason={reasonFor(m, "bounds")} />
        <Field
          label={t("monitor.native")}
          value={m.nativeResolution ? `${m.nativeResolution.width} × ${m.nativeResolution.height}` : undefined}
          reason={reasonFor(m, "nativeResolution")}
        />
      </dl>
      {actions.length > 0 && (
        <div className="mt-3 flex flex-wrap gap-2" role="group" aria-label={t("monitor.actions")}>
          {actions.map((a) => (
            <ActionButton key={a.kind} action={a} disabled={actionsDisabled} onClick={() => onAction(a.kind)} />
          ))}
        </div>
      )}
      <div className="mt-3 flex items-center justify-between gap-2">
        <code className="truncate font-mono text-[11px] text-text-subtle" title={t("monitor.stableId")}>
          {m.id}
        </code>
        {m.identityStrength === IdentityStrength.IdentityWeak && (
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Badge variant="warning">{t("monitor.weakId")}</Badge>
              </span>
            </TooltipTrigger>
            <TooltipContent>
              {t("monitor.weakIdHelp")}
            </TooltipContent>
          </Tooltip>
        )}
      </div>
    </Card>
  );
}
