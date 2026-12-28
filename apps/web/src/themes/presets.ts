/**
 * Theme presets staff can pick in "Cài đặt". Each one has a `<id>.css` file in
 * this folder with its light and dark tokens; presets.test.ts and
 * lib/theme-contrast.test.ts check every entry.
 */
export const THEME_PRESETS = [
  { id: "the-may-rounded", label: "The May Rounded", swatch: "#6b3a1e" },
  { id: "the-may-sharp", label: "The May Sharp", swatch: "#6b3a1e" },
  { id: "catppuccin", label: "Catppuccin", swatch: "#8839ef" },
  { id: "apple", label: "Apple", swatch: "#0066cc" },
] as const;

export type ThemePresetId = (typeof THEME_PRESETS)[number]["id"];

export const DEFAULT_THEME_PRESET: ThemePresetId = "the-may-rounded";

/** Preset ids saved before the presets were renamed, so a terminal keeps its look. */
const LEGACY_PRESET_IDS: Record<string, ThemePresetId> = {
  "the-may": "the-may-rounded",
  indigo: "the-may-sharp",
};

/** Falls back to the default when a stored preset no longer exists. */
export function resolveThemePreset(id: unknown): ThemePresetId {
  const known = THEME_PRESETS.find((p) => p.id === id)?.id;
  if (known) return known;
  return (typeof id === "string" && LEGACY_PRESET_IDS[id]) || DEFAULT_THEME_PRESET;
}

/** Selects the preset's token file, whose rules are scoped by `data-preset`. */
export function applyThemePreset(
  id: ThemePresetId,
  root: { dataset: DOMStringMap } = document.documentElement,
): void {
  root.dataset.preset = id;
}
