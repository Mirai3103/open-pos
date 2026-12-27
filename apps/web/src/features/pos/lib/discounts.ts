import type {
  SalesCheckResponse,
  SalesCompletedSaleCheckResponse,
  SalesDraftEstimateResponse,
  SalesOrderDraftResponse,
} from "@/api/generated/models";
import { calculateDraftSubtotal } from "./pricing";

export interface DiscountLineItem {
  name: string;
  amountVnd: number;
}

type CheckWithDiscounts =
  | SalesCheckResponse
  | SalesCompletedSaleCheckResponse
  | null
  | undefined;

/**
 * Item-scope discounts allocated to a single Charge Allocation on the Check.
 */
export function itemDiscounts(check: SalesCheckResponse | null, allocationId: string): DiscountLineItem[];
export function itemDiscounts(
  check: SalesCompletedSaleCheckResponse | null,
  allocationId: string,
): DiscountLineItem[];
export function itemDiscounts(check: CheckWithDiscounts, allocationId: string): DiscountLineItem[] {
  if (!check || !allocationId) return [];
  const out: DiscountLineItem[] = [];
  for (const discount of check.discounts ?? []) {
    if (discount.scope !== "ITEM") continue;
    let sum = 0;
    for (const share of discount.allocations ?? []) {
      if (share.charge_allocation_id === allocationId) {
        sum += share.amount_vnd ?? 0;
      }
    }
    if (sum > 0) {
      out.push({ name: discount.promotion_name ?? "", amountVnd: sum });
    }
  }
  return out;
}

/**
 * Bill-scope discounts applied to the Check.
 */
export function billDiscounts(check: SalesCheckResponse | null): DiscountLineItem[];
export function billDiscounts(check: SalesCompletedSaleCheckResponse | null): DiscountLineItem[];
export function billDiscounts(check: CheckWithDiscounts): DiscountLineItem[] {
  if (!check) return [];
  const out: DiscountLineItem[] = [];
  for (const discount of check.discounts ?? []) {
    if (discount.scope !== "BILL") continue;
    const amountVnd = discount.amount_vnd ?? 0;
    if (amountVnd > 0) {
      out.push({ name: discount.promotion_name ?? "", amountVnd });
    }
  }
  return out;
}

/**
 * True when the Check carries at least one positive discount line.
 */
export function checkHasDiscounts(check: CheckWithDiscounts): boolean {
  return (check?.discounts ?? []).some((discount) => (discount.amount_vnd ?? 0) > 0);
}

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
