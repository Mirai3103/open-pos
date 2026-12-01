import type { ReactElement } from "react";
import { formatVND } from "@/lib/utils";
import { formatSignedVND, optionBadge, type OptionGroup, type OptionRow, type PreparedRow } from "../lib/costing";
import { formatUnitCost, unitLabel } from "../lib/units";
import { CompleteMark, StatusPill } from "./costing-table";
import { NoCostBadge } from "./ingredient-table";

export const PRICED_WITHOUT_RECIPE = "Có phụ thu nhưng chưa có công thức";

const NUM = "px-4 py-2.5 text-right font-mono text-slate-800 dark:text-foreground";

/** "Topping / Tuỳ chọn" (spec §8.2): each Option's surcharge against its cost delta. */
export function OptionCostingTable({ groups, onEdit }: { groups: OptionGroup[]; onEdit?: (o: OptionRow) => void }): ReactElement {
  return (
    <section className="space-y-3">
      <div>
        <h2 className="text-base font-bold text-slate-900 dark:text-foreground">Topping / Tuỳ chọn</h2>
        <p className="text-xs text-slate-500 dark:text-muted-foreground">
          Công thức của topping là phần cộng thêm (số dương) hoặc bớt đi (số âm) so với công thức của món, áp dụng cho mọi size.
        </p>
      </div>
      {groups.length === 0 ? (
        <p className="text-sm text-slate-500">Chưa có topping hoặc tuỳ chọn.</p>
      ) : (
        groups.map((group) => (
          <div key={group.id} className="overflow-x-auto rounded-2xl border border-slate-200 bg-card shadow-2xs dark:border-border">
            <h3 className="border-b border-slate-100 bg-slate-50 px-4 py-2.5 text-sm font-bold text-slate-800 dark:border-border dark:bg-muted/40 dark:text-foreground">
              {group.name}
            </h3>
            <table className="w-full text-left text-sm">
              <thead className="text-2xs font-bold text-slate-500">
                <tr>
                  <th className="px-4 py-2">Tuỳ chọn</th>
                  <th className="px-4 py-2 text-right">Phụ thu</th>
                  <th className="px-4 py-2 text-right">Chênh giá vốn</th>
                  <th className="px-4 py-2">Trạng thái</th>
                  {onEdit && (
                    <th className="px-4 py-2">
                      <span className="sr-only">Thao tác</span>
                    </th>
                  )}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-border">
                {group.options.map((o) => {
                  const badge = optionBadge(o);
                  return (
                    <tr key={o.id}>
                      <td className="px-4 py-2.5 font-semibold text-slate-800 dark:text-foreground">{o.name}</td>
                      <td className={NUM}>{formatVND(o.surchargeVnd)}</td>
                      <td className={NUM}>{o.hasRecipe ? formatSignedVND(o.costDeltaVnd) : "—"}</td>
                      <td className="px-4 py-2.5">
                        {badge ? (
                          <StatusPill badge={badge} />
                        ) : o.hasRecipe ? (
                          <CompleteMark />
                        ) : (
                          <span className="text-2xs text-slate-500">Không đổi công thức</span>
                        )}
                      </td>
                      {onEdit && (
                        <td className="px-4 py-2 text-right">
                          <button
                            type="button"
                            onClick={() => onEdit(o)}
                            className="h-12 min-h-[48px] rounded-xl border border-slate-200 px-4 text-xs font-bold text-slate-700 hover:bg-slate-100 dark:border-border dark:text-foreground dark:hover:bg-muted"
                          >
                            Công thức
                          </button>
                        </td>
                      )}
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        ))
      )}
    </section>
  );
}

export function PreparedCostingList({ rows }: { rows: PreparedRow[] }): ReactElement | null {
  if (rows.length === 0) return null;
  return (
    <section className="space-y-3">
      <h2 className="text-base font-bold text-slate-900 dark:text-foreground">Bán thành phẩm</h2>
      <ul className="divide-y divide-slate-100 rounded-2xl border border-slate-200 bg-card dark:divide-border dark:border-border">
        {rows.map((p) => (
          <li key={p.id} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
            <span className="font-semibold text-slate-800 dark:text-foreground">{p.name}</span>
            {p.costPerStockUnit === null ? (
              <NoCostBadge />
            ) : (
              <span className="font-mono font-bold text-slate-900 dark:text-foreground">{`${formatUnitCost(p.costPerStockUnit)}/${unitLabel(p.stockUnit)}`}</span>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
