import type { ReactElement } from "react";
import { cn, formatVND } from "@/lib/utils";
import { bareSizeName, formatPct, statusBadge, type CostingCategory, type CostingItem, type CostingRow, type CostingSummary, type StatusBadge } from "../lib/costing";

export const IGNORED_RECIPE_NOTE = "Món đã có size nên công thức cũ của món bị bỏ qua. Sao chép sang từng size rồi xoá.";

const CELL = "px-4 py-2.5";
const NUM = "px-4 py-2.5 text-right font-mono text-slate-800 dark:text-foreground";

export function StatusPill({ badge }: { badge: StatusBadge }): ReactElement {
  return (
    <span
      className={cn(
        "rounded-full border px-2 py-0.5 text-2xs font-bold whitespace-nowrap",
        badge.tone === "amber"
          ? "border-amber-200 bg-amber-50 text-amber-800 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-300"
          : "border-slate-200 bg-slate-50 text-slate-600 dark:border-border dark:bg-muted dark:text-muted-foreground",
      )}
    >
      {badge.label}
    </span>
  );
}

export function CompleteMark(): ReactElement {
  return <span className="text-2xs font-bold text-emerald-700 dark:text-emerald-400">Đủ</span>;
}

export function CostingSummaryBar({ summary }: { summary: CostingSummary }): ReactElement {
  const chips = [
    `${summary.rows} món / size`,
    `${summary.noRecipe} chưa có công thức`,
    `${summary.missingCost} thiếu giá NL`,
    `${summary.pricedWithoutRecipe} topping có phụ thu chưa có công thức`,
  ];
  return (
    <div className="flex flex-wrap gap-2">
      {chips.map((c) => (
        <span key={c} className="rounded-full border border-slate-200 bg-card px-3 py-1 text-xs font-semibold text-slate-700 dark:border-border dark:text-foreground">
          {c}
        </span>
      ))}
    </div>
  );
}

export interface CostingTableProps {
  categories: CostingCategory[];
  onEdit?: (item: CostingItem, row: CostingRow) => void;
  onClearIgnored?: (item: CostingItem) => void;
}

/** The menu grouped by Category, one row per item or Size (spec §8.2). */
export function CostingTable({ categories, onEdit, onClearIgnored }: CostingTableProps): ReactElement {
  if (categories.length === 0) {
    return (
      <p className="rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-500 dark:border-border">
        Không có món phù hợp
      </p>
    );
  }
  return (
    <div className="space-y-4">
      {categories.map((category) => (
        <section key={category.id} className="overflow-x-auto rounded-2xl border border-slate-200 bg-card shadow-2xs dark:border-border">
          <h3 className="border-b border-slate-100 bg-slate-50 px-4 py-2.5 text-sm font-bold text-slate-800 dark:border-border dark:bg-muted/40 dark:text-foreground">
            {category.name}
          </h3>
          <table className="w-full text-left text-sm">
            <thead className="text-2xs font-bold text-slate-500">
              <tr>
                <th className={CELL}>Món</th>
                <th className={`${CELL} text-right`}>Giá bán</th>
                <th className={`${CELL} text-right`}>Giá vốn</th>
                <th className={`${CELL} text-right`}>Lãi</th>
                <th className={`${CELL} text-right`}>%</th>
                <th className={CELL}>Trạng thái</th>
                {onEdit && (
                  <th className={CELL}>
                    <span className="sr-only">Thao tác</span>
                  </th>
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 dark:divide-border">
              {category.items.map((item) => (
                <ItemRows key={item.menuItemId} item={item} onEdit={onEdit} onClearIgnored={onClearIgnored} />
              ))}
            </tbody>
          </table>
        </section>
      ))}
    </div>
  );
}

function ItemRows({
  item,
  onEdit,
  onClearIgnored,
}: {
  item: CostingItem;
  onEdit?: (item: CostingItem, row: CostingRow) => void;
  onClearIgnored?: (item: CostingItem) => void;
}): ReactElement {
  const sized = item.rows.some((r) => r.sizeName !== null);
  return (
    <>
      {sized && (
        <tr>
          <td colSpan={onEdit ? 7 : 6} className="px-4 pt-3 pb-1">
            <div className="text-sm font-bold text-slate-900 dark:text-foreground">{item.itemName}</div>
            {item.itemRecipeIgnored && (
              <div className="mt-1 flex flex-wrap items-center gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-1 text-2xs font-semibold text-amber-800 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-300">
                <span>{IGNORED_RECIPE_NOTE}</span>
                {onClearIgnored && (
                  <button type="button" onClick={() => onClearIgnored(item)} className="min-h-[48px] font-bold underline">
                    Xoá công thức cũ
                  </button>
                )}
              </div>
            )}
          </td>
        </tr>
      )}
      {item.rows.map((row) => (
        <CostingRowView
          key={row.key}
          row={row}
          label={row.sizeName ? `Size ${bareSizeName(row.sizeName)}` : item.itemName}
          indent={sized}
          onEdit={onEdit ? () => onEdit(item, row) : undefined}
        />
      ))}
    </>
  );
}

function CostingRowView({ row, label, indent, onEdit }: { row: CostingRow; label: string; indent: boolean; onEdit?: () => void }): ReactElement {
  const badge = statusBadge(row.status);
  const costed = row.status !== "NONE";
  return (
    <tr>
      <td className={cn(CELL, "font-semibold text-slate-800 dark:text-foreground", indent && "pl-8")}>{label}</td>
      <td className={NUM}>{formatVND(row.priceVnd)}</td>
      <td className={NUM}>{costed ? formatVND(row.costVnd) : "—"}</td>
      <td className={NUM}>{costed ? formatVND(row.marginVnd) : "—"}</td>
      <td className={NUM}>{costed ? formatPct(row.marginPct) : "—"}</td>
      <td className={CELL}>{badge ? <StatusPill badge={badge} /> : <CompleteMark />}</td>
      {onEdit && (
        <td className="px-4 py-2 text-right">
          <button
            type="button"
            onClick={onEdit}
            className="h-12 min-h-[48px] rounded-xl border border-slate-200 px-4 text-xs font-bold text-slate-700 hover:bg-slate-100 dark:border-border dark:text-foreground dark:hover:bg-muted"
          >
            Công thức
          </button>
        </td>
      )}
    </tr>
  );
}
