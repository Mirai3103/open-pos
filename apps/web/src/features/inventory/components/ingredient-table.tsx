import type { ReactElement } from "react";
import { ChevronRight } from "lucide-react";
import { cn, formatVND } from "@/lib/utils";
import { KIND_LABEL, costPerUnit, primaryUnit, type IngredientRow } from "../lib/ingredients";
import { formatUnitCost, unitLabel } from "../lib/units";

export const NO_COST_LABEL = "Chưa có giá";

export function NoCostBadge(): ReactElement {
  return (
    <span className="rounded-full border border-warning/30 bg-warning-soft px-2 py-0.5 text-2xs font-bold text-warning">
      {NO_COST_LABEL}
    </span>
  );
}

/** `muted` for a retired row; the no-cost badge keeps its warning tone. */
function CostCell({ row, muted = false }: { row: IngredientRow; muted?: boolean }): ReactElement {
  if (row.costPerStockUnit === null) return <NoCostBadge />;
  const unit = primaryUnit(row);
  const perUnit = unit ? costPerUnit(row, unit) : null;
  return (
    <div className="font-mono">
      <div className={cn("text-sm font-bold", muted ? "text-muted-foreground" : "text-foreground")}>{`${formatUnitCost(row.costPerStockUnit)}/${unitLabel(row.stockUnit)}`}</div>
      {unit && perUnit !== null && (
        <div className="text-2xs text-muted-foreground">{`${formatVND(perUnit)}/${unit.name}`}</div>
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
      <p className="rounded-2xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
        Chưa có nguyên liệu phù hợp
      </p>
    );
  }
  return (
    <div className="overflow-x-auto rounded-2xl border border-border bg-card shadow-2xs">
      <table className="w-full text-left text-sm">
        <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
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
        <tbody className="divide-y divide-border">
          {rows.map((row) => (
            <tr key={row.id}>
              <td className="px-4 py-3">
                <div className={cn("font-semibold", row.retired ? "text-muted-foreground" : "text-foreground")}>{row.name}</div>
                {row.retired && <span className="text-2xs font-bold text-muted-foreground">Ngừng dùng</span>}
              </td>
              <td className={cn("px-4 py-3", row.retired ? "text-muted-foreground" : "text-foreground")}>{KIND_LABEL[row.kind]}</td>
              <td className={cn("px-4 py-3 font-mono", row.retired ? "text-muted-foreground" : "text-foreground")}>{unitLabel(row.stockUnit)}</td>
              <td className="px-4 py-3 text-right">
                <CostCell row={row} muted={row.retired} />
              </td>
              {onOpen && (
                <td className="px-4 py-2 text-right">
                  <button
                    type="button"
                    onClick={() => onOpen(row)}
                    className="inline-flex h-12 min-h-[48px] items-center gap-1 rounded-xl border border-border px-4 text-xs font-bold text-foreground hover:bg-muted"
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
