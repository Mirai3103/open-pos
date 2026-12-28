import { describe, expect, it } from "bun:test";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import {
  buildPendingOrderCards,
  countByStatusFilter,
  filterPendingOrderCards,
  projectSessionLineItems,
} from "./line-items";

function makeSession(
  overrides: Partial<SalesServiceSessionResponse> = {},
): SalesServiceSessionResponse {
  return {
    id: "sess-1",
    service_number: "001",
    service_mode: "TAKEAWAY",
    state: "ACTIVE",
    created_at: "2026-12-28T03:00:00Z",
    checks: [
      {
        id: "chk-1",
        state: "SETTLED",
        charge_vnd: 90_000,
        balance_vnd: 0,
        created_at: "2026-12-28T03:00:00Z",
        allocations: [
          {
            id: "alloc-1",
            committed_item_id: "ci-1",
            name: "Cà phê sữa",
            allocated_quantity: 3,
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
        items: [{ id: "oi-1", committed_item_id: "ci-1" }],
      },
    ],
    preparation_units: [],
    ...overrides,
  };
}

describe("projectSessionLineItems", () => {
  it("groups 3 units with the same order_item_id into 1 submitted line item with active ids and state counts", () => {
    const session = makeSession({
      preparation_units: [
        {
          id: "u-1",
          order_item_id: "oi-1",
          unit_number: 1,
          state: "QUEUED",
          item_name: "Cà phê sữa",
          size_name: "Lớn",
          modifiers: [{ group_name: "Đá", option_name: "Ít đá" }],
          preparation_note: "Ít ngọt",
          priority: "NORMAL",
          queued_at: "2026-12-28T03:01:00Z",
        },
        {
          id: "u-2",
          order_item_id: "oi-1",
          unit_number: 2,
          state: "IN_PREPARATION",
          item_name: "Cà phê sữa",
          size_name: "Lớn",
          modifiers: [{ group_name: "Đá", option_name: "Ít đá" }],
          preparation_note: "Ít ngọt",
          priority: "NORMAL",
          queued_at: "2026-12-28T03:01:00Z",
        },
        {
          id: "u-3",
          order_item_id: "oi-1",
          unit_number: 3,
          state: "FULFILLED",
          item_name: "Cà phê sữa",
          size_name: "Lớn",
          modifiers: [{ group_name: "Đá", option_name: "Ít đá" }],
          preparation_note: "Ít ngọt",
          priority: "NORMAL",
          queued_at: "2026-12-28T03:01:00Z",
        },
      ],
    });

    const items = projectSessionLineItems(session);
    expect(items).toHaveLength(1);
    const line = items[0];
    expect(line.kind).toBe("submitted");
    expect(line.itemName).toBe("Cà phê sữa");
    expect(line.quantity).toBe(3);
    expect(line.sizeName).toBe("Lớn");
    expect(line.modifiers).toEqual(["Ít đá"]);
    expect(line.preparationNote).toBe("Ít ngọt");
    expect(line.isRemake).toBe(false);
    expect(line.activeUnitIds).toEqual(["u-1", "u-2"]);
    expect(line.queuedCount).toBe(1);
    expect(line.inPrepCount).toBe(1);
    expect(line.readyCount).toBe(0);
    expect(line.fulfilledCount).toBe(1);
    expect(line.cancelledCount).toBe(0);
    expect(line.wastedCount).toBe(0);
    expect(line.allFulfilled).toBe(false);
    expect(line.allCancelled).toBe(false);
    expect(line.allWasted).toBe(false);
  });

  it("separates REMAKE units into a distinct line item flagged isRemake: true", () => {
    const session = makeSession({
      preparation_units: [
        {
          id: "u-1",
          order_item_id: "oi-1",
          unit_number: 1,
          state: "WASTED",
          item_name: "Trà đào",
          priority: "NORMAL",
          queued_at: "2026-12-28T03:01:00Z",
        },
        {
          id: "u-2",
          order_item_id: "oi-1",
          unit_number: 2,
          state: "QUEUED",
          item_name: "Trà đào",
          priority: "REMAKE",
          remake_of_preparation_unit_id: "u-1",
          queued_at: "2026-12-28T03:02:00Z",
        },
      ],
    });

    const items = projectSessionLineItems(session);
    expect(items).toHaveLength(2);

    const original = items.find((i) => !i.isRemake)!;
    const remake = items.find((i) => i.isRemake)!;

    expect(original.allWasted).toBe(true);
    expect(original.activeUnitIds).toEqual([]);
    expect(original.wastedCount).toBe(1);

    expect(remake.isRemake).toBe(true);
    expect(remake.quantity).toBe(1);
    expect(remake.activeUnitIds).toEqual(["u-2"]);
    expect(remake.queuedCount).toBe(1);
  });

  it("excludes CANCELLED/WASTED from activeUnitIds and handles full and partial cancellation cleanly", () => {
    const session = makeSession({
      orders: [
        {
          id: "ord-1",
          submitted_at: "2026-12-28T03:01:00Z",
          items: [
            { id: "oi-partial", committed_item_id: "ci-1" },
            { id: "oi-cancelled", committed_item_id: "ci-2" },
            { id: "oi-wasted", committed_item_id: "ci-3" },
          ],
        },
      ],
      preparation_units: [
        {
          id: "u-p1",
          order_item_id: "oi-partial",
          state: "CANCELLED",
          item_name: "Bạc xỉu",
          priority: "NORMAL",
        },
        {
          id: "u-p2",
          order_item_id: "oi-partial",
          state: "READY",
          item_name: "Bạc xỉu",
          priority: "NORMAL",
        },
        {
          id: "u-c1",
          order_item_id: "oi-cancelled",
          state: "CANCELLED",
          item_name: "Matcha đá xay",
          priority: "NORMAL",
        },
        {
          id: "u-w1",
          order_item_id: "oi-wasted",
          state: "WASTED",
          item_name: "Cacao nóng",
          priority: "NORMAL",
        },
      ],
    });

    const items = projectSessionLineItems(session);
    expect(items).toHaveLength(3);

    const partial = items[0];
    expect(partial.itemName).toBe("Bạc xỉu");
    expect(partial.quantity).toBe(1);
    expect(partial.activeUnitIds).toEqual(["u-p2"]);
    expect(partial.readyCount).toBe(1);
    expect(partial.cancelledCount).toBe(1);
    expect(partial.allCancelled).toBe(false);
    expect(partial.hasPartialRemoval).toBe(true);

    const cancelled = items[1];
    expect(cancelled.itemName).toBe("Matcha đá xay");
    expect(cancelled.quantity).toBe(1);
    expect(cancelled.activeUnitIds).toEqual([]);
    expect(cancelled.allCancelled).toBe(true);
    expect(cancelled.allWasted).toBe(false);

    const wasted = items[2];
    expect(wasted.itemName).toBe("Cacao nóng");
    expect(wasted.quantity).toBe(1);
    expect(wasted.activeUnitIds).toEqual([]);
    expect(wasted.allWasted).toBe(true);
    expect(wasted.allCancelled).toBe(false);
  });

  it("includes unsubmitted committed allocations and editable draft items", () => {
    const session = makeSession({
      checks: [
        {
          id: "chk-1",
          state: "SETTLED",
          charge_vnd: 50_000,
          balance_vnd: 0,
          allocations: [
            {
              id: "alloc-unsub",
              name: "Trà vải",
              allocated_quantity: 2,
              size_name: "Vừa",
              modifiers: [{ option_name: "Thêm thạch" }],
              preparation_note: "Không đá",
              submitted: false,
              withdrawn: false,
            },
            {
              id: "alloc-withdrawn",
              name: "Đã bỏ qua",
              allocated_quantity: 1,
              submitted: false,
              withdrawn: true,
            },
          ],
        },
      ],
      draft: {
        id: "draft-1",
        state: "EDITABLE",
        items: [
          {
            id: "di-1",
            name: "Bánh sừng bò",
            quantity: 1,
            size_name: "Thường",
            selected_modifier_options: [{ name: "Hâm nóng" }],
            preparation_note: "Cắt đôi",
          },
        ],
      },
      orders: [],
      preparation_units: [],
    });

    const items = projectSessionLineItems(session);
    expect(items).toHaveLength(2);

    expect(items[0].kind).toBe("unsubmitted");
    expect(items[0].itemName).toBe("Trà vải");
    expect(items[0].quantity).toBe(2);
    expect(items[0].sizeName).toBe("Vừa");
    expect(items[0].modifiers).toEqual(["Thêm thạch"]);
    expect(items[0].preparationNote).toBe("Không đá");
    expect(items[0].activeUnitIds).toEqual([]);

    expect(items[1].kind).toBe("draft");
    expect(items[1].itemName).toBe("Bánh sừng bò");
    expect(items[1].quantity).toBe(1);
    expect(items[1].modifiers).toEqual(["Hâm nóng"]);
    expect(items[1].preparationNote).toBe("Cắt đôi");
    expect(items[1].activeUnitIds).toEqual([]);
  });

  it("assigns roundNumber when session has multiple submitted rounds", () => {
    const session = makeSession({
      orders: [
        { id: "ord-1", submitted_at: "2026-12-28T03:01:00Z", items: [{ id: "oi-1" }] },
        { id: "ord-2", submitted_at: "2026-12-28T03:10:00Z", items: [{ id: "oi-2" }] },
      ],
      preparation_units: [
        { id: "u-2", order_item_id: "oi-2", state: "QUEUED", item_name: "Trà chanh" },
        { id: "u-1", order_item_id: "oi-1", state: "FULFILLED", item_name: "Cà phê đen" },
      ],
    });

    const items = projectSessionLineItems(session);
    expect(items).toHaveLength(2);
    expect(items[0].itemName).toBe("Cà phê đen");
    expect(items[0].roundNumber).toBe(1);
    expect(items[1].itemName).toBe("Trà chanh");
    expect(items[1].roundNumber).toBe(2);
  });
});

describe("buildPendingOrderCards, badges, counts, and orthogonal filters", () => {
  it("gives unpaid dine-in with queued units both IN_PREPARATION and AWAITING_PAYMENT badges and matches both filters; after fulfill shows AWAITING_PAYMENT only", () => {
    const unpaidQueued = makeSession({
      id: "dine-queued",
      service_number: "010",
      service_mode: "DINE_IN",
      tables: [{ id: "t-1", name: "Bàn 5" }],
      checks: [
        {
          id: "chk-d1",
          state: "OPEN",
          charge_vnd: 45_000,
          balance_vnd: 45_000,
          created_at: "2026-12-28T03:00:00Z",
          allocations: [{ id: "a-1", name: "Trà sen", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "ord-d1", submitted_at: "2026-12-28T03:00:00Z", items: [{ id: "oi-d1" }] }],
      preparation_units: [
        { id: "u-d1", order_item_id: "oi-d1", state: "QUEUED", item_name: "Trà sen" },
      ],
    });

    const unpaidFulfilled = makeSession({
      id: "dine-fulfilled",
      service_number: "011",
      service_mode: "DINE_IN",
      tables: [{ id: "t-2", name: "Bàn 6" }],
      checks: [
        {
          id: "chk-d2",
          state: "OPEN",
          charge_vnd: 35_000,
          balance_vnd: 35_000,
          created_at: "2026-12-28T03:01:00Z",
          allocations: [{ id: "a-2", name: "Americano", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "ord-d2", submitted_at: "2026-12-28T03:01:00Z", items: [{ id: "oi-d2" }] }],
      preparation_units: [
        { id: "u-d2", order_item_id: "oi-d2", state: "FULFILLED", item_name: "Americano" },
      ],
    });

    const readyTakeaway = makeSession({
      id: "take-ready",
      service_number: "012",
      service_mode: "TAKEAWAY",
      checks: [
        {
          id: "chk-t1",
          state: "SETTLED",
          charge_vnd: 30_000,
          balance_vnd: 0,
          allocations: [{ id: "a-3", name: "Cà phê đen", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "ord-t1", submitted_at: "2026-12-28T03:02:00Z", items: [{ id: "oi-t1" }] }],
      preparation_units: [
        { id: "u-t1", order_item_id: "oi-t1", state: "FULFILLED", item_name: "Cà phê đen" },
      ],
    });

    const cards = buildPendingOrderCards([unpaidQueued, unpaidFulfilled, readyTakeaway]);
    const queuedCard = cards.find((c) => c.sessionId === "dine-queued")!;
    const fulfilledCard = cards.find((c) => c.sessionId === "dine-fulfilled")!;
    const readyCard = cards.find((c) => c.sessionId === "take-ready")!;

    expect(queuedCard.badges).toEqual(["IN_PREPARATION", "AWAITING_PAYMENT"]);
    expect(queuedCard.allActiveUnitIds).toEqual(["u-d1"]);
    expect(queuedCard.hasActiveUnits).toBe(true);
    expect(queuedCard.hasOpenCheck).toBe(true);

    expect(fulfilledCard.badges).toEqual(["AWAITING_PAYMENT"]);
    expect(fulfilledCard.badges).not.toContain("READY_TO_CLOSE");
    expect(fulfilledCard.allActiveUnitIds).toEqual([]);
    expect(fulfilledCard.hasActiveUnits).toBe(false);
    expect(fulfilledCard.hasOpenCheck).toBe(true);

    expect(readyCard.badges).toEqual(["READY_TO_CLOSE"]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "in_preparation", query: "" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["dine-queued"]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "awaiting_payment", query: "" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["dine-queued", "dine-fulfilled"]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "ready_to_close", query: "" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["take-ready"]);

    expect(countByStatusFilter(cards)).toEqual({
      all: 3,
      in_preparation: 1,
      ready_to_close: 1,
      awaiting_payment: 2,
      other: 0,
    });
  });

  it("filters case-insensitively by serviceNumber, tableLabel, itemName, and mode", () => {
    const cards = buildPendingOrderCards([
      makeSession({
        id: "s-dine",
        service_number: "A042",
        service_mode: "DINE_IN",
        tables: [{ id: "t-1", name: "Ban Công 2" }],
        preparation_units: [
          { id: "u-1", order_item_id: "oi-1", state: "QUEUED", item_name: "Oolong Nhài" },
        ],
      }),
      makeSession({
        id: "s-take",
        service_number: "B099",
        service_mode: "TAKEAWAY",
        preparation_units: [
          { id: "u-2", order_item_id: "oi-2", state: "QUEUED", item_name: "Espresso" },
        ],
      }),
    ]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "all", query: "a042" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["s-dine"]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "all", query: "ban công" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["s-dine"]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "all", query: "ESPRESSO" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["s-take"]);

    expect(
      filterPendingOrderCards(cards, { mode: "DINE_IN", status: "all", query: "" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["s-dine"]);

    expect(
      filterPendingOrderCards(cards, { mode: "TAKEAWAY", status: "all", query: "" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["s-take"]);
  });

  it("classifies unsubmitted and editable draft sessions under 'other'", () => {
    const unsubmittedSession = makeSession({
      id: "s-unsub",
      checks: [
        {
          id: "c-1",
          state: "SETTLED",
          allocations: [{ id: "a-1", name: "Trà", submitted: false, withdrawn: false }],
        },
      ],
      orders: [],
      preparation_units: [],
    });

    const draftingSession = makeSession({
      id: "s-draft",
      checks: [],
      orders: [],
      preparation_units: [],
      draft: {
        id: "d-1",
        state: "EDITABLE",
        items: [{ id: "di-1", name: "Latte", quantity: 1 }],
      },
    });

    const emptyNewSession = makeSession({
      id: "s-empty-draft",
      service_mode: "DINE_IN",
      tables: [{ id: "t-9", name: "Bàn 9" }],
      checks: [],
      orders: [],
      preparation_units: [],
      draft: {
        id: "d-empty",
        state: "EDITABLE",
        items: [],
      },
    });

    const readyWithRound2Draft = makeSession({
      id: "s-ready-r2-draft",
      service_mode: "DINE_IN",
      tables: [{ id: "t-10", name: "Bàn 10" }],
      checks: [
        {
          id: "c-r1",
          state: "SETTLED",
          charge_vnd: 30_000,
          balance_vnd: 0,
          allocations: [{ id: "a-r1", name: "Cà phê đen", submitted: true, withdrawn: false }],
        },
      ],
      orders: [{ id: "o-r1", submitted_at: "2026-12-28T03:00:00Z", items: [{ id: "oi-r1" }] }],
      preparation_units: [
        { id: "u-r1", order_item_id: "oi-r1", state: "FULFILLED", item_name: "Cà phê đen" },
      ],
      draft: {
        id: "d-r2",
        state: "EDITABLE",
        items: [{ id: "di-r2", name: "Trà đào", quantity: 1 }],
      },
    });

    const cards = buildPendingOrderCards([
      unsubmittedSession,
      draftingSession,
      emptyNewSession,
      readyWithRound2Draft,
    ]);

    expect(cards.find((c) => c.sessionId === "s-unsub")?.badges).toEqual(["AWAITING_SUBMIT"]);
    expect(cards.find((c) => c.sessionId === "s-draft")?.badges).toEqual(["DRAFTING"]);
    expect(cards.find((c) => c.sessionId === "s-empty-draft")?.badges).toEqual(["DRAFTING"]);
    expect(cards.find((c) => c.sessionId === "s-ready-r2-draft")?.badges).toEqual([
      "READY_TO_CLOSE",
    ]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "other", query: "" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["s-unsub", "s-draft", "s-empty-draft"]);

    expect(
      filterPendingOrderCards(cards, { mode: "all", status: "ready_to_close", query: "" }).map(
        (c) => c.sessionId,
      ),
    ).toEqual(["s-ready-r2-draft"]);

    expect(countByStatusFilter(cards)).toEqual({
      all: 4,
      in_preparation: 0,
      ready_to_close: 1,
      awaiting_payment: 0,
      other: 3,
    });
  });
});
