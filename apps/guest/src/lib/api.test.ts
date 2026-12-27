import { afterEach, describe, expect, it } from "bun:test";
import {
  GuestApiError,
  fetchGuestMenu,
  fetchGuestStatus,
  isGuestApiError,
  requestGuestBill,
  submitGuestOrder,
} from "./api";

const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
});

describe("guest API client", () => {
  it("unwraps standard Open POS envelopes for GET menu and status", async () => {
    const calls: string[] = [];
    globalThis.fetch = (async (input: RequestInfo | URL) => {
      const url = String(input);
      calls.push(url);
      if (url.endsWith("/menu")) {
        return new Response(
          JSON.stringify({
            success: true,
            data: {
              store_name: "The MAY Coffee",
              table_name: "Bàn 04",
              feature_enabled: true,
              accepting_orders: true,
              unavailable_reason: null,
              categories: [],
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response(
        JSON.stringify({
          success: true,
          data: {
            table_name: "Bàn 04",
            feature_enabled: true,
            pending_requests: [],
            recent_rejected_requests: [],
            active_sessions: [],
            totals: {
              confirmed_total_vnd: 0,
              pending_total_vnd: 0,
              discount_vnd: 0,
              paid_vnd: 0,
              unpaid_balance_vnd: 0,
            },
            bill_request: { open: false, created_at: null },
            vietqr: null,
          },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    }) as typeof fetch;

    const menu = await fetchGuestMenu("abc1234567890123");
    expect(menu.store_name).toBe("The MAY Coffee");

    const status = await fetchGuestStatus("abc1234567890123");
    expect(status.table_name).toBe("Bàn 04");

    expect(calls).toEqual([
      "/api/v1/guest/t/abc1234567890123/menu",
      "/api/v1/guest/t/abc1234567890123/status",
    ]);
  });

  it("surfaces typed GuestApiError on server error envelopes", async () => {
    globalThis.fetch = (async () =>
      new Response(
        JSON.stringify({
          success: false,
          error: {
            code: "ITEM_UNAVAILABLE",
            message: "Cà Phê Muối hiện tạm hết",
          },
        }),
        { status: 409, headers: { "Content-Type": "application/json" } },
      )) as typeof fetch;

    try {
      await submitGuestOrder("abc1234567890123", {
        client_request_id: "req-1",
        items: [],
      });
      expect.unreachable("expected GuestApiError");
    } catch (err) {
      expect(isGuestApiError(err)).toBe(true);
      expect(err).toBeInstanceOf(GuestApiError);
      const apiErr = err as GuestApiError;
      expect(apiErr.status).toBe(409);
      expect(apiErr.code).toBe("ITEM_UNAVAILABLE");
      expect(apiErr.message).toBe("Cà Phê Muối hiện tạm hết");
    }
  });

  it("throws GuestApiError(0, NETWORK_ERROR) immediately on network failure without queuing", async () => {
    globalThis.fetch = (async () => {
      throw new TypeError("Failed to fetch");
    }) as typeof fetch;

    try {
      await requestGuestBill("abc1234567890123");
      expect.unreachable("expected GuestApiError");
    } catch (err) {
      expect(isGuestApiError(err)).toBe(true);
      const apiErr = err as GuestApiError;
      expect(apiErr.status).toBe(0);
      expect(apiErr.code).toBe("NETWORK_ERROR");
    }
  });
});
