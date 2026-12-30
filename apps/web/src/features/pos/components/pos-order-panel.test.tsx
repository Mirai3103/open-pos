import { describe, expect, it, mock } from "bun:test";
import { renderToString } from "react-dom/server";

mock.module("@tanstack/react-router", () => ({
  Link: ({ children, to, className }: { children?: React.ReactNode; to?: string; className?: string }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}));

import { PosOrderPanel, type PosOrderPanelProps } from "./pos-order-panel";
import { deriveDineInStatus } from "../lib/dine-in";
import type { CatalogSellableCategoryResponse, SalesServiceSessionResponse } from "@/api/generated/models";

const session = {
  id: "s1",
  service_number: "012",
  state: "ACTIVE",
  draft: {
    state: "EDITABLE",
    items: [
      {
        id: "line-1",
        menu_item_id: "item-1",
        name: "Bạc xỉu",
        size_id: "size-m",
        size_name: "Vừa",
        price_vnd: 30_000,
        quantity: 2,
        available: false,
        unavailable_reason: "SIZE_RETIRED",
      },
    ],
  },
} as SalesServiceSessionResponse;

const menuWith = (itemId: string): CatalogSellableCategoryResponse[] => [{ id: "c1", items: [{ id: itemId }] }];

const noop = () => {};

const render = (isDineIn: boolean, menu: CatalogSellableCategoryResponse[] | undefined) => {
  const props = {
    session,
    phase: "DRAFTING",
    isShiftOpen: true,
    isDineIn,
    dineInStatus: deriveDineInStatus(session),
    settlement: {
      sendError: null,
      isSending: false,
      openPaymentDialog: noop,
      sendToBar: noop,
      nextCustomer: noop,
      submitOrder: noop,
      submitStatus: "idle",
      submitError: null,
    },
    closeFlow: { isClosing: false, closeSession: noop },
    editor: { menu, isEditing: false, editDraftItem: noop, changeQuantity: noop, removeItem: noop },
    onLeave: noop,
    onChangeTables: noop,
    onMerge: noop,
    onRequestCancel: noop,
    onRequestWithdraw: noop,
  } as unknown as PosOrderPanelProps;
  return renderToString(<PosOrderPanel {...props} />);
};

describe.each([
  ["takeaway", false],
  ["dine-in", true],
])("PosOrderPanel %s draft line", (_mode, isDineIn) => {
  const removeLabel = /<button[^>]*aria-label="Xóa món"[^>]*>(?:(?!<\/button>).)*Xóa món<\/button>/s;

  it("leaves only removal when the sellable menu no longer offers the item", () => {
    const html = render(isDineIn, menuWith("another-item"));

    expect(html).toContain("Kích cỡ đã chọn đã ngừng bán. Xóa món khỏi đơn.");
    expect(html).not.toContain("Chọn kích cỡ khác");
    expect(html).not.toContain('role="button"');
    expect(html).not.toContain("cursor-pointer");
    expect(html).toMatch(removeLabel);
  });

  it("keeps the line editable while the item is on the sellable menu", () => {
    const html = render(isDineIn, menuWith("item-1"));

    expect(html).toContain("Chọn kích cỡ khác hoặc xóa món.");
    expect(html).toContain('role="button"');
    expect(html).not.toMatch(removeLabel);
  });

  it("keeps the line editable while the menu is not loaded", () => {
    const html = render(isDineIn, undefined);

    expect(html).toContain("Chọn kích cỡ khác hoặc xóa món.");
    expect(html).toContain('role="button"');
    expect(html).not.toMatch(removeLabel);
  });
});

describe("PosOrderPanel order note visibility", () => {
  const renderWithNote = (
    targetSession: SalesServiceSessionResponse,
    phase: PosOrderPanelProps["phase"],
    isDineIn: boolean,
    isShiftOpen = true,
  ) => {
    const props = {
      session: targetSession,
      phase,
      isShiftOpen,
      isDineIn,
      dineInStatus: deriveDineInStatus(targetSession),
      settlement: {
        sendError: null,
        isSending: false,
        openPaymentDialog: noop,
        sendToBar: noop,
        nextCustomer: noop,
        submitOrder: noop,
        submitStatus: "idle",
        submitError: null,
      },
      closeFlow: { isClosing: false, closeSession: noop },
      editor: { menu: undefined, isEditing: false, editDraftItem: noop, changeQuantity: noop, removeItem: noop },
      onLeave: noop,
      onChangeTables: noop,
      onMerge: noop,
      onRequestCancel: noop,
      onRequestWithdraw: noop,
      onSaveOrderNote: async () => {},
    } as unknown as PosOrderPanelProps;
    return renderToString(<PosOrderPanel {...props} />);
  };

  it("shows editable order note on takeaway draft, dine-in, and post-payment active sessions", () => {
    const takeawayDraft = {
      ...session,
      service_mode: "TAKEAWAY",
      order_note: "Ghi chú mang về",
    } as SalesServiceSessionResponse;
    const draftHtml = renderWithNote(takeawayDraft, "DRAFTING", false);
    expect(draftHtml).toContain("Ghi chú đơn");
    expect(draftHtml).toContain("Ghi chú mang về");
    expect(draftHtml).toContain("Sửa");

    const dineInPaid = {
      id: "s2",
      service_number: "013",
      service_mode: "DINE_IN",
      state: "ACTIVE",
      order_note: "Khách đã trả tiền, chờ mang bánh",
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
          allocations: [{ id: "a1", name: "Bánh", allocated_quantity: 1, amount_vnd: 50_000, submitted: true }],
        },
      ],
    } as SalesServiceSessionResponse;

    const dineInHtml = renderWithNote(dineInPaid, "READY_TO_CLOSE", true);
    expect(dineInHtml).toContain("Ghi chú đơn");
    expect(dineInHtml).toContain("Khách đã trả tiền, chờ mang bánh");
    expect(dineInHtml).not.toMatch(/<button[^>]*aria-label="Sửa ghi chú đơn"[^>]*disabled=""/);

    const takeawayPaid = {
      ...dineInPaid,
      service_mode: "TAKEAWAY",
      tables: [],
    } as SalesServiceSessionResponse;
    const checkHtml = renderWithNote(takeawayPaid, "IN_PREPARATION", false);
    expect(checkHtml).toContain("Ghi chú đơn");
    expect(checkHtml).toContain("Khách đã trả tiền, chờ mang bánh");
    expect(checkHtml).not.toMatch(/<button[^>]*aria-label="Sửa ghi chú đơn"[^>]*disabled=""/);
  });

  it("keeps order_note visible with disabled action when shift is closed", () => {
    const dineInSession = {
      id: "s3",
      service_number: "014",
      service_mode: "DINE_IN",
      state: "ACTIVE",
      order_note: "Ghi chú bàn ca trước",
      tables: [{ id: "t1", name: "Bàn 02" }],
      checks: [
        {
          id: "c1",
          state: "OPEN",
          charge_vnd: 40_000,
          balance_vnd: 40_000,
          allocations: [{ id: "a1", name: "Trà", allocated_quantity: 1, amount_vnd: 40_000, submitted: true }],
        },
      ],
    } as SalesServiceSessionResponse;

    const dineInHtml = renderWithNote(dineInSession, "AWAITING_PAYMENT", true, false);
    expect(dineInHtml).toContain("Ghi chú đơn");
    expect(dineInHtml).toContain("Ghi chú bàn ca trước");
    expect(dineInHtml).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Sửa ghi chú đơn"/);

    const checkSession = {
      ...dineInSession,
      service_mode: "TAKEAWAY",
      tables: [],
      order_note: "",
    } as SalesServiceSessionResponse;
    const checkHtml = renderWithNote(checkSession, "AWAITING_PAYMENT", false, false);
    expect(checkHtml).toContain("Ghi chú đơn");
    expect(checkHtml).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Thêm ghi chú đơn"/);
  });
});
