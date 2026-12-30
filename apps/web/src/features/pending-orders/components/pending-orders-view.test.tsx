import { afterAll, afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import type {
  SalesCompletedSaleResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import type { FeatureMap } from "@/features/store-features/lib/store-features";
import type { CommandResult } from "@/lib/command";
import { buildPendingOrderCards } from "../lib/line-items";
import type { FulfillUnitsResult } from "../api/use-fulfill-units";

// Capture real modules and gate stubs so full `bun run test` has zero cross-file leakage.
const realRouter = { ...(await import("@tanstack/react-router")) };
const realPos = { ...(await import("@/features/pos")) };
const realFulfill = { ...(await import("../api/use-fulfill-units")) };
const realClose = { ...(await import("../api/use-quick-close-session")) };
const realCardModule = { ...(await import("./pending-order-card")) };
import type { PendingOrderCardProps } from "./pending-order-card";
import type { PendingOrdersViewProps } from "./pending-orders-view";

let isolated = true;
afterAll(() => {
  isolated = false;
});

const capturedCardProps: PendingOrderCardProps[] = [];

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
const closeSessionMock = mock(
  async (sessionId: string): Promise<CommandResult<SalesCompletedSaleResponse>> => {
    void sessionId;
    return { ok: true, value: { id: "sale-1", service_number: "001" } };
  },
);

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

mock.module("./pending-order-card", () => ({
  ...realCardModule,
  PendingOrderCard: (props: PendingOrderCardProps) => {
    if (isolated) {
      capturedCardProps.push(props);
    }
    return realCardModule.PendingOrderCard(props);
  },
}));

import { Button } from "@/components/ui/button";
const { PendingOrderCard } = realCardModule;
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

function renderView(
  features: FeatureMap,
  props: PendingOrdersViewProps = {},
): string {
  capturedCardProps.length = 0;
  const client = new QueryClient();
  client.setQueryData(getGetFeaturesQueryKey(), { success: true, data: features });
  return renderToString(
    <QueryClientProvider client={client}>
      <PendingOrdersView {...props} />
    </QueryClientProvider>,
  );
}

describe("PendingOrdersView & PendingOrderCard", () => {
  beforeEach(() => {
    capturedCardProps.length = 0;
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
    capturedCardProps.length = 0;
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
    const html = renderView({ kds: false }, { headerActions: <span>Nấu mẻ</span> });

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

    expect(findButtonsByText(tree, "Mở POS")).toHaveLength(1);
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

    expect(findButtonsByText(tree, "Mở POS")).toHaveLength(1);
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
    expect(cardHtml).not.toContain("Mở POS");
    expect(cardHtml).not.toContain("Hoàn thành");

    const payButtons = findButtonsByText(tree, "Thu tiền");
    expect(payButtons).toHaveLength(1);
    (payButtons[0]!.props.onClick as () => void)();
    expect(onOpenPos).toHaveBeenCalledWith("dine-2");
    expect(findButtonsByText(tree, "Mở POS")).toHaveLength(0);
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

  it("wires PendingOrdersView callbacks directly to selectPosSession, navigate, fulfillUnits, and closeSession", async () => {
    const activeTakeaway = makeSession({
      id: "sess-wire-1",
      service_number: "051",
    });
    const readyTakeaway = makeSession({
      id: "sess-wire-2",
      service_number: "052",
      preparation_units: [
        { id: "u-done", order_item_id: "oi-1", state: "FULFILLED", item_name: "Cà phê sữa" },
      ],
    });
    mockSessionsState.data = [activeTakeaway, readyTakeaway];

    renderView({ kds: false });
    expect(capturedCardProps).toHaveLength(2);

    const readyProps = capturedCardProps.find((p) => p.card.sessionId === "sess-wire-2")!;
    const activeProps = capturedCardProps.find((p) => p.card.sessionId === "sess-wire-1")!;

    activeProps.onFulfillUnits(["u-1", "u-3"], "sess-wire-1");
    await Promise.resolve();
    expect(fulfillUnitsMock).toHaveBeenCalledTimes(1);
    expect(fulfillUnitsMock).toHaveBeenCalledWith(["u-1", "u-3"], "sess-wire-1");

    readyProps.onCloseSession("sess-wire-2");
    await Promise.resolve();
    expect(closeSessionMock).toHaveBeenCalledTimes(1);
    expect(closeSessionMock).toHaveBeenCalledWith("sess-wire-2");

    activeProps.onOpenPos("sess-wire-1");
    expect(selectPosSessionMock).toHaveBeenCalledTimes(1);
    expect(selectPosSessionMock).toHaveBeenCalledWith("sess-wire-1");
    expect(navigateMock).toHaveBeenCalledTimes(1);
    expect(navigateMock).toHaveBeenCalledWith({ to: "/" });
  });

  it("narrows rendered cards by mode, orthogonal status filter (including unpaid dine-in), and search query", () => {
    const unpaidDineInActive = makeSession({
      id: "dine-active",
      service_number: "101",
      service_mode: "DINE_IN",
      tables: [{ id: "t-1", name: "Bàn 5" }],
      checks: [
        {
          id: "chk-d1",
          state: "OPEN",
          charge_vnd: 50_000,
          balance_vnd: 50_000,
          allocations: [{ id: "a-d1", name: "Trà sen vàng", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "o-d1", submitted_at: "2026-12-28T03:00:00Z", items: [{ id: "oi-d1" }] }],
      preparation_units: [{ id: "u-d1", order_item_id: "oi-d1", state: "QUEUED", item_name: "Trà sen vàng" }],
    });
    const unpaidDineInFulfilled = makeSession({
      id: "dine-served",
      service_number: "102",
      service_mode: "DINE_IN",
      tables: [{ id: "t-2", name: "Bàn 8" }],
      checks: [
        {
          id: "chk-d2",
          state: "OPEN",
          charge_vnd: 45_000,
          balance_vnd: 45_000,
          allocations: [{ id: "a-d2", name: "Matcha đá xay", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "o-d2", submitted_at: "2026-12-28T03:01:00Z", items: [{ id: "oi-d2" }] }],
      preparation_units: [{ id: "u-d2", order_item_id: "oi-d2", state: "FULFILLED", item_name: "Matcha đá xay" }],
    });
    const readyTakeaway = makeSession({
      id: "take-ready",
      service_number: "103",
      service_mode: "TAKEAWAY",
      preparation_units: [{ id: "u-t1", order_item_id: "oi-1", state: "FULFILLED", item_name: "Cà phê đen" }],
    });

    mockSessionsState.data = [unpaidDineInActive, unpaidDineInFulfilled, readyTakeaway];

    // Mode filter: TAKEAWAY only
    const takeawayHtml = renderView({ kds: false }, { defaultModeFilter: "TAKEAWAY" });
    expect(takeawayHtml).toContain("#103");
    expect(takeawayHtml).not.toContain("#101");
    expect(takeawayHtml).not.toContain("#102");

    // Mode filter: DINE_IN only
    const dineInHtml = renderView({ kds: false }, { defaultModeFilter: "DINE_IN" });
    expect(dineInHtml).toContain("Bàn 5 · #101");
    expect(dineInHtml).toContain("Bàn 8 · #102");
    expect(dineInHtml).not.toContain("#103");

    // Status filter: in_preparation matches active unpaid dine-in ONLY
    const inPrepHtml = renderView({ kds: false }, { defaultStatusFilter: "in_preparation" });
    expect(inPrepHtml).toContain("Bàn 5 · #101");
    expect(inPrepHtml).not.toContain("Bàn 8 · #102");
    expect(inPrepHtml).not.toContain("#103");

    // Status filter: awaiting_payment matches BOTH unpaid dine-in sessions
    const unpaidHtml = renderView({ kds: false }, { defaultStatusFilter: "awaiting_payment" });
    expect(unpaidHtml).toContain("Bàn 5 · #101");
    expect(unpaidHtml).toContain("Bàn 8 · #102");
    expect(unpaidHtml).not.toContain("#103");

    // Status filter: ready_to_close matches settled+fulfilled takeaway only
    const readyHtml = renderView({ kds: false }, { defaultStatusFilter: "ready_to_close" });
    expect(readyHtml).toContain("#103");
    expect(readyHtml).not.toContain("#101");
    expect(readyHtml).not.toContain("#102");

    // Search query narrows by table label or item name
    const searchTableHtml = renderView({ kds: false }, { defaultQuery: "bàn 8" });
    expect(searchTableHtml).toContain("Bàn 8 · #102");
    expect(searchTableHtml).not.toContain("#101");
    expect(searchTableHtml).not.toContain("#103");

    const searchItemHtml = renderView({ kds: false }, { defaultQuery: "trà sen" });
    expect(searchItemHtml).toContain("Bàn 5 · #101");
    expect(searchItemHtml).not.toContain("#102");
    expect(searchItemHtml).not.toContain("#103");

    // Unmatched search shows empty-filter message with clear action
    const noMatchHtml = renderView({ kds: false }, { defaultQuery: "không tồn tại" });
    expect(noMatchHtml).toContain("Không tìm thấy đơn phù hợp bộ lọc");
    expect(noMatchHtml).toContain("Xóa bộ lọc");
  });
});
