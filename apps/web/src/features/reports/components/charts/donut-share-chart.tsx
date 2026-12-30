import type { ReactElement } from "react";
import { Cell, Pie, PieChart } from "recharts";
import { ChartContainer, ChartTooltip, type ChartConfig } from "@/components/ui/chart";
import { formatPercent } from "@/features/reports/lib/format";
import { formatVND } from "@/lib/utils";
import { ChartCard } from "./chart-card";
import {
  CHART_PALETTE,
  rollupTopSlices,
  type DonutSliceInput,
} from "./chart-format";

export interface DonutShareChartProps {
  title: string;
  subtitle?: string;
  slices: readonly DonutSliceInput[];
  centerLabel: string;
  centerValue: string;
  formatValue?: (value: number) => string;
  emptyMessage?: string;
  limit?: number;
  palette?: readonly string[];
}

export function DonutShareChart({
  title,
  subtitle,
  slices,
  centerLabel,
  centerValue,
  formatValue = formatVND,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  limit = 5,
  palette = CHART_PALETTE,
}: DonutShareChartProps): ReactElement {
  const data = rollupTopSlices(slices, { limit, palette });

  const config: ChartConfig = {};
  for (const slice of data) {
    config[slice.key] = { label: slice.label, color: slice.color };
  }

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      isEmpty={data.length === 0}
      emptyMessage={emptyMessage}
    >
      <div className="@container">
        <div className="grid grid-cols-1 items-center gap-4 @md:grid-cols-[200px_1fr]">
          <div className="relative mx-auto size-48 shrink-0">
            <ChartContainer
              config={config}
              initialDimension={{ width: 192, height: 192 }}
              className="aspect-square size-full"
            >
              <PieChart>
                <ChartTooltip
                  content={({ active, payload }) => {
                    if (!active || !payload?.length) return null;
                    const item = payload[0]?.payload as (typeof data)[number] | undefined;
                    if (!item) return null;
                    return (
                      <div className="rounded-xl border border-border bg-card p-2.5 text-xs shadow-lg">
                        <div className="font-bold text-foreground">{item.label}</div>
                        <div className="mt-1 flex items-center justify-between gap-3">
                          <span className="font-mono font-semibold text-foreground tabular-nums">
                            {formatValue(item.value)}
                          </span>
                          <span className="font-mono text-muted-foreground tabular-nums">
                            {formatPercent(item.sharePct)}
                          </span>
                        </div>
                        {item.detail && (
                          <div className="mt-0.5 text-2xs text-muted-foreground">{item.detail}</div>
                        )}
                      </div>
                    );
                  }}
                />
                <Pie
                  data={data}
                  dataKey="value"
                  nameKey="label"
                  cx="50%"
                  cy="50%"
                  innerRadius={58}
                  outerRadius={84}
                  paddingAngle={2}
                  strokeWidth={0}
                >
                  {data.map((slice) => (
                    <Cell key={slice.key} fill={slice.color} />
                  ))}
                </Pie>
              </PieChart>
            </ChartContainer>
            <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-4 text-center">
              <span className="text-2xs font-semibold text-muted-foreground">{centerLabel}</span>
              <span className="mt-0.5 max-w-full truncate font-mono text-xs font-bold text-foreground tabular-nums">
                {centerValue}
              </span>
            </div>
          </div>

          <ul className="flex min-w-0 flex-col gap-2">
            {data.map((slice) => (
              <li
                key={slice.key}
                className="flex items-center justify-between gap-3 rounded-xl border border-border/60 px-3 py-2 text-xs"
              >
                <div className="flex min-w-0 items-center gap-2">
                  <span
                    aria-hidden
                    className="size-2.5 shrink-0 rounded-full"
                    style={{ backgroundColor: slice.color }}
                  />
                  <div className="min-w-0">
                    <div className="truncate font-semibold text-foreground">{slice.label}</div>
                    {slice.detail && (
                      <div className="truncate text-2xs text-muted-foreground">{slice.detail}</div>
                    )}
                  </div>
                </div>
                <div className="shrink-0 text-right font-mono tabular-nums">
                  <div className="font-bold text-foreground">{formatValue(slice.value)}</div>
                  <div className="text-2xs text-muted-foreground">{formatPercent(slice.sharePct)}</div>
                </div>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </ChartCard>
  );
}
