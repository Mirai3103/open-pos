import { describe, expect, it } from "bun:test";
import { mergePreferences, usePreferencesStore, ZOOM_LEVELS } from "./use-preferences-store";

describe("usePreferencesStore", () => {
  it("starts with sound and the new-order chime on at normal size", () => {
    const s = usePreferencesStore.getState();
    expect(s.soundEnabled).toBe(true);
    expect(s.newOrderChime).toBe(true);
    expect(s.zoom).toBe(100);
  });

  it("offers the five zoom steps the settings screen shows", () => {
    expect(ZOOM_LEVELS).toEqual([90, 100, 125, 150, 200]);
  });

  it("changes each preference independently", () => {
    const s = usePreferencesStore.getState();
    s.setZoom(125);
    s.setNewOrderChime(false);
    expect(usePreferencesStore.getState()).toMatchObject({ zoom: 125, newOrderChime: false, soundEnabled: true });
  });

  it("starts in The MAY and changes the theme preset", () => {
    expect(usePreferencesStore.getInitialState().themePreset).toBe("the-may");
    usePreferencesStore.getState().setThemePreset("indigo");
    expect(usePreferencesStore.getState().themePreset).toBe("indigo");
  });
});

describe("mergePreferences", () => {
  const current = usePreferencesStore.getInitialState();

  it("keeps preferences saved before presets existed", () => {
    expect(mergePreferences({ zoom: 125, soundEnabled: false }, current)).toMatchObject({
      zoom: 125,
      soundEnabled: false,
      themePreset: "the-may",
    });
  });

  it("restores a saved preset", () => {
    expect(mergePreferences({ themePreset: "indigo" }, current).themePreset).toBe("indigo");
  });

  it("falls back to The MAY when the saved preset is gone, keeping the rest", () => {
    expect(mergePreferences({ zoom: 125, themePreset: "gone" }, current)).toMatchObject({
      zoom: 125,
      themePreset: "the-may",
    });
  });

  it("starts from the defaults when nothing is saved", () => {
    expect(mergePreferences(undefined, current).themePreset).toBe("the-may");
  });
});
