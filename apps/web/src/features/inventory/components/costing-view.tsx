import { useState, type ReactElement } from "react";
import { Search } from "lucide-react";
import { useSessionStore } from "@/stores/use-session-store";
import { useInventoryCommands, useMenuCosting } from "../api/use-inventory";
import {
  filterCosting,
  summarizeCosting,
  targetForOption,
  targetForRow,
  toCostingCategories,
  toOptionGroups,
  toPreparedRows,
  type CostingItem,
  type RecipeTarget,
} from "../lib/costing";
import { inventoryErrorMessage } from "../lib/errors";
import { CostingSummaryBar, CostingTable } from "./costing-table";
import { OptionCostingTable, PreparedCostingList } from "./option-costing";
import { ConfirmDeleteRecipePanel, RecipeSheet } from "./recipe-sheet";

/** Giá vốn thực đơn: current cost of the menu from current Recipes and costs (spec §7.1). */
export function CostingView(): ReactElement {
  const { costing, isPending, error, refetch } = useMenuCosting();
  const { setRecipe } = useInventoryCommands();
  const [query, setQuery] = useState("");
  const [target, setTarget] = useState<RecipeTarget | null>(null);
  const [clearing, setClearing] = useState<CostingItem | null>(null);
  const [clearBusy, setClearBusy] = useState(false);
  const [clearError, setClearError] = useState<string | null>(null);
  // GET/PUT /inventory/recipes and GET /inventory/ingredients need inventory.administer; the tab itself only needs view_costs.
  const canEdit = useSessionStore((s) => s.capabilities.includes("inventory.administer"));

  if (error) {
    return (
      <div role="alert" className="flex items-center justify-between rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive">
        {inventoryErrorMessage(error)}
        <button type="button" onClick={refetch} className="min-h-[48px] font-bold underline">
          Thử lại
        </button>
      </div>
    );
  }
  if (isPending || !costing) return <p className="p-8 text-center text-sm text-muted-foreground">Đang tải…</p>;

  const categories = toCostingCategories(costing.items);
  const groups = toOptionGroups(costing.options);

  /** Spec §3.4: the ignored item-level Recipe is deleted by sending no lines. */
  const clearIgnored = async (item: CostingItem) => {
    setClearBusy(true);
    setClearError(null);
    const result = await setRecipe("menu-item", item.menuItemId, []);
    setClearBusy(false);
    if (result.ok) setClearing(null);
    else setClearError(result.message);
  };

  return (
    <div className="space-y-6">
      <CostingSummaryBar summary={summarizeCosting(categories, groups)} />
      <label className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-input bg-card px-3 focus-within:border-ring focus-within:ring-2 focus-within:ring-ring">
        <Search className="h-4 w-4 text-muted-foreground" />
        <input
          aria-label="Tìm món"
          placeholder="Tìm món hoặc danh mục…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="w-full bg-transparent text-sm outline-none"
        />
      </label>
      <CostingTable
        categories={filterCosting(categories, query)}
        onEdit={canEdit ? (item, row) => setTarget(targetForRow(item, row)) : undefined}
        onClearIgnored={canEdit ? (item) => { setClearError(null); setClearing(item); } : undefined}
      />
      <OptionCostingTable groups={groups} onEdit={canEdit ? (o) => setTarget(targetForOption(o)) : undefined} />
      <PreparedCostingList rows={toPreparedRows(costing.prepared_ingredients)} />
      {canEdit && <RecipeSheet target={target} onClose={() => setTarget(null)} />}
      {canEdit && clearing && (
        <ConfirmDeleteRecipePanel
          name={clearing.itemName}
          busy={clearBusy}
          error={clearError}
          onConfirm={() => void clearIgnored(clearing)}
          onClose={() => setClearing(null)}
        />
      )}
    </div>
  );
}
