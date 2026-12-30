import { describe, it, expect, mock, spyOn } from "bun:test";
import { isValidElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";

// Mock @tanstack/react-router to allow Link rendering in SSR tests
mock.module("@tanstack/react-router", () => ({
  Link: ({ children, to, className }: { children?: React.ReactNode; to?: string; className?: string }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}));

import { NoShiftNotice } from "./no-shift-notice";
import { DraftEmptyState } from "./draft-empty-state";
import { DraftItemRow } from "./draft-item-row";
import { DraftPanel } from "./draft-panel";
import { BillDiscountControl } from "./manual-discount-controls";
import * as paymentMethodStore from "../lib/payment-method";
import type { SalesDraftItemResponse, SalesServiceSessionResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import type { CancelAction } from "../lib/session-actions";

const mockItem1: SalesDraftItemResponse = {
  id: "draft-item-1",
  menu_item_id: "item-cf-1",
  name: "Cà phê sữa đá",
  size_id: "size-m",
  size_name: "Vừa (M)",
  price_vnd: 30000,
  quantity: 2,
  available: true,
  preparation_note: "Ít sữa",
  selected_modifier_options: [
    { id: "opt-sugar-50", name: "50% đường", surcharge_vnd: 0 },
    { id: "opt-flan", name: "Bánh Flan", surcharge_vnd: 8000 },
  ],
};

const mockItemUnavailable: SalesDraftItemResponse = {
  id: "draft-item-2",
  menu_item_id: "item-tea-1",
  name: "Trà đào cam sả",
  price_vnd: 35000,
  quantity: 1,
  available: false,
};

const mockSessionWithItems: SalesServiceSessionResponse = {
  id: "session-1",
  service_number: "042",
  service_mode: "takeaway",
  draft: {
    items: [mockItem1, mockItemUnavailable],
  },
};

const mockEmptySession: SalesServiceSessionResponse = {
  id: "session-2",
  service_number: "043",
  service_mode: "takeaway",
  draft: {
    items: [],
  },
};

describe("NoShiftNotice", () => {
  it("exports NoShiftNotice component function", () => {
    expect(typeof NoShiftNotice).toBe("function");
  });

  it("renders notice with icon, heading, description, and link to /shift", () => {
    const html = renderToString(<NoShiftNotice />);

    expect(html).toContain("Chưa có ca bán hàng mở");
    expect(html).toContain("Bạn vẫn có thể xem thực đơn, nhưng cần mở ca để bắt đầu tạo đơn và tính tiền.");
    expect(html).toContain('href="/shift"');
    expect(html).toContain("Mở ca làm việc");
    expect(html).toContain("min-h-[48px]");
  });
});

describe("DraftEmptyState", () => {
  it("exports DraftEmptyState component function", () => {
    expect(typeof DraftEmptyState).toBe("function");
  });

  it("renders shopping bag icon and Vietnamese empty state messages", () => {
    const html = renderToString(<DraftEmptyState />);

    expect(html).toContain("Chưa có món nào trong đơn");
    expect(html).toContain("Chạm vào món từ thực đơn bên trái để thêm vào đơn");
    expect(html).not.toContain("đơn mang đi");
  });
});

describe("DraftItemRow", () => {
  it("exports DraftItemRow component function", () => {
    expect(typeof DraftItemRow).toBe("function");
  });

  it("renders item name, size, modifiers, preparation note, and calculates unit and line total", () => {
    const html = renderToString(
      <DraftItemRow
        item={mockItem1}
        onEdit={mock()}
        onQuantityChange={mock()}
        onRemove={mock()}
      />,
    );

    // Name and size
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Vừa (M)");

    // Modifiers and note
    expect(html).toContain("Vừa (M) · 50% đường · Bánh Flan");
    expect(html).toContain("Ít sữa");

    // Unit price: 30000 + 8000 = 38000 VND
    expect(html).toContain(`${formatVND(38000)}/món`);

    // Quantity: 2
    expect(html).toContain(">2</span>");

    // Line total: 38000 * 2 = 76000 VND
    expect(html).toContain(formatVND(76000));

    // Monospace numbers
    expect(html).toContain("font-mono");
    expect(html).toContain("tabular-nums");

    // Delete button
    expect(html).toContain('aria-label="Xóa món"');
  });

  it("renders unavailable warning badge when available is false", () => {
    const html = renderToString(
      <DraftItemRow
        item={mockItemUnavailable}
        onEdit={mock()}
        onQuantityChange={mock()}
        onRemove={mock()}
      />,
    );

    expect(html).toContain("Trà đào cam sả");
    expect(html).toContain("Tạm hết hàng");
  });

  it("disables decrement button when quantity <= 1", () => {
    const html = renderToString(
      <DraftItemRow
        item={mockItemUnavailable} // quantity: 1
        onEdit={mock()}
        onQuantityChange={mock()}
        onRemove={mock()}
      />,
    );

    expect(html).toMatch(/<button[^>]*disabled[^>]*aria-label="Giảm số lượng"/);
  });

  it("disables increment button when quantity >= 9999", () => {
    const maxQtyItem: SalesDraftItemResponse = {
      ...mockItem1,
      quantity: 9999,
    };
    const html = renderToString(
      <DraftItemRow
        item={maxQtyItem}
        onEdit={mock()}
        onQuantityChange={mock()}
        onRemove={mock()}
      />,
    );

    expect(html).toMatch(/<button[^>]*disabled[^>]*aria-label="Tăng số lượng"/);
  });
});

describe("DraftItemRow options line", () => {
  it("shows no summary line for an item with no size or modifiers", () => {
    const html = renderToString(
      <DraftItemRow item={mockItemUnavailable} onEdit={mock()} onQuantityChange={mock()} onRemove={mock()} />,
    );
    expect(html).not.toContain('data-slot="item-options"');
    expect(html).not.toContain("·");
  });
});

describe("DraftItemRow unavailable reasons", () => {
  const renderWith = (unavailable_reason: SalesDraftItemResponse["unavailable_reason"]) =>
    renderToString(
      <DraftItemRow
        item={{ ...mockItem1, available: false, unavailable_reason }}
        onEdit={mock()}
        onQuantityChange={mock()}
        onRemove={mock()}
      />,
    );
  const removeButton = (html: string) => html.match(/<button[^>]*aria-label="Xóa món"[^>]*>.*?<\/button>/s)?.[0] ?? "";

  it("says the required group is no longer sold and leaves only removal", () => {
    const html = renderWith("MODIFIER_GROUP_RETIRED");

    expect(html).toContain("Nhóm tùy chọn ngừng bán");
    expect(html).toMatch(/<p role="status"[^>]*>Nhóm tùy chọn bắt buộc đã ngừng bán\. Xóa món khỏi đơn\./);
    expect(html).not.toContain("Tạm hết hàng");
    expect(html).not.toContain('role="button"');
    expect(html).not.toContain("cursor-pointer");
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Giảm số lượng"/);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Tăng số lượng"/);
    expect(removeButton(html)).toContain("Xóa món</button>");
    expect(removeButton(html)).not.toContain('disabled=""');
  });

  it("treats a retired Menu Item the same way", () => {
    const html = renderWith("MENU_ITEM_RETIRED");

    expect(html).toContain("Món đã ngừng bán");
    expect(html).not.toContain('role="button"');
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Tăng số lượng"/);
    expect(removeButton(html)).toContain("Xóa món</button>");
  });

  it("keeps the line editable while required options are only out of stock", () => {
    const html = renderWith("MODIFIER_GROUP_UNAVAILABLE");

    expect(html).toContain("Hết tùy chọn bắt buộc");
    expect(html).toContain("Không đủ tùy chọn bắt buộc còn hàng. Xóa món hoặc chờ mở bán lại.");
    expect(html).toContain('role="button"');
    expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*aria-label="Tăng số lượng"/);
    expect(removeButton(html)).not.toContain("Xóa món</button>");
  });

  it("keeps a line with a retired option editable", () => {
    const html = renderWith("MODIFIER_OPTION_RETIRED");

    expect(html).toContain("Tùy chọn ngừng bán");
    expect(html).toContain('role="button"');
    expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*aria-label="Tăng số lượng"/);
  });

  it("disables removal too while the whole row is disabled", () => {
    const html = renderToString(
      <DraftItemRow
        item={{ ...mockItem1, available: false, unavailable_reason: "MODIFIER_GROUP_RETIRED" }}
        onEdit={mock()}
        onQuantityChange={mock()}
        onRemove={mock()}
        disabled
      />,
    );
    expect(removeButton(html)).toContain('disabled=""');
  });
});

describe("DraftPanel Lưu chờ", () => {
  const renderPanel = (session: SalesServiceSessionResponse) =>
    renderToString(
      <DraftPanel session={session} isShiftOpen onEditItem={() => {}} onQuantityChange={() => {}}
        onRemoveItem={() => {}} onCheckout={() => {}} canCheckout onHold={() => {}} />,
    );
  const hold = (html: string) => html.match(/<button[^>]*>Lưu chờ<\/button>/)?.[0] ?? "";

  it("is offered once the draft has items", () => {
    expect(hold(renderPanel(mockSessionWithItems))).not.toBe("");
    expect(hold(renderPanel(mockSessionWithItems))).not.toContain('disabled=""');
  });

  it("is disabled on an empty draft", () => {
    expect(hold(renderPanel(mockEmptySession))).toContain('disabled=""');
  });
});

describe("DraftPanel", () => {
  it("exports DraftPanel component function", () => {
    expect(typeof DraftPanel).toBe("function");
  });

  it("renders NoShiftNotice when isShiftOpen is false", () => {
    const html = renderToString(
      <DraftPanel
        session={mockSessionWithItems}
        isShiftOpen={false}
        onEditItem={mock()}
        onQuantityChange={mock()}
        onRemoveItem={mock()}
        onCheckout={() => {}}
        canCheckout={false}
      />,
    );

    expect(html).toContain("Chưa có ca bán hàng mở");
    expect(html).toContain("Mở ca làm việc");
    expect(html).not.toContain("Cà phê sữa đá");
  });

  it("renders DraftEmptyState when cart is empty", () => {
    const html = renderToString(
      <DraftPanel
        session={mockEmptySession}
        isShiftOpen={true}
        onEditItem={mock()}
        onQuantityChange={mock()}
        onRemoveItem={mock()}
        onCheckout={() => {}}
        canCheckout={false}
      />,
    );

    expect(html).toContain("Chưa có món nào trong đơn");
    expect(html).toContain("Chạm vào món từ thực đơn bên trái để thêm vào đơn");
    expect(html).not.toContain("đơn mang đi");
  });

  it("renders DraftEmptyState when session is null and shift is open", () => {
    const html = renderToString(
      <DraftPanel
        session={null}
        isShiftOpen={true}
        onEditItem={mock()}
        onQuantityChange={mock()}
        onRemoveItem={mock()}
        onCheckout={() => {}}
        canCheckout={false}
      />,
    );

    expect(html).toContain("Chưa có món nào trong đơn");
  });

  it("renders order items, totals, and thermal receipt aside layout", () => {
    const html = renderToString(
      <DraftPanel
        session={mockSessionWithItems}
        isShiftOpen={true}
        onEditItem={mock()}
        onQuantityChange={mock()}
        onRemoveItem={mock()}
        onCheckout={() => {}}
        canCheckout={false}
      />,
    );

    // Thermal receipt aside layout
    expect(html).toContain("md:w-[380px]");
    expect(html).toContain("lg:w-[420px]");

    // Service number and takeaway badge
    expect(html).toContain("Đơn mang về #042");
    expect(html).toContain("Mang về");
    expect(html).toContain("3 món trong đơn");
    expect(html).not.toContain('href="/tables"');

    // Items rendered
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Trà đào cam sả");

    // Subtotal: 76000 + 35000 = 111,000 VND
    expect(html).toContain("Tạm tính");
    expect(html).toContain("2");
    expect(html).toContain("món");
    expect(html).toContain(formatVND(111000));
    expect(html).toContain("Tổng cộng");

    // Disabled CTAs per scope boundaries
    expect(html).toContain("Hủy đơn");
    expect(html).toContain("Tại chỗ");
    expect(html).toContain("Tiền mặt");
    expect(html).toContain("VietQR");
    expect(html).toContain("Thanh toán (F9)");
  });

  it("renders fallback header when service_number is omitted", () => {
    const sessionWithoutNumber: SalesServiceSessionResponse = {
      ...mockSessionWithItems,
      service_number: undefined,
    };
    const html = renderToString(
      <DraftPanel
        session={sessionWithoutNumber}
        isShiftOpen={true}
        onEditItem={mock()}
        onQuantityChange={mock()}
        onRemoveItem={mock()}
        onCheckout={() => {}}
        canCheckout={false}
      />,
    );

    expect(html).toContain("Đơn mang về");
    expect(html).not.toContain("Đơn mang về #");
  });

  it("shows Đơn tại chỗ and Chọn bàn when session is null and mode is DINE_IN, and neither in TAKEAWAY", () => {
    const dineInHtml = renderToString(
      <DraftPanel
        session={null}
        isShiftOpen={true}
        mode="DINE_IN"
        onModeChange={mock()}
        modeLocked={false}
        onSelectTables={mock()}
        onEditItem={mock()}
        onQuantityChange={mock()}
        onRemoveItem={mock()}
        onCheckout={() => {}}
        canCheckout={false}
      />,
    );
    expect(dineInHtml).toContain("Đơn tại chỗ");
    expect(dineInHtml).toContain("Chọn bàn");

    const takeawayHtml = renderToString(
      <DraftPanel
        session={null}
        isShiftOpen={true}
        mode="TAKEAWAY"
        onModeChange={mock()}
        modeLocked={false}
        onSelectTables={mock()}
        onEditItem={mock()}
        onQuantityChange={mock()}
        onRemoveItem={mock()}
        onCheckout={() => {}}
        canCheckout={false}
      />,
    );
    expect(takeawayHtml).not.toContain("Đơn tại chỗ");
    expect(takeawayHtml).not.toContain("Chọn bàn");
  });
});

describe("DraftPanel checkout action", () => {
  it("enables the checkout button when the draft has items", () => {
    const html = renderToString(
      <DraftPanel
        session={mockSessionWithItems}
        isShiftOpen
        onEditItem={() => {}}
        onQuantityChange={() => {}}
        onRemoveItem={() => {}}
        onCheckout={() => {}}
        canCheckout
      />,
    );
    expect(html).toContain("Thanh toán (F9)");
    expect(html).not.toContain("Mở ở Slice 4");
  });

  it("lets the cashier pick VietQR as the payment method", () => {
    const html = renderToString(
      <DraftPanel
        session={mockSessionWithItems}
        isShiftOpen
        onEditItem={() => {}}
        onQuantityChange={() => {}}
        onRemoveItem={() => {}}
        onCheckout={() => {}}
        canCheckout
      />,
    );
    expect(html).toContain("VietQR");
    expect(html).not.toContain("Sắp có");
    expect(html).toContain('aria-pressed="true"');
  });
});

describe("DraftPanel Hủy đơn", () => {
  const noop = () => {};
  function render(cancelAction: CancelAction | undefined, session = mockSessionWithItems) {
    return renderToString(
      <DraftPanel
        session={session}
        isShiftOpen
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onCheckout={noop}
        canCheckout
        cancelAction={cancelAction}
        onCancelAction={noop}
      />,
    );
  }
  const button = (html: string) => html.match(/<button[^>]*aria-label="Hủy đơn"[^>]*>/)?.[0] ?? "";

  it("renders an enabled Hủy đơn for an abandonable takeaway", () => {
    const html = button(render("abandon-takeaway"));
    expect(html).toContain("Hủy đơn");
    expect(html).not.toContain('disabled=""');
  });

  it("renders Hủy đơn disabled when there is no cancel action", () => {
    expect(button(render(null))).toContain('disabled=""');
  });

  it("tells the cashier to refund first when the takeaway holds money", () => {
    const paid = { ...mockSessionWithItems, state: "ACTIVE", checks: [{ id: "c1", effective_received_vnd: 50000 }] } as SalesServiceSessionResponse;
    expect(button(render(null, paid))).toContain("Hoàn tiền cho khách trước khi hủy đơn");
  });

  it("keeps the refund-first reason visible next to the icon button", () => {
    const paid = { ...mockSessionWithItems, state: "ACTIVE", checks: [{ id: "c1", effective_received_vnd: 50000 }] } as SalesServiceSessionResponse;
    expect(render(null, paid)).toMatch(/<p[^>]*>Hoàn tiền cho khách trước khi hủy đơn/);
  });

  it("does not claim a refund is due when the cart is simply empty", () => {
    expect(render(null, { ...mockEmptySession, state: "ACTIVE" })).not.toContain("Hoàn tiền cho khách");
  });
});

describe("DraftPanel server estimate", () => {
  const noop = () => {};

  it("shows server estimate subtotal, discounts, and Dự kiến phải trả", () => {
    const session: SalesServiceSessionResponse = {
      ...mockSessionWithItems,
      draft: {
        items: [
          { id: "i1", name: "Cà phê sữa", price_vnd: 50_000, quantity: 2, available: true },
          { id: "i2", name: "Bánh", price_vnd: 100_000, quantity: 1, available: true },
        ],
        estimate: {
          draft_subtotal_vnd: 200_000,
          discounts: [
            { promotion_name: "Cà phê -20%", scope: "ITEM", amount_vnd: 20_000 },
            { promotion_name: "Bill lớn -10%", scope: "BILL", amount_vnd: 18_000 },
          ],
          added_charge_vnd: 162_000,
          check_charge_vnd: 162_000,
        },
      },
    };
    const html = renderToString(
      <DraftPanel
        session={session}
        isShiftOpen
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onCheckout={noop}
        canCheckout
      />,
    );
    expect(html).toContain("Tạm tính");
    expect(html).toContain("200.000");
    expect(html).toContain("Cà phê -20%");
    expect(html).toContain("-20.000");
    expect(html).toContain("Bill lớn -10%");
    expect(html).toContain("-18.000");
    expect(html).toContain("Dự kiến phải trả");
    expect(html).toContain("162.000");
    expect(html).not.toContain("Bill sau khi thêm món");
  });

  it("shows Bill sau khi thêm món when joining an existing Check charge", () => {
    const session: SalesServiceSessionResponse = {
      ...mockSessionWithItems,
      draft: {
        check_target: "CURRENT_UNPAID",
        items: [{ id: "i1", name: "Trà", price_vnd: 100_000, quantity: 1, available: true }],
        estimate: {
          draft_subtotal_vnd: 100_000,
          discounts: [{ promotion_name: "Bill -10%", scope: "BILL", amount_vnd: 20_000 }],
          added_charge_vnd: 80_000,
          check_charge_vnd: 180_000,
        },
      },
    };
    const html = renderToString(
      <DraftPanel
        session={session}
        isShiftOpen
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onCheckout={noop}
        canCheckout
      />,
    );
    expect(html).toContain("Dự kiến phải trả");
    expect(html).toContain("80.000");
    expect(html).toContain("Bill sau khi thêm món");
    expect(html).toContain("180.000");
  });

  it("dims the estimate while an edit is pending", () => {
    const session: SalesServiceSessionResponse = {
      ...mockSessionWithItems,
      draft: {
        items: [{ id: "i1", name: "Cà phê", price_vnd: 50_000, quantity: 2, available: true }],
        estimate: {
          draft_subtotal_vnd: 100_000,
          discounts: [{ promotion_name: "Cà phê -20%", scope: "ITEM", amount_vnd: 20_000 }],
          added_charge_vnd: 80_000,
          check_charge_vnd: 80_000,
        },
      },
    };
    const html = renderToString(
      <DraftPanel
        session={session}
        isShiftOpen
        isEstimatePending
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onCheckout={noop}
        canCheckout
      />,
    );
    expect(html).toContain("opacity-50");
    expect(html).toContain("80.000");
  });

  it("renders automatic promotion and manual Giảm tay lines separately with Chiết khấu đơn control", () => {
    const session: SalesServiceSessionResponse = {
      ...mockSessionWithItems,
      draft: {
        state: "EDITABLE",
        items: [
          {
            id: "i1",
            name: "Cà phê sữa",
            price_vnd: 50_000,
            quantity: 2,
            available: true,
            manual_discount: { kind: "PERCENT", value: 10, reason: "Khách quen" },
          },
        ],
        manual_discount: { kind: "PERCENT", value: 20, reason: "Bạn chủ quán" },
        estimate: {
          draft_subtotal_vnd: 100_000,
          items: [
            {
              draft_item_id: "i1",
              discount_vnd: 20_000,
              manual_discount_vnd: 8_000,
              net_vnd: 72_000,
            },
          ],
          discounts: [
            { source: "PROMOTION", promotion_name: "Cà phê -20%", scope: "ITEM", amount_vnd: 20_000 },
            { source: "MANUAL", promotion_name: "Giảm giá", scope: "ITEM", amount_vnd: 8_000 },
            { source: "MANUAL", promotion_name: "Chiết khấu đơn", scope: "BILL", amount_vnd: 14_400 },
          ],
          added_charge_vnd: 57_600,
          check_charge_vnd: 57_600,
        },
      },
    };
    const html = renderToString(
      <DraftPanel
        session={session}
        isShiftOpen
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onCheckout={noop}
        onEditItemDiscount={noop}
        onRemoveItemDiscount={noop}
        onEditBillDiscount={noop}
        onRemoveBillDiscount={noop}
        canCheckout
      />,
    );
    expect(html).toContain("Giảm tay");
    expect(html).toContain("10%");
    expect(html).toContain("-8.000");
    expect(html).toContain("-20.000");
    expect(html).toContain("72.000");
    expect(html).toContain("Chiết khấu đơn");
    expect(html).toContain("20%");
    expect(html).toContain("57.600");
    expect(html).toContain("sửa");
    expect(html).toContain("bỏ");
  });

  it("shows + Giảm giá trigger on draft items without manual discount", () => {
    const html = renderToString(
      <DraftPanel
        session={mockSessionWithItems}
        isShiftOpen
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onCheckout={noop}
        onEditItemDiscount={noop}
        onEditBillDiscount={noop}
        canCheckout
      />,
    );
    expect(html).toContain("Giảm tay");
    expect(html).toContain("+ Giảm giá");
    expect(html).toContain("Chiết khấu đơn");
  });

  it("never forwards MouseEvent to onEditBillDiscount or onRemoveBillDiscount", () => {
    const spy = spyOn(paymentMethodStore, "usePaymentMethodStore").mockImplementation(
      (selector: (s: { method: "CASH" | "MANUAL_QR"; setMethod: () => void }) => unknown) =>
        selector({ method: "CASH", setMethod: () => {} }),
    );
    try {
      const findButtons = (node: ReactNode, label: string, out: Array<(e: unknown) => void> = []) => {
        if (Array.isArray(node)) {
          for (const child of node) findButtons(child, label, out);
        } else if (isValidElement<{ children?: ReactNode; onClick?: (e: unknown) => void }>(node)) {
          if (node.type === "button" && node.props.children === label && typeof node.props.onClick === "function") {
            out.push(node.props.onClick);
          }
          if (node.type === BillDiscountControl) {
            const render = node.type as (props: unknown) => ReactNode;
            findButtons(render(node.props), label, out);
            return out;
          }
          findButtons(node.props.children, label, out);
        }
        return out;
      };

      const fakeEvent = { type: "click", preventDefault: () => {} };

      const onEditAdd = mock(() => {});
      const addTree = DraftPanel({
        session: mockSessionWithItems,
        isShiftOpen: true,
        onEditItem: noop,
        onQuantityChange: noop,
        onRemoveItem: noop,
        onCheckout: noop,
        onEditBillDiscount: onEditAdd,
        canCheckout: true,
      });
      const addButtons = findButtons(addTree, "+ Giảm giá");
      expect(addButtons.length).toBe(1);
      addButtons[0]!(fakeEvent);
      expect(onEditAdd.mock.calls).toEqual([[]]);

      const onEdit = mock(() => {});
      const onRemove = mock(() => {});
      const editTree = DraftPanel({
        session: {
          ...mockSessionWithItems,
          draft: {
            ...mockSessionWithItems.draft,
            manual_discount: { kind: "PERCENT", value: 10, reason: "Khách quen" },
          },
        },
        isShiftOpen: true,
        onEditItem: noop,
        onQuantityChange: noop,
        onRemoveItem: noop,
        onCheckout: noop,
        onEditBillDiscount: onEdit,
        onRemoveBillDiscount: onRemove,
        canCheckout: true,
      });
      const editButtons = findButtons(editTree, "sửa");
      const removeButtons = findButtons(editTree, "bỏ");
      expect(editButtons.length).toBe(1);
      expect(removeButtons.length).toBe(1);
      editButtons[0]!(fakeEvent);
      removeButtons[0]!(fakeEvent);
      expect(onEdit.mock.calls).toEqual([[]]);
      expect(onRemove.mock.calls).toEqual([[]]);
    } finally {
      spy.mockRestore();
    }
  });
});

describe("DraftPanel bill discount held by unsent items", () => {
  const sessionWithCheck = (check: object) => ({
    ...mockSessionWithItems,
    id: "s1",
    checks: [{ id: "c1", state: "OPEN", created_at: "2026-12-28T00:00:00Z", ...check }],
    draft: {
      ...mockSessionWithItems.draft,
      state: "EDITABLE",
      check_target: "CURRENT_UNPAID",
      manual_discount: { kind: "PERCENT", value: 20, reason: "Bàn 1" },
    },
  }) as SalesServiceSessionResponse;
  const render = (session: SalesServiceSessionResponse) =>
    renderToString(
      <DraftPanel
        session={session}
        isShiftOpen
        onEditItem={() => {}}
        onQuantityChange={() => {}}
        onRemoveItem={() => {}}
        onCheckout={() => {}}
        onEditBillDiscount={() => {}}
        onRemoveBillDiscount={() => {}}
        onRemoveDraftBillDiscount={() => {}}
        canCheckout
      />,
    );

  it("has its own remove control beside the Check's", () => {
    const html = render(sessionWithCheck({ manual_discount: { kind: "FIXED", value: 10_000, reason: "Bàn 2" } }));
    expect(html).toContain("Chiết khấu đơn (món chưa gửi) 20%");
    expect(html).toContain("10.000");
  });

  it("stays removable when the Check is locked", () => {
    const html = render(sessionWithCheck({ effective_received_vnd: 1_000 }));
    expect(html).toContain("Chiết khấu đơn (món chưa gửi) 20%");
    expect(html).toContain("bỏ");
    expect(html).not.toContain("sửa");
  });
});

describe("DraftItemRow manual discount without edit controls", () => {
  it("still shows the discount while the shift is closed", () => {
    const html = renderToString(
      <DraftItemRow
        item={{ ...mockItem1, manual_discount: { kind: "PERCENT", value: 10, reason: "Khách quen" } }}
        onQuantityChange={() => {}}
        onRemove={() => {}}
        onEdit={() => {}}
      />,
    );
    expect(html).toContain("Giảm tay 10%");
    expect(html).not.toContain("sửa");
  });
});
