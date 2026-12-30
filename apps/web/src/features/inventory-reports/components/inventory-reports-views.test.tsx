import { describe, expect, it } from "bun:test";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { renderToStaticMarkup } from "react-dom/server";
import { ReportsToolbar } from "@/components/reports/reports-toolbar";
import { resolveReportRange } from "@/lib/date-range";
import { formatVND } from "@/lib/utils";
import { GrossProfitReportPanel } from "./gross-profit-report-view";
import { PurchasingPanel } from "./purchasing-view";
import { ShrinkagePanel } from "./shrinkage-view";
import { StockMovementPanel } from "./stock-movement-view";

function makeRange(preset: "today" | "7d") {
  const resolved = resolveReportRange({ preset }, new Date(2026, 11, 26, 12, 0));
  if (!resolved.ok) throw new Error("expected valid range");
  return resolved.range;
}

function collectSourceFiles(dir: string): string[] {
  const files: string[] = [];
  for (const entry of readdirSync(dir)) {
    const fullPath = join(dir, entry);
    if (statSync(fullPath).isDirectory()) {
      files.push(...collectSourceFiles(fullPath));
    } else if ((entry.endsWith(".ts") || entry.endsWith(".tsx")) && !entry.endsWith(".test.ts") && !entry.endsWith(".test.tsx")) {
      files.push(fullPath);
    }
  }
  return files;
}

describe("StockMovementPanel", () => {
  const sampleReport = {
    from: "2026-12-20T00:00:00Z",
    to: "2026-12-27T00:00:00Z",
    totals: {
      opening_value_vnd: 1_000_000,
      receipt_in_value_vnd: 500_000,
      sale_out_value_vnd: 300_000,
      closing_value_vnd: 1_200_000,
      tracked_ingredient_count: 3,
      negative_stock_count: 1,
      uncosted_ingredient_count: 1,
      uncosted_sale_lines: 2,
    },
    disabled_intervals: [
      { from: "2026-12-21T01:00:00Z", to: "2026-12-21T03:00:00Z" },
    ],
    rows: [
      {
        ingredient_id: "ing-1",
        name: "Sữa tươi",
        kind: "RAW",
        stock_unit: "ml",
        retired: false,
        has_activity: true,
        opening_qty: 1000,
        receipt_in_qty: 500,
        production_in_qty: 0,
        production_out_qty: 0,
        sale_out_qty: 1800,
        adjustment_net_qty: 0,
        closing_qty: -300,
        closing_negative: true,
        unit_cost_vnd: 30,
        closing_value_vnd: undefined,
        baseline_reset_count: 1,
        feature_gap: true,
      },
      {
        ingredient_id: "ing-2",
        name: "Syrup đường nâu",
        kind: "PREPARED",
        stock_unit: "ml",
        retired: false,
        has_activity: false,
        opening_qty: 400,
        receipt_in_qty: 0,
        production_in_qty: 0,
        production_out_qty: 0,
        sale_out_qty: 0,
        adjustment_net_qty: 0,
        closing_qty: 400,
        closing_negative: false,
        unit_cost_vnd: 50,
        closing_value_vnd: 20_000,
      },
      {
        ingredient_id: "ing-3",
        name: "Bột trà cũ",
        kind: "RAW",
        stock_unit: "g",
        retired: true,
        has_activity: false,
        opening_qty: 100,
        closing_qty: 100,
        closing_negative: false,
      },
    ],
  };

  it("renders KPI cards, notices, and charts by default (view='chart')", () => {
    const html = renderToStaticMarkup(<StockMovementPanel report={sampleReport} />);

    expect(html).toContain("Giá trị tồn đầu kỳ");
    expect(html).toContain("Tổng chi nhập kho");
    expect(html).toContain("Giá vốn xuất bán");
    expect(html).toContain("Giá trị tồn cuối kỳ");
    expect(html).toContain(formatVND(1_000_000));
    expect(html).toContain(formatVND(500_000));
    expect(html).toContain(formatVND(300_000));
    expect(html).toContain(formatVND(1_200_000));
    expect(html).toContain(
      "Giá trị tồn đầu/cuối kỳ được ước tính theo đơn giá hiện tại; nguyên liệu tồn âm không cộng vào tổng giá trị tồn.",
    );
    expect(html).toContain("2 dòng xuất bán chưa có đơn giá");
    expect(html).toContain("Kho tắt từ");
    expect(html).toContain("Luân chuyển giá trị kho trong kỳ");
    expect(html).toContain("Cơ cấu giá trị tồn cuối kỳ theo loại");
    expect(html).toContain("Top 10 nguyên liệu giá trị tồn cuối kỳ cao nhất");
    expect(html).toContain("Tồn cuối kỳ");
    expect(html).toContain("Bán thành phẩm");
    expect(html).toContain(formatVND(20_000));
    expect(html).not.toContain("Chi tiết nhập – xuất – tồn");
    expect(html).not.toContain("NaN");
  });

  it("renders empty chart states safely without NaN when rows are empty or zero-valued", () => {
    const html = renderToStaticMarkup(
      <StockMovementPanel
        report={{
          totals: {
            opening_value_vnd: 0,
            receipt_in_value_vnd: 0,
            sale_out_value_vnd: 0,
            closing_value_vnd: 0,
          },
          rows: [
            {
              ingredient_id: "ing-retired",
              name: "Bột đã ngưng",
              kind: "RAW",
              stock_unit: "g",
              retired: true,
              closing_qty: 100,
              closing_value_vnd: 50_000,
            },
          ],
        }}
      />,
    );

    expect(html).toContain("Luân chuyển giá trị kho trong kỳ");
    expect(html).toContain("Cơ cấu giá trị tồn cuối kỳ theo loại");
    expect(html).toContain("Top 10 nguyên liệu giá trị tồn cuối kỳ cao nhất");
    expect(html).not.toContain("Bột đã ngưng");
    expect(html).not.toContain("NaN");
  });

  it("renders 4 KPI cards, disclosure note, warnings, table badges, and filter chips when view='table'", () => {
    const html = renderToStaticMarkup(
      <StockMovementPanel report={sampleReport} view="table" />,
    );

    expect(html).toContain("Giá trị tồn đầu kỳ");
    expect(html).toContain("Tổng chi nhập kho");
    expect(html).toContain("Giá vốn xuất bán");
    expect(html).toContain("Giá trị tồn cuối kỳ");
    expect(html).toContain(formatVND(1_000_000));
    expect(html).toContain(formatVND(500_000));
    expect(html).toContain(formatVND(300_000));
    expect(html).toContain(formatVND(1_200_000));
    expect(html).toContain(
      "Giá trị tồn đầu/cuối kỳ được ước tính theo đơn giá hiện tại; nguyên liệu tồn âm không cộng vào tổng giá trị tồn.",
    );
    expect(html).toContain("2 dòng xuất bán chưa có đơn giá");
    expect(html).toContain("Kho tắt từ");
    expect(html).toContain("Chi tiết nhập – xuất – tồn");
    expect(html).toContain("Sữa tươi");
    expect(html).toContain("Chốt kiểm kê");
    expect(html).toContain("Thiếu lịch sử");
    expect(html).toContain("font-bold text-destructive");
    expect(html).toContain("Syrup đường nâu");
    expect(html).not.toContain("Bột trà cũ");
    expect(html).toContain("Chỉ hiện có phát sinh");
    expect(html).toContain("Hiện NL đã ngưng");
    expect(html).not.toContain("Luân chuyển giá trị kho trong kỳ");
  });

  it("applies client-side filters for activity, retired, kind, and search query in table view", () => {
    const activityHtml = renderToStaticMarkup(
      <StockMovementPanel
        report={sampleReport}
        view="table"
        filters={{ query: "", kind: "ALL", onlyWithActivity: true, showRetired: false }}
      />,
    );
    expect(activityHtml).toContain("Sữa tươi");
    expect(activityHtml).not.toContain("Syrup đường nâu");

    const retiredHtml = renderToStaticMarkup(
      <StockMovementPanel
        report={sampleReport}
        view="table"
        filters={{ query: "bột trà", kind: "RAW", onlyWithActivity: false, showRetired: true }}
      />,
    );
    expect(retiredHtml).toContain("Bột trà cũ");
    expect(retiredHtml).toContain("Đã ngưng");
    expect(retiredHtml).not.toContain("Sữa tươi");
    expect(retiredHtml).not.toContain("Syrup đường nâu");

    const preparedHtml = renderToStaticMarkup(
      <StockMovementPanel
        report={sampleReport}
        view="table"
        filters={{ query: "", kind: "PREPARED", onlyWithActivity: false, showRetired: true }}
      />,
    );
    expect(preparedHtml).toContain("Syrup đường nâu");
    expect(preparedHtml).not.toContain("Sữa tươi");
  });
});

describe("GrossProfitReportPanel", () => {
  const sampleReport = {
    totals: {
      revenue_vnd: 800_000,
      cost_vnd: 250_000,
      gross_profit_vnd: 550_000,
      gross_margin_pct: 68.75,
      waste_cost_vnd: 30_000,
      units: 20,
      units_cost_none: 2,
      units_cost_partial: 1,
    },
    disabled_intervals: [{ from: "2026-12-22T01:00:00Z", to: "2026-12-22T02:00:00Z" }],
    days: [
      {
        date: "2026-12-26",
        figures: {
          revenue_vnd: 800_000,
          cost_vnd: 250_000,
          gross_profit_vnd: 550_000,
          gross_margin_pct: 68.75,
          units: 20,
        },
      },
    ],
    items: [
      {
        menu_item_id: "item-1",
        item_name: "Cà phê sữa",
        figures: {
          revenue_vnd: 800_000,
          cost_vnd: 250_000,
          gross_profit_vnd: 550_000,
          gross_margin_pct: 68.75,
          units: 20,
        },
        sizes: [
          {
            size_name: "L",
            figures: {
              revenue_vnd: 800_000,
              cost_vnd: 250_000,
              gross_profit_vnd: 550_000,
              gross_margin_pct: 68.75,
              units: 20,
            },
          },
        ],
      },
    ],
  };

  it("renders KPIs, warnings, and Recharts views by default (view='chart')", () => {
    const html = renderToStaticMarkup(
      <GrossProfitReportPanel range={makeRange("7d")} report={sampleReport} />,
    );

    expect(html).toContain("Tỷ suất lãi gộp");
    expect(html).toContain(formatVND(550_000));
    expect(html).toContain("Lãi gộp là số liệu quản trị, chưa trừ hoàn tiền.");
    expect(html).toContain("2 phần chưa có công thức");
    expect(html).toContain("1 phần thiếu giá nguyên liệu");
    expect(html).toContain("Kho tắt từ");
    expect(html).toContain("Doanh thu, giá vốn &amp; lãi gộp theo ngày");
    expect(html).toContain("Top 10 món theo lãi gộp");
    expect(html).toContain("Lãi cao nhất");
    expect(html).toContain("Lãi thấp &amp; lỗ");
    expect(html).not.toContain("<details");
    expect(html).not.toContain("Size L");
    expect(html).not.toContain("NaN");
  });

  it("renders direct daily table without <details> and ReportItemsTable when view='table'", () => {
    const html = renderToStaticMarkup(
      <GrossProfitReportPanel range={makeRange("7d")} report={sampleReport} view="table" />,
    );

    expect(html).toContain("Tỷ suất lãi gộp");
    expect(html).toContain(formatVND(550_000));
    expect(html).toContain("Lãi gộp là số liệu quản trị, chưa trừ hoàn tiền.");
    expect(html).toContain("2 phần chưa có công thức");
    expect(html).toContain("1 phần thiếu giá nguyên liệu");
    expect(html).toContain("Lãi gộp theo ngày");
    expect(html).not.toContain("<details");
    expect(html).toContain("26/12/2026");
    expect(html).toContain("Cà phê sữa");
    expect(html).toContain("Size L");
    expect(html).not.toContain("Doanh thu, giá vốn &amp; lãi gộp theo ngày");
    expect(html).not.toContain("Top 10 món theo lãi gộp");
    expect(html).not.toContain("NaN");
  });

  it("handles negative gross profit, uncosted items, and empty days without NaN", () => {
    const chartHtml = renderToStaticMarkup(
      <GrossProfitReportPanel
        range={makeRange("7d")}
        report={{
          totals: {
            revenue_vnd: 100_000,
            cost_vnd: 150_000,
            gross_profit_vnd: -50_000,
            gross_margin_pct: -50,
            units: 2,
          },
          days: [],
          items: [
            {
              menu_item_id: "loss-1",
              item_name: "Matcha lỗi vốn",
              figures: {
                revenue_vnd: 50_000,
                cost_vnd: 100_000,
                gross_profit_vnd: -50_000,
                gross_margin_pct: -100,
                units: 1,
              },
            },
            {
              menu_item_id: "uncosted-1",
              item_name: "Trà mới",
              figures: {
                revenue_vnd: 50_000,
                cost_vnd: 0,
                gross_profit_vnd: 50_000,
                gross_margin_pct: undefined,
                units: 1,
                units_cost_none: 1,
              },
            },
          ],
        }}
      />,
    );
    expect(chartHtml).toContain("Doanh thu, giá vốn &amp; lãi gộp theo ngày");
    expect(chartHtml).toContain("Top 10 món theo lãi gộp");
    expect(chartHtml).not.toContain("NaN");

    const tableHtml = renderToStaticMarkup(
      <GrossProfitReportPanel
        range={makeRange("7d")}
        view="table"
        report={{
          totals: { revenue_vnd: 0, cost_vnd: 0, gross_profit_vnd: 0, units: 0 },
          days: [
            {
              date: "2026-12-26",
              figures: {
                revenue_vnd: 50_000,
                cost_vnd: 100_000,
                gross_profit_vnd: -50_000,
                gross_margin_pct: -100,
                units: 1,
              },
            },
          ],
          items: [],
        }}
      />,
    );
    expect(tableHtml).toContain("text-destructive");
    expect(tableHtml).toContain("Không có món nào được bán trong khoảng này.");
    expect(tableHtml).not.toContain("NaN");
  });
});

describe("PurchasingPanel", () => {
  const sampleReport = {
    summary: {
      total_spend_vnd: 2_400_000,
      receipt_count: 3,
      line_count: 7,
      unique_ingredients: 2,
      avg_receipt_vnd: 800_000,
      voided_receipt_count: 1,
      voided_amount_vnd: 350_000,
    },
    disabled_intervals: [
      { from: "2026-12-21T01:00:00Z", to: "2026-12-21T03:00:00Z" },
    ],
    daily: [
      { date: "2026-12-25", receipt_count: 2, spend_vnd: 1_500_000 },
      { date: "2026-12-26", receipt_count: 1, spend_vnd: 900_000 },
    ],
    ingredients: [
      {
        ingredient_id: "ing-1",
        ingredient_name: "Hạt Robusta",
        stock_unit: "g",
        receipt_count: 2,
        total_stock_qty: 5000,
        total_spend_vnd: 1_800_000,
        spend_share_pct: 75,
        avg_unit_cost_vnd: 360,
        min_unit_cost_vnd: 340,
        max_unit_cost_vnd: 380,
        latest_unit_cost_vnd: 380,
        price_change_pct: 5.9,
      },
      {
        ingredient_id: "ing-2",
        ingredient_name: "Đường cát",
        stock_unit: "g",
        receipt_count: 1,
        total_stock_qty: 10000,
        total_spend_vnd: 600_000,
        spend_share_pct: 25,
        avg_unit_cost_vnd: 60,
        min_unit_cost_vnd: 60,
        max_unit_cost_vnd: 60,
        latest_unit_cost_vnd: 58,
        price_change_pct: -3.3,
      },
    ],
  };

  it("renders 4 KPI cards, notices, and Recharts views by default (view='chart')", () => {
    const html = renderToStaticMarkup(<PurchasingPanel report={sampleReport} />);

    expect(html).toContain("Tổng chi nhập hàng");
    expect(html).toContain(formatVND(2_400_000));
    expect(html).toContain("3 phiếu");
    expect(html).toContain("7 dòng · 2 NL");
    expect(html).toContain("Giá trị TB / phiếu");
    expect(html).toContain("Phiếu nhập đã hủy");
    expect(html).toContain("1 phiếu");
    expect(html).toContain(formatVND(350_000));
    expect(html).toContain("Kho tắt từ");
    expect(html).toContain("Chi phí nhập hàng &amp; số phiếu theo ngày");
    expect(html).toContain("Tỷ trọng chi phí nhập theo nguyên liệu");
    expect(html).toContain("Tổng chi nhập");
    expect(html).toContain("Biến động giá nhập (%)");
    expect(html).not.toContain("Chi phí nhập theo nguyên liệu");
    expect(html).not.toContain("Chi phí nhập theo ngày");
    expect(html).not.toContain("<details");
    expect(html).not.toContain("NaN");
  });

  it("renders empty chart states safely without NaN when daily and price changes are empty", () => {
    const html = renderToStaticMarkup(
      <PurchasingPanel
        report={{
          summary: { total_spend_vnd: 0, receipt_count: 0 },
          daily: [],
          ingredients: [
            {
              ingredient_id: "ing-zero",
              ingredient_name: "Nước lọc",
              stock_unit: "ml",
              total_spend_vnd: 0,
              price_change_pct: 0,
            },
          ],
        }}
      />,
    );

    expect(html).toContain("Chưa có phiếu nhập hàng phát sinh trong kỳ này.");
    expect(html).toContain("Chưa có biến động đơn giá trong kỳ này.");
    expect(html).not.toContain("NaN");
  });

  it("renders direct daily table and ingredient table with signed price changes when view='table'", () => {
    const html = renderToStaticMarkup(
      <PurchasingPanel report={sampleReport} view="table" />,
    );

    expect(html).toContain("Tổng chi nhập hàng");
    expect(html).toContain(formatVND(2_400_000));
    expect(html).toContain("Kho tắt từ");
    expect(html).toContain("Chi phí nhập theo ngày");
    expect(html).toContain("25/12/2026");
    expect(html).toContain("26/12/2026");
    expect(html).toContain("Số phiếu nhập");
    expect(html).toContain("Chi phí nhập");
    expect(html).toContain("Chi phí nhập theo nguyên liệu");
    expect(html).toContain("Hạt Robusta");
    expect(html).toContain("Đường cát");
    expect(html).toContain("+5.9%");
    expect(html).toContain("-3.3%");
    expect(html).not.toContain("<details");
    expect(html).not.toContain("Chi phí nhập hàng &amp; số phiếu theo ngày");
    expect(html).not.toContain("Tỷ trọng chi phí nhập theo nguyên liệu");
    expect(html).not.toContain("Biến động giá nhập (%)");
    expect(html).not.toContain("NaN");
  });
});

describe("ShrinkagePanel", () => {
  const sampleReport = {
    summary: {
      total_loss_value_vnd: 250_000,
      brew_waste_cost_vnd: 80_000,
      wasted_unit_count: 4,
      damaged_loss_value_vnd: 60_000,
      expired_loss_value_vnd: 70_000,
      other_loss_value_vnd: 40_000,
      adjustment_gain_value_vnd: 25_000,
      adjustment_entry_count: 245,
      uncosted_entries_count: 3,
    },
    disabled_intervals: [
      { from: "2026-12-23T01:00:00Z", to: "2026-12-23T02:00:00Z" },
    ],
    adjustments_truncated: true,
    by_reason: [
      { reason: "WASTED", entry_count: 4, negative_count: 4, positive_count: 0, loss_value_vnd: 80_000, gain_value_vnd: 0, net_value_vnd: -80_000 },
      { reason: "DAMAGED", entry_count: 2, negative_count: 2, positive_count: 0, loss_value_vnd: 60_000, gain_value_vnd: 0, net_value_vnd: -60_000 },
      { reason: "EXPIRED", entry_count: 1, negative_count: 1, positive_count: 0, loss_value_vnd: 70_000, gain_value_vnd: 0, net_value_vnd: -70_000 },
      { reason: "CORRECTION", entry_count: 3, negative_count: 1, positive_count: 2, loss_value_vnd: 30_000, gain_value_vnd: 25_000, net_value_vnd: -5_000 },
      { reason: "OTHER", entry_count: 1, negative_count: 1, positive_count: 0, loss_value_vnd: 10_000, gain_value_vnd: 0, net_value_vnd: -10_000 },
    ],
    by_ingredient: [
      {
        ingredient_id: "ing-1",
        ingredient_name: "Sữa đặc",
        stock_unit: "g",
        brew_waste_qty: 200,
        damaged_qty: 100,
        expired_qty: 0,
        other_loss_qty: 50,
        gain_qty: 20,
        total_loss_value_vnd: 120_000,
      },
    ],
    adjustments: [
      {
        id: "adj-1",
        recorded_at: "2026-12-26T04:15:00Z",
        ingredient_name: "Sữa đặc",
        mode: "SET",
        reason: "CORRECTION",
        stock_delta: -100,
        stock_unit: "g",
        estimated_value_vnd: -15_000,
        actor_name: "Lan",
        note: "Lệch kiểm kê cuối ngày",
      },
    ],
  };

  it("renders 5 KPI cards, notices, and Recharts views by default (view='chart')", () => {
    const html = renderToStaticMarkup(<ShrinkagePanel report={sampleReport} />);

    expect(html).toContain("Tổng giá trị hao hụt");
    expect(html).toContain("Hao hụt pha chế");
    expect(html).toContain("4 phần pha hỏng");
    expect(html).toContain("Hư hỏng");
    expect(html).toContain("Hết hạn");
    expect(html).toContain("Kiểm kê / Khác");
    expect(html).toContain(`Điều chỉnh tăng: +${formatVND(25_000)}`);
    expect(html).toContain(
      "Hao hụt pha chế được tính theo giá vốn thực tế tại thời điểm bán/hủy; hư hỏng, hết hạn và chênh lệch kiểm kê được ước tính theo đơn giá hiện tại.",
    );
    expect(html).toContain("3 dòng hao hụt/điều chỉnh chưa có đơn giá");
    expect(html).toContain("Kho tắt từ");
    expect(html).toContain("Cơ cấu hao hụt theo nhóm lý do");
    expect(html).toContain("Tổng hao hụt");
    expect(html).toContain("Top 10 nguyên liệu hao hụt nhiều nhất");
    expect(html).not.toContain("Phân tích theo lý do");
    expect(html).not.toContain("Nguyên liệu hao hụt nhiều nhất");
    expect(html).not.toContain("Nhật ký điều chỉnh gần đây");
    expect(html).not.toContain("NaN");
  });

  it("renders empty chart states safely without NaN", () => {
    const html = renderToStaticMarkup(
      <ShrinkagePanel
        report={{
          summary: { total_loss_value_vnd: 0 },
          by_reason: [],
          by_ingredient: [],
          adjustments: [],
        }}
      />,
    );

    expect(html).toContain("Cơ cấu hao hụt theo nhóm lý do");
    expect(html).toContain("Top 10 nguyên liệu hao hụt nhiều nhất");
    expect(html).not.toContain("NaN");
  });

  it("renders 5 KPI cards, all 5 Vietnamese reason labels, ingredient ranking, adjustments log, and truncation notice when view='table'", () => {
    const html = renderToStaticMarkup(
      <ShrinkagePanel report={sampleReport} view="table" />,
    );

    expect(html).toContain("Tổng giá trị hao hụt");
    expect(html).toContain("Hao hụt pha chế");
    expect(html).toContain("4 phần pha hỏng");
    expect(html).toContain("Hư hỏng");
    expect(html).toContain("Hết hạn");
    expect(html).toContain("Kiểm kê / Khác");
    expect(html).toContain(`Điều chỉnh tăng: +${formatVND(25_000)}`);
    expect(html).toContain("Phân tích theo lý do");
    expect(html).toContain("Chênh lệch kiểm kê");
    expect(html).toContain("Khác");
    expect(html).toContain("3 dòng hao hụt/điều chỉnh chưa có đơn giá");
    expect(html).toContain("Kho tắt từ");
    expect(html).toContain("Nguyên liệu hao hụt nhiều nhất");
    expect(html).toContain("Sữa đặc");
    expect(html).toContain("Nhật ký điều chỉnh gần đây");
    expect(html).toContain("Tồn đúng là");
    expect(html).toContain("Lệch kiểm kê cuối ngày");
    expect(html).toContain("Chỉ hiển thị 200 phiếu điều chỉnh gần nhất; tổng số liệu bên trên đã bao gồm toàn bộ 245 phiếu trong kỳ.");
    expect(html).not.toContain("Cơ cấu hao hụt theo nhóm lý do");
    expect(html).not.toContain("Top 10 nguyên liệu hao hụt nhiều nhất");
    expect(html).not.toContain("NaN");
  });

  it("omits the truncation notice when adjustments_truncated is false in table view", () => {
    const html = renderToStaticMarkup(
      <ShrinkagePanel
        view="table"
        report={{
          summary: { adjustment_entry_count: 5 },
          adjustments_truncated: false,
          by_reason: [],
          by_ingredient: [],
          adjustments: [],
        }}
      />,
    );

    expect(html).not.toContain("Chỉ hiển thị 200 phiếu điều chỉnh gần nhất");
    expect(html).toContain("Chưa có phiếu điều chỉnh tồn kho nào trong kỳ.");
  });
});

describe("ReportsToolbar with exportConfig", () => {
  it("disables the Print button while isFetching is true and enables it once settled", () => {
    const exportConfig = {
      allLabel: "Xuất toàn bộ báo cáo Kho",
      allHint: "5 sheet",
      sectionLabel: "Xuất tab hiện tại",
      sectionHint: "1 sheet",
    };

    const fetchingHtml = renderToStaticMarkup(
      <ReportsToolbar
        exportConfig={exportConfig}
        range={makeRange("today")}
        search={{ preset: "today" }}
        onSearchChange={() => {}}
        rangeError={null}
        isFetching
        isExporting={false}
        onRefresh={() => {}}
        onPrint={() => {}}
        onExport={() => {}}
      />,
    );
    const fetchingButtons = fetchingHtml.match(/<button\b[\s\S]*?<\/button>/g) ?? [];
    const fetchingPrintBtn = fetchingButtons.find((b) => b.includes("<span>In báo cáo</span>"));
    expect(fetchingPrintBtn).toBeDefined();
    expect(fetchingPrintBtn).toContain('disabled=""');
    expect(fetchingHtml).toContain("Xuất Excel");

    const readyHtml = renderToStaticMarkup(
      <ReportsToolbar
        exportConfig={exportConfig}
        range={makeRange("today")}
        search={{ preset: "today" }}
        onSearchChange={() => {}}
        rangeError={null}
        isFetching={false}
        isExporting={false}
        onRefresh={() => {}}
        onPrint={() => {}}
        onExport={() => {}}
      />,
    );
    const readyButtons = readyHtml.match(/<button\b[\s\S]*?<\/button>/g) ?? [];
    const readyPrintBtn = readyButtons.find((b) => b.includes("<span>In báo cáo</span>"));
    expect(readyPrintBtn).toBeDefined();
    expect(readyPrintBtn).not.toContain('disabled=""');
  });
});

describe("inventory-reports print coupling guard", () => {
  it("contains zero window.print calls across features/inventory-reports/", () => {
    const rootDir = join(import.meta.dir, "..");
    const sourceFiles = collectSourceFiles(rootDir);
    expect(sourceFiles.length).toBeGreaterThan(0);

    for (const file of sourceFiles) {
      const content = readFileSync(file, "utf8");
      expect(content).not.toContain("window.print");
    }
  });
});
