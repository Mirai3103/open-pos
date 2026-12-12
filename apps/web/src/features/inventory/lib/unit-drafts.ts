import type { InventoryIngredientUnitInput } from "@/api/generated/models";
import { normalizeName } from "./ingredients";
import { AMBIGUOUS_QUANTITY_ERROR, formatQty, isAmbiguousDecimal, parseDecimal, round3, type OwnUnit } from "./units";

export const MAX_UNIT_NAME = 40;
export const MAX_UNIT_STOCK_QUANTITY = 1_000_000;

/** One row of the Ingredient Units editor; id is null for a unit not yet saved. */
export interface UnitDraft {
  key: string;
  id: string | null;
  name: string;
  stockQuantity: string;
}

export function unitDraftsFrom(units: readonly OwnUnit[]): UnitDraft[] {
  return units.map((u) => ({ key: u.id, id: u.id, name: u.name, stockQuantity: formatQty(u.stockQuantity) }));
}

export function newUnitDraft(seq: number): UnitDraft {
  return { key: `new-${seq}`, id: null, name: "", stockQuantity: "" };
}

/** The replace-all set for PUT /inventory/ingredients/:id/units (spec §6.2). */
export function checkUnitDrafts(drafts: readonly UnitDraft[]): {
  inputs: InventoryIngredientUnitInput[];
  errors: Record<string, string>;
} {
  const inputs: InventoryIngredientUnitInput[] = [];
  const errors: Record<string, string> = {};
  const seen = new Set<string>();
  for (const d of drafts) {
    const name = normalizeName(d.name);
    const qty = parseDecimal(d.stockQuantity);
    const stockQuantity = qty === null ? 0 : round3(qty);
    if (name === "") errors[d.key] = "Nhập tên đơn vị.";
    else if ([...name].length > MAX_UNIT_NAME) errors[d.key] = `Tên tối đa ${MAX_UNIT_NAME} ký tự.`;
    else if (seen.has(name.toLowerCase())) errors[d.key] = "Tên đơn vị bị trùng.";
    else if (isAmbiguousDecimal(d.stockQuantity)) errors[d.key] = AMBIGUOUS_QUANTITY_ERROR;
    else if (stockQuantity <= 0) errors[d.key] = "Số lượng quy đổi phải lớn hơn 0.";
    else if (stockQuantity > MAX_UNIT_STOCK_QUANTITY) errors[d.key] = "Số lượng quy đổi tối đa 1000000.";
    if (name !== "") seen.add(name.toLowerCase());
    if (!errors[d.key]) inputs.push(d.id ? { id: d.id, name, stock_quantity: stockQuantity } : { name, stock_quantity: stockQuantity });
  }
  return { inputs, errors };
}
