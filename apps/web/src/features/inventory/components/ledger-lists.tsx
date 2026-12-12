import { useState, type ReactElement } from "react";
import type { InventoryProductionResponse, InventoryReceiptLineResponse, InventoryReceiptResponse } from "@/api/generated/models";
import { cn, formatDateTime, formatVND } from "@/lib/utils";
import { useProductions, useReceipts } from "../api/use-inventory";
import { inventoryErrorMessage } from "../lib/errors";
import { displayQuantity, type StockItem } from "../lib/stock";
import { formatQty, unitLabel } from "../lib/units";
import { RangePicker } from "./gross-profit-report";
import { usePeriod } from "./use-period";
import { VoidDialog, productionVoidTarget, receiptVoidTarget, type VoidTarget } from "./void-dialog";

const VOID_BUTTON =
  "h-12 min-h-[48px] rounded-xl border border-destructive/30 bg-destructive-soft/60 px-4 text-xs font-bold text-destructive hover:bg-destructive-soft";

const newestFirst = (a: string | undefined, b: string | undefined) => (b ?? "").localeCompare(a ?? "");

function VoidedBadge(): ReactElement {
  return <span className="rounded-full border border-destructive/30 bg-destructive-soft px-2 py-0.5 text-2xs font-bold text-destructive">Đã hủy</span>;
}

/** "4 lon" or "1 kg": the quantity as entered. */
function enteredQuantity(l: InventoryReceiptLineResponse): string {
  const unit = l.ingredient_unit_name ?? unitLabel(l.unit_code ?? l.stock_unit ?? "");
  return `${formatQty(l.quantity ?? 0)} ${unit}`;
}

/** Phiếu nhập (spec §7.1): by date bought, lines expandable. Amounts appear only with inventory.view_costs. */
export function ReceiptList({ receipts, onVoid }: { receipts: InventoryReceiptResponse[]; onVoid: (r: InventoryReceiptResponse) => void }): ReactElement {
  if (receipts.length === 0) {
    return <p className="rounded-2xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">Chưa có phiếu nhập trong khoảng này.</p>;
  }
  const sorted = [...receipts].sort((a, b) => newestFirst(a.occurred_at, b.occurred_at));
  return (
    <ul className="space-y-2">
      {sorted.map((r) => (
        <li key={r.id}>
          <details className="rounded-2xl border border-border bg-card shadow-2xs">
            <summary className="flex min-h-[48px] cursor-pointer items-center gap-3 px-4 py-2 text-sm">
              <span className={cn("flex flex-1 flex-wrap items-center gap-x-3 gap-y-1", r.voided && "text-muted-foreground line-through")}>
                <span className="font-mono font-bold">{r.occurred_at ? formatDateTime(r.occurred_at) : ""}</span>
                <span className="font-semibold">{`${(r.lines ?? []).length} nguyên liệu`}</span>
                {r.note && <span className="text-muted-foreground">{r.note}</span>}
                <span className="text-xs text-muted-foreground">{r.actor_name}</span>
                {typeof r.total_vnd === "number" && <span className="ml-auto font-mono font-bold">{formatVND(r.total_vnd)}</span>}
              </span>
              {r.voided && <VoidedBadge />}
            </summary>
            <div className="space-y-3 border-t border-border px-4 py-3">
              <table className="w-full text-left text-xs">
                <tbody className="divide-y divide-border">
                  {(r.lines ?? []).map((l) => (
                    <tr key={l.id}>
                      <td className="py-2 font-semibold text-foreground">{l.ingredient_name}</td>
                      <td className="py-2 font-mono text-foreground">{enteredQuantity(l)}</td>
                      <td className="py-2 font-mono text-muted-foreground">{`= ${displayQuantity(l.stock_quantity ?? 0, l.stock_unit ?? "g").main}`}</td>
                      <td className="py-2 text-right font-mono text-foreground">{typeof l.amount_vnd === "number" ? formatVND(l.amount_vnd) : ""}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {r.voided ? (
                <p className="text-xs text-muted-foreground">{`Lý do hủy: ${r.void_reason ?? ""}`}</p>
              ) : (
                <button type="button" onClick={() => onVoid(r)} className={VOID_BUTTON}>
                  Hủy phiếu
                </button>
              )}
            </div>
          </details>
        </li>
      ))}
    </ul>
  );
}

/** Mẻ nấu (spec §7.1): by date, with who made it. Productions carry no cost. */
export function ProductionList({
  productions,
  onVoid,
}: {
  productions: InventoryProductionResponse[];
  onVoid: (p: InventoryProductionResponse) => void;
}): ReactElement {
  if (productions.length === 0) {
    return <p className="rounded-2xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">Chưa có mẻ nấu trong khoảng này.</p>;
  }
  const sorted = [...productions].sort((a, b) => newestFirst(a.recorded_at, b.recorded_at));
  return (
    <ul className="divide-y divide-border overflow-hidden rounded-2xl border border-border bg-card shadow-2xs">
      {sorted.map((p) => {
        const unit = p.stock_unit ?? "g";
        const inputs = (p.lines ?? [])
          .map((l) => `${displayQuantity(l.stock_quantity ?? 0, l.stock_unit ?? "g").main} ${l.ingredient_name ?? ""}`)
          .join(", ");
        return (
          <li key={p.id} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
            <div className={cn("min-w-0 flex-1 space-y-0.5", p.voided && "text-muted-foreground line-through")}>
              <div className="flex flex-wrap items-center gap-x-3">
                <span className="font-mono font-bold">{p.recorded_at ? formatDateTime(p.recorded_at) : ""}</span>
                <span className="font-semibold">{p.ingredient_name}</span>
                <span className="font-mono">{`${formatQty(p.batches ?? 0)} mẻ`}</span>
                <span className="font-mono">{`→ ${displayQuantity(p.yield_stock_quantity ?? 0, unit).main}`}</span>
              </div>
              <div className="text-xs text-muted-foreground">{`${p.actor_name ?? ""}${inputs ? ` · Dùng: ${inputs}` : ""}`}</div>
              {p.voided && <div className="text-xs text-muted-foreground">{`Lý do hủy: ${p.void_reason ?? ""}`}</div>}
            </div>
            {p.voided ? (
              <VoidedBadge />
            ) : (
              <button type="button" onClick={() => onVoid(p)} className={VOID_BUTTON}>
                Hủy
              </button>
            )}
          </li>
        );
      })}
    </ul>
  );
}

function LoadError({ error, onRetry }: { error: unknown; onRetry: () => void }): ReactElement {
  return (
    <div role="alert" className="flex items-center justify-between rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive">
      {inventoryErrorMessage(error)}
      <button type="button" onClick={onRetry} className="min-h-[48px] font-bold underline">
        Thử lại
      </button>
    </div>
  );
}

interface SegmentProps {
  stockById: ReadonlyMap<string, StockItem>;
  onDone: (message: string) => void;
}

export function ReceiptsSegment({ stockById, onDone }: SegmentProps): ReactElement {
  const { range, picker } = usePeriod("7d");
  const { receipts, isPending, error, refetch } = useReceipts(range);
  const [target, setTarget] = useState<VoidTarget | null>(null);
  return (
    <div className="space-y-4">
      <RangePicker {...picker} />
      {error ? (
        <LoadError error={error} onRetry={refetch} />
      ) : !range ? null : isPending ? (
        <p className="p-8 text-center text-sm text-muted-foreground">Đang tải…</p>
      ) : (
        <ReceiptList receipts={receipts} onVoid={(r) => setTarget(receiptVoidTarget(r))} />
      )}
      {target && <VoidDialog key={target.id} target={target} stockById={stockById} onClose={() => setTarget(null)} onDone={onDone} />}
    </div>
  );
}

export function ProductionsSegment({ stockById, onDone }: SegmentProps): ReactElement {
  const { range, picker } = usePeriod("7d");
  const { productions, isPending, error, refetch } = useProductions(range);
  const [target, setTarget] = useState<VoidTarget | null>(null);
  return (
    <div className="space-y-4">
      <RangePicker {...picker} />
      {error ? (
        <LoadError error={error} onRetry={refetch} />
      ) : !range ? null : isPending ? (
        <p className="p-8 text-center text-sm text-muted-foreground">Đang tải…</p>
      ) : (
        <ProductionList productions={productions} onVoid={(p) => setTarget(productionVoidTarget(p))} />
      )}
      {target && <VoidDialog key={target.id} target={target} stockById={stockById} onClose={() => setTarget(null)} onDone={onDone} />}
    </div>
  );
}
