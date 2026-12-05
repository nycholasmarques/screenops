import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { ConfirmWindow } from "./pages/ConfirmWindow";
import { IdentifyOverlay } from "./pages/IdentifyOverlay";
import { QuickSwitcher } from "./pages/QuickSwitcher";
import { loadLanguage } from "./hooks/useLanguage";
import "./styles/index.css";

// The extra windows opened by Go (overlays.go, switcher.go) load the same app with ?view=.
const params = new URLSearchParams(window.location.search);
const view = params.get("view");

void loadLanguage().then(() =>
  ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    {view === "identify" ? (
      <IdentifyOverlay number={params.get("n") ?? "?"} name={params.get("name") ?? ""} />
    ) : view === "confirm" ? (
      <ConfirmWindow />
    ) : view === "switcher" ? (
      <QuickSwitcher />
    ) : (
      <App />
    )}
  </React.StrictMode>,
  ),
);
