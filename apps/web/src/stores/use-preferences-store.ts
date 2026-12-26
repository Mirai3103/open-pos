import { create } from "zustand";
import { persist } from "zustand/middleware";
import { DEFAULT_THEME_PRESET, resolveThemePreset, type ThemePresetId } from "@/themes/presets";

export const ZOOM_LEVELS = [90, 100, 125, 150, 200] as const;
export type ZoomLevel = (typeof ZOOM_LEVELS)[number];

/**
 * Per-device preferences shown on the "Cài đặt" screen. They belong to the
 * terminal, not to the signed-in staff member, so they live in localStorage.
 * The theme preset is kept here; light/dark is kept by next-themes under its own key.
 */
export interface PreferencesState {
  soundEnabled: boolean;
  newOrderChime: boolean;
  zoom: ZoomLevel;
  themePreset: ThemePresetId;
  setSoundEnabled: (enabled: boolean) => void;
  setNewOrderChime: (enabled: boolean) => void;
  setZoom: (zoom: ZoomLevel) => void;
  setThemePreset: (themePreset: ThemePresetId) => void;
}

/** Restores saved preferences; a preset that no longer exists becomes the default. */
export function mergePreferences(persisted: unknown, current: PreferencesState): PreferencesState {
  const saved = (persisted ?? {}) as Partial<PreferencesState>;
  return { ...current, ...saved, themePreset: resolveThemePreset(saved.themePreset) };
}

export const usePreferencesStore = create<PreferencesState>()(
  persist(
    (set) => ({
      soundEnabled: true,
      newOrderChime: true,
      zoom: 100,
      themePreset: DEFAULT_THEME_PRESET,
      setSoundEnabled: (soundEnabled) => set({ soundEnabled }),
      setNewOrderChime: (newOrderChime) => set({ newOrderChime }),
      setZoom: (zoom) => set({ zoom }),
      setThemePreset: (themePreset) => set({ themePreset }),
    }),
    { name: "pos_preferences", merge: mergePreferences },
  ),
);
