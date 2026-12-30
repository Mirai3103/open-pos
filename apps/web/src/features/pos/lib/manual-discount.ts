import type {
  SalesCheckResponse,
  SalesManualDiscountResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";

export type ManualDiscountKind = "PERCENT" | "FIXED";
export type ManualDiscountScope = "ITEM" | "BILL";

export const MAX_MANUAL_DISCOUNT_REASON_LENGTH = 200;

export type ManualDiscountValidationResult =
  | { ok: true; value: number; reason: string }
  | { ok: false; error: string };

/**
 * Validates manual discount inputs matching the server's rules:
 * - kind `PERCENT`: integer 1–100
 * - kind `FIXED`: positive whole VND integer
 * - reason: required, trimmed, 1–200 Unicode code points
 */
export function validateManualDiscount(
  kind: ManualDiscountKind,
  rawValue: string,
  reason: string,
): ManualDiscountValidationResult {
  const trimmedReason = reason.trim();
  if (trimmedReason.length === 0) {
    return { ok: false, error: "Vui lòng nhập lý do giảm giá." };
  }
  if (Array.from(trimmedReason).length > MAX_MANUAL_DISCOUNT_REASON_LENGTH) {
    return { ok: false, error: "Lý do giảm giá tối đa 200 ký tự." };
  }

  const trimmedValue = rawValue.trim();
  if (trimmedValue.length === 0) {
    return { ok: false, error: "Vui lòng nhập giá trị giảm giá." };
  }
  if (!/^\d+$/.test(trimmedValue)) {
    return {
      ok: false,
      error:
        kind === "PERCENT"
          ? "Phần trăm giảm giá phải là số nguyên từ 1 đến 100."
          : "Số tiền giảm giá phải là số nguyên dương (VNĐ).",
    };
  }

  const value = Number(trimmedValue);
  if (!Number.isSafeInteger(value) || value <= 0) {
    return {
      ok: false,
      error:
        kind === "PERCENT"
          ? "Phần trăm giảm giá phải từ 1 đến 100."
          : "Số tiền giảm giá phải lớn hơn 0.",
    };
  }
  if (kind === "PERCENT" && value > 100) {
    return { ok: false, error: "Phần trăm giảm giá phải từ 1 đến 100." };
  }

  return { ok: true, value, reason: trimmedReason };
}

/** Short display label for a manual discount setting (e.g. `20%` or `15.000 ₫`). */
export function formatManualDiscountSummary(
  discount: SalesManualDiscountResponse | null | undefined,
): string {
  if (!discount || typeof discount.value !== "number") return "";
  if (discount.kind === "PERCENT") return `${discount.value}%`;
  return formatVND(discount.value);
}

/**
 * True once a Check's discounts can no longer be edited: locked by the server,
 * non-OPEN state, effective money received, or any payment record (a void never
 * unlocks).
 */
export function isCheckDiscountsLocked(
  check: SalesCheckResponse | null | undefined,
): boolean {
  if (!check) return true;
  if (check.state !== "OPEN") return true;
  if (check.discounts_locked) return true;
  if ((check.effective_received_vnd ?? 0) > 0) return true;
  if ((check.payments?.length ?? 0) > 0) return true;
  return false;
}

/**
 * Server-derived discount amount shown in the zero-check confirmation dialog.
 * Never computes prices from catalog data.
 */
export function zeroConfirmDiscountAmountVnd(
  session: SalesServiceSessionResponse | null | undefined,
  targetCheck?: SalesCheckResponse | null,
): number {
  if (targetCheck) {
    if (targetCheck.charge_vnd != null) {
      return Math.max(0, targetCheck.charge_vnd + (targetCheck.discount_vnd ?? 0));
    }
    return targetCheck.base_charge_vnd ?? targetCheck.discount_vnd ?? 0;
  }
  const estimate = session?.draft?.estimate;
  if (estimate && typeof estimate.draft_subtotal_vnd === "number") {
    const added = estimate.added_charge_vnd ?? 0;
    return Math.max(0, estimate.draft_subtotal_vnd - added);
  }
  return 0;
}
