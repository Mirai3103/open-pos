import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { EMPTY_FIGURES } from "../lib/report-data";
import { GrossProfitKpis, ReportItemsTable, ReportWarnings } from "./gross-profit-sections";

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
