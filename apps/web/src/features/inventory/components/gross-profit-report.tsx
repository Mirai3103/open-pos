import { useEffect, useState, type ReactElement } from "react";
import { AlertTriangle, Info } from "lucide-react";
import type { FeaturesInterval } from "@/api/generated/models";
import { Chip, INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { cn, formatVND } from "@/lib/utils";
import { useGrossProfit } from "../api/use-inventory";
import { bareSizeName, formatPct } from "../lib/costing";
import { inventoryErrorMessage } from "../lib/errors";
import {
  RANGE_PRESETS,
  REFUND_NOTE,
  completenessWarning,
  currentDate,
  dateKey,
  disabledNotices,
  fillDays,
  rangeForDates,
  rangeForPreset,
  toFigures,
  toReportItems,
  type Figures,
  type RangePreset,
  type ReportItemRow,
} from "../lib/report-range";
import { GrossProfitChart } from "./gross-profit-chart";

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

export interface RangePickerProps {
  preset: RangePreset;
  customFrom: string;
  customTo: string;
  error: string | null;
  onPreset: (p: RangePreset) => void;
  onCustom: (from: string, to: string) => void;
}

export function RangePicker({ preset, customFrom, customTo, error, onPreset, onCustom }: RangePickerProps): ReactElement {
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        {RANGE_PRESETS.map((p) => (
          <Chip key={p.key} active={preset === p.key} inverse onClick={() => onPreset(p.key)}>
            {p.label}
          </Chip>
        ))}
        {preset === "custom" && (
          <div className="flex flex-wrap items-center gap-2 text-sm font-semibold text-foreground">
            <input
              type="date"
              aria-label="Từ ngày"
              value={customFrom}
              onChange={(e) => onCustom(e.target.value, customTo)}
              className={cn(INPUT_CLASS, "w-auto")}
            />
            <span>đến</span>
            <input
              type="date"
              aria-label="Đến ngày"
              value={customTo}
              onChange={(e) => onCustom(customFrom, e.target.value)}
              className={cn(INPUT_CLASS, "w-auto")}
            />
          </div>
        )}
      </div>
      {error && (
        <p role="alert" className="text-xs font-semibold text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

/** Re-renders just after local midnight, so a report left open moves its presets to the new day. */
function useMidnightRollover(): void {
  const [day, setDay] = useState(() => dateKey(currentDate()));
  useEffect(() => {
    const now = currentDate();
    const next = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
    const id = setTimeout(() => setDay(dateKey(currentDate())), next.getTime() - now.getTime() + 1000);
    return () => clearTimeout(id);
  }, [day]);
}

/** Báo cáo lãi gộp (spec §7.2, §8.2). */
export function GrossProfitReport(): ReactElement {
  useMidnightRollover();
  const [preset, setPreset] = useState<RangePreset>("today");
  const [custom, setCustom] = useState(() => {
    const today = dateKey(new Date());
    return { from: today, to: today };
  });
  const customRange = rangeForDates(custom.from, custom.to);
  const range = preset === "custom" ? (customRange.ok ? customRange.range : null) : rangeForPreset(preset, currentDate());
  const { report, isPending, isFetching, error, refetch } = useGrossProfit(range);

  return (
    <div className="space-y-4">
      <RangePicker
        preset={preset}
        customFrom={custom.from}
        customTo={custom.to}
        error={preset === "custom" && !customRange.ok ? customRange.error : null}
        onPreset={setPreset}
        onCustom={(from, to) => setCustom({ from, to })}
      />
      {error ? (
        <div role="alert" className="flex items-center justify-between rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive">
          {inventoryErrorMessage(error)}
          <button type="button" onClick={refetch} className="min-h-[48px] font-bold underline">
            Thử lại
          </button>
        </div>
      ) : !range ? null : isPending || !report ? (
        <p className="p-8 text-center text-sm text-muted-foreground">Đang tải…</p>
      ) : (
        <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
          <GrossProfitKpis totals={toFigures(report.totals)} />
          <ReportWarnings totals={toFigures(report.totals)} intervals={report.disabled_intervals ?? []} />
          <GrossProfitChart days={fillDays(range, report.days)} />
          <ReportItemsTable items={toReportItems(report.items)} />
        </div>
      )}
    </div>
  );
}
