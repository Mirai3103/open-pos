import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { resolveReportRange } from "@/lib/date-range";
import { OverviewPanel } from "./overview-view";

describe("OverviewPanel", () => {
  it("labels deductions as Comp & Hủy without adding refunded_vnd and uses accurate net-revenue subtitle", () => {
    const resolved = resolveReportRange({ preset: "7d" }, new Date(2026, 10, 28, 12, 0));
    expect(resolved.ok).toBe(true);
    if (!resolved.ok) return;

    const html = renderToString(
      <OverviewPanel
        range={resolved.range}
        report={{
          totals: {
            gross_sales_vnd: 500_000,
            discount_vnd: 38_000,
            comp_vnd: 20_000,
            cancelled_vnd: 30_000,
            refunded_vnd: 40_000,
            net_revenue_vnd: 442_000,
            total_net_collected_vnd: 402_000,
            completed_sales_count: 5,
            units_sold: 10,
          },
          days: [{ date: "2026-11-28", net_revenue_vnd: 442_000, sales_count: 5, units_sold: 10 }],
          hours: [],
          payment_methods: [],
          service_modes: [],
        }}
      />,
    );

    expect(html).toContain("Giảm giá");
    expect(html).toContain(formatVND(38_000));
    expect(html).toContain("Giảm trừ (Miễn phí &amp; Hủy)");
    expect(html).toContain(formatVND(50_000));
    expect(html).not.toContain(formatVND(60_000));
    expect(html).toContain("Doanh thu thuần (doanh thu gộp sau giảm giá và miễn phí).");
    expect(html).not.toContain("Doanh thu thuần sau comp và hoàn tiền.");
    expect(html).not.toContain("Chi tiết theo ngày");
    expect(html).not.toContain("Chi tiết theo giờ");
  });

  it("splits Comp and Hoàn tiền into separate daily breakdown columns and footer totals", () => {
    const resolved = resolveReportRange({ preset: "7d" }, new Date(2026, 10, 28, 12, 0));
    expect(resolved.ok).toBe(true);
    if (!resolved.ok) return;

    const html = renderToString(
      <OverviewPanel
        range={resolved.range}
        view="table"
        report={{
          totals: {
            gross_sales_vnd: 500_000,
            discount_vnd: 35_000,
            comp_vnd: 120_000,
            cancelled_vnd: 0,
            refunded_vnd: 45_000,
            net_revenue_vnd: 345_000,
            total_net_collected_vnd: 300_000,
            completed_sales_count: 5,
            units_sold: 10,
          },
          days: [
            {
              date: "2026-11-27",
              net_revenue_vnd: 180_000,
              sales_count: 2,
              units_sold: 4,
              cash_net_vnd: 100_000,
              manual_qr_net_vnd: 100_000,
              discount_vnd: 20_000,
              comp_vnd: 100_000,
              refunded_vnd: 30_000,
            },
            {
              date: "2026-11-28",
              net_revenue_vnd: 165_000,
              sales_count: 3,
              units_sold: 6,
              cash_net_vnd: 80_000,
              manual_qr_net_vnd: 100_000,
              discount_vnd: 15_000,
              comp_vnd: 20_000,
              refunded_vnd: 15_000,
            },
          ],
          hours: [],
          payment_methods: [],
          service_modes: [],
        }}
      />,
    );

    const tableStart = html.indexOf("Chi tiết theo ngày");
    expect(tableStart).toBeGreaterThan(-1);
    const tableHtml = html.slice(tableStart);

    expect(tableHtml).toContain("Giảm giá");
    expect(tableHtml).toContain("Miễn phí");
    expect(tableHtml).toContain("Hoàn tiền");
    expect(tableHtml).not.toContain("Hoàn / Comp");
    expect(tableHtml).toContain(formatVND(35_000));
    expect(tableHtml).toContain(formatVND(100_000));
    expect(tableHtml).toContain(formatVND(30_000));
    expect(tableHtml).toContain(formatVND(120_000));
    expect(tableHtml).toContain(formatVND(45_000));
    expect(tableHtml).not.toContain(formatVND(130_000));
    expect(tableHtml).not.toContain(formatVND(165_000 + 120_000));
    expect(html).toContain("Chi tiết theo giờ");
  });
});
