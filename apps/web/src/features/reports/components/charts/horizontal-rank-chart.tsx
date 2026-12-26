import type { ReactElement, ReactNode } from "react";
import { Bar, BarChart, CartesianGrid, Cell, ReferenceLine, XAxis, YAxis } from "recharts";
import { ChartContainer, ChartTooltip, type ChartConfig } from "@/components/ui/chart";
import { cn, formatVND } from "@/lib/utils";
import { ChartCard } from "./chart-card";
import {
  formatCompactVND,
  safeFinite,
  truncateLabel,
} from "./chart-format";
import type { ChartTooltipExtraRow } from "./time-series-chart";

export interface HorizontalRankItem {
  key: string;
  label: string;
  value: number;
  tooltipExtras?: readonly ChartTooltipExtraRow[];
}

export interface HorizontalRankChartProps {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  items: readonly HorizontalRankItem[];
  valueLabel: string;
  formatValue?: (value: number) => string;
  formatAxis?: (value: number) => string;
  emptyMessage?: string;
  diverging?: boolean;
  /** When true (e.g. price increases), positive values use destructive (--chart-5) and negative use success (--chart-2). */
  invertTone?: boolean;
  barColor?: string;
}

export function HorizontalRankChart({
  title,
  subtitle,
  action,
  items,
  valueLabel,
  formatValue = formatVND,
  formatAxis = formatCompactVND,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  diverging = false,
  invertTone = false,
  barColor = "var(--chart-1)",
}: HorizontalRankChartProps): ReactElement {
  const data = items.map((item) => ({
    ...item,
    shortLabel: truncateLabel(item.label, 22),
    value: safeFinite(item.value),
  }));

  const hasAnyData = data.length > 0 && data.some((d) => d.value !== 0);
  const hasNegative = data.some((d) => d.value < 0);
  const chartHeight = Math.max(200, data.length * 36 + 24);

  const positiveColor = diverging
    ? invertTone
      ? "var(--chart-5)"
      : "var(--chart-2)"
    : barColor;
  const negativeColor = diverging
    ? invertTone
      ? "var(--chart-2)"
      : "var(--chart-5)"
    : "var(--chart-5)";

  const config: ChartConfig = {
    value: { label: valueLabel, color: positiveColor },
  };

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      action={action}
      isEmpty={!hasAnyData}
      emptyMessage={emptyMessage}
    >
      <ChartContainer
        config={config}
        initialDimension={{ width: 640, height: chartHeight }}
        className="aspect-auto w-full"
        style={{ height: chartHeight }}
      >
        <BarChart
          data={data}
          layout="vertical"
          margin={{ top: 4, right: 16, left: 4, bottom: 4 }}
        >
          <CartesianGrid horizontal={false} strokeDasharray="3 3" stroke="var(--border)" />
          <XAxis
            type="number"
            tickLine={false}
            axisLine={false}
            tickFormatter={formatAxis}
            tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
          />
          <YAxis
            type="category"
            dataKey="shortLabel"
            width={136}
            tickLine={false}
            axisLine={false}
            tick={{ fontSize: 11, fill: "var(--foreground)" }}
          />
          {(diverging || hasNegative) && (
            <ReferenceLine x={0} stroke="var(--muted-foreground)" strokeOpacity={0.65} />
          )}
          <ChartTooltip
            cursor={{ fill: "var(--muted)", fillOpacity: 0.45 }}
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null;
              const item = payload[0]?.payload as (typeof data)[number] | undefined;
              if (!item) return null;
              const toneNegative = invertTone ? item.value > 0 : item.value < 0;
              const tonePositive = diverging && (invertTone ? item.value < 0 : item.value > 0);
              return (
                <div className="min-w-44 rounded-xl border border-border bg-card p-2.5 text-xs shadow-lg">
                  <div className="mb-1 font-bold text-foreground">{item.label}</div>
                  <div className="flex items-center justify-between gap-3">
                    <span className="text-muted-foreground">{valueLabel}</span>
                    <span
                      className={cn(
                        "font-mono font-bold tabular-nums",
                        toneNegative
                          ? "text-destructive"
                          : tonePositive
                            ? "text-success"
                            : "text-foreground",
                      )}
                    >
                      {formatValue(item.value)}
                    </span>
                  </div>
                  {item.tooltipExtras && item.tooltipExtras.length > 0 && (
                    <div className="mt-1 flex flex-col gap-1 border-t border-border pt-1.5">
                      {item.tooltipExtras.map((extra) => (
                        <div key={extra.label} className="flex items-center justify-between gap-3">
                          <span className="text-muted-foreground">{extra.label}</span>
                          <span className="font-mono text-foreground tabular-nums">{extra.value}</span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              );
            }}
          />
          <Bar dataKey="value" name={valueLabel} radius={[0, 4, 4, 0]} maxBarSize={24}>
            {data.map((item) => (
              <Cell
                key={item.key}
                fill={item.value < 0 ? negativeColor : positiveColor}
              />
            ))}
          </Bar>
        </BarChart>
      </ChartContainer>
    </ChartCard>
  );
}
