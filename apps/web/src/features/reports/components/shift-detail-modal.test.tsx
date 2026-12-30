import { afterAll, beforeEach, describe, expect, it, mock } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import type {
  ReportsHandoverCashMovement,
  ReportsShiftDetailResponse,
  ReportsShiftOrderRow,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";

const realUseReports = { ...(await import("../api/use-reports")) };

let isolated = true;
let mockShiftDetailState: ReturnType<typeof realUseReports.useShiftDetail> = {
  detail: null,
  isPending: true,
  isFetching: false,
  error: null,
  refetch: async () => ({} as never),
};
let lastHookArgs: { shiftId: string | null; options?: { enabled?: boolean; live?: boolean } } | null = null;

afterAll(() => {
  isolated = false;
});

mock.module("@/features/reports/api/use-reports", () => ({
  ...realUseReports,
  useShiftDetail: (shiftId: string | null, options?: { enabled?: boolean; live?: boolean }) => {
    if (!isolated) return realUseReports.useShiftDetail(shiftId, options);
    lastHookArgs = { shiftId, options };
    return mockShiftDetailState;
  },
}));

const { SalesShiftInspector, SalesShiftInspectorContent } = await import("./shift-inspector");
const {
  ShiftCashMovementsList,
  ShiftCategoriesTable,
  ShiftDetailKpiGrid,
  ShiftManualDiscountsCard,
  ShiftOrdersList,
  ShiftPaymentMethodsCard,
  ShiftPromotionsCard,
  ShiftServiceModesCard,
  ShiftUnpaidPanel,
} = await import("./shift-detail-sections");

const FORBIDDEN_PLACEHOLDERS = [
  "VAT",
  "Phí dịch vụ",
  "Phí vận chuyển",
  "Hoa hồng đối tác",
  "Tổng số khách",
  "Phiếu thanh toán nợ",
];

function makeOpenShiftDetail(overrides?: Partial<ReportsShiftDetailResponse>): ReportsShiftDetailResponse {
  return {
    shift: {
      id: "abcd1234-5678-90ef-1234-567890abcdef",
      state: "OPEN",
      opened_at: "2026-12-27T01:00:00Z",
      opener: { display_name: "Lan Anh", login_code: "LAN" },
    },
    drawer: {
      opening_float_vnd: 500_000,
      cash_payment_vnd: 600_000,
      pay_in_vnd: 150_000,
      pay_out_vnd: 80_000,
      cash_refund_vnd: 20_000,
      expected_cash_vnd: 1_150_000,
      manual_qr_payment_vnd: 400_000,
      manual_qr_refund_vnd: 0,
    },
    sales_summary: {
      gross_sales_vnd: 1_200_000,
      discount_vnd: 100_000,
      comp_vnd: 50_000,
      prior_shift_comp_vnd: 15_000,
      refunded_vnd: 20_000,
      cancelled_vnd: 35_000,
      net_revenue_vnd: 1_050_000,
      completed_sales_count: 14,
      units_sold: 28,
      average_order_value_vnd: 75_000,
    },
    payment_methods: [
      {
        method: "CASH",
        received_count: 9,
        received_vnd: 600_000,
        refunded_count: 1,
        refunded_vnd: 20_000,
        net_collected_vnd: 580_000,
      },
      {
        method: "MANUAL_QR",
        received_count: 5,
        received_vnd: 400_000,
        refunded_count: 0,
        refunded_vnd: 0,
        net_collected_vnd: 400_000,
      },
    ],
    service_modes: [
      { service_mode: "DINE_IN", sales_count: 10, units_sold: 20, net_revenue_vnd: 780_000 },
      { service_mode: "TAKEAWAY", sales_count: 4, units_sold: 8, net_revenue_vnd: 270_000 },
    ],
    categories: [
      {
        category_name: "Cà phê",
        units_sold: 18,
        net_revenue_vnd: 630_000,
        items: [
          { item_name: "Cà phê sữa đá", units_sold: 12, net_revenue_vnd: 420_000 },
          { item_name: "Bạc xỉu", units_sold: 6, net_revenue_vnd: 210_000 },
        ],
      },
      {
        category_name: "Trà trái cây",
        units_sold: 10,
        net_revenue_vnd: 420_000,
        items: [{ item_name: "Trà đào cam sả", units_sold: 10, net_revenue_vnd: 420_000 }],
      },
    ],
    promotions: {
      no_promotion_sales_count: 8,
      no_promotion_net_revenue_vnd: 600_000,
      promotions: [
        { promotion_id: "promo-1", promotion_name: "Giờ vàng -20%", bill_count: 6, discount_vnd: 100_000 },
      ],
    },
    unpaid: {
      sessions_count: 2,
      items_count: 3,
      unpaid_total_vnd: 145_000,
      sessions: [
        {
          service_session_id: "sess-1",
          service_number: "S00099",
          service_mode: "DINE_IN",
          table_names: ["Bàn 3"],
          opened_at: "2026-12-27T04:10:00Z",
          items_count: 2,
          unpaid_total_vnd: 95_000,
          items: [
            { item_name: "Latte nóng", size_name: "M", quantity: 1, line_total_vnd: 50_000 },
            { item_name: "Croissant", size_name: "", quantity: 1, line_total_vnd: 45_000 },
          ],
        },
        {
          service_session_id: "sess-2",
          service_number: "S00100",
          service_mode: "DINE_IN",
          table_names: [],
          opened_at: "2026-12-27T04:20:00Z",
          items_count: 1,
          unpaid_total_vnd: 50_000,
          items: [{ item_name: "Trà sen vàng", size_name: "L", quantity: 1, line_total_vnd: 50_000 }],
        },
      ],
    },
    cash_movements: [
      {
        id: "mov-in-1",
        method: "PAY_IN",
        amount_vnd: 150_000,
        reason: "ADD_CHANGE_FUND",
        note: "Đổi tiền lẻ",
        occurred_at: "2026-12-27T02:00:00Z",
        initiated_by: { display_name: "Lan Anh" },
      },
      {
        id: "mov-out-1",
        method: "PAY_OUT",
        amount_vnd: 80_000,
        reason: "OTHER",
        note: "Mua đá viên",
        occurred_at: "2026-12-27T03:00:00Z",
        initiated_by: { display_name: "Lan Anh" },
        approved_by: { display_name: "Hùng" },
      },
    ],
    orders: [
      {
        completed_sale_id: "sale-1",
        service_session_id: "sess-done-1",
        service_number: "S00042",
        service_mode: "DINE_IN",
        table_names: ["Bàn 1"],
        payment_methods: ["CASH", "MANUAL_QR"],
        net_total_vnd: 120_000,
        post_sale_comp_vnd: 25_000,
        completed_at: "2026-12-27T04:00:00Z",
      },
      {
        completed_sale_id: "sale-2",
        service_session_id: "sess-done-2",
        service_number: "S00041",
        service_mode: "DINE_IN",
        table_names: [],
        payment_methods: ["CASH"],
        net_total_vnd: 45_000,
        post_sale_comp_vnd: 0,
        completed_at: "2026-12-27T03:45:00Z",
      },
      {
        completed_sale_id: "sale-3",
        service_session_id: "sess-done-3",
        service_number: "S00040",
        service_mode: "TAKEAWAY",
        table_names: [],
        payment_methods: ["MANUAL_QR"],
        net_total_vnd: 55_000,
        post_sale_comp_vnd: 0,
        completed_at: "2026-12-27T03:30:00Z",
      },
    ],
    ...overrides,
  };
}

describe("SalesShiftInspectorContent (modal)", () => {
  it("renders full 11 KPIs, breakdowns, nested items, unpaid card, and zero forbidden placeholders for an OPEN shift", () => {
    const detail = makeOpenShiftDetail();
    const html = renderToStaticMarkup(
      <SalesShiftInspectorContent
        presentation="modal"
        shiftId={detail.shift!.id!}
        detail={detail}
        isPending={false}
        error={null}
        onViewChange={() => {}}
        onSelectSale={() => {}}
        onClose={() => {}}
      />,
    );

    // Header
    expect(html).toContain("Chi tiết ca #ABCD1234");
    expect(html).toContain("Đang mở");
    expect(html).toContain("Lan Anh");

    // Row 1 (6 KPIs)
    expect(html).toContain("Số dư đầu");
    expect(html).toContain(formatVND(500_000));
    expect(html).toContain("Doanh thu gộp (Gross)");
    expect(html).toContain(formatVND(1_200_000));
    expect(html).toContain("Giảm giá");
    expect(html).toContain(formatVND(100_000));
    expect(html).toContain("Miễn tính tiền");
    expect(html).toContain(formatVND(50_000));
    expect(html).toContain("Hoàn tiền / Hủy");
    expect(html).toContain(formatVND(20_000));
    expect(html).toContain(formatVND(35_000));
    expect(html).toContain("Doanh thu thuần (NET)");
    expect(html).toContain(formatVND(1_050_000));

    // Row 2 (5 KPIs)
    expect(html).toContain("Số hóa đơn");
    expect(html).toContain("14");
    expect(html).toContain("Trung bình hóa đơn");
    expect(html).toContain(formatVND(75_000));
    expect(html).toContain("Thu");
    expect(html).toContain(formatVND(150_000));
    expect(html).toContain("Chi");
    expect(html).toContain(formatVND(80_000));
    expect(html).toContain("Tiền trong két");
    expect(html).toContain(formatVND(1_150_000));
    expect(html).toContain("Dự kiến");

    // Row 3: unpaid + payment methods
    expect(html).toContain("Món chưa thanh toán");
    expect(html).toContain("3 món");
    expect(html).toContain(formatVND(145_000));
    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Tiền mặt (9)");
    expect(html).toContain(formatVND(580_000));
    expect(html).toContain("VietQR (5)");
    expect(html).toContain(formatVND(400_000));

    // Row 4: categories + nested items, service modes, promotions
    expect(html).toContain("Món và Nhóm món");
    expect(html).toContain("Cà phê");
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Bạc xỉu");
    expect(html).toContain("Trà trái cây");
    expect(html).toContain("Trà đào cam sả");
    expect(html).toContain("Nguồn đơn hàng");
    expect(html).toContain("Tại chỗ");
    expect(html).toContain("Mang về");
    expect(html).toContain("Chương trình khuyến mãi");
    expect(html).toContain("Giờ vàng -20%");
    expect(html).toContain("Không có CTKM");

    // Orders list
    expect(html).toContain("#S00042");
    expect(html).toContain(formatVND(25_000));

    // Forbidden placeholders
    for (const forbidden of FORBIDDEN_PLACEHOLDERS) {
      expect(html).not.toContain(forbidden);
    }
    expect(html).not.toContain("NaN");
  });

  it("renders inline drill-down views for pay_in, pay_out, and unpaid with back bar", () => {
    const detail = makeOpenShiftDetail();

    const payInHtml = renderToStaticMarkup(
      <SalesShiftInspectorContent
        presentation="modal"
        shiftId={detail.shift!.id!}
        detail={detail}
        isPending={false}
        error={null}
        view="pay_in"
        onClose={() => {}}
      />,
    );
    expect(payInHtml).toContain("Quay lại tổng quan");
    expect(payInHtml).toContain("Đổi tiền lẻ");
    expect(payInHtml).toContain(`+${formatVND(150_000)}`);
    expect(payInHtml).not.toContain("Mua đá viên");

    const payOutHtml = renderToStaticMarkup(
      <SalesShiftInspectorContent
        presentation="modal"
        shiftId={detail.shift!.id!}
        detail={detail}
        isPending={false}
        error={null}
        view="pay_out"
        onClose={() => {}}
      />,
    );
    expect(payOutHtml).toContain("Quay lại tổng quan");
    expect(payOutHtml).toContain("Mua đá viên");
    expect(payOutHtml).toContain(`-${formatVND(80_000)}`);
    expect(payOutHtml).toContain("Hùng");
    expect(payOutHtml).not.toContain("Đổi tiền lẻ");

    const unpaidHtml = renderToStaticMarkup(
      <SalesShiftInspectorContent
        presentation="modal"
        shiftId={detail.shift!.id!}
        detail={detail}
        isPending={false}
        error={null}
        view="unpaid"
        onClose={() => {}}
        onNavigateSession={() => {}}
      />,
    );
    expect(unpaidHtml).toContain("Quay lại tổng quan");
    expect(unpaidHtml).toContain("Bàn 3");
    expect(unpaidHtml).toContain("Latte nóng");
    expect(unpaidHtml).toContain("Croissant");
    expect(unpaidHtml).toContain("Trà sen vàng");
    expect(unpaidHtml).toContain("Mở đơn trên POS");
    // Dine-in without table names must render "Tại chỗ", never "—"
    expect(unpaidHtml).toContain("Tại chỗ");
  });

  it("handles null AOV, CLOSED shift hiding unpaid card, and falls back to overview if unpaid view selected on closed shift", () => {
    const closedDetail = makeOpenShiftDetail({
      shift: {
        id: "closed99-1111-2222-3333-444455556666",
        state: "CLOSED",
        opened_at: "2026-12-26T01:00:00Z",
        closed_at: "2026-12-26T09:00:00Z",
        opener: { display_name: "Minh" },
        closer: { display_name: "Hùng" },
      },
      sales_summary: {
        gross_sales_vnd: 0,
        discount_vnd: 0,
        comp_vnd: 0,
        refunded_vnd: 0,
        cancelled_vnd: 0,
        net_revenue_vnd: 0,
        completed_sales_count: 0,
        units_sold: 0,
        average_order_value_vnd: undefined,
      },
      unpaid: {
        sessions_count: 0,
        items_count: 0,
        unpaid_total_vnd: 0,
        sessions: [],
      },
    });

    const html = renderToStaticMarkup(
      <SalesShiftInspectorContent
        presentation="modal"
        shiftId={closedDetail.shift!.id!}
        detail={closedDetail}
        isPending={false}
        error={null}
        view="unpaid"
        onClose={() => {}}
      />,
    );

    expect(html).toContain("Chi tiết ca #CLOSED99");
    expect(html).toContain("Đã đóng");
    expect(html).not.toContain("Món chưa thanh toán");
    expect(html).not.toContain("Quay lại tổng quan");
    // AOV null/undefined renders em-dash, never NaN
    expect(html).toContain("Trung bình hóa đơn");
    expect(html).toContain("—");
    expect(html).not.toContain("NaN");
  });

  it("preserves loaded detail with inline alert during transient poll error, and replaces body when error has no detail", () => {
    const detail = makeOpenShiftDetail();
    const withDetailHtml = renderToStaticMarkup(
      <SalesShiftInspectorContent
        presentation="modal"
        shiftId={detail.shift!.id!}
        detail={detail}
        isPending={false}
        error={new Error("Transient 500")}
        onClose={() => {}}
      />,
    );
    expect(withDetailHtml).toContain('role="alert"');
    expect(withDetailHtml).toContain("Không thể làm mới dữ liệu");
    expect(withDetailHtml).toContain("Doanh thu thuần (NET)");
    expect(withDetailHtml).toContain(formatVND(1_050_000));
    expect(withDetailHtml.indexOf('role="alert"')).toBeLessThan(
      withDetailHtml.indexOf("Doanh thu thuần (NET)"),
    );

    const noDetailHtml = renderToStaticMarkup(
      <SalesShiftInspectorContent
        presentation="modal"
        shiftId={detail.shift!.id!}
        detail={null}
        isPending={false}
        error={new Error("Forbidden")}
        onClose={() => {}}
      />,
    );
    expect(noDetailHtml).toContain('role="alert"');
    expect(noDetailHtml).not.toContain("Doanh thu thuần (NET)");
  });
});

describe("SalesShiftInspector (open modal)", () => {
  beforeEach(() => {
    lastHookArgs = null;
    mockShiftDetailState = {
      detail: null,
      isPending: true,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };
  });

  it("returns null when shiftId is null", () => {
    const html = renderToStaticMarkup(<SalesShiftInspector shiftId={null} presentation="modal" onClose={() => {}} />);
    expect(html).toBe("");
    expect(lastHookArgs).toBeNull();
  });

  it("fetches shift detail with live option and renders dialog", () => {
    const detail = makeOpenShiftDetail();
    mockShiftDetailState = {
      detail,
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId={detail.shift!.id!} live presentation="modal" onClose={() => {}} />,
    );

    expect(lastHookArgs).toEqual({
      shiftId: detail.shift!.id!,
      options: { enabled: true, live: true },
    });
    expect(html).toContain('role="dialog"');
    expect(html).toContain("Chi tiết ca #ABCD1234");
  });
});

describe("Shift breakdown section components", () => {
  it("renders DINE_IN without table as 'Tại chỗ', TAKEAWAY as 'Mang về', and post-sale comp badge", () => {
    const orders: ReportsShiftOrderRow[] = [
      {
        completed_sale_id: "s-1",
        service_number: "S00010",
        service_mode: "DINE_IN",
        table_names: [],
        payment_methods: ["CASH"],
        net_total_vnd: 50_000,
        post_sale_comp_vnd: 10_000,
        completed_at: "2026-12-27T04:00:00Z",
      },
      {
        completed_sale_id: "s-2",
        service_number: "S00011",
        service_mode: "TAKEAWAY",
        table_names: [],
        payment_methods: ["MANUAL_QR"],
        net_total_vnd: 40_000,
        post_sale_comp_vnd: 0,
        completed_at: "2026-12-27T04:05:00Z",
      },
    ];

    const html = renderToStaticMarkup(<ShiftOrdersList orders={orders} onSelectSale={() => {}} />);
    expect(html).toContain("#S00010");
    expect(html).toContain("Tại chỗ");
    expect(html).not.toContain(">—<");
    expect(html).toContain("#S00011");
    expect(html).toContain("Mang về");
    expect(html).toContain(`-${formatVND(10_000)}`);
    expect(html).toContain("Tiền mặt");
    expect(html).toContain("VietQR");
  });

  it("renders unpaid empty state when there are no sessions", () => {
    const html = renderToStaticMarkup(
      <ShiftUnpaidPanel unpaid={{ sessions_count: 0, items_count: 0, unpaid_total_vnd: 0, sessions: [] }} />,
    );
    expect(html).toContain("Không có món chưa thanh toán");
  });

  it("renders ShiftCashMovementsList loading, error, empty, and filtered states", () => {
    const movements: ReportsHandoverCashMovement[] = [
      { id: "1", method: "PAY_IN", amount_vnd: 100_000, reason: "ADD_CHANGE_FUND" },
      { id: "2", method: "PAY_OUT", amount_vnd: 50_000, reason: "SAFE_DROP" },
    ];

    expect(renderToStaticMarkup(<ShiftCashMovementsList movements={[]} isLoading />)).toContain("Đang tải");
    expect(renderToStaticMarkup(<ShiftCashMovementsList movements={[]} hasError />)).toContain("Không tải được");
    expect(renderToStaticMarkup(<ShiftCashMovementsList movements={[]} filter="PAY_IN" />)).toContain("Không có giao dịch thu");
    expect(renderToStaticMarkup(<ShiftCashMovementsList movements={[]} filter="PAY_OUT" />)).toContain("Không có giao dịch chi");

    const allHtml = renderToStaticMarkup(<ShiftCashMovementsList movements={movements} filter="ALL" />);
    expect(allHtml).toContain("Bổ sung tiền thối lẻ");
    expect(allHtml).toContain("Chuyển tiền vào két an toàn");
  });

  it("renders individual KPI, payment, service mode, promotions, and category empty states without NaN", () => {
    const kpiHtml = renderToStaticMarkup(
      <ShiftDetailKpiGrid
        detail={{
          shift: { state: "OPEN" },
          sales_summary: { average_order_value_vnd: undefined },
        }}
      />,
    );
    expect(kpiHtml).toContain("—");
    expect(kpiHtml).not.toContain("NaN");

    expect(renderToStaticMarkup(<ShiftPaymentMethodsCard paymentMethods={[]} />)).toContain("Chưa có giao dịch");
    expect(renderToStaticMarkup(<ShiftServiceModesCard serviceModes={[]} />)).toContain("Chưa có đơn hàng");
    expect(renderToStaticMarkup(<ShiftPromotionsCard promotions={{ promotions: [] }} />)).toContain("Không có CTKM");
    expect(renderToStaticMarkup(<ShiftCategoriesTable categories={[]} />)).toContain("Chưa có dữ liệu");
  });

  it("renders Giảm tay staff table when manual_discounts are present and hides it when empty", () => {
    expect(renderToStaticMarkup(<ShiftManualDiscountsCard manualDiscounts={[]} />)).toBe("");
    const html = renderToStaticMarkup(
      <ShiftManualDiscountsCard
        manualDiscounts={[
          { staff_identity_id: "s1", display_name: "Trần Bình", bill_count: 3, discount_vnd: 50_000 },
        ]}
      />,
    );
    expect(html).toContain("Giảm tay");
    expect(html).toContain("Trần Bình");
    expect(html).toContain(">3<");
    expect(html).toContain("50.000");
  });
});
