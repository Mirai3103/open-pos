import { create } from "zustand";
import { createJSONStorage, persist, type StateStorage } from "zustand/middleware";
import { DEFAULT_THEME_PRESET, resolveThemePreset, type ThemePresetId } from "@/themes/presets";

export const ZOOM_LEVELS = [90, 100, 125, 150, 200] as const;
export type ZoomLevel = (typeof ZOOM_LEVELS)[number];

export const KITCHEN_AUTO_PRINT_MODES = ["off", "kitchen", "label"] as const;
export type KitchenAutoPrintMode = (typeof KITCHEN_AUTO_PRINT_MODES)[number];

export const KITCHEN_PAPER_SIZES = ["80mm", "58mm"] as const;
export type KitchenPaperSize = (typeof KITCHEN_PAPER_SIZES)[number];

export const LABEL_PAPER_SIZES = ["label_50x30", "label_40x30"] as const;
export type LabelPaperSize = (typeof LABEL_PAPER_SIZES)[number];

export const RECEIPT_PAPER_SIZES = ["80mm", "58mm"] as const;
export type ReceiptPaperSize = (typeof RECEIPT_PAPER_SIZES)[number];

export const HANDOVER_PAPER_SIZES = ["80mm", "a4"] as const;
export type HandoverPaperSize = (typeof HANDOVER_PAPER_SIZES)[number];

/** Legacy standalone key from before handoverPaper moved into pos_preferences. */
export const LEGACY_HANDOVER_PAPER_STORAGE_KEY = "open-pos.print.handoverPaper";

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
  kitchenAutoPrint: KitchenAutoPrintMode;
  kitchenPaper: KitchenPaperSize;
  labelPaper: LabelPaperSize;
  labelShowPrice: boolean;
  receiptAutoPrint: boolean;
  receiptPaper: ReceiptPaperSize;
  receiptShowQr: boolean;
  handoverPaper: HandoverPaperSize;
  setSoundEnabled: (enabled: boolean) => void;
  setNewOrderChime: (enabled: boolean) => void;
  setZoom: (zoom: ZoomLevel) => void;
  setThemePreset: (themePreset: ThemePresetId) => void;
  setKitchenAutoPrint: (mode: KitchenAutoPrintMode) => void;
  setKitchenPaper: (paper: KitchenPaperSize) => void;
  setLabelPaper: (paper: LabelPaperSize) => void;
  setLabelShowPrice: (show: boolean) => void;
  setReceiptAutoPrint: (enabled: boolean) => void;
  setReceiptPaper: (paper: ReceiptPaperSize) => void;
  setReceiptShowQr: (show: boolean) => void;
  setHandoverPaper: (paper: HandoverPaperSize) => void;
}

function resolveKitchenAutoPrintMode(value: unknown, fallback: KitchenAutoPrintMode): KitchenAutoPrintMode {
  return value === "off" || value === "kitchen" || value === "label" ? value : fallback;
}

function resolveKitchenPaperSize(value: unknown, fallback: KitchenPaperSize): KitchenPaperSize {
  return value === "80mm" || value === "58mm" ? value : fallback;
}

function resolveLabelPaperSize(value: unknown, fallback: LabelPaperSize): LabelPaperSize {
  return value === "label_50x30" || value === "label_40x30" ? value : fallback;
}

function resolveReceiptPaperSize(value: unknown, fallback: ReceiptPaperSize): ReceiptPaperSize {
  return value === "80mm" || value === "58mm" ? value : fallback;
}

function resolveBoolean(value: unknown, fallback: boolean): boolean {
  return typeof value === "boolean" ? value : fallback;
}

function resolveHandoverPaperSize(
  value: unknown,
  fallback: HandoverPaperSize,
): HandoverPaperSize {
  return value === "80mm" || value === "a4" ? value : fallback;
}

/** Reads the legacy standalone localStorage key safely; only synchronous string values migrate. */
function readLegacyHandoverPaper(storage?: StateStorage): string | undefined {
  try {
    const raw = storage
      ? storage.getItem(LEGACY_HANDOVER_PAPER_STORAGE_KEY)
      : typeof window !== "undefined" && window.localStorage
        ? window.localStorage.getItem(LEGACY_HANDOVER_PAPER_STORAGE_KEY)
        : null;
    return typeof raw === "string" ? raw : undefined;
  } catch {
    return undefined;
  }
}

/** Restores saved preferences; unknown or corrupt values safely fall back to defaults. */
export function mergePreferences(
  persisted: unknown,
  current: PreferencesState,
  legacyHandoverPaper?: unknown,
): PreferencesState {
  const saved = (
    persisted !== null && typeof persisted === "object" && !Array.isArray(persisted) ? persisted : {}
  ) as Partial<PreferencesState>;
  const hasSavedHandoverPaper = Object.prototype.hasOwnProperty.call(saved, "handoverPaper");
  return {
    ...current,
    ...saved,
    themePreset: resolveThemePreset(saved.themePreset),
    kitchenAutoPrint: resolveKitchenAutoPrintMode(saved.kitchenAutoPrint, current.kitchenAutoPrint),
    kitchenPaper: resolveKitchenPaperSize(saved.kitchenPaper, current.kitchenPaper),
    labelPaper: resolveLabelPaperSize(saved.labelPaper, current.labelPaper),
    labelShowPrice: resolveBoolean(saved.labelShowPrice, current.labelShowPrice),
    receiptAutoPrint: resolveBoolean(saved.receiptAutoPrint, current.receiptAutoPrint),
    receiptPaper: resolveReceiptPaperSize(saved.receiptPaper, current.receiptPaper),
    receiptShowQr: resolveBoolean(saved.receiptShowQr, current.receiptShowQr),
    handoverPaper: hasSavedHandoverPaper
      ? resolveHandoverPaperSize(saved.handoverPaper, current.handoverPaper)
      : resolveHandoverPaperSize(legacyHandoverPaper, current.handoverPaper),
  };
}

export function createPreferencesStore(storage?: StateStorage) {
  const legacyHandoverPaper = readLegacyHandoverPaper(storage);
  return create<PreferencesState>()(
    persist(
      (set) => ({
        soundEnabled: true,
        newOrderChime: true,
        zoom: 100,
        themePreset: DEFAULT_THEME_PRESET,
        kitchenAutoPrint: "off",
        kitchenPaper: "80mm",
        labelPaper: "label_50x30",
        labelShowPrice: false,
        receiptAutoPrint: false,
        receiptPaper: "80mm",
        receiptShowQr: true,
        handoverPaper: "80mm",
        setSoundEnabled: (soundEnabled) => set({ soundEnabled }),
        setNewOrderChime: (newOrderChime) => set({ newOrderChime }),
        setZoom: (zoom) => set({ zoom }),
        setThemePreset: (themePreset) => set({ themePreset }),
        setKitchenAutoPrint: (kitchenAutoPrint) => set({ kitchenAutoPrint }),
        setKitchenPaper: (kitchenPaper) => set({ kitchenPaper }),
        setLabelPaper: (labelPaper) => set({ labelPaper }),
        setLabelShowPrice: (labelShowPrice) => set({ labelShowPrice }),
        setReceiptAutoPrint: (receiptAutoPrint) => set({ receiptAutoPrint }),
        setReceiptPaper: (receiptPaper) => set({ receiptPaper }),
        setReceiptShowQr: (receiptShowQr) => set({ receiptShowQr }),
        setHandoverPaper: (handoverPaper) => set({ handoverPaper }),
      }),
      {
        name: "pos_preferences",
        merge: (persisted, current) => mergePreferences(persisted, current, legacyHandoverPaper),
        ...(storage ? { storage: createJSONStorage(() => storage) } : {}),
      },
    ),
  );
}

export const usePreferencesStore = createPreferencesStore();
