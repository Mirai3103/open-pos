import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";
import { usePreferencesStore } from "./stores/use-preferences-store";
import { applyThemePreset } from "./themes/presets";

// Every preset's tokens, so a new file in themes/ needs no import here.
import.meta.glob("./themes/*.css", { eager: true });

// Before the first render, so the saved preset never flashes the default one.
applyThemePreset(usePreferencesStore.getState().themePreset);
usePreferencesStore.subscribe((s) => applyThemePreset(s.themePreset));

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
