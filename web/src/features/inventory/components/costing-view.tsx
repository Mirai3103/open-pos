import { useState, type ReactElement } from "react";
import { Search } from "lucide-react";
import { useMenuCosting } from "../api/use-inventory";
import { filterCosting, summarizeCosting, toCostingCategories, toOptionGroups, toPreparedRows } from "../lib/costing";
import { inventoryErrorMessage } from "../lib/errors";
import { CostingSummaryBar, CostingTable } from "./costing-table";
import { OptionCostingTable, PreparedCostingList } from "./option-costing";

/** Giá vốn thực đơn: current cost of the menu from current Recipes and costs (spec §7.1). */
export function CostingView(): ReactElement {
  const { costing, isPending, error, refetch } = useMenuCosting();
  const [query, setQuery] = useState("");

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
      <CostingTable categories={filterCosting(categories, query)} />
      <OptionCostingTable groups={groups} />
      <PreparedCostingList rows={toPreparedRows(costing.prepared_ingredients)} />
    </div>
  );
}
