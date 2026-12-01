import { useState, type ReactElement } from "react";
import type { InventoryRecipeResponse } from "@/api/generated/models";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { BTN_PRIMARY, FormAlert } from "@/features/staff/components/toggle-enabled-dialog";
import { cn } from "@/lib/utils";
import { useIngredients, useInventoryCommands } from "../api/use-inventory";
import { costLookup, indexIngredients, type IngredientRow } from "../lib/ingredients";
import { batchPreviewCost, batchYieldError, checkDraft, draftFromRecipe, isDraftValid, type DraftLine } from "../lib/recipe-draft";
import { formatQty, formatUnitCost, parseDecimal, round3, unitLabel } from "../lib/units";
import { SheetSection } from "./ingredient-sections";
import { RecipeLinesEditor } from "./recipe-lines-editor";

export function BatchCostSummary({ stockUnit, unitCost }: { stockUnit: string; unitCost: number | null }): ReactElement {
  return (
    <p className="text-sm font-semibold text-slate-700 dark:text-foreground">
      {unitCost === null
        ? "Chưa tính được giá: cần sản lượng mẻ và giá của mọi nguyên liệu thô trong mẻ."
        : `≈ ${formatUnitCost(unitCost)}/${unitLabel(stockUnit)}`}
    </p>
  );
}

/** A prepared Ingredient's Batch Recipe: raw lines only, and a yield (spec §3.3). */
export function BatchRecipeSection({ row, recipe }: { row: IngredientRow; recipe: InventoryRecipeResponse | null }): ReactElement {
  const { rows: ingredients, isPending } = useIngredients();
  const { setBatchRecipe } = useInventoryCommands();
  const [lines, setLines] = useState<DraftLine[]>(() => draftFromRecipe(recipe));
  const [yieldText, setYieldText] = useState(() => (typeof recipe?.yield_quantity === "number" ? formatQty(recipe.yield_quantity) : ""));
  const [attempted, setAttempted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (isPending) {
    return (
      <SheetSection title="Mẻ chế biến">
        <p className="text-sm text-slate-500">Đang tải…</p>
      </SheetSection>
    );
  }

  const check = checkDraft(lines, "batch", indexIngredients(ingredients));
  const yieldQty = parseDecimal(yieldText);
  const yieldValue = yieldQty === null ? 0 : round3(yieldQty);
  const yieldError = lines.length > 0 ? batchYieldError(yieldText, yieldValue) : null;
  const unitCost = batchPreviewCost(check, yieldValue, costLookup(ingredients));
  const stock = unitLabel(row.stockUnit);

  const save = async () => {
    setAttempted(true);
    if (!isDraftValid(check) || yieldError) return;
    setBusy(true);
    setError(null);
    const result = await setBatchRecipe(row.id, lines.length > 0 ? yieldValue : 0, check.inputs);
    setBusy(false);
    if (!result.ok) setError(result.message);
  };

  return (
    <SheetSection title="Mẻ chế biến" hint="Nguyên liệu thô cho một mẻ, và mẻ đó làm ra được bao nhiêu. Để trống để xoá mẻ.">
      <RecipeLinesEditor lines={lines} mode="batch" ingredients={ingredients} errors={attempted ? check.errors : {}} onChange={setLines} />
      <label className="flex flex-wrap items-center gap-2 text-sm font-semibold text-slate-700 dark:text-foreground">
        Một mẻ làm ra
        <input
          aria-label="Sản lượng mẻ"
          inputMode="decimal"
          value={yieldText}
          onChange={(e) => setYieldText(e.target.value)}
          className={cn(INPUT_CLASS, "w-28 font-mono")}
        />
        {stock}
      </label>
      {attempted && yieldError && (
        <p role="alert" className="text-2xs font-semibold text-rose-600">
          {yieldError}
        </p>
      )}
      <BatchCostSummary stockUnit={row.stockUnit} unitCost={unitCost} />
      <FormAlert message={attempted ? (check.formError ?? error) : error} />
      <button type="button" disabled={busy} onClick={() => void save()} className={BTN_PRIMARY}>
        {busy ? "Đang lưu…" : "Lưu mẻ chế biến"}
      </button>
    </SheetSection>
  );
}
