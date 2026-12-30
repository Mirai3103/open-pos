import { afterAll, beforeEach, describe, expect, it, mock } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import type { ReportsShiftDetailResponse, ShiftClosedShiftDetailResponse } from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";

const realUseReports = { ...(await import("../api/use-reports")) };
const realShiftsApi = { ...(await import("@/api/generated/endpoints/shifts/shifts")) };
const realSheet = { ...(await import("@/components/ui/sheet")) };

let isolated = true;
let mockShiftDetailState: ReturnType<typeof realUseReports.useShiftDetail> = {
  detail: null,
  isPending: true,
  isFetching: false,
  error: null,
  refetch: async () => ({} as never),
};
let mockClosedState: {
  data: ShiftClosedShiftDetailResponse | undefined;
  isPending: boolean;
  isError: boolean;
  error: unknown;
} = { data: undefined, isPending: true, isError: false, error: null };
let lastDetailArgs: { shiftId: string | null; options?: { enabled?: boolean; live?: boolean } } | null = null;
let closedCalls: { shiftId: string; options?: unknown }[] = [];

afterAll(() => {
  isolated = false;
});

mock.module("@/features/reports/api/use-reports", () => ({
  ...realUseReports,
  useShiftDetail: (shiftId: string | null, options?: { enabled?: boolean; live?: boolean }) => {
    if (!isolated) return realUseReports.useShiftDetail(shiftId, options);
    lastDetailArgs = { shiftId, options };
    return mockShiftDetailState;
  },
}));

mock.module("@/api/generated/endpoints/shifts/shifts", () => ({
  ...realShiftsApi,
  useGetShiftsShiftId: (shiftId: string, options?: unknown) => {
    if (!isolated) return realShiftsApi.useGetShiftsShiftId(shiftId, options as never);
    closedCalls.push({ shiftId, options });
    return mockClosedState;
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

const { SalesShiftInspector } = await import("./shift-inspector");

const SHIFT_ID = "abcd1234-5678-90ef-1234-567890abcdef";

function makeDetail(
  state: "OPEN" | "CLOSING" | "CLOSED",
  id = SHIFT_ID,
): ReportsShiftDetailResponse {
  return {
    shift: {
      id,
      state,
      opened_at: "2026-12-27T01:00:00Z",
      closed_at: state === "CLOSED" ? "2026-12-27T09:00:00Z" : undefined,
      opener: { display_name: "Lan Anh", login_code: "LAN" },
      closer: { display_name: "Chi" },
    },
    drawer: {
      opening_float_vnd: 500_000,
      pay_in_vnd: 150_000,
      pay_out_vnd: 80_000,
      expected_cash_vnd: 1_150_000,
    },
    sales_summary: {
      gross_sales_vnd: 1_200_000,
      discount_vnd: 100_000,
      comp_vnd: 50_000,
      refunded_vnd: 20_000,
      cancelled_vnd: 35_000,
      net_revenue_vnd: 1_050_000,
      completed_sales_count: 14,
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
    ],
    service_modes: [{ service_mode: "DINE_IN", sales_count: 10, units_sold: 20, net_revenue_vnd: 780_000 }],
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
      no_promotion_net_revenue_vnd: 600_000,
      promotions: [{ promotion_id: "promo-1", promotion_name: "Giờ vàng -20%", bill_count: 6, discount_vnd: 100_000 }],
    },
    unpaid: {
      sessions_count: 2,
      items_count: 3,
      unpaid_total_vnd: 145_000,
      sessions: [],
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
    ],
    orders: [
      {
        completed_sale_id: "sale-1",
        service_number: "S00042",
        service_mode: "DINE_IN",
        table_names: ["Bàn 1"],
        payment_methods: ["CASH"],
        net_total_vnd: 120_000,
        post_sale_comp_vnd: 0,
        completed_at: "2026-12-27T04:00:00Z",
      },
    ],
  };
}

const closedDetail: ShiftClosedShiftDetailResponse = {
  id: SHIFT_ID,
  opened_at: "2026-12-27T01:00:00Z",
  closed_at: "2026-12-27T09:00:00Z",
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
      counted_at: "2026-12-27T08:50:00Z",
      counted_by: { display_name: "Chi" },
      counted_cash_vnd: 1_110_000,
    },
  ],
  qr_observations: [
    {
      id: "qr-1",
      sequence: 1,
      observed_at: "2026-12-27T08:55:00Z",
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

beforeEach(() => {
  lastDetailArgs = null;
  closedCalls = [];
  mockShiftDetailState = {
    detail: null,
    isPending: true,
    isFetching: false,
    error: null,
    refetch: async () => ({} as never),
  };
  mockClosedState = { data: closedDetail, isPending: false, isError: false, error: null };
});

describe("SalesShiftInspector", () => {
  it("returns null and requests no detail when shiftId is null", () => {
    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId={null} presentation="modal" onClose={() => {}} />,
    );
    expect(html).toBe("");
    expect(lastDetailArgs).toBeNull();
    expect(closedCalls).toEqual([]);
  });

  it("renders an OPEN live shift in modal chrome without loading closed reconciliation", () => {
    mockShiftDetailState = {
      detail: makeDetail("OPEN"),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId={SHIFT_ID} live onClose={() => {}} />,
    );

    expect(lastDetailArgs).toEqual({
      shiftId: SHIFT_ID,
      options: { enabled: true, live: true },
    });
    expect(html).toContain('role="dialog"');
    expect(html).toContain("Chi tiết ca #ABCD1234");
    expect(html).toContain("Đang mở");
    expect(html).toContain("Doanh thu thuần (NET)");
    expect(html).toContain("Món chưa thanh toán");
    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Danh sách đơn hàng trong ca");
    expect(html).not.toContain("Bảng đối soát");
    expect(closedCalls).toEqual([]);
  });

  it("renders a CLOSING live shift without the unpaid card or closed reconciliation audit", () => {
    mockShiftDetailState = {
      detail: makeDetail("CLOSING"),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId={SHIFT_ID} live onClose={() => {}} />,
    );

    expect(html).toContain("Chi tiết ca #ABCD1234");
    expect(html).toContain("Đang đối soát");
    expect(html).not.toContain("Món chưa thanh toán");
    expect(html).not.toContain("Bảng đối soát");
    expect(closedCalls).toEqual([]);
  });

  it("renders a CLOSED drawer with reconciliation audit blocks, analytics, and print handover", () => {
    const id = "closed-shift-12345678";
    mockShiftDetailState = {
      detail: makeDetail("CLOSED", id),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId={id} presentation="drawer" onClose={() => {}} />,
    );

    expect(closedCalls.length).toBe(1);
    expect(closedCalls[0]?.shiftId).toBe(id);
    expect(html).toContain("Chi tiết ca CLOSED-S");
    expect(html).toContain("Bảng đối soát");
    expect(html).toContain("Lịch sử kiểm đếm tiền mặt");
    expect(html).toContain("Lịch sử đối soát VietQR");
    expect(html).toContain("Lý do chênh lệch");
    expect(html).toContain("Thiếu 1 tờ 20k");
    expect(html).toContain("In phiếu kết ca");
    expect(html).toContain("Tổng quan bán hàng trong ca");
    expect(html).toContain("Số hóa đơn");
    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Danh sách đơn hàng trong ca");
    expect(html).toContain("Thu / Chi trong ca");
  });

  it("appends closed reconciliation audit blocks after KPI/analytics when a live modal shift is CLOSED", () => {
    mockShiftDetailState = {
      detail: makeDetail("CLOSED"),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId={SHIFT_ID} live onClose={() => {}} />,
    );

    expect(closedCalls.length).toBe(1);
    expect(html).toContain("Đã đóng");
    expect(html).toContain("Bảng đối soát");
    expect(html).toContain("Lý do chênh lệch");
    expect(html).toContain("In phiếu kết ca");
    expect(html).not.toContain("Món chưa thanh toán");
    expect(html.indexOf("Bảng đối soát")).toBeGreaterThan(html.indexOf("Doanh thu thuần (NET)"));
  });

  it("renders a unified error alert when the closed reconciliation query fails", () => {
    const id = "closed-shift-12345678";
    mockShiftDetailState = {
      detail: makeDetail("CLOSED", id),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };
    mockClosedState = {
      data: undefined,
      isPending: false,
      isError: true,
      error: new ApiError(404, "UNKNOWN", "missing"),
    };

    const html = renderToStaticMarkup(
      <SalesShiftInspector shiftId={id} presentation="drawer" onClose={() => {}} />,
    );

    expect(html).toContain('role="alert"');
    expect(html).toContain("Không tìm thấy dữ liệu báo cáo.");
  });
});
