import { afterAll, afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import type {
  ReportsShiftDetailResponse,
  ShiftCurrentShiftResponse,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { narrowShift } from "@/features/shift/lib/shift-reconciliation";
import { useSessionStore, type SessionSnapshot } from "@/stores/use-session-store";

const realStoreFeatures = { ...(await import("@/features/store-features/api/use-store-features")) };
const realUseReports = { ...(await import("@/features/reports/api/use-reports")) };
const realRouter = { ...(await import("@tanstack/react-router")) };

let isolated = true;
let mockBlindCountOn = true;
let mockShiftDetailState: ReturnType<typeof realUseReports.useShiftDetail> = {
  detail: null,
  isPending: true,
  isFetching: false,
  error: null,
  refetch: async () => ({} as never),
};
let lastShiftDetailArgs: { shiftId: string | null; options?: { enabled?: boolean; live?: boolean } } | null = null;

// renderToStaticMarkup reads Zustand's initial state, not its current one.
const initialSession = useSessionStore.getInitialState();
const originalSession = { ...initialSession };
const withSession = (session: Partial<SessionSnapshot>) => Object.assign(initialSession, session);

afterEach(() => {
  Object.assign(initialSession, originalSession);
});

afterAll(() => {
  isolated = false;
  Object.assign(initialSession, originalSession);
});

mock.module("@/features/store-features/api/use-store-features", () => ({
  ...realStoreFeatures,
  useBlindShiftCountEnabled: () => {
    if (!isolated) return realStoreFeatures.useBlindShiftCountEnabled();
    return mockBlindCountOn;
  },
}));

mock.module("@/features/reports/api/use-reports", () => ({
  ...realUseReports,
  useShiftDetail: (shiftId: string | null, options?: { enabled?: boolean; live?: boolean }) => {
    if (!isolated) return realUseReports.useShiftDetail(shiftId, options);
    lastShiftDetailArgs = { shiftId, options };
    return mockShiftDetailState;
  },
}));

mock.module("@tanstack/react-router", () => ({
  ...realRouter,
  useNavigate: () => {
    if (!isolated) return realRouter.useNavigate();
    return () => Promise.resolve();
  },
}));

const {
  OpenShiftDashboard,
  OpenShiftDashboardPanel,
  StartReconciliationModalContent,
} = await import("./open-shift-dashboard");

const OPEN_SHIFT_RESPONSE: ShiftCurrentShiftResponse = {
  id: "11223344-5566-7788-99aa-bbccddeeff00",
  state: "OPEN",
  opened_at: "2026-12-27T01:30:00Z",
  opener: { display_name: "Lan Anh", login_code: "LAN" },
};
const OPEN_SHIFT = narrowShift(OPEN_SHIFT_RESPONSE);
if (!OPEN_SHIFT || OPEN_SHIFT.state !== "OPEN") {
  throw new Error("expected OPEN shift fixture");
}

function makeLiveDetail(): ReportsShiftDetailResponse {
  return {
    shift: {
      id: "11223344-5566-7788-99aa-bbccddeeff00",
      state: "OPEN",
      opened_at: "2026-12-27T01:30:00Z",
      opener: { display_name: "Lan Anh", login_code: "LAN" },
    },
    drawer: {
      opening_float_vnd: 500_000,
      cash_payment_vnd: 750_500,
      pay_in_vnd: 100_000,
      pay_out_vnd: 20_000,
      cash_refund_vnd: 0,
      expected_cash_vnd: 1_330_500,
      manual_qr_payment_vnd: 300_000,
      manual_qr_refund_vnd: 0,
    },
    sales_summary: {
      gross_sales_vnd: 1_050_500,
      discount_vnd: 0,
      comp_vnd: 0,
      refunded_vnd: 0,
      cancelled_vnd: 0,
      net_revenue_vnd: 1_050_500,
      completed_sales_count: 5,
      units_sold: 10,
      average_order_value_vnd: 210_100,
    },
    orders: [
      {
        completed_sale_id: "sale-1",
        service_number: "S00042",
        service_mode: "DINE_IN",
        table_names: ["Bàn 2"],
        payment_methods: ["CASH"],
        net_total_vnd: 120_000,
        completed_at: "2026-12-27T03:00:00Z",
      },
    ],
    cash_movements: [
      {
        id: "mov-1",
        method: "PAY_IN",
        amount_vnd: 100_000,
        reason: "ADD_CHANGE_FUND",
        note: "Đổi tiền lẻ",
        occurred_at: "2026-12-27T02:00:00Z",
        initiated_by: { display_name: "Lan Anh" },
      },
    ],
  };
}

function renderWithQuery(node: React.ReactElement): string {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>{node}</QueryClientProvider>,
  );
}

describe("OpenShiftDashboard", () => {
  beforeEach(() => {
    lastShiftDetailArgs = null;
    mockBlindCountOn = true;
    mockShiftDetailState = {
      detail: null,
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };
    withSession({
      state: "authenticated",
      token: "token-test",
      staffId: "staff-1",
      displayName: "Lan Anh",
      loginCode: "LAN",
      roles: ["CASHIER"],
      capabilities: ["sales_shift.operate"],
    });
  });

  it("renders blind count view and disables useShiftDetail when blindCountOn is true", () => {
    mockBlindCountOn = true;
    mockShiftDetailState = {
      detail: makeLiveDetail(),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    const html = renderWithQuery(<OpenShiftDashboard shift={OPEN_SHIFT} />);

    expect(lastShiftDetailArgs).toEqual({
      shiftId: "11223344-5566-7788-99aa-bbccddeeff00",
      options: { enabled: false, live: true },
    });
    expect(html).toContain("Nguyên tắc kiểm đếm mù");
    expect(html).not.toContain("Chi tiết ca");
    expect(html).not.toContain("Danh sách đơn hàng");
    expect(html).not.toContain("Tiền trong két");
    expect(html).not.toContain(formatVND(1_330_500));
    expect(html).not.toContain(formatVND(1_050_500));
    expect(html).not.toContain("Phiếu thanh toán nợ");
  });

  it("renders 2-column live dashboard for cashier without manager button when blindCountOn is false", () => {
    mockBlindCountOn = false;
    mockShiftDetailState = {
      detail: makeLiveDetail(),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    const html = renderWithQuery(<OpenShiftDashboard shift={OPEN_SHIFT} />);

    expect(lastShiftDetailArgs).toEqual({
      shiftId: "11223344-5566-7788-99aa-bbccddeeff00",
      options: { enabled: true, live: true },
    });
    expect(html).not.toContain("Nguyên tắc kiểm đếm mù");
    expect(html).toContain("#11223344");
    expect(html).toContain("Chi tiết ca");
    expect(html).toContain("Tiền trong két (dự kiến)");
    expect(html).toContain(formatVND(1_330_500));
    expect(html).toContain("Doanh thu thuần");
    expect(html).toContain(formatVND(1_050_500));
    expect(html).toContain("Danh sách đơn hàng (1)");
    expect(html).toContain("Thu / Chi (1)");
    expect(html).toContain("#S00042");
    expect(html).not.toContain("Xem danh sách ca");
    expect(html).not.toContain("Phiếu thanh toán nợ");
  });

  it("shows 'Xem danh sách ca' for manager with reports.view when blindCountOn is false", () => {
    mockBlindCountOn = false;
    mockShiftDetailState = {
      detail: makeLiveDetail(),
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };
    withSession({
      state: "authenticated",
      token: "token-mgr",
      staffId: "staff-mgr",
      displayName: "Hùng",
      loginCode: "HUNG",
      roles: ["MANAGER"],
      capabilities: ["sales_shift.operate", "reports.view"],
    });

    const html = renderWithQuery(<OpenShiftDashboard shift={OPEN_SHIFT} />);
    expect(html).toContain("Xem danh sách ca");
  });

  it("immediately reverts to blind view and hides stale figures on mid-shift toggle OFF -> ON", () => {
    const staleDetail = makeLiveDetail();
    mockShiftDetailState = {
      detail: staleDetail,
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({} as never),
    };

    // First render with blind count OFF -> live data visible.
    mockBlindCountOn = false;
    const liveHtml = renderWithQuery(<OpenShiftDashboard shift={OPEN_SHIFT} />);
    expect(liveHtml).toContain(formatVND(1_330_500));
    expect(liveHtml).toContain("Chi tiết ca");

    // Toggle blind count ON while stale detail is still in the hook result.
    mockBlindCountOn = true;
    const blindHtml = renderWithQuery(<OpenShiftDashboard shift={OPEN_SHIFT} />);
    expect(lastShiftDetailArgs?.options?.enabled).toBe(false);
    expect(blindHtml).toContain("Nguyên tắc kiểm đếm mù");
    expect(blindHtml).not.toContain("Chi tiết ca");
    expect(blindHtml).not.toContain("role=\"dialog\"");
    expect(blindHtml).not.toContain(formatVND(1_330_500));
    expect(blindHtml).not.toContain(formatVND(1_050_500));
  });
});

describe("OpenShiftDashboardPanel", () => {
  it("renders movements tab when activeTab is 'movements'", () => {
    const html = renderToStaticMarkup(
      <OpenShiftDashboardPanel
        shift={{ id: "11223344-5566-7788-99aa-bbccddeeff00", opened_at: "2026-12-27T01:30:00Z", opener: { display_name: "Lan Anh" } }}
        blindCountOn={false}
        detail={makeLiveDetail()}
        detailPending={false}
        detailError={null}
        canViewReports={false}
        activeTab="movements"
        onTabChange={() => {}}
        onOpenDetail={() => {}}
        onOpenCashMovement={() => {}}
        onOpenReconcile={() => {}}
        onViewReports={() => {}}
        onSelectSale={() => {}}
        onRetryDetail={() => {}}
      />,
    );

    expect(html).toContain("Đổi tiền lẻ");
    expect(html).toContain(`+${formatVND(100_000)}`);
    expect(html).toContain("Nộp quỹ");
    expect(html).toContain("Rút quỹ");
    expect(html).not.toContain("#S00042");
    expect(html).not.toContain("Phiếu thanh toán nợ");
  });
});

describe("StartReconciliationModalContent", () => {
  it("hides expected cash hint, mode switcher, and quick-fill button when blindCountOn is true", () => {
    const html = renderToStaticMarkup(
      <StartReconciliationModalContent
        blindCountOn
        expectedCashVnd={1_330_500}
        countMode="quick"
        quickTotalInput="1330500"
        counts={{}}
        isPending={false}
        error={null}
        onClose={() => {}}
        onModeChange={() => {}}
        onQuickTotalInputChange={() => {}}
        onCountsChange={() => {}}
        onQuickFill={() => {}}
        onSubmit={() => {}}
      />,
    );

    expect(html).toContain("Bắt đầu kiểm tiền đối soát");
    expect(html).toContain("Mệnh giá");
    expect(html).not.toContain("Tiền mặt dự kiến trong két");
    expect(html).not.toContain("Điền bằng dự kiến");
    expect(html).not.toContain("Nhập tổng nhanh");
    expect(html).not.toContain("Đếm theo mệnh giá");
    expect(html).not.toContain(formatVND(1_330_500));
  });

  it("shows expected cash, quick-fill, mode switcher, and live diff when blindCountOn is false", () => {
    const html = renderToStaticMarkup(
      <StartReconciliationModalContent
        blindCountOn={false}
        expectedCashVnd={1_330_500}
        countMode="quick"
        quickTotalInput="1330500"
        counts={{}}
        isPending={false}
        error={null}
        onClose={() => {}}
        onModeChange={() => {}}
        onQuickTotalInputChange={() => {}}
        onCountsChange={() => {}}
        onQuickFill={() => {}}
        onSubmit={() => {}}
      />,
    );

    expect(html).toContain("Tiền mặt dự kiến trong két");
    expect(html).toContain(formatVND(1_330_500));
    expect(html).toContain("Điền bằng dự kiến");
    expect(html).toContain("Nhập tổng nhanh");
    expect(html).toContain("Đếm theo mệnh giá");
    expect(html).toContain("Khớp dự kiến");
    expect(html).toContain('value="1330500"');

    const overHtml = renderToStaticMarkup(
      <StartReconciliationModalContent
        blindCountOn={false}
        expectedCashVnd={1_330_500}
        countMode="quick"
        quickTotalInput="1335500"
        counts={{}}
        isPending={false}
        error={null}
        onClose={() => {}}
        onModeChange={() => {}}
        onQuickTotalInputChange={() => {}}
        onCountsChange={() => {}}
        onQuickFill={() => {}}
        onSubmit={() => {}}
      />,
    );
    expect(overHtml).toContain(`Thừa +${formatVND(5_000)}`);

    const shortHtml = renderToStaticMarkup(
      <StartReconciliationModalContent
        blindCountOn={false}
        expectedCashVnd={1_330_500}
        countMode="quick"
        quickTotalInput="1320000"
        counts={{}}
        isPending={false}
        error={null}
        onClose={() => {}}
        onModeChange={() => {}}
        onQuickTotalInputChange={() => {}}
        onCountsChange={() => {}}
        onQuickFill={() => {}}
        onSubmit={() => {}}
      />,
    );
    expect(shortHtml).toContain(`Thiếu -${formatVND(10_500)}`);
    expect(shortHtml).not.toContain("--");
  });
});
