import type { ReactElement } from "react";
import { AlertTriangle, ChevronRight } from "lucide-react";
import { cn, formatVND } from "@/lib/utils";
import { KIND_LABEL } from "../lib/ingredients";
import { FEATURE_GAP_NOTICE, NO_STOCK_LABEL, OPENING_ACTION_LABEL, displayQuantity, movedLabel, type StockItem } from "../lib/stock";

const ROW_BUTTON =
  "inline-flex h-12 min-h-[48px] items-center gap-1 rounded-xl border border-border px-4 text-xs font-bold text-foreground hover:bg-muted";

export function FeatureGapBanner(): ReactElement {
  return (
    <p role="status" className="flex items-start gap-2 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs font-semibold text-warning">
      <AlertTriangle className="h-4 w-4 shrink-0" />
      {FEATURE_GAP_NOTICE}
    </p>
  );
}

/** Null without inventory.view_costs. */
export function StockSummary({ totalValueVnd }: { totalValueVnd: number | null }): ReactElement | null {
  if (totalValueVnd === null) return null;
  return (
    <p className="rounded-2xl border border-border bg-card px-4 py-3 text-sm font-semibold text-foreground shadow-2xs">
      {"Giá trị tồn kho: "}
      <span className="font-mono font-bold">{formatVND(totalValueVnd)}</span>{" "}
      <span className="text-xs font-normal text-muted-foreground">(chỉ tính NL có giá)</span>
    </p>
  );
}

function QuantityCell({ item }: { item: StockItem }): ReactElement {
  if (item.quantity === null) return <span className="text-xs font-semibold text-muted-foreground">{NO_STOCK_LABEL}</span>;
  const d = displayQuantity(item.quantity, item.stockUnit, item.units);
  return (
    <div className="font-mono">
      <div className="flex items-center gap-1.5">
        <span className={cn("text-sm font-bold", item.negative ? "text-destructive" : "text-foreground")}>{d.main}</span>
        {item.negative && <AlertTriangle aria-label="Tồn âm" className="h-4 w-4 text-destructive" />}
      </div>
      {d.approx && <div className="text-2xs text-muted-foreground">{d.approx}</div>}
    </div>
  );
}

export interface StockTableProps {
  items: StockItem[];
  now: Date;
  /** True when the caller can view costs. */
  showValue: boolean;
  onOpen: (item: StockItem) => void;
  onOpening: (item: StockItem) => void;
}

/** The Tồn kho segment (spec §7.1). */
export function StockTable({ items, now, showValue, onOpen, onOpening }: StockTableProps): ReactElement {
  if (items.length === 0) {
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
            <th className="px-4 py-3">Tồn kho</th>
            {showValue && <th className="px-4 py-3 text-right">Giá trị</th>}
            <th className="px-4 py-3">Cập nhật</th>
            <th className="px-4 py-3">
              <span className="sr-only">Thao tác</span>
            </th>
          </tr>
        </thead>
        <tbody className="divide-y divide-border">
          {items.map((item) => (
            <tr key={item.id} className={cn(item.negative && "bg-destructive-soft/40")}>
              <td className="px-4 py-3">
                <div className={cn("font-semibold", item.retired ? "text-muted-foreground" : "text-foreground")}>{item.name}</div>
                {item.retired && <span className="text-2xs font-bold text-muted-foreground">Ngừng dùng</span>}
              </td>
              <td className="px-4 py-3 text-foreground">{KIND_LABEL[item.kind]}</td>
              <td className="px-4 py-3">
                <QuantityCell item={item} />
              </td>
              {showValue && (
                <td className="px-4 py-3 text-right font-mono text-sm text-foreground">
                  {item.valueVnd === null ? "—" : formatVND(item.valueVnd)}
                </td>
              )}
              <td className="px-4 py-3 text-xs text-muted-foreground">{movedLabel(item.lastMovementAt, now)}</td>
              <td className="px-4 py-2 text-right">
                {item.quantity === null ? (
                  <button type="button" onClick={() => onOpening(item)} className={ROW_BUTTON}>
                    {OPENING_ACTION_LABEL}
                  </button>
                ) : (
                  <button type="button" onClick={() => onOpen(item)} className={ROW_BUTTON}>
                    Thẻ kho
                    <ChevronRight className="h-4 w-4" />
                  </button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
