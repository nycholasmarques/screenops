import { useCallback, useEffect, useState } from "react";
import { useTopologyChanged } from "./useTopologyChanged";
import { DisplayService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { Snapshot } from "../../bindings/github.com/nycholasmarques/screenops/internal/display/models";

type State =
  | { status: "loading"; snapshot?: Snapshot }
  | { status: "ready"; snapshot: Snapshot }
  | { status: "error"; error: string; snapshot?: Snapshot };

/** Loads the real display snapshot from the Go backend. No mock fallback. */
export function useSnapshot() {
  const [state, setState] = useState<State>({ status: "loading" });

  const refresh = useCallback(() => {
    setState((s) => ({ status: "loading", snapshot: s.snapshot }));
    DisplayService.Snapshot()
      .then((snapshot) => setState({ status: "ready", snapshot }))
      .catch((err: unknown) =>
        setState((s) => ({ status: "error", error: err instanceof Error ? err.message : String(err), snapshot: s.snapshot })),
      );
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);
  useTopologyChanged(refresh);

  return { state, refresh };
}
