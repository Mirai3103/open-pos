import type { SalesDraftEstimateResponse, SalesOrderDraftResponse } from "@/api/generated/models";
import type { DiscountLineItem } from "@/lib/discounts";
import { calculateDraftSubtotal } from "./pricing";

/**
 * Maps a server draft estimate's discount entries to display lines.
 */
export function estimateDiscounts(
  estimate: SalesDraftEstimateResponse | null | undefined,
): DiscountLineItem[] {
  if (!estimate?.discounts) return [];
  const out: DiscountLineItem[] = [];
  for (const discount of estimate.discounts) {
    const amountVnd = discount.amount_vnd ?? 0;
    if (amountVnd > 0) {
      out.push({ name: discount.promotion_name ?? "", amountVnd });
    }
  }
  return out;
}

/**
 * What the cashier expects to owe for the draft: the server estimate's
 * `added_charge_vnd` when present, otherwise the local menu subtotal. Never
 * derives totals by subtracting estimate discount lines.
 */
export function draftExpectedChargeVnd(draft: SalesOrderDraftResponse | null | undefined): number {
  const estimate = draft?.estimate;
  if (estimate && typeof estimate.added_charge_vnd === "number") {
    return estimate.added_charge_vnd;
  }
  return calculateDraftSubtotal(draft?.items);
}
