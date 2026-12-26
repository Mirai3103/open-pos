import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";
import { applyThemePreset, DEFAULT_THEME_PRESET } from "./themes/presets";

// Every preset's tokens, so a new file in themes/ needs no import here.
import.meta.glob("./themes/*.css", { eager: true });

applyThemePreset(DEFAULT_THEME_PRESET);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
