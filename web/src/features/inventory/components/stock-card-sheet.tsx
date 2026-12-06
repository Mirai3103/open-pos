import type { ReactElement } from "react";
import { SlidersHorizontal } from "lucide-react";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { FormAlert } from "@/features/staff/components/toggle-enabled-dialog";
import { cn } from "@/lib/utils";
import { useStockCard } from "../api/use-inventory";
import { inventoryErrorMessage } from "../lib/errors";
import type { StockItem } from "../lib/stock";
import type { CardRow, StockCardModel } from "../lib/stock-card";
import { RangePicker } from "./gross-profit-report";
import { usePeriod } from "./use-period";

const TONE: Record<CardRow["tone"], string> = { in: "text-success", out: "text-foreground", set: "text-primary" };

function Figure({ label, value }: { label: string; value: string }): ReactElement {
  return (
    <div className="flex-1 rounded-2xl border border-border bg-card p-3">
      <div className="text-xs font-semibold text-muted-foreground">{label}</div>
      <div className="mt-1 font-mono text-sm font-bold text-foreground">{value}</div>
    </div>
  );
}

/** The stock card body (spec §6.2, §7.1): opening, entries with a running balance, closing. */
export function StockCardPanel({ card, onAdjust }: { card: StockCardModel; onAdjust: () => void }): ReactElement {
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-stretch gap-2">
        <Figure label="Đầu kỳ" value={card.opening} />
        <Figure label="Cuối kỳ" value={card.closing} />
        <button
          type="button"
          onClick={onAdjust}
          className="flex h-12 min-h-[48px] items-center gap-2 self-center rounded-xl border border-border bg-card px-4 text-xs font-bold text-foreground hover:bg-muted"
        >
          <SlidersHorizontal className="h-4 w-4" />
          Điều chỉnh
        </button>
      </div>
      {card.rows.length === 0 ? (
        <p className="rounded-2xl border border-dashed border-border p-6 text-center text-xs text-muted-foreground">Không có biến động trong khoảng này.</p>
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-border">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-border bg-muted font-bold text-muted-foreground">
              <tr>
                <th className="px-3 py-2">Thời gian</th>
                <th className="px-3 py-2">Loại</th>
                <th className="px-3 py-2 text-right">Số lượng</th>
                <th className="px-3 py-2 text-right">Tồn</th>
                <th className="px-3 py-2">Ghi chú</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {card.rows.map((r) => (
                <tr key={r.key} className={cn(r.voided && "text-muted-foreground line-through")}>
                  <td className="px-3 py-2 font-mono whitespace-nowrap">{r.when}</td>
                  <td className="px-3 py-2 font-semibold">{r.label}</td>
                  <td className={cn("px-3 py-2 text-right font-mono font-bold whitespace-nowrap", !r.voided && TONE[r.tone])}>{r.quantityLabel}</td>
                  <td className="px-3 py-2 text-right font-mono whitespace-nowrap">{r.balanceLabel}</td>
                  <td className="px-3 py-2">
                    <div>{r.detail}</div>
                    {r.actor && <div className="text-2xs text-muted-foreground">{r.actor}</div>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function StockCardBody({ item, onAdjust }: { item: StockItem; onAdjust: () => void }): ReactElement {
  const { range, picker } = usePeriod("7d");
  const { card, isPending, isFetching, error, refetch } = useStockCard(item.id, range);
  return (
    <div className="space-y-4">
      <RangePicker {...picker} />
      {error ? (
        <div className="space-y-2">
          <FormAlert message={inventoryErrorMessage(error)} />
          <button type="button" onClick={refetch} className="min-h-[48px] text-sm font-bold text-foreground underline">
            Thử lại
          </button>
        </div>
      ) : !range ? null : isPending || !card ? (
        <p className="text-sm text-muted-foreground">Đang tải…</p>
      ) : (
        <div className={cn("transition-opacity", isFetching && "opacity-60")}>
          <StockCardPanel card={card} onAdjust={onAdjust} />
        </div>
      )}
    </div>
  );
}

/** Thẻ kho. The body is keyed by Ingredient so one card never shows while another loads. */
export function StockCardSheet({ item, onClose, onAdjust }: { item: StockItem | null; onClose: () => void; onAdjust: (item: StockItem) => void }): ReactElement {
  return (
    <Sheet
      open={item !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetContent side="right" className="w-full overflow-y-auto data-[side=right]:sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle className="text-lg font-bold">{item?.name ?? "Thẻ kho"}</SheetTitle>
          <SheetDescription>Thẻ kho: mọi lần nhập, nấu mẻ, điều chỉnh và bán hàng theo ngày.</SheetDescription>
        </SheetHeader>
        <div className="px-6 pb-6">{item && <StockCardBody key={item.id} item={item} onAdjust={() => onAdjust(item)} />}</div>
      </SheetContent>
    </Sheet>
  );
}
