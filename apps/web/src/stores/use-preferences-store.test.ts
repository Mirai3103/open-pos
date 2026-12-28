import { describe, expect, it } from "bun:test";
import {
  createPreferencesStore,
  mergePreferences,
  RECEIPT_PAPER_SIZES,
  usePreferencesStore,
  ZOOM_LEVELS,
} from "./use-preferences-store";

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

  it("starts in The May Rounded and changes the theme preset", () => {
    expect(usePreferencesStore.getInitialState().themePreset).toBe("the-may-rounded");
    usePreferencesStore.getState().setThemePreset("the-may-sharp");
    expect(usePreferencesStore.getState().themePreset).toBe("the-may-sharp");
  });

  it("defaults per-device print preferences safely to off so staff phones never auto-print", () => {
    const initial = usePreferencesStore.getInitialState();
    expect(initial.kitchenAutoPrint).toBe("off");
    expect(initial.kitchenPaper).toBe("80mm");
    expect(initial.labelPaper).toBe("label_50x30");
    expect(initial.labelShowPrice).toBe(false);
  });

  it("updates kitchen and cup label print preferences via setters", () => {
    const s = usePreferencesStore.getState();
    s.setKitchenAutoPrint("kitchen");
    s.setKitchenPaper("58mm");
    s.setLabelPaper("label_40x30");
    s.setLabelShowPrice(true);
    expect(usePreferencesStore.getState()).toMatchObject({
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "58mm",
      labelPaper: "label_40x30",
      labelShowPrice: true,
    });

    s.setKitchenAutoPrint("label");
    expect(usePreferencesStore.getState().kitchenAutoPrint).toBe("label");

    s.setKitchenAutoPrint("off");
    s.setKitchenPaper("80mm");
    s.setLabelPaper("label_50x30");
    s.setLabelShowPrice(false);
  });

  it("persists and rehydrates print preference updates via Zustand persist storage", async () => {
    const backing = new Map<string, string>();
    const memoryStorage = {
      getItem: (k: string) => backing.get(k) ?? null,
      setItem: (k: string, v: string) => {
        backing.set(k, v);
      },
      removeItem: (k: string) => {
        backing.delete(k);
      },
    };

    const storeA = createPreferencesStore(memoryStorage);
    storeA.getState().setKitchenAutoPrint("label");
    storeA.getState().setKitchenPaper("58mm");
    storeA.getState().setLabelPaper("label_40x30");
    storeA.getState().setLabelShowPrice(true);

    const raw = backing.get("pos_preferences");
    expect(raw).toBeDefined();
    const parsed = JSON.parse(raw!) as { state: Record<string, unknown> };
    expect(parsed.state).toMatchObject({
      kitchenAutoPrint: "label",
      kitchenPaper: "58mm",
      labelPaper: "label_40x30",
      labelShowPrice: true,
    });

    // Fresh store instance reading from the same storage rehydrates persisted print settings.
    const storeB = createPreferencesStore(memoryStorage);
    await storeB.persist.rehydrate();
    expect(storeB.getState()).toMatchObject({
      kitchenAutoPrint: "label",
      kitchenPaper: "58mm",
      labelPaper: "label_40x30",
      labelShowPrice: true,
    });

    // Corrupt localStorage values safely fall back on rehydration.
    backing.set(
      "pos_preferences",
      JSON.stringify({
        state: {
          kitchenAutoPrint: "bogus",
          kitchenPaper: "a4",
          labelPaper: "99x99",
          labelShowPrice: "yes",
        },
        version: 0,
      }),
    );
    const storeC = createPreferencesStore(memoryStorage);
    await storeC.persist.rehydrate();
    expect(storeC.getState()).toMatchObject({
      kitchenAutoPrint: "off",
      kitchenPaper: "80mm",
      labelPaper: "label_50x30",
      labelShowPrice: false,
    });
  });

  it("exposes receipt paper sizes and safe per-device receipt defaults", () => {
    expect(RECEIPT_PAPER_SIZES).toEqual(["80mm", "58mm"]);
    const initial = usePreferencesStore.getInitialState();
    expect(initial.receiptAutoPrint).toBe(false);
    expect(initial.receiptPaper).toBe("80mm");
    expect(initial.receiptShowQr).toBe(true);
  });

  it("updates receipt preferences via setters and restores them from storage", async () => {
    const backing = new Map<string, string>();
    const memoryStorage = {
      getItem: (k: string) => backing.get(k) ?? null,
      setItem: (k: string, v: string) => {
        backing.set(k, v);
      },
      removeItem: (k: string) => {
        backing.delete(k);
      },
    };

    const storeA = createPreferencesStore(memoryStorage);
    storeA.getState().setReceiptAutoPrint(true);
    storeA.getState().setReceiptPaper("58mm");
    storeA.getState().setReceiptShowQr(false);

    expect(storeA.getState()).toMatchObject({
      receiptAutoPrint: true,
      receiptPaper: "58mm",
      receiptShowQr: false,
    });

    const storeB = createPreferencesStore(memoryStorage);
    await storeB.persist.rehydrate();
    expect(storeB.getState()).toMatchObject({
      receiptAutoPrint: true,
      receiptPaper: "58mm",
      receiptShowQr: false,
    });

    backing.set(
      "pos_preferences",
      JSON.stringify({
        state: {
          receiptAutoPrint: "yes",
          receiptPaper: "a4",
          receiptShowQr: 123,
        },
        version: 0,
      }),
    );
    const storeC = createPreferencesStore(memoryStorage);
    await storeC.persist.rehydrate();
    expect(storeC.getState()).toMatchObject({
      receiptAutoPrint: false,
      receiptPaper: "80mm",
      receiptShowQr: true,
    });
  });
});

describe("mergePreferences", () => {
  const current = usePreferencesStore.getInitialState();

  it("keeps preferences saved before presets existed", () => {
    expect(mergePreferences({ zoom: 125, soundEnabled: false }, current)).toMatchObject({
      zoom: 125,
      soundEnabled: false,
      themePreset: "the-may-rounded",
      kitchenAutoPrint: "off",
      kitchenPaper: "80mm",
      labelPaper: "label_50x30",
      labelShowPrice: false,
    });
  });

  it("restores a saved preset", () => {
    expect(mergePreferences({ themePreset: "the-may-sharp" }, current).themePreset).toBe("the-may-sharp");
  });

  it("keeps a preset saved under an old id", () => {
    expect(mergePreferences({ themePreset: "indigo" }, current).themePreset).toBe("the-may-sharp");
    expect(mergePreferences({ themePreset: "the-may" }, current).themePreset).toBe("the-may-rounded");
  });

  it("restores valid saved kitchen and cup label print preferences", () => {
    expect(
      mergePreferences(
        {
          kitchenAutoPrint: "label",
          kitchenPaper: "58mm",
          labelPaper: "label_40x30",
          labelShowPrice: true,
        },
        current,
      ),
    ).toMatchObject({
      kitchenAutoPrint: "label",
      kitchenPaper: "58mm",
      labelPaper: "label_40x30",
      labelShowPrice: true,
    });
  });

  it("falls back to safe defaults on corrupt print values in localStorage", () => {
    expect(
      mergePreferences(
        {
          zoom: 125,
          kitchenAutoPrint: "both",
          kitchenPaper: "a4",
          labelPaper: "99x99",
          labelShowPrice: "yes",
        },
        current,
      ),
    ).toMatchObject({
      zoom: 125,
      kitchenAutoPrint: "off",
      kitchenPaper: "80mm",
      labelPaper: "label_50x30",
      labelShowPrice: false,
    });
  });

  it("handles non-object corrupt persisted data safely", () => {
    expect(mergePreferences("corrupt-string", current)).toMatchObject({
      themePreset: "the-may-rounded",
      kitchenAutoPrint: "off",
      kitchenPaper: "80mm",
      labelPaper: "label_50x30",
      labelShowPrice: false,
    });
  });

  it("falls back to The May Rounded when the saved preset is gone, keeping the rest", () => {
    expect(mergePreferences({ zoom: 125, themePreset: "gone" }, current)).toMatchObject({
      zoom: 125,
      themePreset: "the-may-rounded",
    });
  });

  it("starts from the defaults when nothing is saved", () => {
    expect(mergePreferences(undefined, current).themePreset).toBe("the-may-rounded");
  });

  it("restores valid receipt preferences and falls back on corrupt receipt values", () => {
    expect(
      mergePreferences(
        {
          receiptAutoPrint: true,
          receiptPaper: "58mm",
          receiptShowQr: false,
        },
        current,
      ),
    ).toMatchObject({
      receiptAutoPrint: true,
      receiptPaper: "58mm",
      receiptShowQr: false,
    });

    expect(
      mergePreferences(
        {
          receiptAutoPrint: "true",
          receiptPaper: "letter",
          receiptShowQr: null,
        },
        current,
      ),
    ).toMatchObject({
      receiptAutoPrint: false,
      receiptPaper: "80mm",
      receiptShowQr: true,
    });
  });
});
