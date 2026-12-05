import { Card } from "@/components/ui/card";
import { useT } from "@/i18n";
import type { EditMonitor } from "@/lib/editor";
import { monitorSentence, unlistedSummary } from "@/lib/wizard";

export interface SummaryRow {
  key: string;
  /** Role label in the wizard; the monitor name in the editor. */
  title: string;
  m: EditMonitor;
  /** What a template role says the monitor shows, when not this PC. */
  device?: string;
}

/**
 * "What this profile does": one sentence per monitor plus what happens to
 * the monitors the profile does not list.
 */
export function ProfileSummary({ rows, unlistedPolicy, others }: { rows: SummaryRow[]; unlistedPolicy: string; others?: string[] }) {
  const t = useT();
  return (
    <Card className="flex flex-col gap-2 p-4 text-sm">
      <h2 className="font-semibold">{t("summary.title")}</h2>
      <ul className="flex flex-col gap-1">
        {rows.map((r) => (
          <li key={r.key}>
            <span className="font-semibold">{r.title}</span>
            {r.title !== r.m.name && <span className="text-text-muted"> ({r.m.name})</span>}: {monitorSentence(r.m, r.device)}
          </li>
        ))}
      </ul>
      <p className="text-text-muted">
        {others === undefined
          ? t("summary.unlisted", { what: unlistedSummary(unlistedPolicy) })
          : others.length === 0
            ? t("summary.allListed")
            : t("summary.unlistedNamed", { monitors: others.join(", "), what: unlistedSummary(unlistedPolicy) })}
      </p>
    </Card>
  );
}
