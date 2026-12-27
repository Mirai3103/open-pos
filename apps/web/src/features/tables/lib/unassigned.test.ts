import { describe, expect, it } from "bun:test";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { unassignedOrders } from "./unassigned";

const nowMs = Date.parse("2026-12-27T10:15:00Z");

describe("unassignedOrders", () => {
  it("excludes takeaway, assigned, and non-active sessions and orders oldest first", () => {
    const sessions: SalesServiceSessionResponse[] = [
      {
        id: "s-takeaway",
        service_number: "S00001",
        service_mode: "TAKEAWAY",
        state: "ACTIVE",
        tables: [],
        created_at: "2026-12-27T10:00:00Z",
      },
      {
        id: "s-assigned",
        service_number: "S00002",
        service_mode: "DINE_IN",
        state: "ACTIVE",
        tables: [{ id: "t1", name: "Bàn 1" }],
        created_at: "2026-12-27T10:01:00Z",
      },
      {
        id: "s-closed",
        service_number: "S00003",
        service_mode: "DINE_IN",
        state: "CLOSED",
        tables: [],
        created_at: "2026-12-27T10:02:00Z",
      },
      {
        id: "s-newer",
        service_number: "S00011",
        service_mode: "DINE_IN",
        state: "ACTIVE",
        tables: [],
        created_at: "2026-12-27T10:14:40Z",
      },
      {
        id: "s-older",
        service_number: "S00008",
        service_mode: "DINE_IN",
        state: "ACTIVE",
        tables: [],
        created_at: "2026-12-27T10:03:00Z",
      },
    ];

    expect(unassignedOrders(sessions, nowMs)).toEqual([
      { sessionId: "s-older", serviceNumber: "S00008", minutes: 12 },
      { sessionId: "s-newer", serviceNumber: "S00011", minutes: 0 },
    ]);
  });

  it("handles null or empty sessions", () => {
    expect(unassignedOrders(null, nowMs)).toEqual([]);
    expect(unassignedOrders(undefined, nowMs)).toEqual([]);
    expect(unassignedOrders([], nowMs)).toEqual([]);
  });
});
