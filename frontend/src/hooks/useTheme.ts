import { useEffect } from "react";
import { Events } from "@wailsio/runtime";
import { DisplayService, SettingsService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { ThemeState } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

function applyAccent() {
  DisplayService.AccentColor()
    .then((c) => {
      if (/^#[0-9A-F]{6}$/i.test(c)) document.documentElement.style.setProperty("--accent-base", c);
    })
    .catch(() => {
      /* keep the DESIGN.md default accent */
    });
}

/** Theme and accent from the backend (settings.json + Windows), kept in sync by "theme:changed". */
export function useTheme() {
  useEffect(() => {
    const set = (t: ThemeState) => {
      document.documentElement.dataset.theme = t.effective === "light" ? "light" : "dark";
    };
    SettingsService.Theme()
      .then(set)
      .catch(() => {
        /* dark (the default) stays */
      });
    applyAccent();
    return Events.On("theme:changed", (ev) => {
      set(ev.data as ThemeState);
      applyAccent();
    });
  }, []);
}

