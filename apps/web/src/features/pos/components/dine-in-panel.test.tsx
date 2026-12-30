import { describe, expect, it, mock } from "bun:test";
import { isValidElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import { DineInPanel } from "./dine-in-panel";
import { BillDiscountControl, ItemDiscountControl } from "./manual-discount-controls";
import { deriveDineInStatus } from "../lib/dine-in";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import type { SessionPrintHandle } from "@/features/printing/pos-print";

const session = {
  id: "s1",
  service_number: "012",
  service_mode: "DINE_IN",
  state: "ACTIVE",
  tables: [{ id: "t1", name: "Bàn 1" }],
  draft: { state: "EDITABLE", items: [] },
  checks: [
    {
      id: "c1",
      state: "OPEN",
      charge_vnd: 30_000,
      balance_vnd: 30_000,
      allocations: [{ id: "a1", name: "Bạc xỉu", allocated_quantity: 1, amount_vnd: 30_000, submitted: true }],
      payments: [],
    },
  ],
  orders: [{ id: "o1" }],
  preparation_units: [{ id: "u1", state: "QUEUED" }],
} as SalesServiceSessionResponse;

const noop = () => {};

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

describe("DineInPanel", () => {
  it("shows the Tables, the sent items, and the balance owed", () => {
    const html = renderToString(
      <DineInPanel
        session={session}
        status={deriveDineInStatus(session)}
        isShiftOpen
        sendError={null}
        isSending={false}
        isClosing={false}
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onSend={noop}
        onCollect={noop}
        onClose={noop}
        onLeave={noop}
        onChangeTables={noop} onMerge={noop} mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
      />,
    );
    expect(html).toContain("Bàn 1");
    expect(html).toContain("#012");
    expect(html).toContain("Bạc xỉu");
    expect(html).toContain("Đã gửi bếp");
    expect(html).toContain("0/1");
  });

  it("never lists a committed-but-unsubmitted allocation as already sent to the kitchen", () => {
    const withUnsubmittedRound = {
      ...session,
      checks: [
        {
          id: "c1",
          state: "OPEN",
          charge_vnd: 60_000,
          balance_vnd: 60_000,
          allocations: [
            { id: "a1", name: "Bạc xỉu", allocated_quantity: 1, amount_vnd: 30_000, submitted: true },
            { id: "a2", name: "Trà đào", allocated_quantity: 1, amount_vnd: 30_000, submitted: false },
          ],
          payments: [],
        },
      ],
    } as SalesServiceSessionResponse;

    const html = renderToString(
      <DineInPanel
        session={withUnsubmittedRound}
        status={deriveDineInStatus(withUnsubmittedRound)}
        isShiftOpen
        sendError={null}
        isSending={false}
        isClosing={false}
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onSend={noop}
        onCollect={noop}
        onClose={noop}
        onLeave={noop}
        onChangeTables={noop} onMerge={noop} mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
      />,
    );
    expect(html).toContain("Đã gửi bếp");
    expect(html).toContain("Bạc xỉu");
    expect(html).not.toContain("Trà đào");
  });

  describe("Hủy đơn on the drafted round", () => {
    const renderWith = (s: SalesServiceSessionResponse) =>
      renderToString(
        <DineInPanel
          session={s}
          status={deriveDineInStatus(s)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop} onMerge={noop} mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
          onRequestCancel={noop}
        />,
      );
    const drafting = {
      ...session,
      draft: { state: "EDITABLE", items: [{ id: "i1", name: "Cà phê", price_vnd: 20_000, quantity: 1, available: true }] },
    } as SalesServiceSessionResponse;

    it("offers Hủy đơn when the editable draft has items", () => {
      expect(renderWith(drafting)).toContain("Hủy đơn");
    });

    it("disables it while the shift is closed", () => {
      const html = renderToString(
        <DineInPanel session={drafting} status={deriveDineInStatus(drafting)} isShiftOpen={false} sendError={null} isSending={false} isClosing={false} onEditItem={noop} onQuantityChange={noop} onRemoveItem={noop} onSend={noop} onCollect={noop} onClose={noop} onLeave={noop} onChangeTables={noop} onMerge={noop} mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop} onRequestCancel={noop} />,
      );
      expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Hủy đơn/s);
    });

    it("hides it when the draft is empty", () => {
      expect(renderWith(session)).not.toContain("Hủy đơn");
    });
  });
  it("warns on a drafted line whose required group is no longer sold", () => {
    const s = {
      ...session,
      draft: {
        state: "EDITABLE",
        items: [
          {
            id: "i1",
            name: "Cà phê",
            price_vnd: 20_000,
            quantity: 1,
            available: false,
            unavailable_reason: "MODIFIER_GROUP_RETIRED",
          },
        ],
      },
    } as SalesServiceSessionResponse;
    const html = renderToString(
      <DineInPanel
        session={s}
        status={deriveDineInStatus(s)}
        isShiftOpen
        sendError={null}
        isSending={false}
        isClosing={false}
        onEditItem={noop}
        onQuantityChange={noop}
        onRemoveItem={noop}
        onSend={noop}
        onCollect={noop}
        onClose={noop}
        onLeave={noop}
        onChangeTables={noop}
        onMerge={noop}
        mode="DINE_IN"
        onModeChange={noop}
        modeLocked={false}
        onNewOrder={noop}
      />,
    );
    expect(html).toContain("Lượt đang gọi");
    expect(html).toContain("Nhóm tùy chọn ngừng bán");
    expect(html).toContain("Xóa món khỏi đơn");
  });

  describe("Bỏ đợt chưa gửi bếp", () => {
    const stuck = {
      ...session,
      checks: [
        {
          id: "c1",
          state: "OPEN",
          charge_vnd: 30_000,
          balance_vnd: 30_000,
          allocations: [{ id: "a1", name: "Bạc xỉu", allocated_quantity: 1, amount_vnd: 30_000, submitted: false }],
          payments: [],
        },
      ],
    } as SalesServiceSessionResponse;
    const renderStuck = (extra: Partial<Parameters<typeof DineInPanel>[0]>) =>
      renderToString(
        <DineInPanel
          session={stuck}
          status={deriveDineInStatus(stuck)}
          isShiftOpen
          sendError="Máy chủ không phản hồi"
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop} onMerge={noop} mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
          {...extra}
        />,
      );

    it("sits next to the send-error alert when the round can be withdrawn", () => {
      const html = renderStuck({ canWithdraw: true, onWithdrawRound: noop });
      expect(html).toContain("Chưa gửi được bếp");
      expect(html).toContain("Bỏ đợt chưa gửi bếp");
      expect(html.indexOf("Chưa gửi được bếp")).toBeLessThan(html.indexOf("Bỏ đợt chưa gửi bếp"));
    });

    it("is hidden when it cannot be withdrawn", () => {
      expect(renderStuck({ canWithdraw: false })).not.toContain("Bỏ đợt chưa gửi bếp");
      expect(renderStuck({})).not.toContain("Bỏ đợt chưa gửi bếp");
    });

    it("is disabled while the shift is closed", () => {
      const html = renderStuck({ canWithdraw: true, onWithdrawRound: noop, isShiftOpen: false });
      expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Bỏ đợt chưa gửi bếp/s);
    });
  });

  describe("operational reprint and unit cancel controls", () => {
    it("renders reprint buttons and per-station picker when features are enabled, and hides them when disabled", () => {
      const multiStationSession = {
        ...session,
        orders: [{ id: "o1", items: [{ id: "oi1", committed_item_id: "ci1" }, { id: "oi2", committed_item_id: "ci2" }] }],
        preparation_units: [
          {
            id: "u1",
            unit_number: 1,
            order_item_id: "oi1",
            item_name: "Bạc xỉu",
            size_name: "L",
            modifiers: [{ option_name: "Ít đường" }],
            preparation_note: "Ít đá",
            station_name: "Quầy Cà phê",
            skip_kitchen_ticket: false,
            print_label: true,
            state: "QUEUED",
          },
          {
            id: "u2",
            unit_number: 2,
            order_item_id: "oi2",
            item_name: "Bánh mì",
            station_name: "Bếp nóng",
            skip_kitchen_ticket: false,
            print_label: false,
            state: "QUEUED",
          },
        ],
      } as SalesServiceSessionResponse;

      const offHtml = renderToString(
        <DineInPanel
          session={multiStationSession}
          status={deriveDineInStatus(multiStationSession)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop}
          onMerge={noop}
          mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
          print={makePrintHandle({ canPrintKitchen: false, canPrintLabels: false })}
        />,
      );
      expect(offHtml).not.toContain("In lại phiếu bếp");
      expect(offHtml).not.toContain("In lại tem");

      const onHtml = renderToString(
        <DineInPanel
          session={multiStationSession}
          status={deriveDineInStatus(multiStationSession)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop}
          onMerge={noop}
          mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
          print={makePrintHandle({
            splitByStation: true,
            stationOrder: ["Quầy Cà phê", "Bếp nóng"],
          })}
          onRequestCancelUnit={noop}
        />,
      );
      expect(onHtml).toContain("In lại phiếu bếp");
      expect(onHtml).toContain("Chọn quầy — In lại phiếu bếp");
      expect(onHtml).toContain("In lại tem");
      expect(onHtml).toContain("Hủy món");
      expect(onHtml).toContain("#1");
      expect(onHtml).toContain("#2");
      expect(onHtml).toContain("Ít đường");
      expect(onHtml).toContain("Ít đá");
    });

    it("renders shared print actions for pre-check and receipt eligibility", () => {
      const unpaidHtml = renderToString(
        <DineInPanel
          session={session}
          status={deriveDineInStatus(session)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop}
          onMerge={noop}
          mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
          print={makePrintHandle()}
        />,
      );
      expect(unpaidHtml).toContain("In tạm tính");
      expect(unpaidHtml).not.toContain("In phiếu thanh toán");

      const settledSession = {
        ...session,
        checks: [{ ...session.checks![0]!, state: "SETTLED", balance_vnd: 0 }],
      } as SalesServiceSessionResponse;
      const settledHtml = renderToString(
        <DineInPanel
          session={settledSession}
          status={deriveDineInStatus(settledSession)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop}
          onMerge={noop}
          mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
          print={makePrintHandle()}
          receiptPrinted
        />,
      );
      expect(settledHtml).toContain("In lại phiếu thanh toán");
    });
  });

  describe("amount before anything is sent", () => {
    const unsent = {
      ...session,
      checks: [],
      orders: [],
      preparation_units: [],
      draft: {
        state: "EDITABLE",
        items: [{ id: "i1", name: "Bánh", price_vnd: 66_000, quantity: 1, available: true }],
        estimate: { draft_subtotal_vnd: 66_000, added_charge_vnd: 60_000, check_charge_vnd: 60_000 },
      },
    } as SalesServiceSessionResponse;

    const render = (s: SalesServiceSessionResponse) =>
      renderToString(
        <DineInPanel
          session={s} status={deriveDineInStatus(s)} isShiftOpen sendError={null}
          isSending={false} isClosing={false} onEditItem={noop} onQuantityChange={noop}
          onRemoveItem={noop} onSend={noop} onCollect={noop} onClose={noop} onLeave={noop}
          onChangeTables={noop} onMerge={noop} mode="DINE_IN" onModeChange={noop}
          modeLocked={false} onNewOrder={noop}
        />,
      );

    it("shows the draft's expected charge instead of a zero balance", () => {
      const html = render(unsent);
      expect(html).toContain("Dự kiến phải trả");
      expect(html).toContain("60.000");
      expect(html).not.toContain("Còn phải thu");
    });

    it("keeps the balance owed once a round is on a check", () => {
      const html = render({ ...unsent, checks: session.checks, orders: session.orders });
      expect(html).toContain("Còn phải thu");
      expect(html).not.toContain("Dự kiến phải trả");
    });
  });

  describe("promotions and draft estimate", () => {
    it("shows draft server estimate with Bill sau khi thêm món when adding to an existing check", () => {
      const s = {
        ...session,
        draft: {
          state: "EDITABLE",
          check_target: "CURRENT_UNPAID",
          items: [{ id: "i1", name: "Bánh", price_vnd: 100_000, quantity: 1, available: true }],
          estimate: {
            draft_subtotal_vnd: 100_000,
            discounts: [{ promotion_name: "Bill lớn -10%", scope: "BILL", amount_vnd: 10_000 }],
            added_charge_vnd: 90_000,
            check_charge_vnd: 120_000,
          },
        },
      } as SalesServiceSessionResponse;

      const html = renderToString(
        <DineInPanel
          session={s}
          status={deriveDineInStatus(s)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop}
          onMerge={noop}
          mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
        />,
      );
      expect(html).toContain("Bill lớn -10%");
      expect(html).toContain("-10.000");
      expect(html).toContain("Dự kiến phải trả");
      expect(html).toContain("90.000");
      expect(html).toContain("Bill sau khi thêm món");
      expect(html).toContain("120.000");
    });

    it("shows item and bill discounts on sent checks", () => {
      const s = {
        ...session,
        checks: [
          {
            id: "c1",
            state: "OPEN",
            base_charge_vnd: 200_000,
            discount_vnd: 38_000,
            charge_vnd: 162_000,
            balance_vnd: 162_000,
            allocations: [
              { id: "a-coffee", name: "Cà phê sữa", allocated_quantity: 2, amount_vnd: 100_000, submitted: true },
              { id: "a-cake", name: "Bánh", allocated_quantity: 1, amount_vnd: 100_000, submitted: true },
            ],
            discounts: [
              {
                id: "d-item",
                scope: "ITEM",
                promotion_name: "Cà phê -20%",
                amount_vnd: 20_000,
                allocations: [{ charge_allocation_id: "a-coffee", amount_vnd: 20_000 }],
              },
              {
                id: "d-bill",
                scope: "BILL",
                promotion_name: "Bill lớn -10%",
                amount_vnd: 18_000,
                allocations: [
                  { charge_allocation_id: "a-coffee", amount_vnd: 8_000 },
                  { charge_allocation_id: "a-cake", amount_vnd: 10_000 },
                ],
              },
            ],
            payments: [],
          },
        ],
      } as SalesServiceSessionResponse;

      const html = renderToString(
        <DineInPanel
          session={s}
          status={deriveDineInStatus(s)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop}
          onMerge={noop}
          mode="DINE_IN" onModeChange={noop} modeLocked={false} onNewOrder={noop}
        />,
      );
      expect(html).toContain("Cà phê -20%");
      expect(html).toContain("-20.000");
      expect(html).toContain("Tạm tính");
      expect(html).toContain("200.000");
      expect(html).toContain("Bill lớn -10%");
      expect(html).toContain("-18.000");
      expect(html).toContain("Phải trả");
      expect(html).toContain("162.000");
    });

    it("hides manual discount controls on a locked check while keeping draft line discount available", () => {
      const s = {
        ...session,
        draft: {
          state: "EDITABLE",
          check_target: "CURRENT_UNPAID",
          items: [{ id: "i1", name: "Trà đào", price_vnd: 35_000, quantity: 1, available: true }],
        },
        checks: [
          {
            id: "c1",
            state: "OPEN",
            charge_vnd: 30_000,
            balance_vnd: 20_000,
            effective_received_vnd: 10_000,
            payments: [{ id: "p1", method: "CASH", applied_amount_vnd: 10_000 }],
            allocations: [
              { id: "a1", committed_item_id: "ci1", name: "Bạc xỉu", allocated_quantity: 1, amount_vnd: 30_000, submitted: true },
            ],
          },
        ],
      } as SalesServiceSessionResponse;

      const html = renderToString(
        <DineInPanel
          session={s}
          status={deriveDineInStatus(s)}
          isShiftOpen
          sendError={null}
          isSending={false}
          isClosing={false}
          onEditItem={noop}
          onQuantityChange={noop}
          onRemoveItem={noop}
          onEditItemDiscount={noop}
          onEditCommittedItemDiscount={noop}
          onEditBillDiscount={noop}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onChangeTables={noop}
          onMerge={noop}
          mode="DINE_IN"
          onModeChange={noop}
          modeLocked={false}
          onNewOrder={noop}
        />,
      );
      // Draft line still shows + Giảm giá
      const draftSection = html.slice(html.indexOf("Lượt đang gọi"), html.indexOf("Đã gửi bếp"));
      const sentSection = html.slice(html.indexOf("Đã gửi bếp"));
      expect(draftSection).toContain("+ Giảm giá");
      // Locked check hides committed line and bill discount controls
      expect(sentSection).not.toContain("+ Giảm giá");
      expect(sentSection).not.toContain("Chiết khấu đơn");
    });

    it("never forwards MouseEvent to onEditBillDiscount or onRemoveBillDiscount", () => {
      const findButtons = (node: ReactNode, label: string, out: Array<(e: unknown) => void> = []) => {
        if (Array.isArray(node)) {
          for (const child of node) findButtons(child, label, out);
        } else if (isValidElement<{ children?: ReactNode; onClick?: (e: unknown) => void }>(node)) {
          if (node.type === "button" && node.props.children === label && typeof node.props.onClick === "function") {
            out.push(node.props.onClick);
          }
          if (node.type === BillDiscountControl || node.type === ItemDiscountControl) {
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
      const addTree = DineInPanel({
        session,
        status: deriveDineInStatus(session),
        isShiftOpen: true,
        sendError: null,
        isSending: false,
        isClosing: false,
        onEditItem: noop,
        onQuantityChange: noop,
        onRemoveItem: noop,
        onEditBillDiscount: onEditAdd,
        onSend: noop,
        onCollect: noop,
        onClose: noop,
        onLeave: noop,
        onChangeTables: noop,
        onMerge: noop,
        mode: "DINE_IN",
        onModeChange: noop,
        modeLocked: false,
        onNewOrder: noop,
      });
      const addButtons = findButtons(addTree, "+ Giảm giá");
      expect(addButtons.length).toBe(1);
      addButtons[0]!(fakeEvent);
      expect(onEditAdd.mock.calls).toEqual([[]]);

      const withBillDiscount = {
        ...session,
        checks: [
          {
            ...session.checks![0]!,
            manual_discount: { kind: "PERCENT", value: 15, reason: "VIP" },
          },
        ],
      } as SalesServiceSessionResponse;
      const onEdit = mock(() => {});
      const onRemove = mock(() => {});
      const editTree = DineInPanel({
        session: withBillDiscount,
        status: deriveDineInStatus(withBillDiscount),
        isShiftOpen: true,
        sendError: null,
        isSending: false,
        isClosing: false,
        onEditItem: noop,
        onQuantityChange: noop,
        onRemoveItem: noop,
        onEditBillDiscount: onEdit,
        onRemoveBillDiscount: onRemove,
        onSend: noop,
        onCollect: noop,
        onClose: noop,
        onLeave: noop,
        onChangeTables: noop,
        onMerge: noop,
        mode: "DINE_IN",
        onModeChange: noop,
        modeLocked: false,
        onNewOrder: noop,
      });
      const editButtons = findButtons(editTree, "sửa");
      const removeButtons = findButtons(editTree, "bỏ");
      expect(editButtons.length).toBe(1);
      expect(removeButtons.length).toBe(1);
      editButtons[0]!(fakeEvent);
      removeButtons[0]!(fakeEvent);
      expect(onEdit.mock.calls).toEqual([[]]);
      expect(onRemove.mock.calls).toEqual([[]]);
    });
  });
});
