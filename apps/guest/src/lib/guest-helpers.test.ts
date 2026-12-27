import { describe, expect, it } from "bun:test";
import { GuestApiError, type GuestTableStatusResponse } from "./api";
import {
  countTableOrderUnits,
  formatBillRequestError,
  formatGuestRejectionReason,
  formatOrderItemDetails,
  formatSubmitOrderError,
  generateClientRequestId,
  initialLoadFailure,
  parseGuestTokenFromPath,
  summarizePreparationUnits,
} from "./guest-helpers";

const UUID_V7_REGEX =
  /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

describe("parseGuestTokenFromPath", () => {
  it("parses valid /guest/t/:token paths with or without trailing slash", () => {
    expect(parseGuestTokenFromPath("/guest/t/AbCd1234EfGh5678")).toBe("AbCd1234EfGh5678");
    expect(parseGuestTokenFromPath("/guest/t/AbCd1234EfGh5678/")).toBe("AbCd1234EfGh5678");
  });

  it("rejects missing, empty, whitespace, or nested paths", () => {
    expect(parseGuestTokenFromPath("/")).toBeNull();
    expect(parseGuestTokenFromPath("/guest")).toBeNull();
    expect(parseGuestTokenFromPath("/guest/t/")).toBeNull();
    expect(parseGuestTokenFromPath("/guest/t")).toBeNull();
    expect(parseGuestTokenFromPath("/guest/t/abc/extra")).toBeNull();
    expect(parseGuestTokenFromPath("/guest/t/%20")).toBeNull();
    expect(parseGuestTokenFromPath("/guest/t/%E0%A4%A")).toBeNull();
    expect(parseGuestTokenFromPath("/guest/t/abc%2Fdef")).toBeNull();
  });
});

describe("generateClientRequestId", () => {
  it("generates an RFC 9562 UUIDv7 with the 48-bit timestamp prefix", () => {
    const id = generateClientRequestId(
      {
        getRandomValues<T extends ArrayBufferView>(arr: T): T {
          const bytes = new Uint8Array(arr.buffer, arr.byteOffset, arr.byteLength);
          for (let i = 0; i < bytes.length; i += 1) {
            bytes[i] = (i * 17 + 3) & 0xff;
          }
          return arr;
        },
      },
      0x019b12345678
    );
    expect(id).toMatch(UUID_V7_REGEX);
    expect(id.slice(0, 13)).toBe("019b1234-5678");
  });

  it("falls back safely when crypto is completely unavailable", () => {
    const id = generateClientRequestId(null);
    expect(id).toMatch(UUID_V7_REGEX);
  });
});

describe("formatGuestRejectionReason", () => {
  it("maps every staff rejection code to calm Vietnamese guest copy", () => {
    expect(formatGuestRejectionReason("GUEST_CHANGED_MIND", null)).toEqual({
      label: "Khách đổi ý",
      note: null,
    });
    expect(formatGuestRejectionReason("ITEM_UNAVAILABLE", "Hết kem muối")).toEqual({
      label: "Món tạm hết",
      note: "Hết kem muối",
    });
    expect(formatGuestRejectionReason("WRONG_TABLE", "  ")).toEqual({
      label: "Đặt nhầm bàn",
      note: null,
    });
    expect(formatGuestRejectionReason("OTHER", "Quán sắp đóng ca")).toEqual({
      label: "Khác",
      note: "Quán sắp đóng ca",
    });
    expect(formatGuestRejectionReason(null, null)).toEqual({
      label: "Chưa được xác nhận",
      note: null,
    });
  });
});

describe("summarizePreparationUnits", () => {
  it("groups units in canonical KDS order and collapses uniform statuses", () => {
    expect(
      summarizePreparationUnits([
        { id: "u1", unit_number: 1, status: "READY" },
        { id: "u2", unit_number: 2, status: "IN_PREPARATION" },
        { id: "u3", unit_number: 3, status: "READY" },
      ]),
    ).toEqual([
      { status: "IN_PREPARATION", label: "Đang pha chế", count: 1, tone: "warning" },
      { status: "READY", label: "Sẵn sàng", count: 2, tone: "info" },
    ]);

    expect(
      summarizePreparationUnits([{ id: "u1", unit_number: 1, status: "FULFILLED" }]),
    ).toEqual([{ status: "FULFILLED", label: "Đã phục vụ", count: 1, tone: "success" }]);

    expect(summarizePreparationUnits([])).toEqual([]);
  });
});

describe("formatOrderItemDetails", () => {
  it("joins size, modifiers, and barista note with middle dots", () => {
    expect(
      formatOrderItemDetails(
        "Size M",
        [
          { name: "Ít ngọt" },
          { name: "Kem trứng muối" },
        ],
        "nhiều đào",
      ),
    ).toBe("Size M · Ít ngọt · Kem trứng muối · Ghi chú: nhiều đào");

    expect(formatOrderItemDetails(null, [], "   ")).toBe("");
  });
});

describe("countTableOrderUnits", () => {
  it("sums pending and active confirmed unit quantities", () => {
    const status: GuestTableStatusResponse = {
      table_name: "Bàn 04",
      feature_enabled: true,
      pending_requests: [
        {
          id: "req-1",
          table_id: "t1",
          client_request_id: "c1",
          state: "PENDING",
          estimated_total_vnd: 90_000,
          created_at: "2026-12-13T07:00:00Z",
          resolved_at: null,
          rejection_reason_code: null,
          rejection_note: null,
          service_session_id: null,
          order_id: null,
          items: [
            {
              id: "ri-1",
              menu_item_id: "m1",
              item_name: "Cà Phê Muối",
              size_id: null,
              size_name: "Size M",
              modifier_option_ids: [],
              modifiers: [],
              quantity: 2,
              unit_price_vnd: 45_000,
              line_total_vnd: 90_000,
              preparation_note: "",
            },
          ],
        },
      ],
      recent_rejected_requests: [],
      active_sessions: [
        {
          id: "s1",
          service_number: "SV-01",
          discounts: [],
          created_at: "2026-12-13T06:45:00Z",
          orders: [
            {
              id: "o1",
              submitted_at: "2026-12-13T06:46:00Z",
              items: [
                {
                  id: "ci-1",
                  item_name: "Bạc Xỉu",
                  size_name: null,
                  modifiers: [],
                  quantity: 1,
                  unit_price_vnd: 39_000,
                  total_vnd: 39_000,
                  preparation_note: "",
                  units: [{ id: "u1", unit_number: 1, status: "FULFILLED" }],
                },
              ],
            },
          ],
        },
      ],
      totals: {
        confirmed_total_vnd: 39_000,
        pending_total_vnd: 90_000,
        discount_vnd: 0,
        paid_vnd: 0,
        unpaid_balance_vnd: 39_000,
      },
      bill_request: { open: false, created_at: null },
      vietqr: null,
    };

    expect(countTableOrderUnits(status)).toBe(3);
    expect(countTableOrderUnits(null)).toBe(0);
  });
});

describe("formatSubmitOrderError", () => {
  it("maps known API error codes to Vietnamese inline guidance", () => {
    expect(
      formatSubmitOrderError(new GuestApiError(409, "ITEM_UNAVAILABLE", "raw")),
    ).toContain("tạm hết");
    expect(
      formatSubmitOrderError(new GuestApiError(429, "TOO_MANY_PENDING_REQUESTS", "raw")),
    ).toContain("quá nhiều lượt");
    expect(
      formatSubmitOrderError(new GuestApiError(429, "RATE_LIMITED", "raw")),
    ).toContain("hơi nhanh");
    expect(
      formatSubmitOrderError(new GuestApiError(409, "SHIFT_NOT_OPEN", "raw")),
    ).toContain("tạm nghỉ");
    expect(
      formatSubmitOrderError(new GuestApiError(403, "GUEST_ORDER_DISABLED", "raw")),
    ).toContain("tạm ngưng");
    expect(
      formatSubmitOrderError(new GuestApiError(0, "NETWORK_ERROR", "raw")),
    ).toContain("Giỏ hàng vẫn được giữ nguyên");
  });
});

describe("formatBillRequestError", () => {
  it("returns bill-specific copy on NETWORK_ERROR without mentioning the cart", () => {
    const msg = formatBillRequestError(new GuestApiError(0, "NETWORK_ERROR", "raw"));
    expect(msg).toContain("Wi-Fi");
    expect(msg).toContain("thanh toán");
    expect(msg).not.toContain("Giỏ hàng");
  });

  it("maps known API error codes and non-API errors to Vietnamese bill guidance", () => {
    expect(
      formatBillRequestError(new GuestApiError(429, "RATE_LIMITED", "raw")),
    ).toContain("hơi nhanh");
    expect(
      formatBillRequestError(new GuestApiError(403, "GUEST_ORDER_DISABLED", "raw")),
    ).toContain("tạm ngưng");
    expect(
      formatBillRequestError(new GuestApiError(409, "TABLE_UNAVAILABLE", "raw")),
    ).toContain("nhân viên thanh toán");
    expect(
      formatBillRequestError(new GuestApiError(404, "GUEST_TABLE_NOT_FOUND", "raw")),
    ).toContain("quét lại mã QR");
    expect(formatBillRequestError(new Error("boom"))).toContain("yêu cầu thanh toán");
  });
});

describe("initialLoadFailure", () => {
  it("tells a busy cafe apart from a broken connection", () => {
    expect(initialLoadFailure(new GuestApiError(429, "RATE_LIMITED", "raw"))).toBe("busy");
    expect(initialLoadFailure(new TypeError("Failed to fetch"))).toBe("network_error");
    expect(initialLoadFailure(new GuestApiError(500, "INTERNAL", "raw"))).toBe("network_error");
  });

  it("keeps the table and feature states", () => {
    expect(initialLoadFailure(new GuestApiError(404, "GUEST_TABLE_NOT_FOUND", "raw"))).toBe("invalid_token");
    expect(initialLoadFailure(new GuestApiError(409, "GUEST_ORDER_DISABLED", "raw"))).toBe("feature_disabled");
    expect(initialLoadFailure(new GuestApiError(409, "TABLE_UNAVAILABLE", "raw"))).toBe("table_unavailable");
  });
});
