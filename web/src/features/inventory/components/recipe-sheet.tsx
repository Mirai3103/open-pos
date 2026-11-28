import { useState, type ReactElement } from "react";
import { Copy } from "lucide-react";
import type { InventoryRecipeResponse } from "@/api/generated/models";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { BTN_PRIMARY, BTN_SECONDARY, FormAlert } from "@/features/staff/components/toggle-enabled-dialog";
import { formatVND } from "@/lib/utils";
import { fetchRecipe, useIngredients, useInventoryCommands, useRecipe } from "../api/use-inventory";
import { compose, costDelta } from "../lib/compose";
import { formatPct, formatSignedVND, marginPct, type CopySource, type RecipeTarget } from "../lib/costing";
import { inventoryErrorMessage } from "../lib/errors";
import { costLookup, indexIngredients, type IngredientRow } from "../lib/ingredients";
import { checkDraft, draftFromRecipe, isDraftValid, type DraftLine } from "../lib/recipe-draft";
import { RecipeLinesEditor } from "./recipe-lines-editor";

export interface RecipeCostSummaryProps {
  mode: "base" | "delta";
  priceVnd: number;
  costVnd: number;
  complete: boolean;
  hasLines: boolean;
  /** The draft has lines that cannot be costed yet; no figure is shown rather than one that drops them. */
  draftInvalid?: boolean;
}

function Figure({ label, value }: { label: string; value: string }): ReactElement {
  return (
    <div className="rounded-xl border border-slate-200 px-3 py-2 dark:border-border">
      <div className="text-2xs font-bold text-slate-500">{label}</div>
      <div className="font-mono text-sm font-bold text-slate-900 dark:text-foreground">{value}</div>
    </div>
  );
}

/** Live cost of the Recipe being edited. The server's costing stays authoritative. */
export function RecipeCostSummary({ mode, priceVnd, costVnd, complete, hasLines, draftInvalid = false }: RecipeCostSummaryProps): ReactElement {
  const costed = hasLines && !draftInvalid;
  return (
    <div className="space-y-2">
      {mode === "base" ? (
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Figure label="Giá bán" value={formatVND(priceVnd)} />
          <Figure label="Giá vốn" value={costed ? formatVND(costVnd) : "—"} />
          <Figure label="Lãi" value={costed ? formatVND(priceVnd - costVnd) : "—"} />
          <Figure label="%" value={costed ? formatPct(marginPct(priceVnd, costVnd)) : "—"} />
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-2">
          <Figure label="Phụ thu" value={formatVND(priceVnd)} />
          <Figure label="Chênh giá vốn" value={costed ? formatSignedVND(costVnd) : "—"} />
        </div>
      )}
      {!hasLines && mode === "base" && <p className="text-xs font-semibold text-slate-500">Chưa có công thức</p>}
      {draftInvalid && <p className="text-xs font-semibold text-slate-500">Sửa các dòng chưa hợp lệ để xem giá vốn.</p>}
      {costed && !complete && (
        <p className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs font-semibold text-amber-800 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-300">
          Thiếu giá nguyên liệu: giá vốn đang thấp hơn thực tế.
        </p>
      )}
    </div>
  );
}

/** The recipe editor (spec §8.2) for a Menu Item without Sizes, a Size, or a Topping delta. */
export function RecipeSheet({ target, onClose }: { target: RecipeTarget | null; onClose: () => void }): ReactElement {
  const { recipe, isPending, error } = useRecipe(target);
  const { rows: ingredients, isPending: ingredientsPending } = useIngredients();
  return (
    <Sheet
      open={target !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetContent side="right" className="w-full overflow-y-auto data-[side=right]:sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle className="text-lg font-bold">{target ? `Công thức: ${target.title}` : "Công thức"}</SheetTitle>
          {target && <SheetDescription>{target.subtitle}</SheetDescription>}
        </SheetHeader>
        <div className="space-y-4 px-6 pb-6">
          {error ? (
            <FormAlert message={inventoryErrorMessage(error)} />
          ) : !target || isPending || ingredientsPending || !recipe ? (
            <p className="text-sm text-slate-500">Đang tải…</p>
          ) : (
            <RecipeEditorBody key={`${target.ownerKind}:${target.ownerId}`} target={target} recipe={recipe} ingredients={ingredients} onSaved={onClose} />
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

function RecipeEditorBody({
  target,
  recipe,
  ingredients,
  onSaved,
}: {
  target: RecipeTarget;
  recipe: InventoryRecipeResponse;
  ingredients: IngredientRow[];
  onSaved: () => void;
}): ReactElement {
  const { setRecipe } = useInventoryCommands();
  const [lines, setLines] = useState<DraftLine[]>(() => draftFromRecipe(recipe));
  const [attempted, setAttempted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const check = checkDraft(lines, target.mode, indexIngredients(ingredients));
  const costOf = costLookup(ingredients);
  const live =
    target.mode === "base"
      ? (() => {
          const c = compose(check.stockLines, [], costOf);
          return { costVnd: c.totalVnd, complete: c.status !== "PARTIAL" };
        })()
      : costDelta(check.stockLines, costOf);
  const hadRecipe = (recipe.lines ?? []).length > 0;

  const copyFrom = async (source: CopySource) => {
    setError(null);
    try {
      setLines(draftFromRecipe(await fetchRecipe(source.ownerKind, source.ownerId)));
    } catch (err) {
      setError(inventoryErrorMessage(err));
    }
  };

  const save = async (clear: boolean) => {
    setAttempted(true);
    if (!clear && !isDraftValid(check)) return;
    setBusy(true);
    setError(null);
    const result = await setRecipe(target.ownerKind, target.ownerId, clear ? [] : check.inputs);
    setBusy(false);
    if (result.ok) onSaved();
    else setError(result.message);
  };

  return (
    <>
      <RecipeCostSummary
        mode={target.mode}
        priceVnd={target.priceVnd}
        costVnd={live.costVnd}
        complete={live.complete}
        hasLines={lines.length > 0}
        draftInvalid={!isDraftValid(check)}
      />
      {target.copySources.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {target.copySources.map((s) => (
            <button key={`${s.ownerKind}:${s.ownerId}`} type="button" onClick={() => void copyFrom(s)} className={BTN_SECONDARY}>
              <span className="flex items-center gap-2">
                <Copy className="h-4 w-4" />
                {s.label}
              </span>
            </button>
          ))}
        </div>
      )}
      <RecipeLinesEditor lines={lines} mode={target.mode} ingredients={ingredients} errors={attempted ? check.errors : {}} onChange={setLines} />
      <FormAlert message={attempted ? (check.formError ?? error) : error} />
      <div className="flex flex-wrap justify-between gap-2">
        <div>
          {hadRecipe && (
            <button type="button" disabled={busy} onClick={() => void save(true)} className={BTN_SECONDARY}>
              Xoá công thức
            </button>
          )}
        </div>
        <button type="button" disabled={busy || lines.length === 0} onClick={() => void save(false)} className={BTN_PRIMARY}>
          {busy ? "Đang lưu…" : "Lưu công thức"}
        </button>
      </div>
    </>
  );
}
