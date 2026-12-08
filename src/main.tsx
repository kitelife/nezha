import React from "react";
import ReactDOM from "react-dom/client";
import "./components/arc/foundation.css";
import App from "./App";
import { applyStoredTheme } from "./lib/theme";

// The brand accent is fixed; the saved light/dark appearance is painted before
// the first React render to avoid a startup flash.
document.documentElement.dataset.accent = "violet";
applyStoredTheme();

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
