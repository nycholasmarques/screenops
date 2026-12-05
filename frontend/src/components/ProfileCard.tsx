import {
  ArrowDownload20Regular,
  Copy20Regular,
  Delete20Regular,
  Edit20Regular,
  Play20Regular,
  Rename20Regular,
  SaveCopy20Regular,
  Star12Filled,
  Star20Filled,
  Star20Regular,
} from "@fluentui/react-icons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { LayoutPreview } from "@/components/LayoutPreview";
import { applyPlan, statusLabel } from "@/lib/profiles";
import { unlistedSummary } from "@/lib/wizard";
import { describeDifference, describeProblem, describeReason, modeText } from "@/lib/describe";
import { useT } from "@/i18n";
import type { DisplayView, ProfileView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

interface Props {
  profile: ProfileView;
  /** Disables every action (a change is in flight, or changes are blocked). */
  disabled: boolean;
  /** Why applying is impossible for this process (e.g. another Windows account). */
  blockedReason?: string;
  onApply: () => void;
  onRename: () => void;
  onDuplicate: () => void;
  onExport: () => void;
  onDelete: () => void;
  onEdit: () => void;
  onSaveTemplate: () => void;
  onToggleFavorite: () => void;
}

const statusTone = (d: DisplayView) => (d.status === "exact" ? "text-text-muted" : d.status === "missing" && !d.enabled ? "text-text-subtle" : "text-warning");

function DisplayRow({ d }: { d: DisplayView }) {
  const t = useT();
  const details = d.enabled
    ? [modeText(d.resolution, d.refreshHz), d.orientation !== undefined && d.orientation !== null ? `${d.orientation}°` : undefined, d.position ? t("profileCard.at", { position: d.position }) : undefined].filter(Boolean).join(" · ")
    : t("profileCard.offInWindows");
  const input =
    d.inputSource !== undefined && d.inputSource !== null
      ? t("profileCard.switchesInput", { input: d.inputName || `0x${d.inputSource.toString(16).toUpperCase().padStart(2, "0")}` })
      : undefined;
  return (
    <li className="flex items-start justify-between gap-3 py-1.5 text-sm">
      <div className="min-w-0">
        <p className="flex items-center gap-1.5 truncate">
          {d.primary && <Star12Filled className="text-accent" aria-label={t("monitor.primary")} />}
          <span className="truncate">{d.label}</span>
        </p>
        <p className="truncate text-xs text-text-muted">{input ? `${details} · ${input}` : details}</p>
      </div>
      <span className={`shrink-0 text-xs ${statusTone(d)}`} title={describeReason(d.why)}>
        {statusLabel(d)}
      </span>
    </li>
  );
}

function IconAction({ label, onClick, disabled, children }: { label: string; onClick: () => void; disabled?: boolean; children: React.ReactNode }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button size="icon" variant="subtle" aria-label={label} onClick={onClick} disabled={disabled}>
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}

export function ProfileCard({ profile: p, disabled, blockedReason, onApply, onRename, onDuplicate, onExport, onDelete, onEdit, onSaveTemplate, onToggleFavorite }: Props) {
  const t = useT();
  const plan = applyPlan(p);
  const applyReason = blockedReason ?? (plan.kind === "blocked" ? plan.reason : plan.kind === "current" ? t("profileCard.alreadyCurrent") : undefined);
  const missing = p.missingEnabled ?? [];

  const apply = (
    <Button variant="accent" onClick={onApply} disabled={disabled || !!applyReason}>
      <Play20Regular aria-hidden />
      {t("common.apply")}
    </Button>
  );

  return (
    <Card className={`flex flex-col gap-3 p-4 ${p.current ? "border-accent/60" : ""}`} aria-label={t("profileCard.label", { name: p.name })}>
      <header className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 className="truncate font-display text-base font-semibold">{p.name}</h2>
          {p.description && <p className="mt-0.5 text-sm text-text-muted">{p.description}</p>}
        </div>
        <div className="flex shrink-0 flex-wrap justify-end gap-1">
          {p.current && <Badge variant="accent">{t("profileCard.current")}</Badge>}
          {p.readOnly && <Badge variant="warning">{t("profileCard.readOnly")}</Badge>}
          {missing.length > 0 && <Badge variant={p.missingPrimary ? "danger" : "warning"}>{t("profileCard.missing", { count: missing.length })}</Badge>}
          {p.needsChoice && <Badge variant="warning">{t("profileCard.needsChoice")}</Badge>}
        </div>
      </header>

      <LayoutPreview displays={p.displays ?? []} />

      <ul className="divide-y divide-border">
        {(p.displays ?? []).map((d) => (
          <DisplayRow key={d.monitorId} d={d} />
        ))}
      </ul>

      {(p.problems ?? []).map((pr, i) => (
        <p key={i} className="text-xs text-warning">
          {describeProblem(pr)}
        </p>
      ))}
      {!p.current && (p.differences?.length ?? 0) > 0 && !p.readOnly && (
        <p className="text-xs text-text-muted">
          {t("profileCard.differences", { count: p.differences!.length, first: describeDifference(p.differences![0]!) })}
          {p.differences!.length > 1 ? "…" : ""}
        </p>
      )}
      <p className="text-xs text-text-subtle">{t("summary.unlisted", { what: unlistedSummary(p.unlistedPolicy) })}</p>

      <footer className="mt-auto flex items-center justify-between gap-2 pt-1">
        {applyReason ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <span tabIndex={0} aria-label={`${t("common.apply")}: ${applyReason}`}>
                {apply}
              </span>
            </TooltipTrigger>
            <TooltipContent>{applyReason}</TooltipContent>
          </Tooltip>
        ) : (
          apply
        )}
        <div className="flex gap-0.5">
          <IconAction label={p.favorite ? t("profileCard.unfavorite") : t("profileCard.favorite")} onClick={onToggleFavorite} disabled={disabled}>
            {p.favorite ? <Star20Filled className="text-accent" aria-hidden /> : <Star20Regular aria-hidden />}
          </IconAction>
          <IconAction label={t("profileCard.edit")} onClick={onEdit} disabled={disabled || p.readOnly}>
            <Edit20Regular aria-hidden />
          </IconAction>
          <IconAction label={t("details.rename")} onClick={onRename} disabled={disabled || p.readOnly}>
            <Rename20Regular aria-hidden />
          </IconAction>
          <IconAction label={t("profileCard.duplicate")} onClick={onDuplicate} disabled={disabled}>
            <Copy20Regular aria-hidden />
          </IconAction>
          <IconAction label={t("profileCard.saveTemplate")} onClick={onSaveTemplate} disabled={disabled}>
            <SaveCopy20Regular aria-hidden />
          </IconAction>
          <IconAction label={t("profileCard.export")} onClick={onExport} disabled={disabled}>
            <ArrowDownload20Regular aria-hidden />
          </IconAction>
          <IconAction label={t("common.delete")} onClick={onDelete} disabled={disabled}>
            <Delete20Regular aria-hidden />
          </IconAction>
        </div>
      </footer>
    </Card>
  );
}
