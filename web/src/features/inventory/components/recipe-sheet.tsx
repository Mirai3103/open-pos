import { useState, type ReactElement } from "react";
import { Copy } from "lucide-react";
import type { InventoryRecipeResponse } from "@/api/generated/models";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { BTN_DANGER, BTN_PRIMARY, BTN_SECONDARY, FormAlert, ModalShell } from "@/features/staff/components/toggle-enabled-dialog";
import { cn, formatVND } from "@/lib/utils";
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

function Figure({ label, value, loss = false }: { label: string; value: string; loss?: boolean }): ReactElement {
  return (
    <div className="rounded-xl border border-border px-3 py-2">
      <div className="text-2xs font-bold text-muted-foreground">{label}</div>
      <div className={cn("font-mono text-sm font-bold", loss ? "text-destructive" : "text-foreground")}>{value}</div>
    </div>
  );
}

/** Live cost of the Recipe being edited. The server's costing stays authoritative. */
export function RecipeCostSummary({ mode, priceVnd, costVnd, complete, hasLines, draftInvalid = false }: RecipeCostSummaryProps): ReactElement {
  const costed = hasLines && !draftInvalid;
  const loss = costed && mode === "base" && priceVnd - costVnd < 0;
  return (
    <div className="space-y-2">
      {mode === "base" ? (
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Figure label="Giá bán" value={formatVND(priceVnd)} />
          <Figure label="Giá vốn" value={costed ? formatVND(costVnd) : "—"} />
          <Figure label="Lãi" value={costed ? formatVND(priceVnd - costVnd) : "—"} loss={loss} />
          <Figure label="%" value={costed ? formatPct(marginPct(priceVnd, costVnd)) : "—"} loss={loss} />
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-2">
          <Figure label="Phụ thu" value={formatVND(priceVnd)} />
          <Figure label="Chênh giá vốn" value={costed ? formatSignedVND(costVnd) : "—"} />
        </div>
      )}
      {!hasLines && mode === "base" && <p className="text-xs font-semibold text-muted-foreground">Chưa có công thức</p>}
      {draftInvalid && <p className="text-xs font-semibold text-muted-foreground">Sửa các dòng chưa hợp lệ để xem giá vốn.</p>}
      {costed && !complete && (
        <p className="rounded-lg border border-warning/30 bg-warning-soft px-3 py-2 text-xs font-semibold text-warning">
          {mode === "base" ? "Thiếu giá nguyên liệu: giá vốn đang thấp hơn thực tế." : "Thiếu giá nguyên liệu: chênh lệch giá vốn chưa đầy đủ."}
        </p>
      )}
    </div>
  );
}

export interface ConfirmDeleteRecipePanelProps {
  /** What the Recipe belongs to: a menu item, size or topping name. */
  name: string;
  busy: boolean;
  error: string | null;
  onConfirm: () => void;
  onClose: () => void;
}

/** Confirmation before a Recipe is deleted: there is no backfill, so past sales stay without cost. */
export function ConfirmDeleteRecipePanel({ name, busy, error, onConfirm, onClose }: ConfirmDeleteRecipePanelProps): ReactElement {
  return (
    <ModalShell labelledBy="delete-recipe-title">
      <div>
        <h2 id="delete-recipe-title" className="text-base font-bold text-foreground">
          {`Xoá công thức “${name}”?`}
        </h2>
        <p className="mt-1 text-xs text-muted-foreground">
          Các món bán trước khi nhập lại công thức sẽ không có giá vốn.
        </p>
      </div>
      <FormAlert message={error} />
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onClose} disabled={busy} className={BTN_SECONDARY}>
          Hủy bỏ
        </button>
        <button type="button" onClick={onConfirm} disabled={busy} className={BTN_DANGER}>
          {busy ? "Đang xoá…" : "Xoá công thức"}
        </button>
      </div>
    </ModalShell>
  );
}

/** The recipe editor (spec §8.2) for a Menu Item without Sizes, a Size, or a Topping delta. */
export function RecipeSheet({ target, onClose }: { target: RecipeTarget | null; onClose: () => void }): ReactElement {
  const { recipe, isPending, error } = useRecipe(target);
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
          ) : !target || isPending || !recipe ? (
            <p className="text-sm text-muted-foreground">Đang tải…</p>
          ) : (
            <RecipeEditorLoader key={`${target.ownerKind}:${target.ownerId}`} target={target} recipe={recipe} onSaved={onClose} />
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

function RecipeEditorLoader({ target, recipe, onSaved }: { target: RecipeTarget; recipe: InventoryRecipeResponse; onSaved: () => void }): ReactElement {
  const { rows: ingredients, isPending } = useIngredients();
  if (isPending) return <p className="text-sm text-muted-foreground">Đang tải…</p>;
  return <RecipeEditorBody target={target} recipe={recipe} ingredients={ingredients} onSaved={onSaved} />;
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
  const [confirmingDelete, setConfirmingDelete] = useState(false);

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
            <button type="button" disabled={busy} onClick={() => setConfirmingDelete(true)} className={BTN_SECONDARY}>
              Xoá công thức
            </button>
          )}
        </div>
        <button type="button" disabled={busy || lines.length === 0} onClick={() => void save(false)} className={BTN_PRIMARY}>
          {busy ? "Đang lưu…" : "Lưu công thức"}
        </button>
      </div>
      {confirmingDelete && (
        <ConfirmDeleteRecipePanel
          name={target.title}
          busy={busy}
          error={error}
          onConfirm={() => void save(true)}
          onClose={() => {
            setConfirmingDelete(false);
            setError(null);
          }}
        />
      )}
    </>
  );
}
