import { describe, expect, it } from "bun:test";
import type {
  GuestorderGuestOrderRequestItemResponse,
  GuestorderStaffInboxResponse,
} from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";
import {
  buildConfirmPayload,
  canRejectWithReason,
  countInboxItems,
  CREATE_NEW_SESSION_VALUE,
  filterInboxByTable,
  formatRelativeTimeVi,
  formatWaitingDurationVi,
  guestOrderErrorMessage,
  inboxBadgeForTable,
  MAX_GUEST_ITEM_QUANTITY,
} from "./inbox-helpers";

const sampleInbox: GuestorderStaffInboxResponse = {
  pending_orders: [
    { id: "o1", table_id: "t1", table_name: "Bàn 1" },
    { id: "o2", table_id: "t1", table_name: "Bàn 1" },
    { id: "o3", table_id: "t2", table_name: "Bàn 2" },
  ],
  bill_requests: [
    { id: "b1", table_id: "t1", table_name: "Bàn 1", unpaid_balance_vnd: 85000 },
    { id: "b2", table_id: "t3", table_name: "Bàn 3", unpaid_balance_vnd: 45000 },
  ],
};

const sampleItems: GuestorderGuestOrderRequestItemResponse[] = [
  {
    id: "item-1",
    item_name: "Cà phê sữa đá",
    quantity: 2,
    unit_price_vnd: 35000,
    line_total_vnd: 70000,
  },
  {
    id: "item-2",
    item_name: "Trà đào cam sả",
    quantity: 1,
    unit_price_vnd: 45000,
    line_total_vnd: 45000,
  },
];

describe("countInboxItems", () => {
  it("returns 0 when inbox is undefined or empty", () => {
    expect(countInboxItems(undefined)).toBe(0);
    expect(countInboxItems(null)).toBe(0);
    expect(countInboxItems({})).toBe(0);
    expect(countInboxItems({ pending_orders: [], bill_requests: [] })).toBe(0);
  });

  it("sums pending orders and open bill calls", () => {
    expect(countInboxItems(sampleInbox)).toBe(5);
  });
});

describe("inboxBadgeForTable", () => {
  it("returns zeroed badge when table has no inbox items", () => {
    expect(inboxBadgeForTable(sampleInbox, "t99")).toEqual({
      pendingOrders: 0,
      billCallOpen: false,
    });
    expect(inboxBadgeForTable(undefined, "t1")).toEqual({
      pendingOrders: 0,
      billCallOpen: false,
    });
  });

  it("counts pending orders and detects open bill call per table", () => {
    expect(inboxBadgeForTable(sampleInbox, "t1")).toEqual({
      pendingOrders: 2,
      billCallOpen: true,
    });
    expect(inboxBadgeForTable(sampleInbox, "t2")).toEqual({
      pendingOrders: 1,
      billCallOpen: false,
    });
    expect(inboxBadgeForTable(sampleInbox, "t3")).toEqual({
      pendingOrders: 0,
      billCallOpen: true,
    });
  });
});

describe("buildConfirmPayload", () => {
  it("keeps original quantities when no edits are supplied and omits session fields when unchosen", () => {
    const res = buildConfirmPayload("req-1", sampleItems, {});
    expect(res.canConfirm).toBe(true);
    expect(res.remainingItemCount).toBe(2);
    expect(res.estimatedTotalVnd).toBe(115000);
    expect(res.payload).toEqual({
      request_id: "req-1",
      items: [
        { item_id: "item-1", quantity: 2 },
        { item_id: "item-2", quantity: 1 },
      ],
    });
  });

  it("omits zero-quantity items and recalculates estimated total", () => {
    const res = buildConfirmPayload("req-2", sampleItems, {
      "item-1": 0,
      "item-2": 3,
    });
    expect(res.canConfirm).toBe(true);
    expect(res.remainingItemCount).toBe(1);
    expect(res.estimatedTotalVnd).toBe(135000);
    expect(res.payload).toEqual({
      request_id: "req-2",
      items: [{ item_id: "item-2", quantity: 3 }],
    });
  });

  it("disables confirm when 0 items remain", () => {
    const res = buildConfirmPayload("req-3", sampleItems, {
      "item-1": 0,
      "item-2": 0,
    });
    expect(res.canConfirm).toBe(false);
    expect(res.remainingItemCount).toBe(0);
    expect(res.estimatedTotalVnd).toBe(0);
    expect(res.payload).toBeNull();
  });

  it("passes target_service_session_id only when chosen", () => {
    const res = buildConfirmPayload("req-4", sampleItems, {}, "session-abc");
    expect(res.canConfirm).toBe(true);
    expect(res.payload?.target_service_session_id).toBe("session-abc");
    expect(res.payload?.create_new_session).toBeUndefined();
  });

  it("passes create_new_session and omits target_service_session_id when creating a new session", () => {
    const viaSentinel = buildConfirmPayload("req-5", sampleItems, {}, CREATE_NEW_SESSION_VALUE);
    expect(viaSentinel.canConfirm).toBe(true);
    expect(viaSentinel.payload?.create_new_session).toBe(true);
    expect(viaSentinel.payload?.target_service_session_id).toBeUndefined();

    const viaFlag = buildConfirmPayload("req-6", sampleItems, {}, "session-ignored", true);
    expect(viaFlag.canConfirm).toBe(true);
    expect(viaFlag.payload?.create_new_session).toBe(true);
    expect(viaFlag.payload?.target_service_session_id).toBeUndefined();
  });

  it("caps item quantity at MAX_GUEST_ITEM_QUANTITY", () => {
    const res = buildConfirmPayload("req-7", sampleItems, {
      "item-1": MAX_GUEST_ITEM_QUANTITY + 5,
    });
    expect(res.payload?.items?.[0]).toEqual({
      item_id: "item-1",
      quantity: MAX_GUEST_ITEM_QUANTITY,
    });
  });
});

describe("filterInboxByTable", () => {
  it("returns all items when tableId is null or undefined", () => {
    const all = filterInboxByTable(sampleInbox, null);
    expect(all.pendingOrders).toHaveLength(3);
    expect(all.billRequests).toHaveLength(2);
  });

  it("filters both pending orders and bill requests by tableId", () => {
    const filtered = filterInboxByTable(sampleInbox, "t1");
    expect(filtered.pendingOrders.map((o) => o.id)).toEqual(["o1", "o2"]);
    expect(filtered.billRequests.map((b) => b.id)).toEqual(["b1"]);
  });
});

describe("time formatting", () => {
  const baseMs = Date.parse("2026-12-13T10:30:00Z");

  it("formats relative order time in Vietnamese", () => {
    expect(formatRelativeTimeVi("2026-12-13T10:29:40Z", baseMs)).toBe("Vừa xong");
    expect(formatRelativeTimeVi("2026-12-13T10:28:00Z", baseMs)).toBe("2 phút trước");
    expect(formatRelativeTimeVi("2026-12-13T09:15:00Z", baseMs)).toBe("1 giờ 15 phút trước");
  });

  it("formats bill-call waiting duration in Vietnamese", () => {
    expect(formatWaitingDurationVi("2026-12-13T10:29:45Z", baseMs)).toBe("Vừa gọi");
    expect(formatWaitingDurationVi("2026-12-13T10:26:00Z", baseMs)).toBe("Đang chờ 4 phút");
  });
});

describe("canRejectWithReason", () => {
  it("allows preset reasons without a note", () => {
    expect(canRejectWithReason("GUEST_CHANGED_MIND", "")).toBe(true);
    expect(canRejectWithReason("ITEM_UNAVAILABLE", "")).toBe(true);
    expect(canRejectWithReason("WRONG_TABLE", "")).toBe(true);
  });

  it("requires a non-empty note for OTHER", () => {
    expect(canRejectWithReason("OTHER", "")).toBe(false);
    expect(canRejectWithReason("OTHER", "   ")).toBe(false);
    expect(canRejectWithReason("OTHER", "Khách gọi nhầm món")).toBe(true);
  });
});

describe("guestOrderErrorMessage", () => {
  it("maps guest-order backend error codes to Vietnamese messages", () => {
    expect(guestOrderErrorMessage(new ApiError(409, "SHIFT_NOT_OPEN", "shift closed"))).toContain("ca bán hàng");
    expect(guestOrderErrorMessage(new ApiError(409, "AMBIGUOUS_TABLE_SESSION", "ambiguous"))).toContain("nhiều phiên");
    expect(guestOrderErrorMessage(new ApiError(409, "GUEST_ORDER_ALREADY_RESOLVED", "resolved"))).toContain("đã được xử lý");
  });

  it("explains a required option group that stopped a guest round", () => {
    expect(guestOrderErrorMessage(new ApiError(409, "MODIFIER_GROUP_RETIRED", "retired"))).toBe(
      "Nhóm tùy chọn bắt buộc của món này đã ngừng bán.",
    );
    expect(guestOrderErrorMessage(new ApiError(409, "MODIFIER_GROUP_UNAVAILABLE", "sold out"))).toBe(
      "Nhóm tùy chọn bắt buộc của món này hiện tạm hết.",
    );
  });
});
