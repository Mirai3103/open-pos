import { useId, type ReactElement, type ReactNode } from "react";
import {
  Area,
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  Curve,
  Line,
  ReferenceLine,
  XAxis,
  YAxis,
  type ActiveDotProps,
  type CurveProps,
  type DotItemDotProps,
} from "recharts";
import {
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  type ChartConfig,
} from "@/components/ui/chart";
import { cn, formatVND } from "@/lib/utils";
import { ChartCard } from "./chart-card";
import {
  formatCompactNumber,
  formatCompactVND,
  resolveLineDotColor,
  resolveLineStrokeSplit,
  resolveSeriesPointColor,
  safeFinite,
  shouldAnimate,
  xAxisTickInterval,
  type LineStrokeSplit,
} from "./chart-format";

export interface ChartTooltipExtraRow {
  label: string;
  value: string;
  tone?: "default" | "positive" | "negative";
  strong?: boolean;
}

export interface TimeSeriesDatum {
  key: string;
  label: string;
  tooltipTitle?: string;
  tooltipExtras?: readonly ChartTooltipExtraRow[];
  [field: string]: unknown;
}

export interface TimeSeriesSeries {
  dataKey: string;
  label: string;
  kind: "bar" | "area" | "line";
  color: string;
  negativeColor?: string;
  stackId?: string;
  yAxis?: "left" | "right";
  formatValue?: (value: number) => string;
}

export interface TimeSeriesChartProps {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  data: readonly TimeSeriesDatum[];
  series: readonly TimeSeriesSeries[];
  emptyMessage?: string;
  formatLeftAxis?: (value: number) => string;
  formatRightAxis?: (value: number) => string;
  showLegend?: boolean;
  heightClassName?: string;
  onPointClick?: (datum: TimeSeriesDatum) => void;
  footer?: ReactNode;
}

export function TimeSeriesChart({
  title,
  subtitle,
  action,
  data,
  series,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  formatLeftAxis = formatCompactVND,
  formatRightAxis = formatCompactNumber,
  showLegend = series.length > 1,
  heightClassName = "h-64",
  onPointClick,
  footer,
}: TimeSeriesChartProps): ReactElement {
  const gradientPrefix = useId().replace(/:/g, "");
  const sanitized = data.map((row) => {
    const next: TimeSeriesDatum = { ...row };
    for (const s of series) {
      next[s.dataKey] = safeFinite(row[s.dataKey] as number | null | undefined);
    }
    return next;
  });

  const hasAnyData =
    sanitized.length > 0 &&
    sanitized.some((row) => series.some((s) => safeFinite(row[s.dataKey] as number) !== 0));

  const hasRightAxis = series.some((s) => s.yAxis === "right");
  const hasStackedSeries = series.some((s) => Boolean(s.stackId));
  const hasNegativeLeft = sanitized.some((row) =>
    series.some((s) => (s.yAxis ?? "left") === "left" && safeFinite(row[s.dataKey] as number) < 0),
  );
  const lineSplitByKey = new Map<string, LineStrokeSplit>();
  for (const s of series) {
    if (s.kind !== "line" || !s.negativeColor) continue;
    const values = sanitized.map((row) => safeFinite(row[s.dataKey] as number));
    lineSplitByKey.set(s.dataKey, resolveLineStrokeSplit(values, s.color, s.negativeColor));
  }

  const config: ChartConfig = {};
  for (const s of series) {
    config[s.dataKey] = { label: s.label, color: s.color };
  }

  const animate = shouldAnimate(sanitized.length);
  const tickInterval = xAxisTickInterval(sanitized.length);

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      action={action}
      isEmpty={!hasAnyData}
      emptyMessage={emptyMessage}
      footer={footer}
    >
      <ChartContainer
        config={config}
        initialDimension={{ width: 640, height: 256 }}
        className={cn("aspect-auto w-full", heightClassName)}
      >
        <ComposedChart
          data={sanitized}
          stackOffset={hasStackedSeries ? "sign" : undefined}
          margin={{ top: 8, right: hasRightAxis ? 12 : 8, left: 4, bottom: 0 }}
          onClick={(state) => {
            if (!onPointClick) return;
            const rawIdx = state?.activeTooltipIndex;
            const idx =
              typeof rawIdx === "number"
                ? rawIdx
                : typeof rawIdx === "string" && rawIdx.trim() !== ""
                  ? Number(rawIdx)
                  : -1;
            const datum = Number.isInteger(idx) && idx >= 0 ? sanitized[idx] : undefined;
            if (datum) onPointClick(datum);
          }}
          className={onPointClick ? "cursor-pointer" : undefined}
        >
          <defs>
            {series
              .filter((s) => s.kind === "area")
              .map((s) => (
                <linearGradient
                  key={s.dataKey}
                  id={`${gradientPrefix}-${s.dataKey}`}
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="5%" stopColor={s.color} stopOpacity={0.32} />
                  <stop offset="95%" stopColor={s.color} stopOpacity={0.02} />
                </linearGradient>
              ))}
            {series.map((s) => {
              const split = lineSplitByKey.get(s.dataKey);
              if (split?.kind !== "gradient") return null;
              const offsetPct = `${split.zeroOffset * 100}%`;
              return (
                <linearGradient
                  key={`line-${s.dataKey}`}
                  id={`${gradientPrefix}-line-${s.dataKey}`}
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="0%" stopColor={split.positiveColor} />
                  <stop offset={offsetPct} stopColor={split.positiveColor} />
                  <stop offset={offsetPct} stopColor={split.negativeColor} />
                  <stop offset="100%" stopColor={split.negativeColor} />
                </linearGradient>
              );
            })}
          </defs>

          <CartesianGrid vertical={false} strokeDasharray="3 3" stroke="var(--border)" />
          <XAxis
            dataKey="label"
            tickLine={false}
            axisLine={false}
            tickMargin={8}
            interval={tickInterval}
            tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
          />
          <YAxis
            yAxisId="left"
            tickLine={false}
            axisLine={false}
            width={56}
            tickFormatter={formatLeftAxis}
            tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
          />
          {hasRightAxis && (
            <YAxis
              yAxisId="right"
              orientation="right"
              tickLine={false}
              axisLine={false}
              width={40}
              allowDecimals={false}
              tickFormatter={formatRightAxis}
              tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
            />
          )}

          {hasNegativeLeft && (
            <ReferenceLine yAxisId="left" y={0} stroke="var(--muted-foreground)" strokeOpacity={0.6} />
          )}

          <ChartTooltip
            cursor={{ fill: "var(--muted)", fillOpacity: 0.45 }}
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null;
              const datum = payload[0]?.payload as TimeSeriesDatum | undefined;
              if (!datum) return null;
              return (
                <div className="min-w-48 rounded-xl border border-border bg-card p-2.5 text-xs shadow-lg">
                  <div className="mb-1.5 font-bold text-foreground">
                    {datum.tooltipTitle ?? datum.label}
                  </div>
                  <div className="flex flex-col gap-1">
                    {series.map((s) => {
                      const raw = safeFinite(datum[s.dataKey] as number);
                      const formatter =
                        s.formatValue ?? ((s.yAxis ?? "left") === "left" ? formatVND : (v: number) => String(v));
                      const dotColor = resolveSeriesPointColor(raw, s.color, s.negativeColor);
                      return (
                        <div key={s.dataKey} className="flex items-center justify-between gap-3">
                          <span className="inline-flex items-center gap-1.5 text-muted-foreground">
                            <span
                              className="size-2 shrink-0 rounded-xs"
                              style={{ backgroundColor: dotColor }}
                            />
                            {s.label}
                          </span>
                          <span
                            className={cn(
                              "font-mono font-semibold tabular-nums",
                              raw < 0 ? "text-destructive" : "text-foreground",
                            )}
                          >
                            {formatter(raw)}
                          </span>
                        </div>
                      );
                    })}
                    {datum.tooltipExtras && datum.tooltipExtras.length > 0 && (
                      <div className="mt-1 flex flex-col gap-1 border-t border-border pt-1.5">
                        {datum.tooltipExtras.map((extra) => (
                          <div key={extra.label} className="flex items-center justify-between gap-3">
                            <span className="text-muted-foreground">{extra.label}</span>
                            <span
                              className={cn(
                                "font-mono tabular-nums",
                                extra.tone === "negative"
                                  ? "text-destructive"
                                  : extra.tone === "positive"
                                    ? "text-success"
                                    : "text-foreground",
                                extra.strong && "font-bold",
                              )}
                            >
                              {extra.value}
                            </span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              );
            }}
          />

          {showLegend && <ChartLegend content={<ChartLegendContent />} />}

          {series.map((s) => {
            const yAxisId = s.yAxis ?? "left";
            if (s.kind === "area") {
              return (
                <Area
                  key={s.dataKey}
                  type="monotone"
                  yAxisId={yAxisId}
                  dataKey={s.dataKey}
                  name={s.label}
                  stroke={s.color}
                  strokeWidth={2}
                  fill={`url(#${gradientPrefix}-${s.dataKey})`}
                  dot={sanitized.length <= 14 ? { r: 2.5, fill: s.color } : false}
                  activeDot={{ r: 4 }}
                  isAnimationActive={animate}
                />
              );
            }
            if (s.kind === "line") {
              const split = lineSplitByKey.get(s.dataKey);
              const lineStroke =
                split?.kind === "gradient"
                  ? `url(#${gradientPrefix}-line-${s.dataKey})`
                  : (split?.color ?? s.color);
              const negativeColor = s.negativeColor;
              const renderDot = negativeColor
                ? (dotProps: DotItemDotProps) => {
                    const pointColor = resolveLineDotColor(
                      dotProps.cx,
                      dotProps.cy,
                      dotProps.value,
                      s.color,
                      negativeColor,
                    );
                    if (!pointColor) return null;
                    return (
                      <circle
                        cx={dotProps.cx}
                        cy={dotProps.cy}
                        r={2.5}
                        fill={pointColor}
                        stroke={pointColor}
                        strokeWidth={2}
                        className="recharts-dot recharts-line-dot"
                      />
                    );
                  }
                : undefined;
              const renderActiveDot = negativeColor
                ? (dotProps: ActiveDotProps) => {
                    const pointColor = resolveLineDotColor(
                      dotProps.cx,
                      dotProps.cy,
                      dotProps.value,
                      s.color,
                      negativeColor,
                    );
                    if (!pointColor) return null;
                    return (
                      <circle
                        cx={dotProps.cx}
                        cy={dotProps.cy}
                        r={4}
                        fill={pointColor}
                        stroke="var(--card)"
                        strokeWidth={2}
                        className="recharts-dot recharts-active-dot"
                      />
                    );
                  }
                : undefined;
              return (
                <Line
                  key={s.dataKey}
                  type="monotone"
                  yAxisId={yAxisId}
                  dataKey={s.dataKey}
                  name={s.label}
                  stroke={s.color}
                  strokeWidth={2}
                  shape={
                    lineStroke !== s.color
                      ? (curveProps: CurveProps) => <Curve {...curveProps} stroke={lineStroke} />
                      : undefined
                  }
                  dot={sanitized.length <= 14 ? (renderDot ?? { r: 2.5, fill: s.color }) : false}
                  activeDot={renderActiveDot ?? { r: 4 }}
                  isAnimationActive={animate}
                />
              );
            }
            return (
              <Bar
                key={s.dataKey}
                yAxisId={yAxisId}
                dataKey={s.dataKey}
                name={s.label}
                stackId={s.stackId}
                fill={s.color}
                radius={s.stackId ? [0, 0, 0, 0] : [4, 4, 0, 0]}
                maxBarSize={44}
                isAnimationActive={animate}
              >
                {s.negativeColor &&
                  sanitized.map((row) => {
                    const val = safeFinite(row[s.dataKey] as number);
                    return (
                      <Cell
                        key={row.key}
                        fill={val < 0 ? s.negativeColor : s.color}
                      />
                    );
                  })}
              </Bar>
            );
          })}
        </ComposedChart>
      </ChartContainer>
    </ChartCard>
  );
}
