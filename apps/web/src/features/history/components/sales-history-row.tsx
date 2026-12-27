import type { ReactElement } from "react";
import type { SalesCompletedSaleSummaryResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { formatSaleTime } from "../lib/period";
import { methodLabel } from "../lib/sales-filters";

export interface SalesHistoryRowProps {
  sale: SalesCompletedSaleSummaryResponse;
  onOpen?: (id: string) => void;
}

function placeLabel(sale: SalesCompletedSaleSummaryResponse): string {
  if (sale.service_mode === "TAKEAWAY") return "Mang về";
  const tables = (sale.table_names ?? []).filter(Boolean);
  return tables.length > 0 ? tables.join(", ") : "Tại chỗ";
}

/** One completed sale: time, number, table, item count, total, methods, cashier, corrections. */
export function SalesHistoryRow({ sale, onOpen }: SalesHistoryRowProps): ReactElement {
  return (
    <button
      type="button"
      onClick={() => onOpen?.(sale.id ?? "")}
      className="flex w-full items-center gap-3 rounded-xl border border-border bg-card px-4 py-3 text-left text-sm transition hover:bg-muted active:scale-[0.995]"
    >
      <span className="w-12 shrink-0 font-mono text-xs text-muted-foreground">{formatSaleTime(sale.completed_at)}</span>
      <span className="w-24 shrink-0 truncate font-mono text-sm font-bold text-foreground">{sale.service_number}</span>
      <span className="min-w-0 flex-1 truncate text-foreground">{placeLabel(sale)}</span>
      <span className="w-16 shrink-0 text-right text-xs text-muted-foreground">{`${sale.item_count ?? 0} món`}</span>
      <span className="w-28 shrink-0 text-right font-mono text-sm font-bold text-foreground">
        {formatVND(sale.charge_vnd ?? 0)}
      </span>
      <span className="w-28 shrink-0 truncate text-xs text-muted-foreground">
        {(sale.methods ?? []).map(methodLabel).join(" · ")}
      </span>
      <span className="w-24 shrink-0 truncate text-xs text-muted-foreground">{sale.completed_by?.display_name ?? ""}</span>
      <span aria-label="Có điều chỉnh" className="w-4 shrink-0 text-center text-xs font-bold text-warning">
        {sale.has_corrections ? "↩" : ""}
      </span>
    </button>
  );
}
