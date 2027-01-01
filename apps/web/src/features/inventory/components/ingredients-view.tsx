import { useState, type ReactElement } from "react";
import { Plus, Search } from "lucide-react";
import { useIngredients } from "../api/use-inventory";
import { inventoryErrorMessage } from "../lib/errors";
import { filterIngredients } from "../lib/ingredients";
import { CreateIngredientModal } from "./create-ingredient-modal";
import { IngredientSheet } from "./ingredient-sheet";
import { IngredientTable } from "./ingredient-table";

type CreateState = { open: false } | { open: true; key: number };

/** Nguyên liệu tab (spec §8.2). */
export function IngredientsView(): ReactElement {
  const { rows, isPending, error, refetch } = useIngredients();
  const [query, setQuery] = useState("");
  const [showRetired, setShowRetired] = useState(false);
  const [create, setCreate] = useState<CreateState>({ open: false });
  const [openId, setOpenId] = useState<string | null>(null);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={() => setCreate({ open: true, key: Date.now() })}
          className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl bg-primary px-5 text-sm font-bold text-primary-foreground hover:bg-primary-hover"
        >
          <Plus className="h-4 w-4" />
          Thêm nguyên liệu
        </button>
        <label className="flex h-12 min-h-[48px] flex-1 items-center gap-2 rounded-xl border border-input bg-card px-3 focus-within:border-ring focus-within:ring-2 focus-within:ring-ring">
          <Search className="h-4 w-4 text-muted-foreground" />
          <input
            aria-label="Tìm nguyên liệu"
            placeholder="Tìm theo tên…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full bg-transparent text-sm outline-none"
          />
        </label>
        <label className="flex min-h-[48px] items-center gap-2 text-sm font-semibold text-foreground">
          <input
            type="checkbox"
            checked={showRetired}
            onChange={(e) => setShowRetired(e.target.checked)}
            className="h-5 w-5 accent-primary"
          />
          Hiện nguyên liệu đã ngừng dùng
        </label>
      </div>

      {error ? (
        <div role="alert" className="flex items-center justify-between rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive">
          {inventoryErrorMessage(error)}
          <button type="button" onClick={refetch} className="min-h-[48px] font-bold underline">
            Thử lại
          </button>
        </div>
      ) : isPending ? (
        <p className="p-8 text-center text-sm text-muted-foreground">Đang tải…</p>
      ) : (
        <IngredientTable rows={filterIngredients(rows, query, showRetired)} onOpen={(row) => setOpenId(row.id)} />
      )}

      {create.open && (
        <CreateIngredientModal key={create.key} onClose={() => setCreate({ open: false })} onCreated={(row) => setOpenId(row.id)} />
      )}
      <IngredientSheet ingredientId={openId} onClose={() => setOpenId(null)} />
    </div>
  );
}
