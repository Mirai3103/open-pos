import { describe, it, expect } from "bun:test";
import { renderToString } from "react-dom/server";
import { CheckPanel, type CheckPanelProps } from "./check-panel";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import type { SessionPrintHandle } from "@/features/printing/pos-print";

function session(
  checks: SalesServiceSessionResponse["checks"],
  preparation_units: SalesServiceSessionResponse["preparation_units"] = [],
): SalesServiceSessionResponse {
  return {
    id: "session-1",
    service_number: "007",
    service_mode: "TAKEAWAY",
    state: "ACTIVE",
    sales_shift_id: "shift-1",
    tables: [],
    checks,
    orders: [],
    preparation_units,
  };
}

const openCheck = {
  id: "check-1",
  state: "OPEN",
  charge_vnd: 47_000,
  balance_vnd: 47_000,
  created_at: "2026-09-24T01:00:00Z",
  payments: [],
  allocations: [
    {
      id: "alloc-1",
      committed_item_id: "ci-1",
      name: "Cà phê sữa đá",
      size_name: "Vừa (M)",
      allocated_quantity: 2,
      amount_vnd: 47_000,
      modifiers: [],
      submitted: false,
    },
  ],
};

const settledCheck = (submitted: boolean) => ({
  ...openCheck,
  state: "SETTLED",
  balance_vnd: 0,
  total_applied_vnd: 47_000,
  allocations: openCheck.allocations.map((a) => ({ ...a, submitted })),
  payments: [
    {
      id: "pay-1",
      method: "CASH",
      applied_amount_vnd: 47_000,
      cash_tendered_vnd: 50_000,
      change_due_vnd: 3_000,
      received_at: "2026-09-24T02:00:00Z",
    },
  ],
});

function makePrintHandle(overrides: Partial<SessionPrintHandle> = {}): SessionPrintHandle {
  return {
    canPrintKitchen: true,
    canPrintLabels: true,
    splitByStation: false,
    stationOrder: [],
    printOrderKitchenTickets: async () => ({ printed: true, count: 1 }),
    printOrderCupLabels: async () => ({ printed: true, count: 1 }),
    printPreCheck: async () => ({ printed: true, count: 1 }),
    printSessionReceipt: async () => ({ printed: true, count: 1 }),
    ...overrides,
  };
}

const handlers = {
  onCollect: () => {},
  onSubmit: () => {},
  onClose: () => {},
  onNextCustomer: () => {},
  isSubmitting: false,
  isClosing: false,
  submitError: null,
};

function render(props: Pick<CheckPanelProps, "session" | "phase"> & Partial<CheckPanelProps>) {
  return renderToString(<CheckPanel {...handlers} {...props} />);
}

describe("CheckPanel", () => {
  it("lists the committed items and the outstanding balance", () => {
    const html = render({ session: session([openCheck]), phase: "AWAITING_PAYMENT" });
    expect(html).toContain("Đã chốt");
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Vừa (M)");
    expect(html).toContain("Còn phải thu");
    expect(html).toContain("47.000");
    expect(html).toContain("Thu tiền (F9)");
  });

  it("refuses to collect when more than one Check is open", () => {
    const html = render({
      session: session([openCheck, { ...openCheck, id: "check-2" }]),
      phase: "AWAITING_PAYMENT",
    });
    expect(html).toContain("nhiều hóa đơn");
    expect(html).toContain("disabled");
  });

  it("offers Gửi bếp when paid but not submitted", () => {
    const html = render({ session: session([settledCheck(false)]), phase: "AWAITING_SUBMIT" });
    expect(html).toContain("Chờ gửi bếp");
    expect(html).toContain("Tiền thối");
    expect(html).toContain("3.000");
    expect(html).toContain("Gửi bếp (F9)");
    expect(html).toContain("Khách tiếp theo");
    expect(html).not.toContain("Mở ở Slice 5");
  });

  it("shows the submit failure beside the retry", () => {
    const html = render({
      session: session([settledCheck(false)]),
      phase: "AWAITING_SUBMIT",
      submitError: "Không kết nối được máy chủ.",
    });
    expect(html).toContain("Không kết nối được máy chủ.");
  });

  it("shows progress and a disabled Hoàn tất while the kitchen works", () => {
    const html = render({
      session: session([settledCheck(true)], [{ state: "FULFILLED" }, { state: "QUEUED" }]),
      phase: "IN_PREPARATION",
    });
    expect(html).toContain("Đang pha chế");
    expect(html).toContain("Đã xong 1/2 món");
    expect(html).toContain("Chờ bếp hoàn tất");
    expect(html).toContain("Khách tiếp theo (F9)");
  });

  it("offers Hoàn tất once every unit is terminal", () => {
    const html = render({
      session: session([settledCheck(true)], [{ state: "FULFILLED" }, { state: "FULFILLED" }]),
      phase: "READY_TO_CLOSE",
    });
    expect(html).toContain("Sẵn sàng hoàn tất");
    expect(html).toContain("Đã xong 2/2 món");
    expect(html).toContain("Hoàn tất (F9)");
  });

  it("distinguishes duplicate cancellable QUEUED units by #unit_number, modifiers, and preparation_note", () => {
    const html = render({
      session: session(
        [settledCheck(true)],
        [
          {
            id: "u-1",
            unit_number: 1,
            item_name: "Cà phê sữa đá",
            size_name: "L",
            modifiers: [{ option_name: "Ít đường" }, { option_name: "Ít đá" }],
            preparation_note: "Không ống hút",
            state: "QUEUED",
          },
          {
            id: "u-2",
            unit_number: 2,
            item_name: "Cà phê sữa đá",
            size_name: "L",
            modifiers: [{ option_name: "Nhiều sữa" }],
            preparation_note: "Đá riêng",
            state: "QUEUED",
          },
        ],
      ),
      phase: "IN_PREPARATION",
      isShiftOpen: true,
      onRequestCancelUnit: () => {},
    });
    expect(html).toContain("#1");
    expect(html).toContain("#2");
    expect(html).toContain("Ít đường, Ít đá");
    expect(html).toContain("Không ống hút");
    expect(html).toContain("Nhiều sữa");
    expect(html).toContain("Đá riêng");
  });

  it("renders item and bill discounts for the spec example (20.000, 18.000, 162.000)", () => {
    const discountedCheck = {
      id: "check-spec",
      state: "OPEN",
      base_charge_vnd: 200_000,
      discount_vnd: 38_000,
      charge_vnd: 162_000,
      balance_vnd: 162_000,
      created_at: "2026-12-27T01:00:00Z",
      payments: [],
      allocations: [
        {
          id: "alloc-coffee",
          name: "Cà phê sữa",
          allocated_quantity: 2,
          amount_vnd: 100_000,
          modifiers: [],
          submitted: false,
        },
        {
          id: "alloc-cake",
          name: "Bánh",
          allocated_quantity: 1,
          amount_vnd: 100_000,
          modifiers: [],
          submitted: false,
        },
      ],
      discounts: [
        {
          id: "d-item",
          scope: "ITEM",
          promotion_name: "Cà phê -20%",
          amount_vnd: 20_000,
          allocations: [{ charge_allocation_id: "alloc-coffee", amount_vnd: 20_000 }],
        },
        {
          id: "d-bill",
          scope: "BILL",
          promotion_name: "Bill lớn -10%",
          amount_vnd: 18_000,
          allocations: [
            { charge_allocation_id: "alloc-coffee", amount_vnd: 8_000 },
            { charge_allocation_id: "alloc-cake", amount_vnd: 10_000 },
          ],
        },
      ],
    };

    const html = render({ session: session([discountedCheck]), phase: "AWAITING_PAYMENT" });
    expect(html).toContain("Cà phê -20%");
    expect(html).toContain("-20.000");
    expect(html).toContain("Tạm tính");
    expect(html).toContain("200.000");
    expect(html).toContain("Bill lớn -10%");
    expect(html).toContain("-18.000");
    expect(html).toContain("Phải trả");
    expect(html).toContain("162.000");
    expect(html.indexOf("Cà phê -20%")).toBeLessThan(html.indexOf("Bánh"));
    expect(html.indexOf("Tạm tính")).toBeLessThan(html.indexOf("Bill lớn -10%"));
    expect(html.indexOf("Bill lớn -10%")).toBeLessThan(html.indexOf("Phải trả"));
  });

  it("omits discount block and Tạm tính on undiscounted checks", () => {
    const html = render({ session: session([openCheck]), phase: "AWAITING_PAYMENT" });
    expect(html).not.toContain("Tạm tính");
    expect(html).not.toContain("Phải trả");
  });

  it("renders In tạm tính in AWAITING_PAYMENT and hides it for ambiguous checks", () => {
    const html = render({
      session: session([openCheck]),
      phase: "AWAITING_PAYMENT",
      print: makePrintHandle(),
    });
    expect(html).toContain("In tạm tính");
    expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*In tạm tính/s);

    const ambiguousHtml = render({
      session: session([openCheck, { ...openCheck, id: "check-2" }]),
      phase: "AWAITING_PAYMENT",
      print: makePrintHandle(),
    });
    expect(ambiguousHtml).not.toContain("In tạm tính");
  });

  it("renders In lại phiếu thanh toán in post-payment phases for a settled check", () => {
    const html = render({
      session: session([settledCheck(true)], [{ state: "QUEUED" }]),
      phase: "IN_PREPARATION",
      print: makePrintHandle(),
    });
    expect(html).toContain("In lại phiếu thanh toán");
  });

  it("claims money was collected only when a payment was applied", () => {
    const paid = render({ session: session([settledCheck(false)]), phase: "AWAITING_SUBMIT" });
    expect(paid).toContain("Đã thu tiền, chưa gửi bếp");

    const zeroCheck = { ...settledCheck(false), charge_vnd: 0, total_applied_vnd: 0, payments: [] };
    const zero = render({ session: session([zeroCheck]), phase: "AWAITING_SUBMIT" });
    expect(zero).toContain("Đơn 0 ₫ đã chốt, chưa gửi bếp");
    expect(zero).not.toContain("Đã thu tiền");
  });

  it("shows manual discount controls on an unlocked OPEN Check and hides them once paid/locked", () => {
    const unlockedHtml = render({
      session: session([openCheck]),
      phase: "AWAITING_PAYMENT",
      onEditCommittedItemDiscount: () => {},
      onEditBillDiscount: () => {},
    });
    expect(unlockedHtml).toContain("Giảm tay");
    expect(unlockedHtml).toContain("+ Giảm giá");
    expect(unlockedHtml).toContain("Chiết khấu đơn");

    const paidOpenCheck = { ...openCheck, effective_received_vnd: 10_000, payments: [{ id: "p1" }] };
    const lockedHtml = render({
      session: session([paidOpenCheck]),
      phase: "AWAITING_PAYMENT",
      onEditCommittedItemDiscount: () => {},
      onEditBillDiscount: () => {},
    });
    expect(lockedHtml).not.toContain("+ Giảm giá");
    expect(lockedHtml).not.toContain("Chiết khấu đơn");

    const settledHtml = render({
      session: session([settledCheck(false)]),
      phase: "AWAITING_SUBMIT",
      onEditCommittedItemDiscount: () => {},
      onEditBillDiscount: () => {},
    });
    expect(settledHtml).not.toContain("+ Giảm giá");
    expect(settledHtml).not.toContain("Chiết khấu đơn");

    const ambiguousHtml = render({
      session: session([openCheck, { ...openCheck, id: "check-2" }]),
      phase: "AWAITING_PAYMENT",
      onEditCommittedItemDiscount: () => {},
      onEditBillDiscount: () => {},
    });
    expect(ambiguousHtml).not.toContain("+ Giảm giá");
    expect(ambiguousHtml).not.toContain("Chiết khấu đơn");
  });
});
