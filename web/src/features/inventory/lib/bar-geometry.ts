import type { DayPoint } from "./report-range";

export interface BarGeometry {
  /** Distance of the zero baseline from the top, in % of the plot height. */
  zeroPct: number;
  bars: { date: string; topPct: number; heightPct: number; positive: boolean }[];
}

/** Gains grow up and losses down from one shared baseline, on one scale. */
export function barGeometry(days: readonly DayPoint[]): BarGeometry {
  const values = days.map((d) => d.figures.grossProfitVnd);
  const maxGain = Math.max(0, ...values);
  const maxLoss = Math.max(0, ...values.map((v) => -v));
  const scale = maxGain + maxLoss;
  if (scale === 0) {
    return { zeroPct: 100, bars: days.map((d) => ({ date: d.date, topPct: 100, heightPct: 0, positive: true })) };
  }
  const zeroPct = (maxGain / scale) * 100;
  return {
    zeroPct,
    bars: days.map((d, i) => {
      const v = values[i] ?? 0;
      const heightPct = (Math.abs(v) / scale) * 100;
      return { date: d.date, topPct: v >= 0 ? zeroPct - heightPct : zeroPct, heightPct, positive: v >= 0 };
    }),
  };
}

/** Show about eight day labels whatever the period. */
export function tickEvery(count: number): number {
  return Math.max(1, Math.ceil(count / 8));
}

