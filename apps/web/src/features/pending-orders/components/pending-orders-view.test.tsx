import { afterAll, afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import type { FeatureMap } from "@/features/store-features/lib/store-features";
import { buildPendingOrderCards } from "../lib/line-items";
import type { FulfillUnitsResult } from "../api/use-fulfill-units";
import type { QuickCloseResult } from "../api/use-quick-close-session";

// Capture real modules and gate stubs so full `bun run test` has zero cross-file leakage.
const realRouter = { ...(await import("@tanstack/react-router")) };
const realPos = { ...(await import("@/features/pos")) };
const realFulfill = { ...(await import("../api/use-fulfill-units")) };
const realClose = { ...(await import("../api/use-quick-close-session")) };

let isolated = true;
afterAll(() => {
  isolated = false;
});

const navigateMock = mock((opts: { to: string }) => {
  void opts;
});
const selectPosSessionMock = mock((id: string) => {
  void id;
});
const fulfillUnitsMock = mock(async (unitIds: string[], sessionId?: string): Promise<FulfillUnitsResult> => {
  void unitIds;
  void sessionId;
  return { ok: true, fulfilledCount: unitIds.length, alreadyHandled: false, failedCount: 0, outcomes: [] };
});
const closeSessionMock = mock(async (sessionId: string): Promise<QuickCloseResult> => {
  void sessionId;
  return { ok: true, sale: { id: "sale-1", service_number: "001" } };
});

let mockSessionsState: {
  data: SalesServiceSessionResponse[] | undefined;
  isLoading: boolean;
  isError: boolean;
  error: unknown;
  dataUpdatedAt: number;
  refetch: () => Promise<unknown>;
} = {
  data: [],
  isLoading: false,
  isError: false,
  error: null,
  dataUpdatedAt: Date.parse("2026-12-28T03:10:00Z"),
  refetch: async () => ({}),
};

mock.module("@tanstack/react-router", () => ({
  ...realRouter,
  useNavigate: (...args: Parameters<typeof realRouter.useNavigate>) =>
    isolated ? navigateMock : realRouter.useNavigate(...args),
}));

mock.module("@/features/pos", () => ({
  ...realPos,
  useActiveSessions: (...args: Parameters<typeof realPos.useActiveSessions>) =>
    isolated ? mockSessionsState : realPos.useActiveSessions(...args),
  selectPosSession: (...args: Parameters<typeof realPos.selectPosSession>) =>
    isolated ? selectPosSessionMock(...args) : realPos.selectPosSession(...args),
}));

mock.module("../api/use-fulfill-units", () => ({
  ...realFulfill,
  useFulfillUnits: (...args: Parameters<typeof realFulfill.useFulfillUnits>) =>
    isolated
      ? {
          fulfillUnits: fulfillUnitsMock,
          isPending: false,
          pendingUnitIds: new Set<string>(),
        }
      : realFulfill.useFulfillUnits(...args),
}));

mock.module("../api/use-quick-close-session", () => ({
  ...realClose,
  useQuickCloseSession: (...args: Parameters<typeof realClose.useQuickCloseSession>) =>
    isolated
      ? {
          closeSession: closeSessionMock,
          closingSessionId: null,
        }
      : realClose.useQuickCloseSession(...args),
}));

import { Button } from "@/components/ui/button";
const { PendingOrderCard } = await import("./pending-order-card");
const { PendingOrdersView, resolveFulfillNotice } = await import("./pending-orders-view");

function textContentOf(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(textContentOf).join("");
  if (isValidElement(node)) {
    const el = node as ReactElement<{ children?: ReactNode }>;
    return textContentOf(el.props.children);
  }
  return "";
}

function findButtonsByText(
  node: ReactNode,
  label: string,
  out: Array<ReactElement<Record<string, unknown>>> = [],
): Array<ReactElement<Record<string, unknown>>> {
  if (Array.isArray(node)) {
    for (const child of node) findButtonsByText(child, label, out);
    return out;
  }
  if (!isValidElement(node)) return out;
  const el = node as ReactElement<Record<string, unknown>>;
  if (el.type === "button" || el.type === Button) {
    const text = textContentOf(el.props.children as ReactNode).trim();
    if (text.includes(label)) {
      out.push(el);
    }
    return out;
  }
  if (el.props.children !== undefined) {
    findButtonsByText(el.props.children as ReactNode, label, out);
  }
  return out;
}

function makeSession(
  overrides: Partial<SalesServiceSessionResponse> = {},
): SalesServiceSessionResponse {
  return {
    id: "sess-1",
    service_number: "015",
    service_mode: "TAKEAWAY",
    state: "ACTIVE",
    created_at: "2026-12-28T03:00:00Z",
    checks: [
      {
        id: "chk-1",
        state: "SETTLED",
        charge_vnd: 95_000,
        balance_vnd: 0,
        created_at: "2026-12-28T03:00:00Z",
        allocations: [
          {
            id: "a-1",
            name: "Cà phê sữa",
            allocated_quantity: 2,
            submitted: true,
            withdrawn: false,
          },
        ],
      },
    ],
    orders: [
      {
        id: "ord-1",
        submitted_at: "2026-12-28T03:01:00Z",
        items: [
          { id: "oi-1", committed_item_id: "ci-1" },
          { id: "oi-2", committed_item_id: "ci-2" },
        ],
      },
    ],
    preparation_units: [
      {
        id: "u-1",
        order_item_id: "oi-1",
        unit_number: 1,
        state: "QUEUED",
        item_name: "Cà phê sữa",
        size_name: "Lớn",
        modifiers: [{ group_name: "Đá", option_name: "Ít đá" }, { group_name: "Đường", option_name: "50%" }],
        preparation_note: "Không lấy ống hút",
        priority: "NORMAL",
      },
      {
        id: "u-2",
        order_item_id: "oi-1",
        unit_number: 2,
        state: "FULFILLED",
        item_name: "Cà phê sữa",
        size_name: "Lớn",
        modifiers: [{ group_name: "Đá", option_name: "Ít đá" }, { group_name: "Đường", option_name: "50%" }],
        preparation_note: "Không lấy ống hút",
        priority: "NORMAL",
      },
      {
        id: "u-3",
        order_item_id: "oi-2",
        unit_number: 1,
        state: "IN_PREPARATION",
        item_name: "Trà đào",
        size_name: "Vừa",
        modifiers: [],
        priority: "NORMAL",
      },
    ],
    ...overrides,
  };
}

function renderView(features: FeatureMap, headerActions?: ReactNode): string {
  const client = new QueryClient();
  client.setQueryData(getGetFeaturesQueryKey(), { success: true, data: features });
  return renderToString(
    <QueryClientProvider client={client}>
      <PendingOrdersView headerActions={headerActions} />
    </QueryClientProvider>,
  );
}

describe("PendingOrdersView & PendingOrderCard", () => {
  beforeEach(() => {
    navigateMock.mockClear();
    selectPosSessionMock.mockClear();
    fulfillUnitsMock.mockClear();
    closeSessionMock.mockClear();
    mockSessionsState = {
      data: [makeSession()],
      isLoading: false,
      isError: false,
      error: null,
      dataUpdatedAt: Date.parse("2026-12-28T03:10:00Z"),
      refetch: async () => ({}),
    };
  });

  afterEach(() => {
    mockSessionsState = {
      data: [],
      isLoading: false,
      isError: false,
      error: null,
      dataUpdatedAt: Date.parse("2026-12-28T03:10:00Z"),
      refetch: async () => ({}),
    };
  });

  it("renders full line items (name, qty, size, modifiers, note) and direct-fulfill pill when KDS is OFF", () => {
    const html = renderView({ kds: false }, <span>Nấu mẻ</span>);

    expect(html).toContain("Đơn đang chờ");
    expect(html).toContain("Chế độ giao món trực tiếp");
    expect(html).toContain("Nấu mẻ");
    expect(html).toContain("#015");
    expect(html).toContain("2×");
    expect(html).toContain("Cà phê sữa");
    expect(html).toContain("Lớn · Ít đá · 50%");
    expect(html).toContain("Không lấy ống hút");
    expect(html).toContain("1/2 đã giao");
    expect(html).toContain("Trà đào");
    expect(html).toContain("Đã giao khách");
    expect(html).toContain("Giao hết món");
    expect(html).toContain("min-h-[44px]");
  });

  it("invokes fulfillUnits with line activeUnitIds on Đã giao khách and allActiveUnitIds on Giao hết món when KDS is OFF", () => {
    const [card] = buildPendingOrderCards([makeSession()]);
    const onFulfillUnits = mock(() => {});
    const onCloseSession = mock(() => {});
    const onOpenPos = mock(() => {});

    const tree = PendingOrderCard({
      card,
      kdsEnabled: false,
      nowMs: Date.parse("2026-12-28T03:10:00Z"),
      onFulfillUnits,
      onCloseSession,
      onOpenPos,
    });

    const lineButtons = findButtonsByText(tree, "Đã giao khách");
    expect(lineButtons).toHaveLength(2);
    (lineButtons[0]!.props.onClick as () => void)();
    expect(onFulfillUnits).toHaveBeenCalledWith(["u-1"], "sess-1");

    const deliverAllButtons = findButtonsByText(tree, "Giao hết món");
    expect(deliverAllButtons).toHaveLength(1);
    (deliverAllButtons[0]!.props.onClick as () => void)();
    expect(onFulfillUnits).toHaveBeenCalledWith(["u-1", "u-3"], "sess-1");
  });

  it("shows live KDS state chips and hides direct-fulfill buttons when KDS is ON", () => {
    const session = makeSession({
      preparation_units: [
        { id: "u-q", order_item_id: "oi-1", state: "QUEUED", item_name: "Cà phê sữa" },
        { id: "u-p", order_item_id: "oi-1", state: "IN_PREPARATION", item_name: "Cà phê sữa" },
        { id: "u-r", order_item_id: "oi-1", state: "READY", item_name: "Cà phê sữa" },
        { id: "u-f", order_item_id: "oi-1", state: "FULFILLED", item_name: "Cà phê sữa" },
      ],
    });
    mockSessionsState.data = [session];

    const html = renderView({ kds: true });
    expect(html).not.toContain("Chế độ giao món trực tiếp");
    expect(html).toContain("Chờ pha");
    expect(html).toContain("Đang pha");
    expect(html).toContain("Đã xong");
    expect(html).toContain("Đã giao");
    expect(html).not.toContain("Đã giao khách");
    expect(html).not.toContain("Giao hết món");
  });

  it("renders Hoàn thành for READY_TO_CLOSE in both KDS ON and OFF and calls onCloseSession", () => {
    const readySession = makeSession({
      id: "sess-ready",
      service_number: "020",
      preparation_units: [
        { id: "u-1", order_item_id: "oi-1", state: "FULFILLED", item_name: "Cà phê sữa" },
      ],
    });
    mockSessionsState.data = [readySession];

    expect(renderView({ kds: true })).toContain("Hoàn thành");
    expect(renderView({ kds: false })).toContain("Hoàn thành");

    const [card] = buildPendingOrderCards([readySession]);
    const onCloseSession = mock(() => {});
    const tree = PendingOrderCard({
      card,
      kdsEnabled: false,
      nowMs: Date.parse("2026-12-28T03:10:00Z"),
      onFulfillUnits: () => {},
      onCloseSession,
      onOpenPos: () => {},
    });

    const closeButtons = findButtonsByText(tree, "Hoàn thành");
    expect(closeButtons).toHaveLength(1);
    (closeButtons[0]!.props.onClick as () => void)();
    expect(onCloseSession).toHaveBeenCalledWith("sess-ready");
  });

  it("handles unpaid dine-in with active units (dual badges, direct fulfill) and after fulfill shows Thu tiền instead of Hoàn thành", () => {
    const unpaidActive = makeSession({
      id: "dine-1",
      service_number: "030",
      service_mode: "DINE_IN",
      tables: [{ id: "t-1", name: "Bàn 5" }],
      checks: [
        {
          id: "chk-d1",
          state: "OPEN",
          charge_vnd: 50_000,
          balance_vnd: 50_000,
          allocations: [{ id: "a-d1", name: "Trà sen", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "o-d1", submitted_at: "2026-12-28T03:00:00Z", items: [{ id: "oi-d1" }] }],
      preparation_units: [
        { id: "u-d1", order_item_id: "oi-d1", state: "QUEUED", item_name: "Trà sen" },
      ],
    });

    mockSessionsState.data = [unpaidActive];
    const htmlActive = renderView({ kds: false });
    expect(htmlActive).toContain("Bàn 5 · #030");
    expect(htmlActive).toContain("Đang pha chế");
    expect(htmlActive).toContain("Chờ thu tiền");
    expect(htmlActive).toContain("Đã giao khách");
    expect(htmlActive).toContain("Giao hết món");
    expect(htmlActive).not.toContain("Hoàn thành");

    const unpaidFulfilled = makeSession({
      ...unpaidActive,
      id: "dine-2",
      preparation_units: [
        { id: "u-d1", order_item_id: "oi-d1", state: "FULFILLED", item_name: "Trà sen" },
      ],
    });
    const [fulfilledCard] = buildPendingOrderCards([unpaidFulfilled]);
    const onOpenPos = mock(() => {});
    const tree = PendingOrderCard({
      card: fulfilledCard,
      kdsEnabled: false,
      nowMs: Date.parse("2026-12-28T03:10:00Z"),
      onFulfillUnits: () => {},
      onCloseSession: () => {},
      onOpenPos,
    });
    const cardHtml = renderToString(
      PendingOrderCard({
        card: fulfilledCard,
        kdsEnabled: false,
        nowMs: Date.parse("2026-12-28T03:10:00Z"),
        onFulfillUnits: () => {},
        onCloseSession: () => {},
        onOpenPos: () => {},
      }),
    );

    expect(cardHtml).toContain("Chờ thu tiền");
    expect(cardHtml).not.toContain("Đang pha chế");
    expect(cardHtml).toContain("Thu tiền");
    expect(cardHtml).not.toContain("Hoàn thành");

    const payButtons = findButtonsByText(tree, "Thu tiền");
    expect(payButtons).toHaveLength(1);
    (payButtons[0]!.props.onClick as () => void)();
    expect(onOpenPos).toHaveBeenCalledWith("dine-2");
  });

  it("renders a muted Đã hủy / Hỏng badge for a mixed CANCELLED + WASTED line item", () => {
    const mixedSession = makeSession({
      id: "sess-mixed",
      preparation_units: [
        { id: "u-c", order_item_id: "oi-1", state: "CANCELLED", item_name: "Matcha Latte" },
        { id: "u-w", order_item_id: "oi-1", state: "WASTED", item_name: "Matcha Latte" },
      ],
    });
    const [card] = buildPendingOrderCards([mixedSession]);
    const html = renderToString(
      PendingOrderCard({
        card,
        kdsEnabled: false,
        nowMs: Date.parse("2026-12-28T03:10:00Z"),
        onFulfillUnits: () => {},
        onCloseSession: () => {},
        onOpenPos: () => {},
      }),
    );

    expect(html).toContain("Đã hủy / Hỏng");
    expect(html).not.toContain("Đã giao khách");
  });

  it("surfaces Vietnamese notice when fulfillUnits fails with kdsModeActive", () => {
    const notice = resolveFulfillNotice({
      ok: false,
      kdsModeActive: true,
      message: "Bếp KDS đang bật, vui lòng thao tác trên màn hình Bếp KDS.",
      error: new Error("conflict"),
    });
    expect(notice).toEqual({
      tone: "info",
      message: "Bếp KDS đang bật, vui lòng thao tác trên màn hình Bếp KDS.",
    });

    expect(
      resolveFulfillNotice({
        ok: true,
        fulfilledCount: 0,
        alreadyHandled: true,
        failedCount: 1,
        outcomes: [],
      }),
    ).toBeNull();
  });

  it("renders filter counts including orthogonal dual-state dine-in sessions, loading, error, and empty states", () => {
    const unpaidDineIn = makeSession({
      id: "dine-1",
      service_number: "031",
      service_mode: "DINE_IN",
      tables: [{ id: "t-1", name: "Bàn 3" }],
      checks: [
        {
          id: "chk-d1",
          state: "OPEN",
          charge_vnd: 40_000,
          balance_vnd: 40_000,
          allocations: [{ id: "a-d1", name: "Trà sen", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "o-d1", submitted_at: "2026-12-28T03:00:00Z", items: [{ id: "oi-d1" }] }],
      preparation_units: [{ id: "u-d1", order_item_id: "oi-d1", state: "QUEUED", item_name: "Trà sen" }],
    });
    mockSessionsState.data = [unpaidDineIn];
    const html = renderView({ kds: false });
    expect(html).toContain("Mang về");
    expect(html).toContain("Tại chỗ");
    expect(html).toContain("Đang pha chế (1)");
    expect(html).toContain("Chờ thu tiền (1)");

    mockSessionsState = { ...mockSessionsState, data: [], isLoading: true };
    expect(renderView({ kds: false })).toContain("animate-pulse");

    mockSessionsState = {
      ...mockSessionsState,
      data: [],
      isLoading: false,
      isError: true,
      error: new Error("timeout"),
    };
    expect(renderView({ kds: false })).toContain("Thử lại");

    mockSessionsState = { ...mockSessionsState, data: [], isLoading: false, isError: false };
    expect(renderView({ kds: false })).toContain("Không có đơn nào đang chờ");
  });
});
