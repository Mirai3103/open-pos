import { useState, type ReactElement } from "react";
import { Search, Trash2 } from "lucide-react";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { cn, formatVND } from "@/lib/utils";
import { KIND_LABEL, indexIngredients, optionsFor, pickable, type IngredientRow } from "../lib/ingredients";
import { addLine, draftLineCost, removeLine, updateLine, type DraftLine, type RecipeMode } from "../lib/recipe-draft";

export interface RecipeLinesEditorProps {
  lines: DraftLine[];
  mode: RecipeMode;
  ingredients: IngredientRow[];
  /** Keyed by ingredientId. */
  errors: Record<string, string>;
  onChange: (lines: DraftLine[]) => void;
}

/**
 * The shared line editor (spec §8.2): an ingredient picker that searches
 * Vietnamese-normalized names, a quantity, a unit picker limited to units that
 * convert, and the live cost of each line.
 */
export function RecipeLinesEditor({ lines, mode, ingredients, errors, onChange }: RecipeLinesEditorProps): ReactElement {
  const [query, setQuery] = useState("");
  const byId = indexIngredients(ingredients);
  const picks = query.trim()
    ? pickable(ingredients, { excludeIds: new Set(lines.map((l) => l.ingredientId)), rawOnly: mode === "batch", query })
    : [];

  return (
    <div className="space-y-3">
      {lines.length === 0 ? (
        <p className="text-xs text-slate-500">Chưa có nguyên liệu nào.</p>
      ) : (
        <ul className="space-y-2">
          {lines.map((line) => (
            <RecipeLineRow
              key={line.ingredientId}
              line={line}
              ingredient={byId.get(line.ingredientId)}
              mode={mode}
              error={errors[line.ingredientId]}
              cost={draftLineCost(line, mode, byId)}
              onChange={(patch) => onChange(updateLine(lines, line.ingredientId, patch))}
              onRemove={() => onChange(removeLine(lines, line.ingredientId))}
            />
          ))}
        </ul>
      )}
      <label className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-slate-300 bg-card px-3 dark:border-border">
        <Search className="h-4 w-4 text-slate-400" />
        <input
          aria-label="Thêm nguyên liệu"
          placeholder={mode === "batch" ? "Tìm nguyên liệu thô để thêm…" : "Tìm nguyên liệu để thêm…"}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="w-full bg-transparent text-sm outline-none"
        />
      </label>
      {query.trim() !== "" && (
        <PickerResults
          rows={picks}
          onPick={(row) => {
            onChange(addLine(lines, row));
            setQuery("");
          }}
        />
      )}
    </div>
  );
}

export function PickerResults({ rows, onPick }: { rows: IngredientRow[]; onPick: (row: IngredientRow) => void }): ReactElement {
  if (rows.length === 0) return <p className="text-xs text-slate-500">Không tìm thấy nguyên liệu phù hợp.</p>;
  return (
    <ul className="divide-y divide-slate-100 overflow-hidden rounded-xl border border-slate-200 dark:divide-border dark:border-border">
      {rows.map((r) => (
        <li key={r.id}>
          <button
            type="button"
            onClick={() => onPick(r)}
            className="flex min-h-[48px] w-full items-center justify-between gap-3 px-3 text-left text-sm hover:bg-emerald-50 dark:hover:bg-muted"
          >
            <span className="font-semibold text-slate-900 dark:text-foreground">{r.name}</span>
            <span className="text-2xs text-slate-500">{KIND_LABEL[r.kind]}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}

interface RecipeLineRowProps {
  line: DraftLine;
  ingredient: IngredientRow | undefined;
  mode: RecipeMode;
  error: string | undefined;
  cost: number | null;
  onChange: (patch: Partial<Pick<DraftLine, "quantity" | "unitKey">>) => void;
  onRemove: () => void;
}

function RecipeLineRow({ line, ingredient, mode, error, cost, onChange, onRemove }: RecipeLineRowProps): ReactElement {
  const name = ingredient?.name ?? "Nguyên liệu không còn";
  const options = ingredient ? optionsFor(ingredient) : [];
  return (
    <li className="space-y-1 rounded-xl border border-slate-200 p-2 dark:border-border">
      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-semibold text-slate-900 dark:text-foreground">{name}</div>
          {ingredient?.retired && <span className="text-2xs font-bold text-slate-500">Ngừng dùng</span>}
        </div>
        <input
          aria-label={`Số lượng ${name}`}
          inputMode="decimal"
          placeholder={mode === "delta" ? "+/−" : "0"}
          value={line.quantity}
          onChange={(e) => onChange({ quantity: e.target.value })}
          className={cn(INPUT_CLASS, "w-24 font-mono")}
        />
        <select
          aria-label={`Đơn vị ${name}`}
          value={line.unitKey}
          onChange={(e) => onChange({ unitKey: e.target.value })}
          className={cn(INPUT_CLASS, "w-auto")}
        >
          {options.map((o) => (
            <option key={o.key} value={o.key}>
              {o.label}
            </option>
          ))}
        </select>
        <span
          className="w-24 text-right font-mono text-xs font-bold text-slate-700 dark:text-foreground"
          title={cost === null ? "Chưa có giá" : undefined}
        >
          {cost === null ? "—" : formatVND(cost)}
        </span>
        <button
          type="button"
          aria-label={`Bỏ ${name}`}
          onClick={onRemove}
          className="flex h-12 w-12 min-w-[48px] items-center justify-center rounded-xl text-slate-400 hover:bg-rose-50 hover:text-rose-600"
        >
          <Trash2 className="h-4 w-4" />
        </button>
      </div>
      {error && (
        <p role="alert" className="text-2xs font-semibold text-rose-600">
          {error}
        </p>
      )}
    </li>
  );
}
