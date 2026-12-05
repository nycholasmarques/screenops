import { Badge } from "@/components/ui/badge";
import { useT } from "@/i18n";
import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

export function StateBadge({ monitor }: { monitor: Monitor }) {
  const t = useT();
  if (monitor.ambiguous) return <Badge variant="warning">{t("state.ambiguous")}</Badge>;
  switch (monitor.state) {
    case State.StateActive:
      return <Badge variant="success">{t("state.active")}</Badge>;
    case State.StateDetectedDisabled:
      return <Badge variant="neutral">{t("state.detectedDisabled")}</Badge>;
    default:
      return <Badge variant="warning">{String(monitor.state) || t("common.unknown")}</Badge>;
  }
}
