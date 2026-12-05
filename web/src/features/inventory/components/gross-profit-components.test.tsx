import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { EMPTY_FIGURES, fillDays, rangeForDates, rangeForPreset, type DayPoint } from "../lib/report-range";
import { barGeometry, tickEvery } from "../lib/bar-geometry";
import { GrossProfitChart } from "./gross-profit-chart";
import { GrossProfitKpis, RangePicker, ReportItemsTable, ReportWarnings } from "./gross-profit-report";

const noop = () => {};
const day = (date: string, grossProfitVnd: number): DayPoint => ({
  date,
  label: date.slice(8),
  figures: { ...EMPTY_FIGURES, grossProfitVnd, revenueVnd: Math.max(grossProfitVnd, 0) },
});

describe("barGeometry", () => {
  it("puts the zero baseline between the largest gain and the largest loss", () => {
    const g = barGeometry([day("2026-11-01", 100), day("2026-11-02", -50), day("2026-11-03", 0)]);
    expect(g.zeroPct).toBeCloseTo(66.667, 2);
    expect(g.bars[0]).toMatchObject({ topPct: 0, positive: true });
    expect(g.bars[0]?.heightPct).toBeCloseTo(66.667, 2);
    expect(g.bars[1]?.topPct).toBeCloseTo(66.667, 2);
    expect(g.bars[1]?.heightPct).toBeCloseTo(33.333, 2);
    expect(g.bars[1]?.positive).toBe(false);
    expect(g.bars[2]?.heightPct).toBe(0);
  });

  it("sits on the bottom when nothing was sold", () => {
    const g = barGeometry([day("2026-11-01", 0)]);
    expect(g.zeroPct).toBe(100);
    expect(g.bars[0]?.heightPct).toBe(0);
  });

  it("thins the day labels to about eight", () => {
    expect(tickEvery(7)).toBe(1);
    expect(tickEvery(31)).toBe(4);
  });
});

describe("GrossProfitChart", () => {
  it("labels each day for screen readers and offers the day table", () => {
    const days = fillDays(rangeForPreset("7d", new Date(2026, 10, 28)), [
      { date: "2026-11-24", figures: { revenue_vnd: 50000, cost_vnd: 12000, gross_profit_vnd: 38000, units: 2 } },
    ]);
    const html = renderToString(<GrossProfitChart days={days} />);
    expect(html).toContain("Lãi gộp theo ngày");
    expect(html).toContain(`24/11: lãi gộp ${formatVND(38000)}`);
    expect(html).toContain("Xem bảng theo ngày");
    expect(html.match(/tabindex="0"/g)?.length).toBe(7);
  });

  it("drops the day bars out of the tab order past two months; the day table covers them", () => {
    const year = rangeForDates("2026-01-01", "2026-12-31");
    if (!year.ok) throw new Error(year.error);
    const html = renderToString(<GrossProfitChart days={fillDays(year.range, [])} />);
    expect(html).not.toContain('tabindex="0"');
    expect(html).toContain("Xem bảng theo ngày");
  });

  it("shows a loss day in destructive in the tooltip and the day table, and a profit day without it", () => {
    const loss = renderToString(<GrossProfitChart days={[{ ...day("2026-11-01", -2000), figures: { ...EMPTY_FIGURES, revenueVnd: 10000, costVnd: 12000, grossProfitVnd: -2000, grossMarginPct: -20 } }]} />);
    // Tooltip "Lãi gộp" value, day-table profit cell and margin cell.
    expect(loss.match(/text-destructive/g)).toHaveLength(3);
    const profit = renderToString(<GrossProfitChart days={[day("2026-11-01", 3000)]} />);
    expect(profit).not.toContain("text-destructive");
  });
});

describe("GrossProfitKpis", () => {
  it("shows revenue, cost, gross profit, margin, waste and units", () => {
    const html = renderToString(
      <GrossProfitKpis
        totals={{ ...EMPTY_FIGURES, revenueVnd: 500000, costVnd: 150000, grossProfitVnd: 350000, grossMarginPct: 70, wasteCostVnd: 8000, units: 20 }}
      />,
    );
    for (const text of ["Doanh thu", formatVND(500000), "Giá vốn", formatVND(150000), "Lãi gộp", formatVND(350000), "70%", "Hao hụt", formatVND(8000), "20"]) {
      expect(html).toContain(text);
    }
  });

  it("shows no margin without revenue", () => {
    expect(renderToString(<GrossProfitKpis totals={EMPTY_FIGURES} />)).toContain("—");
  });

  it("shows a loss in destructive, and a profit without it", () => {
    const loss = renderToString(<GrossProfitKpis totals={{ ...EMPTY_FIGURES, revenueVnd: 10000, costVnd: 12000, grossProfitVnd: -2000, grossMarginPct: -20 }} />);
    expect(loss).toContain("text-destructive");
    const profit = renderToString(<GrossProfitKpis totals={{ ...EMPTY_FIGURES, revenueVnd: 10000, costVnd: 4000, grossProfitVnd: 6000, grossMarginPct: 60 }} />);
    expect(profit).not.toContain("text-destructive");
  });
});

describe("ReportWarnings", () => {
  it("always says refunds are excluded, and adds completeness and switch-off notices", () => {
    const html = renderToString(
      <ReportWarnings
        totals={{ ...EMPTY_FIGURES, units: 5, unitsCostNone: 1 }}
        intervals={[{ from: "2026-11-24T03:00:00Z", to: "2026-11-25T03:00:00Z" }]}
      />,
    );
    expect(html).toContain("chưa trừ hoàn tiền");
    expect(html).toContain("1 phần chưa có công thức");
    expect(html).toContain("Kho tắt từ");
  });
});

describe("ReportItemsTable", () => {
  it("lists items with their Sizes, or an empty state", () => {
    const html = renderToString(
      <ReportItemsTable
        items={[
          {
            id: "b",
            name: "Trà sữa",
            figures: { ...EMPTY_FIGURES, units: 3, grossProfitVnd: 42000 },
            sizes: [{ name: "M", figures: { ...EMPTY_FIGURES, units: 1, grossProfitVnd: 20000 } }],
          },
        ]}
      />,
    );
    expect(html).toContain("Trà sữa");
    expect(html).toContain("Size M");
    expect(html).toContain(formatVND(42000));
    expect(renderToString(<ReportItemsTable items={[]} />)).toContain("Không có món nào được bán trong khoảng này.");
  });

  it("shows a loss-making item's margin in destructive", () => {
    const row = (grossProfitVnd: number) => [{ id: "a", name: "Bánh", figures: { ...EMPTY_FIGURES, units: 1, grossProfitVnd }, sizes: [] }];
    expect(renderToString(<ReportItemsTable items={row(-3000)} />)).toContain("text-destructive");
    expect(renderToString(<ReportItemsTable items={row(3000)} />)).not.toContain("text-destructive");
  });
});

describe("RangePicker", () => {
  it("offers the presets and shows date inputs only for a custom range", () => {
    const props = { customFrom: "2026-11-01", customTo: "2026-11-28", error: null, onPreset: noop, onCustom: noop };
    const today = renderToString(<RangePicker preset="today" {...props} />);
    for (const label of ["Hôm nay", "7 ngày", "Tháng này", "Tuỳ chọn"]) expect(today).toContain(label);
    expect(today).not.toContain('type="date"');
    const custom = renderToString(<RangePicker preset="custom" {...props} error="Khoảng thời gian tối đa 366 ngày." />);
    expect(custom).toContain('type="date"');
    expect(custom).toContain("Khoảng thời gian tối đa 366 ngày.");
  });
});
