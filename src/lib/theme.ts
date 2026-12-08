import { useEffect, useState } from "react";

export type ThemeMode = "system" | "light" | "dark";

const STORAGE_KEY = "nezha-theme";

function readMode(): ThemeMode {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    return saved === "light" || saved === "dark" ? saved : "system";
  } catch {
    return "system";
  }
}

function resolve(mode: ThemeMode): "light" | "dark" {
  if (mode !== "system") return mode;
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

// applyStoredTheme paints the saved appearance before React mounts, so the
// window never flashes the other theme on startup.
export function applyStoredTheme() {
  document.documentElement.dataset.theme = resolve(readMode());
}

// useTheme keeps the chosen appearance in localStorage and writes the resolved
// theme to <html data-theme>, which is what the Arc design tokens read.
export function useTheme() {
  const [mode, setModeState] = useState<ThemeMode>(readMode);

  useEffect(() => {
    const apply = () => {
      document.documentElement.dataset.theme = resolve(mode);
    };
    apply();
    if (mode !== "system") return;
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    media.addEventListener("change", apply);
    return () => media.removeEventListener("change", apply);
  }, [mode]);

  const setMode = (next: ThemeMode) => {
    try {
      if (next === "system") {
        localStorage.removeItem(STORAGE_KEY);
      } else {
        localStorage.setItem(STORAGE_KEY, next);
      }
    } catch {
      // Private browsing: the choice lasts for this session.
    }
    setModeState(next);
  };

  return { mode, setMode };
}
