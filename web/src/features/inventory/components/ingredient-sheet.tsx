import type { ReactElement } from "react";
import type { InventoryIngredientDetailResponse } from "@/api/generated/models";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { FormAlert } from "@/features/staff/components/toggle-enabled-dialog";
import { useIngredientDetail } from "../api/use-inventory";
import { inventoryErrorMessage } from "../lib/errors";
import { KIND_LABEL, toIngredientRow } from "../lib/ingredients";
import { formatUnitCost, unitLabel } from "../lib/units";
import { BatchRecipeSection } from "./batch-recipe-section";
import { CostSection, RenameSection, RetireSection, UnitsSection } from "./ingredient-sections";
import { NoCostBadge } from "./ingredient-table";

/** The Nguyên liệu detail sheet (spec §8.2). */
export function IngredientSheet({ ingredientId, onClose }: { ingredientId: string | null; onClose: () => void }): ReactElement {
  const { detail, isPending, error } = useIngredientDetail(ingredientId);
  const row = detail ? toIngredientRow(detail) : null;
  return (
    <Sheet
      open={ingredientId !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetContent side="right" className="w-full overflow-y-auto data-[side=right]:sm:max-w-xl">
        <SheetHeader>
          <SheetTitle className="text-lg font-bold">{row?.name ?? "Nguyên liệu"}</SheetTitle>
          {row && (
            <SheetDescription>
              {`${KIND_LABEL[row.kind]} · đơn vị kho ${unitLabel(row.stockUnit)} · `}
              {row.costPerStockUnit === null ? <NoCostBadge /> : `${formatUnitCost(row.costPerStockUnit)}/${unitLabel(row.stockUnit)}`}
            </SheetDescription>
          )}
        </SheetHeader>
        <div className="space-y-4 px-6 pb-6">
          {error ? (
            <FormAlert message={inventoryErrorMessage(error)} />
          ) : isPending || !detail ? (
            <p className="text-sm text-slate-500">Đang tải…</p>
          ) : (
            <IngredientDetailBody detail={detail} />
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

function IngredientDetailBody({ detail }: { detail: InventoryIngredientDetailResponse }): ReactElement {
  const row = toIngredientRow(detail);
  // Keys remount a section when the server's state changes, so a draft never
  // outlives the data it was built from (a saved unit gets its id, a rename sticks).
  const unitsKey = row.units.map((u) => `${u.id}:${u.name}:${u.stockQuantity}`).join("|");
  return (
    <>
      {row.retired && (
        <p className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-semibold text-slate-600 dark:border-border dark:bg-muted dark:text-muted-foreground">
          Nguyên liệu đã ngừng dùng. Công thức đang dùng vẫn giữ nguyên.
        </p>
      )}
      {!row.retired && <RenameSection key={row.name} row={row} />}
      {!row.retired && <UnitsSection key={unitsKey} row={row} />}
      {row.kind === "RAW" && <CostSection row={row} history={detail.cost_history ?? []} />}
      {row.kind === "PREPARED" && !row.retired && (
        <BatchRecipeSection key={JSON.stringify(detail.batch_recipe ?? null)} row={row} recipe={detail.batch_recipe ?? null} />
      )}
      {!row.retired && <RetireSection row={row} />}
    </>
  );
}
