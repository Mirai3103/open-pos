import { ApiError } from "@/lib/unwrap";

/** The Store Feature key INV-1 owns (internal/inventory FeatureKey). */
export const INVENTORY_FEATURE = "inventory";

/** Required by PUT /features/:key (spec §6.1). Manager only. */
export const FEATURES_ADMIN_CAPABILITY = "features.administer";

export type FeatureMap = Readonly<Record<string, boolean>>;

/** An unknown key is off, as on the server (spec §4.6). */
export function isFeatureOn(map: FeatureMap | undefined, key: string): boolean {
  return map?.[key] === true;
}

export function enabledFeatureKeys(map: FeatureMap | undefined): string[] {
  return Object.entries(map ?? {})
    .filter(([, on]) => on)
    .map(([key]) => key)
    .sort();
}

/** 403 FEATURE_DISABLED: this client missed a switch-off. */
export function isFeatureDisabledError(error: unknown): boolean {
  return error instanceof ApiError && error.code === "FEATURE_DISABLED";
}

/**
 * How long the refusal stays on screen before the switch refetch shuts the
 * screen. The open screen paints "Tính năng này đang tắt cho toàn cửa hàng."
 * in the frame the refusal arrives; closing in the same frame would show the
 * user nothing at all (spec §8.1).
 */
export const FEATURE_DISABLED_NOTICE_MS = 1600;

/** What a gated screen does with the current map. */
export function gateDecision(map: FeatureMap | undefined, key: string): "wait" | "allow" | "redirect" {
  if (map === undefined) return "wait";
  return isFeatureOn(map, key) ? "allow" : "redirect";
}

export function canAdministerFeatures(capabilities: readonly string[]): boolean {
  return capabilities.includes(FEATURES_ADMIN_CAPABILITY);
}

export interface StoreFeatureDef {
  key: string;
  label: string;
  hint: string;
  /** Shown before turning the feature off. */
  offWarning: string;
}

/** Rows of the Settings "Tính năng cửa hàng" section (spec §8.1). */
export const STORE_FEATURES: readonly StoreFeatureDef[] = [
  {
    key: INVENTORY_FEATURE,
    label: "Quản lý kho & giá vốn",
    hint: "Áp dụng cho toàn cửa hàng. Khi tắt: ngừng ghi tiêu hao, ẩn các màn hình kho; dữ liệu vẫn được giữ.",
    offWarning:
      "Món bán ra trong lúc tắt sẽ không có giá vốn, kể cả khi bật lại sau đó. Nguyên liệu, công thức và số liệu cũ vẫn được giữ.",
  },
];
