import { describe, it, expect, mock, beforeEach } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToString } from "react-dom/server";
import type {
  CatalogSellableCategoryResponse,
  SalesDraftItemResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import type { ItemPickerConfig } from "./item-picker-dialog";

// Mock @tanstack/react-router
mock.module("@tanstack/react-router", () => ({
  Link: ({
    children,
    to,
    className,
  }: {
    children?: React.ReactNode;
    to?: string;
    className?: string;
  }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
  // PosView calls useNavigate unconditionally (leaving the floor / dismissing
  // a dine-in sale); a no-op stub keeps the render tests off the real router.
  useNavigate: () => () => {},
}));

// Mock hooks
let mockShiftState: { data?: { state?: string }; isLoading: boolean } = {
  data: { state: "OPEN" },
  isLoading: false,
};

let mockMenuState: {
  data?: { categories?: CatalogSellableCategoryResponse[] };
  isLoading: boolean;
  isError: boolean;
  error?: unknown;
  refetch: () => void;
} = {
  data: { categories: [] },
  isLoading: false,
  isError: false,
  refetch: () => {},
};

let mockSessionState: {
  data?: SalesServiceSessionResponse | null;
  isLoading: boolean;
  isError: boolean;
  refetch: () => void;
} = {
  data: null,
  isLoading: false,
  isError: false,
  refetch: () => {},
};

let mockFeatureMap: Record<string, boolean> = {};

mock.module("@/features/shift", () => ({
  useCurrentShift: () => mockShiftState,
}));

mock.module("../api/use-pos", () => ({
  useSellableMenu: () => mockMenuState,
  useServiceSession: () => mockSessionState,
  useStartTakeawaySession: () => ({
    startTakeaway: async () => ({ id: "mock-session-id" }),
  }),
  useActiveSessions: () => ({
    data: [],
    isLoading: false,
    isError: false,
    error: null,
    dataUpdatedAt: 0,
    refetch: async () => ({}),
  }),
  useCompletedSale: () => ({ data: undefined, isError: false }),
  useStartNextDraft: () => ({
    startNextDraft: async () => ({}),
  }),
  useSetServiceMode: () => ({
    setServiceMode: async () => ({}),
    isPending: false,
  }),
  useSetOrderNote: () => ({
    setOrderNote: async () => ({}),
    isPending: false,
  }),
}));

// Stub only the React adapter PosView drives settlement through. The
// framework-free Order Settlement core stays real for its own suite.
mock.module("../api/use-order-settlement", () => ({
  useOrderSettlement: () => ({
    isPaymentOpen: false,
    isPaying: false,
    paymentError: null,
    changeDueVnd: null,
    paidMethod: null,
    paidAmountVnd: null,
    paymentTotalVnd: 0,
    isSending: false,
    sendError: null,
    submitStatus: "idle",
    submitError: null,
    zeroConfirm: null,
    openPaymentDialog: () => {},
    closePaymentDialog: () => {},
    confirmPayment: async () => {},
    prepareQr: async () => {},
    confirmQrPayment: async () => {},
    sendToBar: async () => {},
    submitOrder: async () => {},
    finishPayment: () => {},
    nextCustomer: () => {},
    clearSendError: () => {},
    confirmZero: async () => {},
    dismissZero: () => {},
  }),
}));

mock.module("../api/use-close-session", () => ({
  useCloseFlow: () => ({
    isClosing: false,
    completedSale: null,
    closeSession: async () => {},
    dismissCompletedSale: () => {},
  }),
}));

let mockManualDiscountState: {
  target: {
    sessionId: string;
    scope: "ITEM" | "BILL";
    kind: "DRAFT_ITEM" | "DRAFT_BILL" | "CHECK" | "COMMITTED_ITEM";
    targetId: string;
    current: { kind: "PERCENT" | "FIXED"; value: number; reason: string } | null;
    error: string | null;
  } | null;
  zeroConfirm: { discountAmountVnd: number } | null;
  isPending: boolean;
  isModalOpen: boolean;
} = { target: null, zeroConfirm: null, isPending: false, isModalOpen: false };

mock.module("../api/use-manual-discount-workflow", () => ({
  useManualDiscountWorkflow: () => ({
    ...mockManualDiscountState,
    editDraftItem: () => {},
    editCommittedItem: () => {},
    editBill: () => {},
    closeDialog: () => {},
    submit: async () => {},
    removeTarget: async () => {},
    removeDraftItemDiscount: async () => {},
    removeCommittedItemDiscount: async () => {},
    removeBillDiscount: async () => {},
    removeDraftBillDiscount: async () => {},
    confirmZero: async () => {},
    dismissZero: () => {},
  }),
}));

let mockSessionCorrectionsState: {
  cancelRequest: {
    surface: "draft" | "check" | "dine-in-panel";
    action: "abandon-takeaway" | "clear-draft" | "abandon-table";
  } | null;
  withdrawOpen: boolean;
  cancelUnit: { id?: string; item_name?: string } | null;
  mergeOpen: boolean;
  changeTablesOpen: boolean;
  isPending: boolean;
  isModalOpen: boolean;
  mergeCandidates: Array<{
    sessionId: string;
    tableLabel: string;
    rounds: number;
    openTotalVnd: number;
  }>;
} = {
  cancelRequest: null,
  withdrawOpen: false,
  cancelUnit: null,
  mergeOpen: false,
  changeTablesOpen: false,
  isPending: false,
  isModalOpen: false,
  mergeCandidates: [],
};

mock.module("../api/use-session-corrections", () => ({
  useSessionCorrections: () => ({
    ...mockSessionCorrectionsState,
    requestCancel: () => {},
    dismissCancel: () => {},
    confirmCancel: async () => {},
    requestWithdraw: () => {},
    dismissWithdraw: () => {},
    confirmWithdraw: async () => {},
    requestCancelUnit: () => {},
    dismissCancelUnit: () => {},
    confirmCancelUnit: async () => {},
    openMerge: () => {},
    closeMerge: () => {},
    confirmMerge: async () => {},
    openChangeTables: () => {},
    closeChangeTables: () => {},
    changeTablesOpened: () => {},
  }),
}));

let mockPrintFeedbackState: {
  postSubmit: {
    session: SalesServiceSessionResponse;
    orderId: string;
    printedKitchenKeys: ReadonlySet<string>;
  } | null;
  paidReceipt: {
    session: SalesServiceSessionResponse;
    checkId: string;
    printed: boolean;
  } | null;
  postCancel: {
    sessionId: string;
    itemName: string;
    input: {
      serviceNumber: string | number;
      serviceMode: "DINE_IN" | "TAKEAWAY" | (string & {});
      units: readonly unknown[];
    };
  } | null;
  isModalOpen: boolean;
  hasBanner: boolean;
} = {
  postSubmit: null,
  paidReceipt: null,
  postCancel: null,
  isModalOpen: false,
  hasBanner: false,
};

mock.module("../api/use-print-feedback", () => ({
  usePrintFeedback: () => ({
    ...mockPrintFeedbackState,
    onOrderSubmitted: () => {},
    onSettled: () => {},
    showPostCancel: () => {},
    dismissPostSubmit: () => {},
    dismissPostCancel: () => {},
    printPostSubmitKitchen: () => {},
    printPostSubmitLabels: () => {},
    printPaidReceipt: () => {},
    printPostCancelTicket: () => {},
  }),
}));

import { PosView } from "./pos-view";
import { matchesDraftItemConfig } from "../lib/selection";

function renderPosView() {
  const client = new QueryClient();
  if (Object.keys(mockFeatureMap).length > 0) {
    client.setQueryData(getGetFeaturesQueryKey(), {
      success: true,
      data: mockFeatureMap,
    });
  }
  return renderToString(
    <QueryClientProvider client={client}>
      <PosView />
    </QueryClientProvider>,
  );
}

describe("pos-view coordinator", () => {
  beforeEach(() => {
    mockShiftState = {
      data: { state: "OPEN" },
      isLoading: false,
    };
    mockMenuState = {
      data: { categories: [] },
      isLoading: false,
      isError: false,
      refetch: () => {},
    };
    mockSessionState = {
      data: null,
      isLoading: false,
      isError: false,
      refetch: () => {},
    };
    mockFeatureMap = {};
    mockManualDiscountState = {
      target: null,
      zeroConfirm: null,
      isPending: false,
      isModalOpen: false,
    };
    mockSessionCorrectionsState = {
      cancelRequest: null,
      withdrawOpen: false,
      cancelUnit: null,
      mergeOpen: false,
      changeTablesOpen: false,
      isPending: false,
      isModalOpen: false,
      mergeCandidates: [],
    };
    mockPrintFeedbackState = {
      postSubmit: null,
      paidReceipt: null,
      postCancel: null,
      isModalOpen: false,
      hasBanner: false,
    };
  });

  describe("exports", () => {
    it("exports PosView component function", () => {
      expect(typeof PosView).toBe("function");
    });
  });

  describe("workflow dialog and banner wiring", () => {
    it("opens the Manual Discount dialog and zero-confirm prompt from workflow state", () => {
      mockManualDiscountState.target = {
        sessionId: "s1",
        scope: "BILL",
        kind: "CHECK",
        targetId: "c1",
        current: { kind: "PERCENT", value: 20, reason: "VIP" },
        error: "Lỗi giảm giá",
      };
      let html = renderPosView();
      expect(html).toContain("Chiết khấu đơn");
      expect(html).toContain("Lỗi giảm giá");
      expect(html).toContain("Bỏ giảm giá");

      mockManualDiscountState.target = null;
      mockManualDiscountState.zeroConfirm = { discountAmountVnd: 50_000 };
      html = renderPosView();
      expect(html).toContain("Xác nhận giảm giá về 0₫");
      expect(html).toContain("50.000");
    });

    it("opens session correction dialogs from workflow state", () => {
      mockSessionState.data = {
        id: "s1",
        service_number: "012",
        service_mode: "TAKEAWAY",
        state: "ACTIVE",
        draft: { state: "EDITABLE", items: [] },
        checks: [],
        orders: [],
      } as SalesServiceSessionResponse;
      mockSessionCorrectionsState.cancelRequest = {
        surface: "draft",
        action: "abandon-takeaway",
      };
      let html = renderPosView();
      expect(html).toContain("Hủy đơn #012?");
      expect(html).toContain("Giữ lại");

      mockSessionCorrectionsState.cancelRequest = null;
      mockSessionCorrectionsState.cancelUnit = { id: "u1", item_name: "Trà đào", size_name: "M" };
      html = renderPosView();
      expect(html).toContain("Hủy món đã gửi bếp");
      expect(html).toContain("Trà đào");

      mockSessionCorrectionsState.cancelUnit = null;
      mockSessionCorrectionsState.withdrawOpen = true;
      html = renderPosView();
      expect(html).toContain("Bỏ đợt chưa gửi bếp");
    });

    it("opens the merge dialog with workflow candidates for a dine-in session", () => {
      mockSessionState.data = {
        id: "s1",
        service_number: "013",
        service_mode: "DINE_IN",
        state: "ACTIVE",
        tables: [{ id: "t1", name: "Bàn 3" }],
        checks: [],
        orders: [],
        preparation_units: [],
      } as SalesServiceSessionResponse;
      mockSessionCorrectionsState.mergeOpen = true;
      mockSessionCorrectionsState.mergeCandidates = [
        { sessionId: "s2", tableLabel: "Bàn 4", rounds: 1, openTotalVnd: 30_000 },
      ];
      const html = renderPosView();
      expect(html).toContain("Gộp Bàn 3 vào bàn nào?");
      expect(html).toContain("Bàn 4 · 1 đợt · 30.000");
    });

    it("renders print feedback banners and receipt state from the Print Feedback handle", () => {
      mockFeatureMap = { kitchen_ticket_printing: true, cup_label_printing: true };
      const feedbackSession = {
        id: "s1",
        service_number: "012",
        state: "ACTIVE",
      } as SalesServiceSessionResponse;
      mockPrintFeedbackState.postSubmit = {
        session: feedbackSession,
        orderId: "o1",
        printedKitchenKeys: new Set<string>(),
      };
      let html = renderPosView();
      expect(html).toContain("Đã gửi bếp đơn #012");
      expect(html).toContain("In phiếu bếp");

      mockPrintFeedbackState.postSubmit = null;
      mockPrintFeedbackState.postCancel = {
        sessionId: "s1",
        itemName: "Trà đào",
        input: { serviceNumber: "012", serviceMode: "DINE_IN", units: [] },
      };
      html = renderPosView();
      expect(html).toContain("Đã hủy Trà đào");
      expect(html).toContain("In phiếu hủy bếp");

      mockPrintFeedbackState.postCancel = null;
      mockPrintFeedbackState.paidReceipt = {
        session: {
          id: "s2",
          service_number: "013",
          service_mode: "DINE_IN",
          state: "ACTIVE",
          tables: [{ id: "t1", name: "Bàn 01" }],
          checks: [
            {
              id: "c1",
              state: "SETTLED",
              charge_vnd: 50_000,
              balance_vnd: 0,
              total_applied_vnd: 50_000,
              effective_received_vnd: 50_000,
              payments: [{ id: "p1", method: "CASH", applied_amount_vnd: 50_000 }],
              allocations: [
                {
                  id: "a1",
                  name: "Bánh",
                  allocated_quantity: 1,
                  amount_vnd: 50_000,
                  submitted: true,
                },
              ],
            },
          ],
          orders: [{ id: "o-done", items: [] }],
          preparation_units: [],
        } as SalesServiceSessionResponse,
        checkId: "c1",
        printed: true,
      };
      mockSessionState.data = mockPrintFeedbackState.paidReceipt.session;
      html = renderPosView();
      expect(html).toContain("In lại phiếu thanh toán");
    });
  });

  describe("matchesDraftItemConfig", () => {
    const baseDraftItem: SalesDraftItemResponse = {
      id: "draft-1",
      menu_item_id: "item-cf-1",
      size_id: "size-m",
      preparation_note: "it duong",
      selected_modifier_options: [
        { id: "opt-1", name: "Tran chau" },
        { id: "opt-2", name: "Thach" },
      ],
    };

    const baseConfig: ItemPickerConfig = {
      sizeId: "size-m",
      preparationNote: "it duong",
      selectedOptionIds: ["opt-1", "opt-2"],
      quantity: 1,
    };

    it("returns true when menu item, size, note, and modifiers match exactly", () => {
      expect(
        matchesDraftItemConfig(baseDraftItem, "item-cf-1", baseConfig),
      ).toBe(true);
    });

    it("returns true regardless of modifier option array order", () => {
      const reversedConfig: ItemPickerConfig = {
        ...baseConfig,
        selectedOptionIds: ["opt-2", "opt-1"],
      };
      expect(
        matchesDraftItemConfig(baseDraftItem, "item-cf-1", reversedConfig),
      ).toBe(true);
    });

    it("returns false when menu_item_id differs", () => {
      expect(
        matchesDraftItemConfig(baseDraftItem, "item-other", baseConfig),
      ).toBe(false);
    });

    it("returns false when size_id differs", () => {
      const differentSize: ItemPickerConfig = {
        ...baseConfig,
        sizeId: "size-l",
      };
      expect(
        matchesDraftItemConfig(baseDraftItem, "item-cf-1", differentSize),
      ).toBe(false);
    });

    it("returns false when preparation_note differs", () => {
      const differentNote: ItemPickerConfig = {
        ...baseConfig,
        preparationNote: "nhieu da",
      };
      expect(
        matchesDraftItemConfig(baseDraftItem, "item-cf-1", differentNote),
      ).toBe(false);
    });

    it("returns false when modifier option count or IDs differ", () => {
      const fewerModifiers: ItemPickerConfig = {
        ...baseConfig,
        selectedOptionIds: ["opt-1"],
      };
      expect(
        matchesDraftItemConfig(baseDraftItem, "item-cf-1", fewerModifiers),
      ).toBe(false);

      const differentModifiers: ItemPickerConfig = {
        ...baseConfig,
        selectedOptionIds: ["opt-1", "opt-3"],
      };
      expect(
        matchesDraftItemConfig(baseDraftItem, "item-cf-1", differentModifiers),
      ).toBe(false);
    });

    it("handles items with undefined sizes, notes, and modifier options", () => {
      const simpleDraftItem: SalesDraftItemResponse = {
        id: "draft-2",
        menu_item_id: "item-simple",
      };
      const simpleConfig: ItemPickerConfig = {
        selectedOptionIds: [],
        preparationNote: "",
        quantity: 1,
      };

      expect(
        matchesDraftItemConfig(simpleDraftItem, "item-simple", simpleConfig),
      ).toBe(true);
    });
  });

  describe("rendering states", () => {
    it("renders loading state when shift query is loading", () => {
      mockShiftState.isLoading = true;
      const html = renderPosView();
      expect(html).toContain("Đang tải thực đơn bán hàng...");
    });

    it("renders loading state when menu query is loading", () => {
      mockMenuState.isLoading = true;
      const html = renderPosView();
      expect(html).toContain("Đang tải thực đơn bán hàng...");
    });

    it("renders error state with retry button when menu query fails on first load", () => {
      // Genuine first-load failure: no previous data to fall back on.
      mockMenuState.data = undefined;
      mockMenuState.isError = true;
      mockMenuState.error = new Error("Network timeout");
      const html = renderPosView();
      expect(html).toContain("Không thể tải thực đơn");
      expect(html).toContain("Thử lại");
    });

    it("renders closed shift state with NoShiftNotice in draft panel when shift is not open", () => {
      mockShiftState.data = { state: "CLOSED" };
      const html = renderPosView();
      expect(html).toContain("Chưa có ca bán hàng mở");
      expect(html).toContain("Mở ca làm việc");
    });

    it("renders open shift terminal with menu categories and empty draft state", () => {
      mockShiftState.data = { state: "OPEN" };
      mockMenuState.data = {
        categories: [
          {
            id: "cat-1",
            name: "Cà phê",
            items: [
              {
                id: "item-cf-1",
                name: "Cà phê sữa đá",
                price_vnd: 29000,
              },
            ],
          },
        ],
      };

      const html = renderPosView();
      expect(html).toContain("Cà phê");
      expect(html).toContain("Cà phê sữa đá");
      expect(html).toContain("29.000");
      expect(html).toContain("Chưa có món nào trong đơn");
    });

    it("renders open shift terminal with active session items in draft panel", () => {
      mockShiftState.data = { state: "OPEN" };
      mockMenuState.data = {
        categories: [
          {
            id: "cat-1",
            name: "Cà phê",
            items: [
              {
                id: "item-cf-1",
                name: "Cà phê sữa đá",
                price_vnd: 30000,
              },
            ],
          },
        ],
      };
      mockSessionState.data = {
        id: "session-active-1",
        service_number: "088",
        service_mode: "takeaway",
        state: "ACTIVE",
        draft: {
          items: [
            {
              id: "draft-item-1",
              menu_item_id: "item-cf-1",
              name: "Cà phê sữa đá",
              price_vnd: 30000,
              quantity: 2,
              available: true,
            },
          ],
        },
      };

      const html = renderPosView();
      expect(html).toContain("#088");
      expect(html).toContain("60.000"); // 30000 * 2 line total and subtotal
      expect(html).toContain('aria-label="Đang có 2 trong đơn"');
      expect(html).toContain("Cà phê sữa đá");
    });

    it("swaps the draft panel for the check panel once the draft is committed", () => {
      mockShiftState.data = { state: "OPEN" };
      mockSessionState.data = {
        id: "session-committed-1",
        service_number: "091",
        service_mode: "takeaway",
        state: "ACTIVE",
        checks: [
          {
            id: "check-1",
            state: "OPEN",
            charge_vnd: 47000,
            balance_vnd: 47000,
            created_at: "2026-09-24T01:00:00Z",
            payments: [],
            allocations: [
              {
                id: "alloc-1",
                name: "Cà phê sữa đá",
                allocated_quantity: 2,
                amount_vnd: 47000,
                modifiers: [],
              },
            ],
          },
        ],
      };

      const html = renderPosView();
      expect(html).toContain("Còn phải thu");
      expect(html).toContain("Thu tiền (F9)");
      expect(html).toContain("47.000");
      // The editable-draft affordances are gone.
      expect(html).not.toContain("Thanh toán (F9)");
      expect(html).not.toContain("Tạm tính");
    });

    it("renders the DineInPanel (not CheckPanel/DraftPanel) and enables ordering when a DINE_IN session can order", () => {
      mockShiftState.data = { state: "OPEN" };
      mockMenuState.data = {
        categories: [
          {
            id: "cat-tra",
            name: "Trà",
            items: [
              {
                id: "item-tra-1",
                name: "Trà đào cam sả",
                price_vnd: 39000,
              },
            ],
          },
        ],
      };
      mockSessionState.data = {
        id: "session-dinein-1",
        service_number: "201",
        service_mode: "DINE_IN",
        state: "ACTIVE",
        tables: [{ id: "t1", name: "Bàn 5" }],
        checks: [
          {
            id: "check-dinein-1",
            state: "OPEN",
            charge_vnd: 55000,
            balance_vnd: 55000,
            payments: [],
            allocations: [
              {
                id: "alloc-dinein-1",
                name: "Trà đào cam sả",
                allocated_quantity: 1,
                amount_vnd: 55000,
                submitted: true,
              },
            ],
          },
        ],
        orders: [{ id: "order-dinein-1" }],
        preparation_units: [{ id: "unit-dinein-1", state: "FULFILLED" }],
      };

      const html = renderPosView();

      // DineInPanel-only chrome: DineInHeader's change-tables button and
      // DineInActions' leave-to-floor button. Neither CheckPanel nor
      // DraftPanel ever renders these strings.
      expect(html).toContain("Đổi bàn");
      expect(html).toContain("Về sơ đồ bàn");
      expect(html).toContain("Khách dùng tại chỗ");
      // The open Check has no draft in progress, so DineInActions offers
      // collecting, with F9 bound to it (no unsubmitted round to send first).
      expect(html).toContain("Thu tiền (F9)");

      // The takeaway-only chrome from CheckPanel/DraftPanel must not appear.
      expect(html).not.toContain("Đơn mang về");
      expect(html).not.toContain("Thanh toán (F9)");

      // MenuGrid: canOrder is true and the shift is open, so the item card
      // renders enabled (no disabled styling on the card).
      expect(html).toContain("Trà đào cam sả");
      expect(html).not.toContain("opacity-50 cursor-not-allowed");
    });

    it("disables MenuGrid ordering and offers Gửi bếp when a DINE_IN round is committed but unsubmitted", () => {
      mockShiftState.data = { state: "OPEN" };
      mockMenuState.data = {
        categories: [
          {
            id: "cat-tra",
            name: "Trà",
            items: [
              {
                id: "item-tra-1",
                name: "Trà đào cam sả",
                price_vnd: 39000,
              },
            ],
          },
        ],
      };
      mockSessionState.data = {
        id: "session-dinein-2",
        service_number: "202",
        service_mode: "DINE_IN",
        state: "ACTIVE",
        tables: [{ id: "t2", name: "Bàn 7" }],
        checks: [
          {
            id: "check-dinein-2",
            state: "OPEN",
            charge_vnd: 40000,
            balance_vnd: 40000,
            payments: [],
            allocations: [
              {
                id: "alloc-dinein-2",
                name: "Cà phê đen",
                allocated_quantity: 1,
                amount_vnd: 40000,
                // Committed to the Check but not yet sent to the bar: this is
                // what makes deriveDineInStatus().canOrder false.
                submitted: false,
              },
            ],
          },
        ],
        orders: [{ id: "order-dinein-2" }],
        preparation_units: [],
      };

      const html = renderPosView();

      // DineInPanel warns that ordering is blocked until the round is sent...
      expect(html).toContain("Gửi bếp lượt trước để gọi thêm");
      // ...and DineInActions' F9 binding goes to sending, not collecting.
      expect(html).toContain("Gửi bếp (F9)");

      // MenuGrid: canOrder is false (dineInStatus gates disabled here, not
      // phase), so the item card renders with its disabled styling.
      expect(html).toContain("Trà đào cam sả");
      expect(html).toContain("opacity-50 cursor-not-allowed");
    });

    it("keeps existing order_note visible and disables editing when shift is closed", () => {
      mockShiftState = { data: { state: "CLOSED" }, isLoading: false };
      mockSessionState.data = {
        id: "session-closed-shift",
        service_number: "D00099",
        service_mode: "DINE_IN",
        state: "ACTIVE",
        order_note: "Khách chờ mang bánh sau",
        tables: [{ id: "t9", name: "Bàn 9" }],
        checks: [
          {
            id: "check-closed-shift",
            state: "OPEN",
            charge_vnd: 40000,
            balance_vnd: 40000,
            payments: [],
            allocations: [
              {
                id: "alloc-closed-shift",
                name: "Cà phê đen",
                allocated_quantity: 1,
                amount_vnd: 40000,
                submitted: true,
              },
            ],
          },
        ],
        orders: [{ id: "order-closed-shift" }],
        preparation_units: [],
      };

      const html = renderPosView();
      expect(html).toContain("Ghi chú đơn");
      expect(html).toContain("Khách chờ mang bánh sau");
      expect(html).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Sửa ghi chú đơn"/);
    });
  });
});
