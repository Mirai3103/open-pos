import type { ReactElement } from "react";
import { ChevronRight } from "lucide-react";
import { formatVND } from "@/lib/utils";
import { KIND_LABEL, costPerUnit, primaryUnit, type IngredientRow } from "../lib/ingredients";
import { formatUnitCost, unitLabel } from "../lib/units";

export const NO_COST_LABEL = "Chưa có giá";

export function NoCostBadge(): ReactElement {
  return (
    <span className="rounded-full border border-amber-200 bg-amber-50 px-2 py-0.5 text-2xs font-bold text-amber-800 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-300">
      {NO_COST_LABEL}
    </span>
  );
}

function CostCell({ row }: { row: IngredientRow }): ReactElement {
  if (row.costPerStockUnit === null) return <NoCostBadge />;
  const unit = primaryUnit(row);
  const perUnit = unit ? costPerUnit(row, unit) : null;
  return (
    <div className="font-mono">
      <div className="text-sm font-bold text-slate-900 dark:text-foreground">{`${formatUnitCost(row.costPerStockUnit)}/${unitLabel(row.stockUnit)}`}</div>
      {unit && perUnit !== null && (
        <div className="text-2xs text-slate-500 dark:text-muted-foreground">{`${formatVND(perUnit)}/${unit.name}`}</div>
      )}
    </div>
  );
}

export interface IngredientTableProps {
  rows: IngredientRow[];
  onOpen?: (row: IngredientRow) => void;
}

export function IngredientTable({ rows, onOpen }: IngredientTableProps): ReactElement {
  if (rows.length === 0) {
    return (
      <p className="rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-500 dark:border-border">
        Chưa có nguyên liệu phù hợp
      </p>
    );
  }
  return (
    <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-card shadow-2xs dark:border-border">
      <table className="w-full text-left text-sm">
        <thead className="border-b border-slate-100 bg-slate-50 text-xs font-bold text-slate-500 dark:border-border dark:bg-muted/40">
          <tr>
            <th className="px-4 py-3">Nguyên liệu</th>
            <th className="px-4 py-3">Loại</th>
            <th className="px-4 py-3">Đơn vị kho</th>
            <th className="px-4 py-3 text-right">Giá vốn</th>
            {onOpen && (
              <th className="px-4 py-3">
                <span className="sr-only">Thao tác</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100 dark:divide-border">
          {rows.map((row) => (
            <tr key={row.id} className={row.retired ? "opacity-60" : undefined}>
              <td className="px-4 py-3">
                <div className="font-semibold text-slate-900 dark:text-foreground">{row.name}</div>
                {row.retired && <span className="text-2xs font-bold text-slate-500">Ngừng dùng</span>}
              </td>
              <td className="px-4 py-3 text-slate-700 dark:text-foreground">{KIND_LABEL[row.kind]}</td>
              <td className="px-4 py-3 font-mono text-slate-700 dark:text-foreground">{unitLabel(row.stockUnit)}</td>
              <td className="px-4 py-3 text-right">
                <CostCell row={row} />
              </td>
              {onOpen && (
                <td className="px-4 py-2 text-right">
                  <button
                    type="button"
                    onClick={() => onOpen(row)}
                    className="inline-flex h-12 min-h-[48px] items-center gap-1 rounded-xl border border-slate-200 px-4 text-xs font-bold text-slate-700 hover:bg-slate-100 dark:border-border dark:text-foreground dark:hover:bg-muted"
                  >
                    Chi tiết
                    <ChevronRight className="h-4 w-4" />
                  </button>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
