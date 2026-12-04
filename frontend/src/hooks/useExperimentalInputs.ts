import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { SettingsService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { SettingsView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

/** Whether experimental input switching is on in Settings. */
export function useExperimentalInputs(): boolean {
  const [on, setOn] = useState(false);
  useEffect(() => {
    SettingsService.GetSettings()
      .then((s) => setOn(s.experimentalInputSwitching))
      .catch(() => setOn(false));
    return Events.On("settings:changed", (ev) => setOn((ev.data as SettingsView).experimentalInputSwitching));
  }, []);
  return on;
}
