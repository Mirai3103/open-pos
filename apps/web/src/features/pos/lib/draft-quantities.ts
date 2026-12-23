import type { SalesDraftItemResponse } from "@/api/generated/models";

/** How many of each menu item the drafted round holds, across all its lines. */
export function quantityByMenuItem(items: readonly SalesDraftItemResponse[]): Map<string, number> {
  const totals = new Map<string, number>();
  for (const item of items) {
    if (!item.menu_item_id) continue;
    totals.set(item.menu_item_id, (totals.get(item.menu_item_id) ?? 0) + (item.quantity ?? 1));
  }
  return totals;
}
