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
    dineIn: { sendError: null, isSending: false, openPaymentDialog: noop, sendToBar: noop },
    checkout: { openPaymentDialog: noop, nextCustomer: noop },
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
