import type { InventoryRecipeLineInput, InventoryRecipeResponse } from "@/api/generated/models";
import { batchUnitCost, type CostOf, type StockLine } from "./compose";
import { optionsFor, type IngredientRow } from "./ingredients";
import {
  AMBIGUOUS_QUANTITY_ERROR,
  MAX_STOCK_QUANTITY,
  formatQty,
  isAmbiguousDecimal,
  parseDecimal,
  round2,
  round3,
  systemUnitKey,
  toStockQuantity,
  unitKeyOf,
} from "./units";

/** base: an item or Size Recipe; delta: a Modifier Option; batch: a Batch Recipe. */
export type RecipeMode = "base" | "delta" | "batch";

/** The `:owner_kind` path segment of /inventory/recipes (spec §6.2). */
export type RecipeOwnerKind = "menu-item" | "size" | "modifier-option";

export const MAX_RECIPE_LINES = 50;
export const MAX_LINE_QUANTITY = 100_000;

/** One editable line. At most one per Ingredient, so ingredientId is its key. */
export interface DraftLine {
  ingredientId: string;
  quantity: string;
  unitKey: string;
}

export function draftFromRecipe(res: InventoryRecipeResponse | null | undefined): DraftLine[] {
  return (res?.lines ?? []).map((l) => ({
    ingredientId: l.ingredient_id ?? "",
    quantity: typeof l.quantity === "number" ? formatQty(l.quantity) : "",
    unitKey: unitKeyOf(l),
  }));
}

export function addLine(lines: DraftLine[], ing: IngredientRow): DraftLine[] {
  if (lines.some((l) => l.ingredientId === ing.id)) return lines;
  return [...lines, { ingredientId: ing.id, quantity: "", unitKey: systemUnitKey(ing.stockUnit) }];
}

export function updateLine(lines: DraftLine[], ingredientId: string, patch: Partial<Pick<DraftLine, "quantity" | "unitKey">>): DraftLine[] {
  return lines.map((l) => (l.ingredientId === ingredientId ? { ...l, ...patch } : l));
}

export function removeLine(lines: DraftLine[], ingredientId: string): DraftLine[] {
  return lines.filter((l) => l.ingredientId !== ingredientId);
}

interface ResolvedLine {
  ingredient: IngredientRow;
  stockQty: number;
  input: InventoryRecipeLineInput;
}

function resolveLine(
  line: DraftLine,
  mode: RecipeMode,
  byId: ReadonlyMap<string, IngredientRow>,
): { ok: true; value: ResolvedLine } | { ok: false; error: string } {
  const ingredient = byId.get(line.ingredientId);
  if (!ingredient) return { ok: false, error: "Nguyên liệu không còn tồn tại." };
  if (mode === "batch" && ingredient.kind !== "RAW") return { ok: false, error: "Mẻ chế biến chỉ dùng nguyên liệu thô." };
  const parsed = parseDecimal(line.quantity);
  if (parsed === null) return { ok: false, error: isAmbiguousDecimal(line.quantity) ? AMBIGUOUS_QUANTITY_ERROR : "Nhập số lượng." };
  const quantity = round3(parsed);
  if (mode === "delta" && quantity === 0) return { ok: false, error: "Số lượng phải khác 0 (số âm để bớt)." };
  if (mode !== "delta" && quantity <= 0) return { ok: false, error: "Số lượng phải lớn hơn 0." };
  if (Math.abs(quantity) > MAX_LINE_QUANTITY) return { ok: false, error: "Số lượng tối đa 100000." };
  const unit = optionsFor(ingredient).find((o) => o.key === line.unitKey);
  if (!unit) return { ok: false, error: "Đơn vị không quy đổi được." };
  const stockQty = toStockQuantity(quantity, unit.factor);
  // prevalidateLines: |quantity| x factor must stay within MaxStockQuantity.
  if (Math.abs(quantity) * unit.factor > MAX_STOCK_QUANTITY) return { ok: false, error: "Số lượng quá lớn với đơn vị này." };
  return {
    ok: true,
    value: {
      ingredient,
      stockQty,
      input: { ingredient_id: ingredient.id, quantity, unit: unit.ref },
    },
  };
}

export interface DraftCheck {
  /** Request lines for the valid draft lines. */
  inputs: InventoryRecipeLineInput[];
  /** The valid lines in Stock Units, for the live cost. */
  stockLines: StockLine[];
  /** Keyed by ingredientId. */
  errors: Record<string, string>;
  formError: string | null;
}

/** Spec §3.3 to §3.5 and §9, checked before sending; the server re-checks. */
export function checkDraft(lines: readonly DraftLine[], mode: RecipeMode, byId: ReadonlyMap<string, IngredientRow>): DraftCheck {
  const check: DraftCheck = { inputs: [], stockLines: [], errors: {}, formError: null };
  for (const line of lines) {
    const resolved = resolveLine(line, mode, byId);
    if (resolved.ok) {
      check.inputs.push(resolved.value.input);
      check.stockLines.push({ ingredientId: resolved.value.ingredient.id, stockQty: resolved.value.stockQty });
    } else {
      check.errors[line.ingredientId] = resolved.error;
    }
  }
  if (lines.length > MAX_RECIPE_LINES) check.formError = `Tối đa ${MAX_RECIPE_LINES} nguyên liệu.`;
  return check;
}

/** SetBatchRecipe: a Batch Recipe with lines needs a yield in (0, MaxStockQuantity]. */
export function batchYieldError(text: string, value: number): string | null {
  if (isAmbiguousDecimal(text)) return AMBIGUOUS_QUANTITY_ERROR;
  if (value <= 0) return "Sản lượng mẻ phải lớn hơn 0.";
  if (value > MAX_STOCK_QUANTITY) return `Sản lượng mẻ tối đa ${formatQty(MAX_STOCK_QUANTITY)}.`;
  return null;
}

export function isDraftValid(check: DraftCheck): boolean {
  return check.formError === null && Object.keys(check.errors).length === 0;
}

/** The live cost of one line, or null when it is invalid or the Ingredient has no cost. */
export function draftLineCost(line: DraftLine, mode: RecipeMode, byId: ReadonlyMap<string, IngredientRow>): number | null {
  const resolved = resolveLine(line, mode, byId);
  if (!resolved.ok || resolved.value.ingredient.costPerStockUnit === null) return null;
  return round2(resolved.value.stockQty * resolved.value.ingredient.costPerStockUnit);
}

/**
 * The batch's cost per Stock Unit for the live preview (spec §3.2): only a
 * fully valid draft with a positive yield has one. A dropped invalid line must
 * never make the cost look complete, so anything else is null.
 */
export function batchPreviewCost(check: DraftCheck, yieldValue: number, costOf: CostOf): number | null {
  if (!isDraftValid(check) || yieldValue <= 0) return null;
  return batchUnitCost(check.stockLines, yieldValue, costOf);
}
