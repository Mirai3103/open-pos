import type { ReactElement } from "react";
import { formatDurationSeconds, formatPercent } from "@/features/reports/lib/period";
import { ChartCard } from "./chart-card";
import { safeFinite } from "./chart-format";

export interface KdsStageChartProps {
  title: string;
  subtitle?: string;
  waitSeconds?: number | null;
  prepSeconds?: number | null;
  handoffSeconds?: number | null;
  totalSeconds?: number | null;
  p90Seconds?: number | null;
  wasteRatePct?: number | null;
  totalUnits?: number;
  fulfilledUnits?: number;
  emptyMessage?: string;
}

export function KdsStageChart({
  title,
  subtitle,
  waitSeconds,
  prepSeconds,
  handoffSeconds,
  totalSeconds,
  p90Seconds,
  wasteRatePct,
  totalUnits = 0,
  fulfilledUnits = 0,
  emptyMessage = "Chưa có dữ liệu tốc độ pha chế trong kỳ.",
}: KdsStageChartProps): ReactElement {
  const wait = Math.max(0, safeFinite(waitSeconds));
  const prep = Math.max(0, safeFinite(prepSeconds));
  const handoff = Math.max(0, safeFinite(handoffSeconds));
  const stagesSum = wait + prep + handoff;
  const total = Math.max(0, safeFinite(totalSeconds));
  const hasTiming = stagesSum > 0 || total > 0;

  const stages = [
    { key: "wait", label: "Chờ bắt đầu", seconds: wait, rawSeconds: waitSeconds, color: "var(--chart-4)" },
    { key: "prep", label: "Pha chế", seconds: prep, rawSeconds: prepSeconds, color: "var(--chart-1)" },
    { key: "handoff", label: "Chờ giao", seconds: handoff, rawSeconds: handoffSeconds, color: "var(--chart-3)" },
  ];
  const barBase = stagesSum > 0 ? stagesSum : 1;

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      isEmpty={!hasTiming}
      emptyMessage={emptyMessage}
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <div className="text-2xs font-semibold text-muted-foreground">Tổng thời gian ra món TB</div>
            <div className="font-mono text-2xl font-bold text-foreground tabular-nums">
              {formatDurationSeconds(totalSeconds)}
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-3 text-xs">
            <div className="rounded-xl border border-border/70 bg-muted/40 px-3 py-1.5">
              <span className="text-muted-foreground">P90: </span>
              <span className="font-mono font-bold text-foreground tabular-nums">
                {formatDurationSeconds(p90Seconds)}
              </span>
            </div>
            <div className="rounded-xl border border-border/70 bg-muted/40 px-3 py-1.5">
              <span className="text-muted-foreground">Tỷ lệ hỏng: </span>
              <span className="font-mono font-bold text-foreground tabular-nums">
                {formatPercent(wasteRatePct)}
              </span>
            </div>
          </div>
        </div>

        {stagesSum > 0 && (
          <div
            aria-label="Phân rã thời gian pha chế theo chặng"
            className="flex h-8 w-full overflow-hidden rounded-xl bg-muted"
          >
            {stages.map((stage) => {
              const pct = (stage.seconds / barBase) * 100;
              if (pct <= 0) return null;
              return (
                <div
                  key={stage.key}
                  title={`${stage.label}: ${formatDurationSeconds(stage.seconds)}`}
                  style={{ width: `${pct}%`, backgroundColor: stage.color }}
                  className="h-full transition-all"
                />
              );
            })}
          </div>
        )}

        <div className="grid grid-cols-3 gap-2">
          {stages.map((stage) => (
            <div
              key={stage.key}
              className="rounded-xl border border-border/70 bg-muted/25 px-3 py-2 text-xs"
            >
              <div className="flex items-center gap-1.5 text-2xs font-semibold text-muted-foreground">
                <span
                  aria-hidden
                  className="size-2 shrink-0 rounded-full"
                  style={{ backgroundColor: stage.color }}
                />
                <span>{stage.label}</span>
              </div>
              <div className="mt-1 font-mono text-sm font-bold text-foreground tabular-nums">
                {formatDurationSeconds(stage.rawSeconds)}
              </div>
            </div>
          ))}
        </div>

        <p className="text-2xs text-muted-foreground">
          Hoàn thành <span className="font-mono font-semibold text-foreground">{fulfilledUnits}</span> /{" "}
          <span className="font-mono font-semibold text-foreground">{totalUnits}</span> ly trong kỳ.
        </p>
      </div>
    </ChartCard>
  );
}
