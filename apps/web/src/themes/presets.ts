/**
 * Theme presets staff can pick in "Cài đặt". Each one has a `<id>.css` file in
 * this folder with its light and dark tokens; presets.test.ts and
 * lib/theme-contrast.test.ts check every entry.
 */
export const THEME_PRESETS = [
  { id: "the-may", label: "The MAY", swatch: "#6b3a1e" },
  { id: "indigo", label: "Indigo", swatch: "oklch(0.457 0.24 277.023)" },
] as const;

export type ThemePresetId = (typeof THEME_PRESETS)[number]["id"];

export const DEFAULT_THEME_PRESET: ThemePresetId = "the-may";

/** Falls back to the default when a stored preset no longer exists. */
export function resolveThemePreset(id: unknown): ThemePresetId {
  return THEME_PRESETS.find((p) => p.id === id)?.id ?? DEFAULT_THEME_PRESET;
}

/** Selects the preset's token file, whose rules are scoped by `data-preset`. */
export function applyThemePreset(
  id: ThemePresetId,
  root: { dataset: DOMStringMap } = document.documentElement,
): void {
  root.dataset.preset = id;
}
