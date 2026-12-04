import { Badge } from "@/components/ui/badge";
import { State, type Monitor } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

export function StateBadge({ monitor }: { monitor: Monitor }) {
  if (monitor.ambiguous) return <Badge variant="warning">Ambiguous</Badge>;
  switch (monitor.state) {
    case State.StateActive:
      return <Badge variant="success">Active</Badge>;
    case State.StateDetectedDisabled:
      return <Badge variant="neutral">Detected · disabled</Badge>;
    default:
      return <Badge variant="warning">{String(monitor.state) || "Unknown"}</Badge>;
  }
}
