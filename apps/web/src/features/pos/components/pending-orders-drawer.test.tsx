import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { PendingOrdersList, PendingOrdersButton } from "./pending-orders-drawer";
import type { PendingOrder } from "../lib/pending-orders";

// The Sheet shell renders through a portal, which renderToString leaves empty,
// so these tests cover the list body the Sheet wraps.

const order = (overrides: Partial<PendingOrder>): PendingOrder => ({
  sessionId: "s1",
  serviceNumber: "012",
  createdAt: "2026-09-25T01:00:00Z",
  phase: "IN_PREPARATION",
  progress: { done: 1, total: 3 },
  totalVnd: 47_000,
  itemSummary: "Cà phê sữa đá",
  tableLabel: null,
  ...overrides,
});

const base = {
  orders: [] as PendingOrder[],
  isLoading: false,
  errorMessage: null,
  activeSessionId: null,
  nowMs: Date.parse("2026-09-25T01:05:00Z"),
  onSelect: () => {},
  onRetry: () => {},
};

describe("PendingOrdersList", () => {
  it("shows skeleton rows while loading", () => {
    const html = renderToString(<PendingOrdersList {...base} isLoading />);
    expect(html).toContain("animate-pulse");
    expect(html).not.toContain("Không có đơn nào đang chờ");
  });

  it("says so when nothing is waiting", () => {
    expect(renderToString(<PendingOrdersList {...base} />)).toContain(
      "Không có đơn nào đang chờ",
    );
  });

  it("renders each order with status, progress, total and age", () => {
    const html = renderToString(
      <PendingOrdersList
        {...base}
        orders={[order({}), order({ sessionId: "s2", serviceNumber: "013", phase: "AWAITING_SUBMIT" })]}
        activeSessionId="s2"
      />,
    );
    expect(html).toContain("#012");
    expect(html).toContain("Đang pha chế");
    expect(html).toContain("1/3 món xong");
    expect(html).toContain("47.000");
    expect(html).toContain("5 phút trước");
    expect(html).toContain("#013");
    expect(html).toContain("Chờ gửi bếp");
    expect(html).toContain('aria-current="true"');
  });

  it("shows the error with a retry", () => {
    const html = renderToString(
      <PendingOrdersList {...base} errorMessage="Không kết nối được máy chủ." />,
    );
    expect(html).toContain("Không kết nối được máy chủ.");
    expect(html).toContain("Thử lại");
  });

  it("renders reprint buttons for submitted orders when print features are ON", () => {
    const submittedOrder = order({
      session: {
        id: "s1",
        service_number: "012",
        service_mode: "TAKEAWAY",
        orders: [{ id: "o1", items: [{ id: "oi1", committed_item_id: "ci1" }] }],
        preparation_units: [
          {
            id: "u1",
            order_item_id: "oi1",
            item_name: "Cà phê sữa đá",
            station_name: "Quầy Cà phê",
            skip_kitchen_ticket: false,
            print_label: true,
            state: "QUEUED",
          },
        ],
      },
    });

    const html = renderToString(
      <PendingOrdersList
        {...base}
        orders={[submittedOrder]}
        canPrintKitchen
        canPrintLabels
        splitByStation={false}
        onReprintKitchen={() => {}}
        onReprintLabels={() => {}}
      />,
    );
    expect(html).toContain("In lại phiếu bếp");
    expect(html).toContain("In lại tem");
  });

  it("renders In tạm tính for AWAITING_PAYMENT even when Spec 1 features are OFF", () => {
    const awaitingPaymentOrder = order({
      phase: "AWAITING_PAYMENT",
      session: {
        id: "s1",
        service_number: "012",
        service_mode: "TAKEAWAY",
        checks: [{ id: "c1", state: "OPEN", balance_vnd: 47_000, payments: [] }],
      },
    });
    const html = renderToString(
      <PendingOrdersList
        {...base}
        orders={[awaitingPaymentOrder]}
        canPrintKitchen={false}
        canPrintLabels={false}
        onPrintPreCheck={() => {}}
        onPrintReceipt={() => {}}
      />,
    );
    expect(html).toContain("In tạm tính");
    expect(html).not.toContain("In lại hóa đơn");
  });

  it("hides In tạm tính when multiple checks are open, balance is zero, or draft items exist", () => {
    const multiOpen = order({
      phase: "AWAITING_PAYMENT",
      session: {
        id: "s1",
        checks: [
          { id: "c1", state: "OPEN", balance_vnd: 20_000 },
          { id: "c2", state: "OPEN", balance_vnd: 30_000 },
        ],
      },
    });
    const withDraft = order({
      phase: "AWAITING_PAYMENT",
      session: {
        id: "s2",
        draft: { state: "EDITABLE", items: [{ id: "i1", quantity: 1 }] },
        checks: [{ id: "c1", state: "OPEN", balance_vnd: 20_000 }],
      },
    });
    const zeroBalance = order({
      phase: "AWAITING_PAYMENT",
      session: {
        id: "s3",
        checks: [{ id: "c1", state: "OPEN", balance_vnd: 0 }],
      },
    });
    const html = renderToString(
      <PendingOrdersList
        {...base}
        orders={[multiOpen, withDraft, zeroBalance]}
        onPrintPreCheck={() => {}}
      />,
    );
    expect(html).not.toContain("In tạm tính");
  });

  it("renders In lại hóa đơn for post-payment orders with a settled check even when Spec 1 features are OFF", () => {
    const paidOrder = order({
      phase: "IN_PREPARATION",
      session: {
        id: "s1",
        service_number: "012",
        service_mode: "TAKEAWAY",
        checks: [{ id: "c1", state: "SETTLED", balance_vnd: 0 }],
      },
    });
    const html = renderToString(
      <PendingOrdersList
        {...base}
        orders={[paidOrder]}
        canPrintKitchen={false}
        canPrintLabels={false}
        onPrintPreCheck={() => {}}
        onPrintReceipt={() => {}}
      />,
    );
    expect(html).toContain("In lại hóa đơn");
    expect(html).not.toContain("In tạm tính");
  });

  it("hides In lại hóa đơn for an AWAITING_SUBMIT dine-in session with no settled check", () => {
    const unpaidDineIn = order({
      phase: "AWAITING_SUBMIT",
      session: {
        id: "s1",
        service_mode: "DINE_IN",
        draft: { state: "EDITABLE", items: [{ id: "i1", quantity: 1 }] },
        checks: [{ id: "c1", state: "OPEN", balance_vnd: 30_000 }],
      },
    });
    const html = renderToString(
      <PendingOrdersList
        {...base}
        orders={[unpaidDineIn]}
        onPrintReceipt={() => {}}
      />,
    );
    expect(html).not.toContain("In lại hóa đơn");
  });
});

describe("PendingOrdersButton", () => {
  it("shows the count and the ready badge", () => {
    const html = renderToString(<PendingOrdersButton count={3} readyCount={2} onClick={() => {}} />);
    expect(html).toContain("Đơn chờ");
    expect(html).toContain("(3)");
    expect(html).toContain("2 đơn sẵn sàng hoàn tất");
    expect(html).toContain("F4");
  });

  it("hides the ready badge at zero", () => {
    const html = renderToString(<PendingOrdersButton count={1} readyCount={0} onClick={() => {}} />);
    expect(html).not.toContain("sẵn sàng hoàn tất");
  });
});
