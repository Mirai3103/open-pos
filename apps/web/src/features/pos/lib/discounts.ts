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
  /** A Charge Adjustment (cancellation, comp, withdrawal), not a Promotion. */
  isAdjustment?: boolean;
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

/** The Charge Adjustment kinds, worded as the rest of the app words them. */
const ADJUSTMENT_LABELS = [
  ["CANCELLATION", "Hủy món"],
  ["COMP", "Miễn tính tiền"],
  ["WITHDRAWAL", "Bỏ đợt chưa gửi bếp"],
] as const;

/**
 * Every row between "Tạm tính" and "Phải trả": item discounts as one total,
 * each bill discount, then Charge Adjustments by kind. The server keeps
 * `charge = base - discounts - adjustments` both before the lock (menu-price
 * adjustments, discounts recalculated on what stays) and after it (net-price
 * adjustments, discounts unchanged), so summing the stored amounts reconciles
 * either way. Nothing here computes a discount.
 */
export function summaryDeductions(
  checks: readonly (SalesCheckResponse | SalesCompletedSaleCheckResponse | null)[],
): DiscountLineItem[] {
  const discounts = checks.flatMap((check) => check?.discounts ?? []);
  const adjustments = checks.flatMap((check) => check?.charge_adjustments ?? []);
  const sum = (entries: readonly { amount_vnd?: number }[]) =>
    entries.reduce((total, entry) => total + (entry.amount_vnd ?? 0), 0);

  const rows = [
    { name: "Giảm giá món", amountVnd: sum(discounts.filter((d) => d.scope === "ITEM")) },
    ...discounts
      .filter((d) => d.scope === "BILL")
      .map((d) => ({ name: d.promotion_name ?? "", amountVnd: d.amount_vnd ?? 0 })),
    ...ADJUSTMENT_LABELS.map(([kind, name]) => ({
      name,
      amountVnd: sum(adjustments.filter((a) => a.kind === kind)),
      isAdjustment: true,
    })),
  ];
  return rows.filter((row) => row.amountVnd > 0);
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
