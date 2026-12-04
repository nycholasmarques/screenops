import { useEffect, useRef } from "react";
import { Events } from "@wailsio/runtime";

/** Name of the Go event (services.EventTopologyChanged). */
export const EVENT_TOPOLOGY_CHANGED = "display:topology-changed";

/**
 * Calls onChange whenever Windows reports a display change (WM_DISPLAYCHANGE,
 * debounced in Go). Disabled monitors that are unplugged do not raise it.
 */
export function useTopologyChanged(onChange: () => void) {
  const ref = useRef(onChange);
  ref.current = onChange;
  useEffect(() => Events.On(EVENT_TOPOLOGY_CHANGED, () => ref.current()), []);
}
