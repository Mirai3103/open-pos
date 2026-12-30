import { readFileSync } from "node:fs";
import { afterAll, afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type {
  ReportsKDSSpeedSummary,
  ReportsShiftDetailResponse,
  ShiftClosedShiftDetailResponse,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { resolveReportRange } from "@/lib/date-range";
import { formatDurationSeconds } from "../lib/format";
import { OverviewPanel } from "./overview-view";
import { PrintHandoverButton } from "./print-handover-button";
import { ProductsPanel } from "./products-view";
import { ReportsToolbar } from "@/components/reports/reports-toolbar";

const realShiftsApi = { ...(await import("@/api/generated/endpoints/shifts/shifts")) };
const realUseReports = { ...(await import("@/features/reports/api/use-reports")) };
const realSheet = { ...(await import("@/components/ui/sheet")) };
const realStoreFeatures = { ...(await import("@/features/store-features/api/use-store-features")) };

let isolated = true;
let mockKdsEnabled = true;
let mockClosedShiftQuery: {
  data: ShiftClosedShiftDetailResponse | undefined;
  isPending: boolean;
  isError: boolean;
  error: unknown;
} = {
  data: undefined,
  isPending: true,
  isError: false,
  error: null,
};
let mockShiftDetailState: ReturnType<typeof realUseReports.useShiftDetail> = {
  detail: null,
  isPending: true,
  isFetching: false,
  error: null,
  refetch: async () => ({} as never),
};

afterEach(() => {
  mockKdsEnabled = true;
});

afterAll(() => {
  isolated = false;
  mockKdsEnabled = true;
});

mock.module("@/features/store-features/api/use-store-features", () => ({
  ...realStoreFeatures,
  useKdsEnabled: () => {
    if (!isolated) return realStoreFeatures.useKdsEnabled();
    return mockKdsEnabled;
  },
}));

mock.module("@/api/generated/endpoints/shifts/shifts", () => ({
  ...realShiftsApi,
  useGetShiftsShiftId: (shiftId: string, options?: unknown) => {
    if (!isolated) return realShiftsApi.useGetShiftsShiftId(shiftId, options as never);
    return mockClosedShiftQuery;
  },
}));

mock.module("@/features/reports/api/use-reports", () => ({
  ...realUseReports,
  useShiftDetail: (shiftId: string | null, options?: { enabled?: boolean; live?: boolean }) => {
    if (!isolated) return realUseReports.useShiftDetail(shiftId, options);
    return mockShiftDetailState;
  },
}));

mock.module("@/components/ui/sheet", () => ({
  ...realSheet,
  Sheet: (props: React.ComponentProps<typeof realSheet.Sheet>) =>
    isolated ? (props.open ? <div data-slot="sheet">{props.children}</div> : null) : <realSheet.Sheet {...props} />,
  SheetContent: (props: React.ComponentProps<typeof realSheet.SheetContent>) =>
    isolated ? <div data-slot="sheet-content">{props.children}</div> : <realSheet.SheetContent {...props} />,
  SheetHeader: (props: React.ComponentProps<typeof realSheet.SheetHeader>) =>
    isolated ? <div data-slot="sheet-header">{props.children}</div> : <realSheet.SheetHeader {...props} />,
  SheetTitle: (props: React.ComponentProps<typeof realSheet.SheetTitle>) =>
    isolated ? <h2 data-slot="sheet-title">{props.children}</h2> : <realSheet.SheetTitle {...props} />,
  SheetDescription: (props: React.ComponentProps<typeof realSheet.SheetDescription>) =>
    isolated ? <p data-slot="sheet-description">{props.children}</p> : <realSheet.SheetDescription {...props} />,
}));

const { OperationsPanel } = await import("./operations-view");
const { SalesShiftInspector } = await import("./shift-inspector");
const { ShiftSalesSummarySection } = await import("./shift-detail-sections");
const { ShiftsPanel } = await import("./shifts-view");

function findButtonByText(node: ReactNode, text: string): ReactElement<{ onClick?: () => void; disabled?: boolean; children?: ReactNode }> | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findButtonByText(child, text);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement<{ children?: ReactNode; onClick?: () => void; disabled?: boolean }>(node)) {
    return null;
  }
  if (node.type === "button" && renderToStaticMarkup(node).includes(text)) {
    return node;
  }
  return findButtonByText(node.props.children, text);
}

function makeRange(preset: "today" | "7d") {
  const resolved = resolveReportRange({ preset }, new Date(2026, 11, 26, 12, 0));
  if (!resolved.ok) throw new Error("expected valid range");
  return resolved.range;
}

describe("OverviewPanel", () => {
  const sampleOverviewReport = {
    totals: {
      gross_sales_vnd: 600_000,
      comp_vnd: 25_000,
      cancelled_vnd: 15_000,
      refunded_vnd: 10_000,
      net_revenue_vnd: 575_000,
      total_net_collected_vnd: 565_000,
      completed_sales_count: 8,
      units_sold: 14,
      average_order_value_vnd: 71_875,
    },
    previous_totals: {
      net_revenue_vnd: 0,
      completed_sales_count: 4,
    },
    live_active: {
      active_sessions_count: 2,
      open_checks_charge_vnd: 120_000,
      payments_received_vnd: 50_000,
    },
    days: [{ date: "2026-12-26", net_revenue_vnd: 575_000, sales_count: 8, units_sold: 14 }],
    hours: [{ hour: 9, net_revenue_vnd: 200_000, sales_count: 3, units_sold: 5 }],
    payment_methods: [
      { method: "CASH", received_vnd: 300_000, refunded_vnd: 0, net_collected_vnd: 300_000, share_pct: undefined },
    ],
    service_modes: [
      { service_mode: "DINE_IN", sales_count: 5, units_sold: 9, net_revenue_vnd: 400_000, share_pct: Number.NaN },
    ],
  };

  it("renders chart view by default with single-day hourly chart, donuts, KPIs, live banner, and no NaN", () => {
    const html = renderToStaticMarkup(
      <OverviewPanel range={makeRange("today")} report={sampleOverviewReport} />,
    );

    expect(html).toContain("Doanh thu &amp; số đơn theo giờ");
    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Hình thức phục vụ");
    expect(html).toContain("Đang có 2 bàn/đơn đang mở chưa kết thúc.");
    expect(html).toContain(formatVND(575_000));
    expect(html).toContain("+100% so với kỳ trước");
    expect(html).not.toContain("Chi tiết theo ngày");
    expect(html).not.toContain("Chi tiết theo giờ");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("renders daily and hourly breakdown tables in table view", () => {
    const html = renderToStaticMarkup(
      <OverviewPanel range={makeRange("today")} report={sampleOverviewReport} view="table" />,
    );

    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Hình thức phục vụ");
    expect(html).toContain("Chi tiết theo ngày");
    expect(html).toContain("Chi tiết theo giờ");
    expect(html).toContain("00h");
    expect(html).toContain("23h");
    expect(html).toContain("09h");
    expect(html).toContain("Đang có 2 bàn/đơn đang mở chưa kết thúc.");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });
});

describe("ProductsPanel", () => {
  const sampleProductsReport = {
    total_units_sold: 12,
    total_net_revenue_vnd: 540_000,
    categories: [
      {
        category_name: "Cà phê",
        units_sold: 12,
        gross_revenue_vnd: 560_000,
        discount_vnd: 15_000,
        comp_vnd: 20_000,
        net_revenue_vnd: 525_000,
        share_pct: 100,
      },
      {
        category_name: "Trà trái cây",
        units_sold: 0,
        net_revenue_vnd: 0,
        share_pct: Number.NaN,
      },
    ],
    items: [
      {
        menu_item_id: "item-1",
        item_name: "Cà phê sữa đá",
        category_name: "Cà phê",
        units_sold: 12,
        gross_revenue_vnd: 560_000,
        discount_vnd: 15_000,
        comp_vnd: 20_000,
        net_revenue_vnd: 525_000,
        share_pct: 100,
        sizes: [
          { size_name: "Cỡ M", units_sold: 8, discount_vnd: 10_000, net_revenue_vnd: 310_000 },
          { size_name: "Cỡ L", units_sold: 4, discount_vnd: 5_000, net_revenue_vnd: 215_000 },
        ],
      },
      {
        menu_item_id: "item-2",
        item_name: "Trà đào cam sả",
        category_name: "Trà trái cây",
        units_sold: 0,
        gross_revenue_vnd: 0,
        comp_vnd: 0,
        net_revenue_vnd: 0,
        share_pct: 0,
        sizes: [],
      },
    ],
    modifiers: [
      {
        group_name: "Topping",
        option_name: "Trân châu trắng",
        selection_count: 6,
        surcharge_total_vnd: 60_000,
      },
    ],
  };

  it("renders chart view by default with category donut, top items, top modifiers, and KPIs", () => {
    const html = renderToStaticMarkup(<ProductsPanel report={sampleProductsReport} />);

    expect(html).toContain("Tổng món đã bán");
    expect(html).toContain("Tổng doanh thu thuần");
    expect(html).toContain("Món chưa bán được");
    expect(html).toContain("Tỷ trọng doanh thu theo nhóm món");
    expect(html).toContain("Top 10 món bán chạy");
    expect(html).toContain("Top 10 Topping &amp; Tùy chọn");
    expect(html).toContain('aria-label="Chỉ số xếp hạng món"');
    expect(html).toContain("Doanh thu");
    expect(html).toContain("Số lượng");
    expect(html).toContain("Cà phê");
    expect(html).toContain("recharts-wrapper");
    expect(html).not.toContain("Chưa có dữ liệu nhóm món trong kỳ.");
    expect(html).not.toContain("Chưa có món nào bán trong kỳ.");
    expect(html).not.toContain("Chưa có topping/tùy chọn nào được chọn trong kỳ.");
    expect(html).not.toContain("Xếp hạng món bán");
    expect(html).not.toContain("Topping &amp; Tùy chọn đã bán");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("renders category shares, zero-mover badge, expanded size rows, and modifiers table in table view", () => {
    const html = renderToStaticMarkup(
      <ProductsPanel
        report={sampleProductsReport}
        view="table"
        defaultExpandedIds={["item-1\0Cà phê\0Cà phê sữa đá"]}
      />,
    );

    expect(html).toContain("Xếp hạng món bán");
    expect(html).toContain("Topping &amp; Tùy chọn đã bán");
    expect(html).toContain("Giảm giá");
    expect(html).toContain(formatVND(15_000));
    expect(html).toContain(formatVND(10_000));
    expect(html).toContain(formatVND(5_000));
    expect(html).toContain("Cà phê");
    expect(html).toContain("100%");
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Cỡ M");
    expect(html).toContain("Cỡ L");
    expect(html).toContain("Trà đào cam sả");
    expect(html).toContain("Chưa bán");
    expect(html).toContain("Trân châu trắng");
    expect(html).toContain(formatVND(60_000));
    expect(html).toContain("Tìm món…");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("keeps distinct row keys when the same menu_item_id was renamed mid-period", () => {
    const html = renderToStaticMarkup(
      <ProductsPanel
        view="table"
        report={{
          total_units_sold: 5,
          total_net_revenue_vnd: 250_000,
          categories: [],
          items: [
            {
              menu_item_id: "item-renamed",
              item_name: "Cà phê cũ",
              category_name: "Cà phê",
              units_sold: 2,
              gross_revenue_vnd: 100_000,
              comp_vnd: 0,
              net_revenue_vnd: 100_000,
              share_pct: 40,
              sizes: [{ size_name: "Size Cũ", units_sold: 2, net_revenue_vnd: 100_000 }],
            },
            {
              menu_item_id: "item-renamed",
              item_name: "Cà phê mới",
              category_name: "Cà phê",
              units_sold: 3,
              gross_revenue_vnd: 150_000,
              comp_vnd: 0,
              net_revenue_vnd: 150_000,
              share_pct: 60,
              sizes: [{ size_name: "Size Mới", units_sold: 3, net_revenue_vnd: 150_000 }],
            },
          ],
          modifiers: [],
        }}
        defaultExpandedIds={["item-renamed\0Cà phê\0Cà phê mới"]}
      />,
    );

    expect(html).toContain("Cà phê cũ");
    expect(html).toContain("Cà phê mới");
    expect(html).toContain("Size Mới");
    expect(html).not.toContain("Size Cũ");
  });

  it("renders empty states when no items, categories, or modifiers exist in table view", () => {
    const html = renderToStaticMarkup(
      <ProductsPanel
        view="table"
        report={{
          total_units_sold: 0,
          total_net_revenue_vnd: 0,
          categories: [],
          items: [],
          modifiers: [],
        }}
      />,
    );

    expect(html).toContain("Chưa có dữ liệu nhóm món trong kỳ.");
    expect(html).toContain("Chưa có món nào khớp bộ lọc.");
    expect(html).toContain("Chưa có topping/tùy chọn nào được chọn trong kỳ.");
  });

  it("renders empty states when no items, categories, or modifiers exist in chart view", () => {
    const html = renderToStaticMarkup(
      <ProductsPanel
        report={{
          total_units_sold: 0,
          total_net_revenue_vnd: 0,
          categories: [],
          items: [],
          modifiers: [],
        }}
      />,
    );

    expect(html).toContain("Chưa có dữ liệu nhóm món trong kỳ.");
    expect(html).toContain("Chưa có món nào bán trong kỳ.");
    expect(html).toContain("Chưa có topping/tùy chọn nào được chọn trong kỳ.");
  });
});

describe("ShiftsPanel", () => {
  const sampleShiftsReport = {
    active_shift: {
      id: "active-shift-12345678",
      state: "OPEN",
      opened_at: "2026-12-26T01:00:00Z",
      opener: { display_name: "Lan" },
      opening_float_vnd: 500_000,
    },
    summary: {
      closed_shifts_count: 2,
      discrepancy_shifts_count: 1,
      total_net_cash_sales_vnd: 1_200_000,
      total_net_qr_sales_vnd: 800_000,
      total_pay_in_vnd: 200_000,
      total_pay_out_vnd: 100_000,
      total_cash_difference_vnd: -20_000,
      total_qr_received_difference_vnd: 0,
      total_qr_refunded_difference_vnd: 0,
    },
    shifts: [
      {
        shift_id: "shift-ok-1",
        opened_at: "2026-12-25T01:00:00Z",
        closed_at: "2026-12-25T09:00:00Z",
        opener: { display_name: "An" },
        closer: { display_name: "An" },
        opening_float_vnd: 500_000,
        cash_payment_vnd: 550_000,
        cash_refund_vnd: 30_000,
        cash_payment_void_vnd: 20_000,
        manual_qr_payment_vnd: 420_000,
        manual_qr_refund_vnd: 20_000,
        manual_qr_payment_void_vnd: 0,
        expected_cash_vnd: 1_000_000,
        observed_cash_vnd: 1_000_000,
        cash_difference_vnd: 0,
        expected_manual_qr_received_vnd: 400_000,
        observed_manual_qr_received_vnd: 400_000,
        manual_qr_received_difference_vnd: 0,
        manual_qr_refunded_difference_vnd: 0,
        has_discrepancy: false,
      },
      {
        shift_id: "shift-diff-2",
        opened_at: "2026-12-25T09:30:00Z",
        closed_at: "2026-12-25T16:00:00Z",
        opener: { display_name: "Minh" },
        closer: { display_name: "Hùng" },
        opening_float_vnd: 500_000,
        cash_payment_vnd: 700_000,
        cash_refund_vnd: 0,
        cash_payment_void_vnd: 0,
        manual_qr_payment_vnd: 400_000,
        manual_qr_refund_vnd: 0,
        manual_qr_payment_void_vnd: 0,
        expected_cash_vnd: 1_100_000,
        observed_cash_vnd: 1_080_000,
        cash_difference_vnd: -20_000,
        expected_manual_qr_received_vnd: 400_000,
        observed_manual_qr_received_vnd: 400_000,
        manual_qr_received_difference_vnd: 0,
        manual_qr_refunded_difference_vnd: 0,
        has_discrepancy: true,
      },
    ],
  };

  it("renders chart view by default with active shift banner, 6 KPI cards, and shift charts", () => {
    const html = renderToStaticMarkup(<ShiftsPanel report={sampleShiftsReport} />);

    expect(html).toContain('href="/shift"');
    expect(html).toContain("Lan");
    expect(html).toContain("Số ca đã đóng");
    expect(html).toContain("1 ca có chênh lệch");
    expect(html).toContain("Tổng thực thu Tiền mặt");
    expect(html).toContain("Tổng thực thu VietQR");
    expect(html).toContain("Thu / Chi trong ca");
    expect(html).toContain("Tổng chênh lệch Tiền mặt");
    expect(html).toContain("Tổng chênh lệch VietQR");
    expect(html).toContain(formatVND(1_200_000));
    expect(html).toContain(formatVND(800_000));
    expect(html).toContain(`-${formatVND(20_000)}`);
    expect(html).toContain("Thực thu theo từng ca");
    expect(html).toContain("Chênh lệch đối soát theo ca");
    expect(html).toContain("recharts-wrapper");
    expect(html).not.toContain("Danh sách ca đã đóng");
    expect(html).not.toContain("NaN");
  });

  it("caps shift charts to 30 most recent closed shifts with Vietnamese subtitle note", () => {
    const manyShifts = Array.from({ length: 32 }, (_, idx) => {
      const day = String((idx % 28) + 1).padStart(2, "0");
      const month = idx < 28 ? "11" : "12";
      return {
        shift_id: `shift-${idx + 1}`,
        opened_at: `2026-${month}-${day}T01:00:00Z`,
        closed_at: `2026-${month}-${day}T09:00:00Z`,
        opener: { display_name: `NV ${idx + 1}` },
        closer: { display_name: `NV ${idx + 1}` },
        opening_float_vnd: 500_000,
        cash_payment_vnd: 100_000,
        manual_qr_payment_vnd: 50_000,
        cash_difference_vnd: idx === 31 ? -10_000 : 0,
        manual_qr_received_difference_vnd: 0,
        manual_qr_refunded_difference_vnd: 0,
        has_discrepancy: idx === 31,
      };
    });

    const chartHtml = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          summary: { closed_shifts_count: 32, discrepancy_shifts_count: 1 },
          shifts: manyShifts,
        }}
      />,
    );
    expect(chartHtml).toContain(
      "Hiển thị 30 ca gần nhất — chuyển sang Bảng để xem toàn bộ 32 ca.",
    );

    const tableHtml = renderToStaticMarkup(
      <ShiftsPanel
        view="table"
        report={{
          summary: { closed_shifts_count: 32, discrepancy_shifts_count: 1 },
          shifts: manyShifts,
        }}
      />,
    );
    expect(tableHtml).toContain("Danh sách ca đã đóng");
    expect(tableHtml).toContain("NV 1");
    expect(tableHtml).toContain("NV 32");
    expect(tableHtml).not.toContain("Hiển thị 30 ca gần nhất");
  });

  it("renders active shift banner, KPI cards, and closed shifts table with discrepancy badges in table view", () => {
    const html = renderToStaticMarkup(<ShiftsPanel view="table" report={sampleShiftsReport} />);

    expect(html).toContain('href="/shift"');
    expect(html).toContain("Lan");
    expect(html).toContain("Số ca đã đóng");
    expect(html).toContain("1 ca có chênh lệch");
    expect(html).toContain("Danh sách ca đã đóng");
    expect(html).toContain("Khớp");
    expect(html).toContain("Có lệch");
    expect(html).toContain(formatVND(1_200_000));
    expect(html).toContain(formatVND(800_000));
    expect(html).toContain(`-${formatVND(20_000)}`);
    expect(html).not.toContain("Thực thu theo từng ca");
    expect(html).not.toContain("Chênh lệch đối soát theo ca");
    expect(html).not.toContain("NaN");
  });

  it("shows VietQR received and refunded discrepancies separately without offsetting to 0", () => {
    const html = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          summary: {
            closed_shifts_count: 2,
            discrepancy_shifts_count: 1,
            total_cash_difference_vnd: 0,
            total_qr_received_difference_vnd: 50_000,
            total_qr_refunded_difference_vnd: -50_000,
          },
          shifts: [],
        }}
      />,
    );

    const qrStart = html.indexOf("Tổng chênh lệch VietQR");
    expect(qrStart).toBeGreaterThan(-1);
    const qrCardHtml = html.slice(qrStart, qrStart + 320);

    expect(qrCardHtml).toContain(`Nhận: +${formatVND(50_000)}`);
    expect(qrCardHtml).toContain(`Hoàn: -${formatVND(50_000)}`);
    expect(qrCardHtml).toContain("text-destructive");
    expect(qrCardHtml).not.toContain("text-success");
    expect(qrCardHtml).not.toContain(`Nhận: ${formatVND(0)}`);
  });

  it("renders manual_qr_refunded_difference_vnd in destructive tone and null diffs as muted in table view", () => {
    const html = renderToStaticMarkup(
      <ShiftsPanel
        view="table"
        report={{
          summary: {
            closed_shifts_count: 2,
            discrepancy_shifts_count: 1,
            total_cash_difference_vnd: 0,
            total_qr_received_difference_vnd: 0,
            total_qr_refunded_difference_vnd: -20_000,
          },
          shifts: [
            {
              shift_id: "shift-qr-refund-diff",
              opened_at: "2026-12-26T01:00:00Z",
              closed_at: "2026-12-26T09:00:00Z",
              opener: { display_name: "An" },
              closer: { display_name: "Bình" },
              opening_float_vnd: 500_000,
              expected_cash_vnd: 1_000_000,
              observed_cash_vnd: 1_000_000,
              cash_difference_vnd: 0,
              expected_manual_qr_received_vnd: 400_000,
              observed_manual_qr_received_vnd: 400_000,
              manual_qr_received_difference_vnd: 0,
              manual_qr_refunded_difference_vnd: -20_000,
              has_discrepancy: true,
            },
            {
              shift_id: "shift-null-diff",
              opened_at: "2026-12-25T01:00:00Z",
              closed_at: "2026-12-25T09:00:00Z",
              opener: { display_name: "Chi" },
              closer: { display_name: "Dung" },
              opening_float_vnd: 500_000,
              cash_difference_vnd: undefined,
              manual_qr_received_difference_vnd: undefined,
              manual_qr_refunded_difference_vnd: undefined,
              has_discrepancy: false,
            },
          ],
        }}
      />,
    );

    const diffRowStart = html.indexOf("Bình");
    const nullRowStart = html.indexOf("Dung");
    expect(diffRowStart).toBeGreaterThan(-1);
    expect(nullRowStart).toBeGreaterThan(diffRowStart);

    const diffRowHtml = html.slice(diffRowStart, nullRowStart);
    expect(diffRowHtml).toContain(`Nhận: ${formatVND(0)}`);
    expect(diffRowHtml).toContain(`class="font-bold text-destructive">Hoàn: -${formatVND(20_000)}</div>`);
    expect(diffRowHtml).toContain("Có lệch");

    const nullRowHtml = html.slice(nullRowStart);
    expect(nullRowHtml).toContain('class="font-bold text-muted-foreground">—</div>');
    expect(nullRowHtml).toContain('class="font-bold text-muted-foreground">Nhận: —</div>');
    expect(nullRowHtml).toContain('class="font-bold text-muted-foreground">Hoàn: —</div>');
    expect(nullRowHtml).not.toContain('class="font-bold text-success">—</div>');
  });

  it("renders empty states cleanly when there are no closed shifts or no discrepancies", () => {
    const emptyChartHtml = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          summary: {
            closed_shifts_count: 0,
            discrepancy_shifts_count: 0,
          },
          shifts: [],
        }}
      />,
    );
    expect(emptyChartHtml).toContain("Chưa có ca làm việc nào đã đóng trong kỳ.");
    expect(emptyChartHtml).not.toContain("NaN");

    const balancedChartHtml = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          summary: {
            closed_shifts_count: 1,
            discrepancy_shifts_count: 0,
          },
          shifts: [
            {
              shift_id: "shift-balanced",
              opened_at: "2026-12-26T01:00:00Z",
              closed_at: "2026-12-26T09:00:00Z",
              cash_payment_vnd: 500_000,
              cash_difference_vnd: 0,
              manual_qr_received_difference_vnd: 0,
              manual_qr_refunded_difference_vnd: 0,
              has_discrepancy: false,
            },
          ],
        }}
      />,
    );
    expect(balancedChartHtml).toContain("Không có chênh lệch đối soát trong các ca đã đóng.");

    const emptyTableHtml = renderToStaticMarkup(
      <ShiftsPanel
        view="table"
        report={{
          summary: {
            closed_shifts_count: 0,
            discrepancy_shifts_count: 0,
          },
          shifts: [],
        }}
      />,
    );
    expect(emptyTableHtml).toContain("Chưa có ca làm việc nào đã đóng trong kỳ.");
  });
});

describe("OperationsPanel", () => {
  const sampleOperationsReport = {
    losses: {
      cancellations: { count: 2, amount_vnd: 80_000 },
      wastes: { count: 1, amount_vnd: 50_000 },
      remakes: { count: 3, amount_vnd: 120_000 },
      comps: { count: 1, amount_vnd: 40_000 },
      refunds: { count: 1, amount_vnd: 30_000 },
      payment_voids: { count: 1, amount_vnd: 60_000 },
    },
    by_reason: [
      { kind: "CANCELLATION", reason: "ORDER_ENTRY_ERROR", count: 1, amount_vnd: 35_000 },
      { kind: "CANCELLATION", reason: "ITEM_UNAVAILABLE", count: 1, amount_vnd: 45_000 },
      { kind: "WASTE", reason: "PREPARATION_ERROR", count: 1, amount_vnd: 50_000 },
      { kind: "PAYMENT_VOID", reason: "WRONG_METHOD", count: 1, amount_vnd: 60_000 },
    ],
    kds: {
      total_units: 25,
      fulfilled_units: 18,
      cancelled_units: 5,
      wasted_units: 2,
      remake_units: 3,
      waste_rate_pct: 10,
      avg_wait_seconds: 18.5,
      avg_prep_seconds: 95.1,
      avg_total_seconds: 113.6,
      p90_total_seconds: 180,
      avg_handoff_seconds: undefined,
    },
    staff: [
      {
        staff_id: "staff-1",
        display_name: "Minh",
        login_code: "MINH",
        roles: ["CASHIER", "MANAGER"],
        completed_sales_count: 15,
        payments_collected_vnd: 950_000,
        units_prepared_count: 4,
        cancellations_count: 1,
        wastes_count: 0,
        refunds_count: 1,
        payment_voids_count: 1,
      },
    ],
    recent_incidents: [
      {
        occurred_at: "2026-12-26T04:00:00Z",
        kind: "WASTE",
        item_or_label: "Iced Latte",
        amount_vnd: 50_000,
        reason: "PREPARATION_ERROR",
        note: "Đổ tại quầy",
        actor_name: "An",
        approver_name: "Hùng",
        service_session_id: "session-abc-123",
      },
    ],
  };

  it("formats duration values cleanly with em-dash for null/invalid", () => {
    expect(formatDurationSeconds(null)).toBe("—");
    expect(formatDurationSeconds(undefined)).toBe("—");
    expect(formatDurationSeconds(Number.NaN)).toBe("—");
    expect(formatDurationSeconds(18.4)).toBe("18 giây");
    expect(formatDurationSeconds(95.1)).toBe("01:35");
    expect(formatDurationSeconds(180)).toBe("03:00");
  });

  it("renders chart view by default with 6 loss KPI cards, donut, top reasons, KDS stages, and staff chart", () => {
    const html = renderToStaticMarkup(
      <OperationsPanel canInspectAudit report={sampleOperationsReport} />,
    );

    expect(html).toContain("Hủy món");
    expect(html).toContain("Làm hỏng");
    expect(html).toContain("Làm lại (tham khảo)");
    expect(html).toContain("Miễn tính tiền");
    expect(html).toContain("Hoàn tiền");
    expect(html).toContain("Hủy thanh toán");
    expect(html).toContain("Cơ cấu giá trị thất thoát theo loại");
    expect(html).toContain("Không bao gồm Làm lại (tham khảo).");
    expect(html).toContain("Tổng thất thoát");
    expect(html).toContain(formatVND(260_000));
    expect(html).toContain("Top lý do thất thoát");
    expect(html).toContain("Cấu trúc thời gian pha chế (KDS)");
    expect(html).toContain("01:54");
    expect(html).toContain("03:00");
    expect(html).toContain("10%");
    expect(html).toContain("Hiệu suất nhân viên");
    expect(html).toContain('aria-label="Chỉ số hiệu suất nhân viên"');
    expect(html).toContain("Tiền thu");
    expect(html).toContain("Ly pha");
    expect(html).toContain("Đơn đóng");
    expect(html).toContain("recharts-wrapper");
    expect(html).not.toContain("Thất thoát theo lý do");
    expect(html).not.toContain("Tốc độ pha chế (KDS)");
    expect(html).not.toContain("Hoạt động nhân viên");
    expect(html).not.toContain("Sự cố gần đây");
    expect(html).not.toContain("/history/audit");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("renders losses, reason breakdown, KDS speeds, staff roles, and audit link for incidents in table view", () => {
    const html = renderToStaticMarkup(
      <OperationsPanel view="table" canInspectAudit report={sampleOperationsReport} />,
    );

    expect(html).toContain("Làm lại (tham khảo)");
    expect(html).toContain("Thất thoát theo lý do");
    expect(html).toContain("Tốc độ pha chế (KDS)");
    expect(html).toContain("Hoạt động nhân viên");
    expect(html).toContain("Sự cố gần đây");
    expect(html).toContain("Nhập sai đơn");
    expect(html).toContain("Hết món / nguyên liệu");
    expect(html).toContain("Lỗi pha chế");
    expect(html).toContain("Sai phương thức");
    expect(html).toContain("10%");
    expect(html).toContain("19 giây");
    expect(html).toContain("01:35");
    expect(html).toContain("01:54");
    expect(html).toContain("03:00");
    expect(html).toContain("Thu ngân, Quản lý");
    expect(html).toContain("Iced Latte");
    expect(html).toContain("Đổ tại quầy");
    expect(html).toContain("/history/audit?session=session-abc-123");
    expect(html).not.toContain("Cơ cấu giá trị thất thoát theo loại");
    expect(html).not.toContain("recharts-wrapper");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("hides audit links when user lacks audit.inspect and renders empty states cleanly in table view", () => {
    const html = renderToStaticMarkup(
      <OperationsPanel
        view="table"
        canInspectAudit={false}
        report={{
          losses: {},
          by_reason: [],
          kds: {
            total_units: 0,
            fulfilled_units: 0,
            waste_rate_pct: undefined,
            avg_wait_seconds: undefined,
            avg_prep_seconds: undefined,
            avg_total_seconds: undefined,
            p90_total_seconds: undefined,
            avg_handoff_seconds: undefined,
          },
          staff: [],
          recent_incidents: [
            {
              occurred_at: "2026-12-26T04:00:00Z",
              kind: "COMP",
              item_or_label: "A001",
              amount_vnd: 30_000,
              reason: "CAFE_ERROR",
              actor_name: "An",
              service_session_id: "session-hidden",
            },
          ],
        }}
      />,
    );

    expect(html).not.toContain("/history/audit");
    expect(html).toContain("Chưa có dữ liệu thất thoát theo lý do trong kỳ.");
    expect(html).toContain("Chưa có hoạt động nhân viên trong kỳ.");
    expect(html).toContain("Lỗi của quán");
    expect(html).not.toContain("NaN%");
  });

  it("renders empty states cleanly in chart view", () => {
    const html = renderToStaticMarkup(
      <OperationsPanel
        report={{
          losses: {},
          by_reason: [],
          kds: {
            total_units: 0,
            fulfilled_units: 0,
            waste_rate_pct: undefined,
            avg_wait_seconds: undefined,
            avg_prep_seconds: undefined,
            avg_total_seconds: undefined,
            p90_total_seconds: undefined,
            avg_handoff_seconds: undefined,
          },
          staff: [],
          recent_incidents: [],
        }}
      />,
    );

    expect(html).toContain("Không phát sinh thất thoát trong kỳ.");
    expect(html).toContain("Chưa có dữ liệu thất thoát theo lý do trong kỳ.");
    expect(html).toContain("Chưa có dữ liệu tốc độ pha chế trong kỳ.");
    expect(html).toContain("Chưa có hoạt động nhân viên trong kỳ.");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("renders direct-fulfillment totals and em-dash stage timings with hidden stacked bar when stages are null", () => {
    const directKds = {
      total_units: 5,
      fulfilled_units: 5,
      avg_total_seconds: 105,
      p90_total_seconds: 130,
      avg_wait_seconds: null,
      avg_prep_seconds: null,
      avg_handoff_seconds: null,
    } as unknown as ReportsKDSSpeedSummary;

    const chartHtml = renderToStaticMarkup(
      <OperationsPanel view="chart" report={{ losses: {}, by_reason: [], kds: directKds, staff: [], recent_incidents: [] }} />,
    );
    expect(chartHtml).toContain("Tổng thời gian ra món TB");
    expect(chartHtml).toContain("01:45");
    expect(chartHtml).toContain("P90");
    expect(chartHtml).toContain("02:10");
    expect(chartHtml).not.toContain("Chưa có dữ liệu tốc độ pha chế trong kỳ.");
    expect(chartHtml).not.toContain('aria-label="Phân rã thời gian pha chế theo chặng"');
    expect(chartHtml).not.toContain("0s");
    expect(chartHtml).not.toContain("0 giây");
    expect(chartHtml).toContain("—");
    // All 3 stage cards should show "—" instead of "0 giây" / "0s".
    const stageLabels = ["Chờ bắt đầu", "Pha chế", "Chờ giao"];
    for (const label of stageLabels) {
      const idx = chartHtml.indexOf(`<span>${label}</span>`);
      expect(idx).toBeGreaterThan(-1);
      const cardSlice = chartHtml.slice(idx, idx + 220);
      expect(cardSlice).toContain(">—</div>");
      expect(cardSlice).not.toContain("0 giây");
      expect(cardSlice).not.toContain("0s");
    }

    const tableHtml = renderToStaticMarkup(
      <OperationsPanel view="table" report={{ losses: {}, by_reason: [], kds: directKds, staff: [], recent_incidents: [] }} />,
    );
    expect(tableHtml).toContain("Tổng thời gian ra món TB");
    expect(tableHtml).toContain("01:45");
    expect(tableHtml).toContain("P90 ra món");
    expect(tableHtml).toContain("02:10");
    expect(tableHtml).not.toContain("0s");
    expect(tableHtml).not.toContain("0 giây");
    for (const label of ["Chờ bắt đầu TB", "Pha chế TB", "Chờ giao TB"]) {
      const idx = tableHtml.indexOf(`>${label}</div>`);
      expect(idx).toBeGreaterThan(-1);
      const cardSlice = tableHtml.slice(idx, idx + 220);
      expect(cardSlice).toContain(">—</div>");
      expect(cardSlice).not.toContain("0 giây");
      expect(cardSlice).not.toContain("0s");
    }
  });

  it("adapts KDS section headings when the kds store feature is OFF and keeps (KDS) labels when ON", () => {
    mockKdsEnabled = false;
    const directKds = {
      total_units: 5,
      fulfilled_units: 5,
      avg_total_seconds: 105,
      p90_total_seconds: 130,
      avg_wait_seconds: null,
      avg_prep_seconds: null,
      avg_handoff_seconds: null,
    } as unknown as ReportsKDSSpeedSummary;

    const chartOffHtml = renderToStaticMarkup(
      <OperationsPanel view="chart" report={{ losses: {}, by_reason: [], kds: directKds, staff: [], recent_incidents: [] }} />,
    );
    expect(chartOffHtml).toContain("Cấu trúc thời gian ra món");
    expect(chartOffHtml).not.toContain("(KDS)");

    const tableOffHtml = renderToStaticMarkup(
      <OperationsPanel view="table" report={{ losses: {}, by_reason: [], kds: directKds, staff: [], recent_incidents: [] }} />,
    );
    expect(tableOffHtml).toContain("Tốc độ ra món");
    expect(tableOffHtml).not.toContain("(KDS)");

    mockKdsEnabled = true;
    const chartOnHtml = renderToStaticMarkup(
      <OperationsPanel view="chart" report={{ losses: {}, by_reason: [], kds: directKds, staff: [], recent_incidents: [] }} />,
    );
    expect(chartOnHtml).toContain("Cấu trúc thời gian pha chế (KDS)");

    const tableOnHtml = renderToStaticMarkup(
      <OperationsPanel view="table" report={{ losses: {}, by_reason: [], kds: directKds, staff: [], recent_incidents: [] }} />,
    );
    expect(tableOnHtml).toContain("Tốc độ pha chế (KDS)");
  });
});

describe("PrintHandoverButton", () => {
  it("renders 80mm/A4 paper toggle and handover print button", () => {
    const html = renderToStaticMarkup(<PrintHandoverButton shiftId="shift-123" />);

    expect(html).toContain("80mm");
    expect(html).toContain("A4");
    expect(html).toContain("In phiếu kết ca");
    expect(html).toContain('aria-pressed="true"');
  });

  it("supports custom label and compact styling", () => {
    const html = renderToStaticMarkup(
      <PrintHandoverButton shiftId="shift-123" label="In lại phiếu" compact />,
    );

    expect(html).toContain("In lại phiếu");
    expect(html).toContain("80mm");
    expect(html).toContain("A4");
  });
});

describe("ReportsToolbar view toggle", () => {
  it("renders chart/table radiogroup defaulting to chart and reflecting table mode", () => {
    const chartHtml = renderToStaticMarkup(
      <ReportsToolbar
        exportConfig={{
          allLabel: "Xuất toàn bộ kỳ (7 sheet)",
          allHint: "Tổng quan",
          sectionLabel: "Xuất tab hiện tại",
          sectionHint: "Tổng quan",
        }}
        isExporting={false}
        onExport={() => {}}
        range={makeRange("7d")}
        search={{ preset: "7d" }}
        onSearchChange={() => {}}
        rangeError={null}
        isFetching={false}
        onRefresh={() => {}}
      />,
    );
    expect(chartHtml).toContain('role="radiogroup"');
    expect(chartHtml).toContain("Biểu đồ");
    expect(chartHtml).toContain("Bảng");
    expect(chartHtml).toMatch(/aria-checked="true"[^>]*>.*Biểu đồ/);

    const tableHtml = renderToStaticMarkup(
      <ReportsToolbar
        exportConfig={{
          allLabel: "Xuất toàn bộ kỳ (7 sheet)",
          allHint: "Tổng quan",
          sectionLabel: "Xuất tab hiện tại",
          sectionHint: "Tổng quan",
        }}
        isExporting={false}
        onExport={() => {}}
        range={makeRange("7d")}
        search={{ preset: "7d", view: "table" }}
        onSearchChange={() => {}}
        rangeError={null}
        isFetching={false}
        onRefresh={() => {}}
      />,
    );
    expect(tableHtml).toMatch(/aria-checked="true"[^>]*>.*Bảng/);
  });
});

describe("ShiftSalesSummarySection", () => {
  it("renders Giảm giá beside Miễn tính tiền with Hoàn tiền, Hủy món, order count, and AOV", () => {
    const html = renderToStaticMarkup(
      <ShiftSalesSummarySection
        summary={{
          gross_sales_vnd: 500_000,
          discount_vnd: 42_000,
          comp_vnd: 18_000,
          refunded_vnd: 12_000,
          cancelled_vnd: 30_000,
          net_revenue_vnd: 440_000,
          completed_sales_count: 11,
          average_order_value_vnd: 40_000,
        }}
      />,
    );

    expect(html).toContain("Giảm giá");
    expect(html).toContain(formatVND(42_000));
    expect(html).toContain("Miễn tính tiền");
    expect(html).toContain(formatVND(18_000));
    expect(html).toContain("Hoàn tiền");
    expect(html).toContain(formatVND(12_000));
    expect(html).toContain("Hủy món");
    expect(html).toContain(formatVND(30_000));
    expect(html).toContain(formatVND(500_000));
    expect(html).toContain(formatVND(440_000));
    expect(html).toContain("Số hóa đơn");
    expect(html).toContain("11");
    expect(html).toContain("Trung bình hóa đơn");
    expect(html).toContain(formatVND(40_000));
  });

  it("renders em-dash for null/undefined average_order_value_vnd and 0 for missing refunded/cancelled", () => {
    const html = renderToStaticMarkup(
      <ShiftSalesSummarySection
        summary={{
          gross_sales_vnd: 0,
          discount_vnd: 0,
          comp_vnd: 0,
          net_revenue_vnd: 0,
          completed_sales_count: 0,
          average_order_value_vnd: undefined,
        }}
      />,
    );

    expect(html).toContain("Hoàn tiền");
    expect(html).toContain("Hủy món");
    expect(html).toContain("Trung bình hóa đơn");
    expect(html).toContain("—");
    expect(html).not.toContain("NaN");
  });
});

describe("ShiftsPanel active shift peek", () => {
  it("renders 'Xem chi tiết ca' beside 'Mở màn hình ca' and invokes onInspectActiveShift(id)", () => {
    const report = {
      active_shift: {
        id: "active-shift-999",
        state: "OPEN",
        opened_at: "2026-12-26T01:00:00Z",
        opener: { display_name: "Lan" },
        opening_float_vnd: 500_000,
      },
      summary: { closed_shifts_count: 0 },
      shifts: [],
    };

    let inspectedId: string | null = null;
    const onInspectActiveShift = (id: string) => {
      inspectedId = id;
    };

    const html = renderToStaticMarkup(
      <ShiftsPanel report={report} onInspectActiveShift={onInspectActiveShift} />,
    );
    expect(html).toContain("Xem chi tiết ca");
    expect(html).toContain("Mở màn hình ca");
    expect(html.indexOf("Xem chi tiết ca")).toBeGreaterThan(-1);

    const tree = ShiftsPanel({ report, onInspectActiveShift });
    const button = findButtonByText(tree, "Xem chi tiết ca");
    expect(button).not.toBeNull();
    expect(button?.props.disabled).toBe(false);
    button?.props.onClick?.();
    expect(inspectedId).toBe("active-shift-999");
  });
});

describe("SalesShiftInspector (closed drawer)", () => {
  const closedShiftData: ShiftClosedShiftDetailResponse = {
    id: "closed-shift-12345678",
    opened_at: "2026-12-26T01:00:00Z",
    closed_at: "2026-12-26T09:00:00Z",
    opener: { display_name: "An" },
    starter: { display_name: "Bình" },
    closer: { display_name: "Chi" },
    approver: { display_name: "Hùng" },
    opening_float_vnd: 500_000,
    cash_payment_vnd: 600_000,
    pay_in_vnd: 100_000,
    pay_out_vnd: 50_000,
    cash_refund_vnd: 20_000,
    cash_payment_void_vnd: 0,
    manual_qr_payment_vnd: 300_000,
    manual_qr_payment_void_vnd: 0,
    expected_cash_vnd: 1_130_000,
    observed_cash_vnd: 1_110_000,
    cash_difference_vnd: -20_000,
    expected_manual_qr_received_vnd: 300_000,
    observed_manual_qr_received_vnd: 300_000,
    manual_qr_received_difference_vnd: 0,
    expected_manual_qr_refunded_vnd: 0,
    observed_manual_qr_refunded_vnd: 0,
    manual_qr_refunded_difference_vnd: 0,
    has_discrepancy: true,
    cash_counts: [
      {
        id: "cc-1",
        sequence: 1,
        counted_at: "2026-12-26T08:50:00Z",
        counted_by: { display_name: "Chi" },
        counted_cash_vnd: 1_110_000,
      },
    ],
    qr_observations: [
      {
        id: "qr-1",
        sequence: 1,
        observed_at: "2026-12-26T08:55:00Z",
        observed_by: { display_name: "Chi" },
        observed_received_vnd: 300_000,
        observed_refunded_vnd: 0,
      },
    ],
    discrepancies: [
      {
        dimension: "CASH",
        difference_vnd: -20_000,
        reason: "COUNTING_ERROR",
        note: "Thiếu 1 tờ 20k",
      },
    ],
  };

  const shiftDetailData: ReportsShiftDetailResponse = {
    shift: {
      id: "closed-shift-12345678",
      state: "CLOSED",
      opened_at: "2026-12-26T01:00:00Z",
      closed_at: "2026-12-26T09:00:00Z",
      opener: { display_name: "An" },
      closer: { display_name: "Chi" },
    },
    sales_summary: {
      gross_sales_vnd: 950_000,
      discount_vnd: 50_000,
      comp_vnd: 25_000,
      net_revenue_vnd: 875_000,
      completed_sales_count: 10,
      average_order_value_vnd: 87_500,
    },
    payment_methods: [
      {
        method: "CASH",
        received_count: 6,
        received_vnd: 600_000,
        refunded_count: 1,
        refunded_vnd: 20_000,
        net_collected_vnd: 580_000,
      },
      {
        method: "MANUAL_QR",
        received_count: 4,
        received_vnd: 300_000,
        refunded_count: 0,
        refunded_vnd: 0,
        net_collected_vnd: 300_000,
      },
    ],
    service_modes: [
      { service_mode: "DINE_IN", sales_count: 7, units_sold: 14, net_revenue_vnd: 600_000 },
      { service_mode: "TAKEAWAY", sales_count: 3, units_sold: 6, net_revenue_vnd: 275_000 },
    ],
    categories: [
      {
        category_name: "Cà phê",
        units_sold: 12,
        net_revenue_vnd: 500_000,
        items: [{ item_name: "Cà phê sữa đá", units_sold: 12, net_revenue_vnd: 500_000 }],
      },
    ],
    promotions: {
      no_promotion_sales_count: 8,
      no_promotion_net_revenue_vnd: 700_000,
      promotions: [
        { promotion_id: "p1", promotion_name: "Combo sáng", bill_count: 2, discount_vnd: 50_000 },
      ],
    },
    cash_movements: [
      {
        id: "mov-1",
        method: "PAY_IN",
        amount_vnd: 100_000,
        reason: "ADD_CHANGE_FUND",
        note: "Đổi tiền lẻ",
        occurred_at: "2026-12-26T02:00:00Z",
        initiated_by: { display_name: "An" },
      },
    ],
    orders: [
      {
        completed_sale_id: "sale-closed-1",
        service_number: "S00088",
        service_mode: "DINE_IN",
        table_names: ["Bàn 5"],
        payment_methods: ["CASH"],
        net_total_vnd: 90_000,
        post_sale_comp_vnd: 0,
        completed_at: "2026-12-26T05:00:00Z",
      },
    ],
  };

  beforeEach(() => {
    mockClosedShiftQuery = {
      data: closedShiftData,
      isPending: false,
      isError: false,
      error: null,
    };
    mockShiftDetailState = {
      detail: shiftDetailData,
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };
  });

  it("renders upgraded sales summary, breakdowns, orders list, reconciliation, counts, movements, discrepancies, and PrintHandoverButton", () => {
    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId="closed-shift-12345678" presentation="drawer" onClose={() => {}} />,
    );

    // Upgraded sales summary
    expect(html).toContain("Tổng quan bán hàng trong ca");
    expect(html).toContain(formatVND(950_000));
    expect(html).toContain(formatVND(875_000));
    expect(html).toContain(formatVND(50_000));
    expect(html).toContain(formatVND(25_000));
    expect(html).toContain("Số hóa đơn");
    expect(html).toContain("10");
    expect(html).toContain("Trung bình hóa đơn");
    expect(html).toContain(formatVND(87_500));

    // Shared breakdown sections
    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Tiền mặt (6)");
    expect(html).toContain("Nguồn đơn hàng");
    expect(html).toContain("Chương trình khuyến mãi");
    expect(html).toContain("Combo sáng");
    expect(html).toContain("Món và Nhóm món");
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Danh sách đơn hàng trong ca");
    expect(html).toContain("#S00088");
    expect(html).toContain("Bàn 5");

    // Existing immutable reconciliation, counts, QR observations, movements, discrepancies, print
    expect(html).toContain("Bảng đối soát");
    expect(html).toContain("Lịch sử kiểm đếm tiền mặt");
    expect(html).toContain("Lịch sử đối soát VietQR");
    expect(html).toContain("Thu / Chi trong ca");
    expect(html).toContain("Đổi tiền lẻ");
    expect(html).toContain("Lý do chênh lệch");
    expect(html).toContain("Thiếu 1 tờ 20k");
    expect(html).toContain("In phiếu kết ca");
  });

  it("renders a fallback alert beneath reconciliation sections when shiftDetailQuery fails while detailQuery succeeds", () => {
    mockShiftDetailState = {
      detail: null,
      isPending: false,
      isFetching: false,
      error: new Error("Network down"),
      refetch: async () => ({} as never),
    };

    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId="closed-shift-12345678" presentation="drawer" onClose={() => {}} />,
    );

    expect(html).toContain("Bảng đối soát");
    expect(html).toContain('role="alert"');
    expect(html).toContain("Không thể tải đầy đủ phân tích bán hàng và danh sách đơn hàng");
    expect(html.indexOf('role="alert"')).toBeGreaterThan(html.indexOf("Lý do chênh lệch"));
  });

  it("nests SaleDetailSheet inside SheetContent and cancels outer close while a sale is open", () => {
    const drawerSource = readFileSync(
      new URL("./shift-inspector.tsx", import.meta.url),
      "utf8",
    );
    const contentOpen = drawerSource.indexOf("<SheetContent");
    const saleSheet = drawerSource.indexOf("<SaleDetailSheet");
    const contentClose = drawerSource.indexOf("</SheetContent>");
    expect(contentOpen).toBeGreaterThan(-1);
    expect(saleSheet).toBeGreaterThan(contentOpen);
    expect(contentClose).toBeGreaterThan(saleSheet);
    expect(drawerSource).toContain("eventDetails?.cancel()");
  });
});
