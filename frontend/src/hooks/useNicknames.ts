import { useCallback, useEffect, useState } from "react";
import { ProfileService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import { t } from "@/i18n";

/**
 * Monitor nicknames from monitors.json. A read failure leaves the
 * monitors' own names in place and is returned so the page can show it.
 */
export function useNicknames() {
  const [names, setNames] = useState<Record<string, string>>({});
  const [error, setError] = useState<string>();
  const reload = useCallback(() => {
    ProfileService.MonitorNicknames()
      .then((n) => {
        setNames(Object.fromEntries(Object.entries(n ?? {}).filter((e): e is [string, string] => !!e[1])));
        setError(undefined);
      })
      .catch((err: unknown) => setError(t("error.readNicknames", { error: err instanceof Error ? err.message : String(err) })));
  }, []);
  useEffect(reload, [reload]);
  return { names, error, reload };
}
