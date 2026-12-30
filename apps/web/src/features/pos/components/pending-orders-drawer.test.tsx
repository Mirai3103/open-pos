import { afterAll, describe, expect, it, mock } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import type { PendingOrder } from "../lib/pending-orders";
import type { SessionPrintHandle } from "@/features/printing/pos-print";

const realRouter = { ...(await import("@tanstack/react-router")) };
let isolated = true;
afterAll(() => {
  isolated = false;
});

const navigateMock = mock((opts: { to: string }) => {
  void opts;
});

mock.module("@tanstack/react-router", () => ({
  ...realRouter,
  useNavigate: (...args: Parameters<typeof realRouter.useNavigate>) =>
    isolated ? navigateMock : realRouter.useNavigate(...args),
}));

const {
  PendingOrdersList,
  PendingOrdersButton,
  PendingOrdersDrawer,
  PendingOrdersDrawerHeader,
} = await import("./pending-orders-drawer");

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
        print={makePrintHandle()}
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
        print={makePrintHandle({ canPrintKitchen: false, canPrintLabels: false })}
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
        print={makePrintHandle({ canPrintKitchen: false, canPrintLabels: false })}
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
        print={makePrintHandle({ canPrintKitchen: false, canPrintLabels: false })}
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
        print={makePrintHandle({ canPrintKitchen: false, canPrintLabels: false })}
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

function findHeaderElement(node: ReactNode): ReactElement<{ count: number; onOpenFullScreen: () => void }> | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findHeaderElement(child);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement(node)) return null;
  const el = node as ReactElement<{ children?: ReactNode; count?: number; onOpenFullScreen?: () => void }>;
  if (el.type === PendingOrdersDrawerHeader) {
    return el as ReactElement<{ count: number; onOpenFullScreen: () => void }>;
  }
  return findHeaderElement(el.props.children);
}

function findButton(node: ReactNode): ReactElement<{ onClick?: () => void }> | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findButton(child);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement(node)) return null;
  const el = node as ReactElement<{ children?: ReactNode; onClick?: () => void }>;
  if (el.type === "button") return el;
  return findButton(el.props.children);
}

describe("PendingOrdersDrawer fullscreen shortcut", () => {
  it("renders Xem toàn màn hình, closes the drawer, and navigates to /orders", () => {
    navigateMock.mockClear();
    const onClose = mock(() => {});
    const tree = PendingOrdersDrawer({ ...base, isOpen: true, onClose, orders: [order({})] });
    const headerEl = findHeaderElement(tree);
    expect(headerEl).not.toBeNull();

    const headerTree = PendingOrdersDrawerHeader(headerEl!.props);
    const button = findButton(headerTree);
    expect(button).not.toBeNull();
    expect(renderToString(button!)).toContain("Xem toàn màn hình");

    button!.props.onClick?.();
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(navigateMock).toHaveBeenCalledWith({ to: "/orders" });
  });
});
