import { ApiError } from "./unwrap";

/** 403 FEATURE_DISABLED: this client missed a Store Feature switch-off. */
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
