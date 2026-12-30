import type { ReactElement } from "react";
import { AlertTriangle, Info } from "lucide-react";
import type { FeaturesInterval } from "@/api/generated/models";
import { bareSizeName, formatPct } from "@/features/inventory/lib/costing";
import { cn, formatVND } from "@/lib/utils";
import {
  REFUND_NOTE,
  completenessWarning,
  disabledNotices,
  type Figures,
  type ReportItemRow,
} from "../lib/report-data";

function Kpi({ label, value, hint, loss = false }: { label: string; value: string; hint?: string; loss?: boolean }): ReactElement {
  return (
    <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="text-xs font-semibold text-muted-foreground">{label}</div>
      <div className={cn("mt-1 font-mono text-xl font-bold", loss ? "text-destructive" : "text-foreground")}>{value}</div>
      {hint && <div className="text-2xs text-muted-foreground">{hint}</div>}
    </div>
  );
}

export function GrossProfitKpis({ totals }: { totals: Figures }): ReactElement {
  const loss = totals.grossProfitVnd < 0;
  return (
    <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-3 @min-[96rem]/manage:grid-cols-6">
      <Kpi label="Doanh thu" value={formatVND(totals.revenueVnd)} />
      <Kpi label="Giá vốn" value={formatVND(totals.costVnd)} />
      <Kpi label="Lãi gộp" value={formatVND(totals.grossProfitVnd)} loss={loss} />
      <Kpi label="Tỷ suất lãi gộp" value={formatPct(totals.grossMarginPct)} loss={loss} />
      <Kpi label="Hao hụt" value={formatVND(totals.wasteCostVnd)} hint="Giá vốn của phần làm hỏng" />
      <Kpi label="Số phần bán" value={String(totals.units)} />
    </div>
  );
}

function Notice({ tone, children }: { tone: "warning" | "neutral"; children: string }): ReactElement {
  const Icon = tone === "warning" ? AlertTriangle : Info;
  return (
    <p
      className={cn(
        "flex items-start gap-2 rounded-xl border px-3 py-2 text-xs font-semibold",
        tone === "warning"
          ? "border-warning/30 bg-warning-soft text-warning"
          : "border-border bg-muted text-muted-foreground",
      )}
    >
      <Icon aria-hidden className="mt-0.5 h-4 w-4 shrink-0" />
      {children}
    </p>
  );
}

export function ReportWarnings({ totals, intervals }: { totals: Figures; intervals: FeaturesInterval[] }): ReactElement {
  const warning = completenessWarning(totals);
  return (
    <div className="space-y-2">
      {warning && <Notice tone="warning">{warning}</Notice>}
      {disabledNotices(intervals).map((n) => (
        <Notice key={n} tone="warning">
          {n}
        </Notice>
      ))}
      <Notice tone="neutral">{REFUND_NOTE}</Notice>
    </div>
  );
}

const NUM = "px-4 py-2.5 text-right font-mono text-foreground";

function FigureCells({ f }: { f: Figures }): ReactElement {
  const loss = f.grossProfitVnd < 0;
  return (
    <>
      <td className={NUM}>{f.units}</td>
      <td className={NUM}>{formatVND(f.revenueVnd)}</td>
      <td className={NUM}>{formatVND(f.costVnd)}</td>
      <td className={cn(NUM, loss && "text-destructive")}>{formatVND(f.grossProfitVnd)}</td>
      <td className={cn(NUM, loss && "text-destructive")}>{formatPct(f.grossMarginPct)}</td>
    </>
  );
}

export function ReportItemsTable({ items }: { items: ReportItemRow[] }): ReactElement {
  if (items.length === 0) {
    return (
      <p className="rounded-2xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
        Không có món nào được bán trong khoảng này.
      </p>
    );
  }
  return (
    <div className="overflow-x-auto rounded-2xl border border-border bg-card shadow-2xs">
      <table className="w-full text-left text-sm">
        <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
          <tr>
            <th className="px-4 py-3">Món</th>
            <th className="px-4 py-3 text-right">Số phần</th>
            <th className="px-4 py-3 text-right">Doanh thu</th>
            <th className="px-4 py-3 text-right">Giá vốn</th>
            <th className="px-4 py-3 text-right">Lãi gộp</th>
            <th className="px-4 py-3 text-right">%</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-border">
          {items.map((item) => (
            <ItemRows key={item.id} item={item} />
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ItemRows({ item }: { item: ReportItemRow }): ReactElement {
  return (
    <>
      <tr>
        <td className="px-4 py-2.5 font-semibold text-foreground">{item.name}</td>
        <FigureCells f={item.figures} />
      </tr>
      {item.sizes.map((s) => (
        <tr key={s.name} className="text-xs">
          <td className="py-2 pr-4 pl-8 text-muted-foreground">{`Size ${bareSizeName(s.name)}`}</td>
          <FigureCells f={s.figures} />
        </tr>
      ))}
    </>
  );
}
