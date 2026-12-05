import { CheckmarkCircle20Regular, Dismiss16Regular, ErrorCircle20Regular, Info20Regular } from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ErrorDetails } from "@/components/ErrorDetails";
import type { ChangeNotice } from "@/hooks/useDisplayChange";
import { useT } from "@/i18n";

export function Notice({ notice, onDismiss }: { notice: ChangeNotice; onDismiss: () => void }) {
  const t = useT();
  const Icon = notice.kind === "error" ? ErrorCircle20Regular : notice.kind === "success" ? CheckmarkCircle20Regular : Info20Regular;
  const tone = notice.kind === "error" ? "border-danger/40 text-danger" : notice.kind === "success" ? "border-success/40 text-success" : "border-border-strong text-accent";
  return (
    <Card role={notice.kind === "error" ? "alert" : "status"} className={`flex items-start gap-3 px-4 py-3 ${tone}`}>
      <Icon className="mt-0.5 shrink-0" aria-hidden />
      <div className="flex-1">
        <p className="text-sm text-text">{notice.text}</p>
        <ErrorDetails detail={notice.detail} />
      </div>
      <Button size="icon" variant="subtle" aria-label={t("common.dismiss")} onClick={onDismiss}>
        <Dismiss16Regular aria-hidden />
      </Button>
    </Card>
  );
}
