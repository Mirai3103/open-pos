import { useState, type ReactElement } from "react";
import { Search } from "lucide-react";
import { FormAlert } from "@/features/staff/components/toggle-enabled-dialog";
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
import { RecipeSheet } from "./recipe-sheet";

/** Giá vốn thực đơn: current cost of the menu from current Recipes and costs (spec §7.1). */
export function CostingView(): ReactElement {
  const { costing, isPending, error, refetch } = useMenuCosting();
  const { setRecipe } = useInventoryCommands();
  const [query, setQuery] = useState("");
  const [target, setTarget] = useState<RecipeTarget | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  if (error) {
    return (
      <div role="alert" className="flex items-center justify-between rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
        {inventoryErrorMessage(error)}
        <button type="button" onClick={refetch} className="min-h-[48px] font-bold underline">
          Thử lại
        </button>
      </div>
    );
  }
  if (isPending || !costing) return <p className="p-8 text-center text-sm text-slate-500">Đang tải…</p>;

  const categories = toCostingCategories(costing.items);
  const groups = toOptionGroups(costing.options);

  /** Spec §3.4: the ignored item-level Recipe is deleted by sending no lines. */
  const clearIgnored = async (item: CostingItem) => {
    setActionError(null);
    const result = await setRecipe("menu-item", item.menuItemId, []);
    if (!result.ok) setActionError(result.message);
  };

  return (
    <div className="space-y-6">
      <CostingSummaryBar summary={summarizeCosting(categories, groups)} />
      <label className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-slate-300 bg-card px-3 dark:border-border">
        <Search className="h-4 w-4 text-slate-400" />
        <input
          aria-label="Tìm món"
          placeholder="Tìm món hoặc danh mục…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="w-full bg-transparent text-sm outline-none"
        />
      </label>
      <FormAlert message={actionError} />
      <CostingTable
        categories={filterCosting(categories, query)}
        onEdit={(item, row) => setTarget(targetForRow(item, row))}
        onClearIgnored={(item) => void clearIgnored(item)}
      />
      <OptionCostingTable groups={groups} onEdit={(o) => setTarget(targetForOption(o))} />
      <PreparedCostingList rows={toPreparedRows(costing.prepared_ingredients)} />
      <RecipeSheet target={target} onClose={() => setTarget(null)} />
    </div>
  );
}
