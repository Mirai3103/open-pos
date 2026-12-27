import { describe, expect, it } from "bun:test";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import {
  canAbandon,
  holdsMoneyWithoutOrder,
  canWithdrawRound,
  cancelActionFor,
  extendFollow,
  followNotice,
  mergedSurvivorId,
  mergeCandidates,
  mergeConfirmLine,
  nextSessionPointer,
  selectCancellableQueuedUnits,
  tableSnapshot,
  toMergeCandidate,
  withdrawRoundIsPaid,
} from "./session-actions";
import { ApiError } from "@/lib/unwrap";
import { hasUnsubmittedWork } from "./phase";

type Session = SalesServiceSessionResponse;
type Check = NonNullable<Session["checks"]>[number];

function check(overrides: Partial<Check> = {}): Check {
  return {
    id: "check-1",
    state: "OPEN",
    charge_vnd: 60_000,
    balance_vnd: 60_000,
    total_applied_vnd: 0,
    effective_received_vnd: 0,
    pending_refund_vnd: 0,
    created_at: "2026-12-12T01:00:00Z",
    allocations: [{ id: "a1", name: "Bạc xỉu", submitted: true }],
    payments: [],
    refunds: [],
    ...overrides,
  };
}

function session(overrides: Partial<Session> = {}): Session {
  return {
    id: "s1",
    service_number: "007",
    service_mode: "TAKEAWAY",
    state: "ACTIVE",
    tables: [],
    draft: null,
    checks: [],
    orders: [],
    preparation_units: [],
    ...overrides,
  } as Session;
}

function dineIn(label: string, overrides: Partial<Session> = {}): Session {
  return session({
    id: `s-${label}`,
    service_mode: "DINE_IN",
    tables: [{ id: `t-${label}`, name: label }],
    ...overrides,
  });
}

const draftWith = (count: number) =>
  ({
    state: "EDITABLE",
    items: Array.from({ length: count }, (_, i) => ({ id: `d${i}`, name: "Trà đào", quantity: 1 })),
  }) as Session["draft"];

const order = { id: "o1" };
const refundDone = { id: "r1", amount_vnd: 60_000, completion: { id: "rc1" } };

describe("canAbandon", () => {
  it("allows a Session with no Order and no Check", () => {
    expect(canAbandon(session())).toBe(true);
  });

  it("allows an unpaid open Check", () => {
    expect(canAbandon(session({ checks: [check()] }))).toBe(true);
  });

  it("refuses once an Order exists", () => {
    expect(canAbandon(session({ orders: [order] } as Partial<Session>))).toBe(false);
  });

  it("refuses while a Payment is held", () => {
    const paid = check({
      state: "SETTLED",
      balance_vnd: 0,
      total_applied_vnd: 60_000,
      effective_received_vnd: 60_000,
    });
    expect(canAbandon(session({ checks: [paid] }))).toBe(false);
  });

  it("allows a fully refunded takeaway: gross applied stays, net received is zero", () => {
    const refunded = check({
      total_applied_vnd: 60_000,
      total_refunded_vnd: 60_000,
      effective_received_vnd: 0,
      refunds: [refundDone],
    });
    expect(canAbandon(session({ checks: [refunded] }))).toBe(true);
  });

  it("refuses while a Refund is pending: over-receipt owed back, nothing else amiss", () => {
    const owed = check({ effective_received_vnd: 0, pending_refund_vnd: 60_000 });
    expect(canAbandon(session({ checks: [owed] }))).toBe(false);
  });

  it("refuses while a Refund has no completion: net receipt zero, nothing else amiss", () => {
    const unfinished = check({
      effective_received_vnd: 0,
      pending_refund_vnd: 0,
      refunds: [{ id: "r1", amount_vnd: 60_000 }],
    });
    expect(canAbandon(session({ checks: [unfinished] }))).toBe(false);
  });

  it("refuses an Session that is not ACTIVE, and a missing one", () => {
    expect(canAbandon(session({ state: "CLOSED" }))).toBe(false);
    expect(canAbandon(null)).toBe(false);
  });
});

describe("holdsMoneyWithoutOrder", () => {
  const held = check({ effective_received_vnd: 60_000 });

  it("is true for an ACTIVE takeaway with money and no Order", () => {
    expect(holdsMoneyWithoutOrder(session({ checks: [held] }))).toBe(true);
  });

  it("is false when the takeaway can be abandoned", () => {
    expect(holdsMoneyWithoutOrder(session())).toBe(false);
  });

  it("is false once an Order exists, for dine-in, and for no Session", () => {
    expect(holdsMoneyWithoutOrder(session({ checks: [held], orders: [order] } as Partial<Session>))).toBe(false);
    expect(holdsMoneyWithoutOrder(dineIn("Bàn 4", { checks: [held] }))).toBe(false);
    expect(holdsMoneyWithoutOrder(null)).toBe(false);
  });
});

describe("cancelActionFor", () => {
  it("draft: takeaway abandons the Session", () => {
    expect(cancelActionFor(session({ draft: draftWith(1) }), "draft")).toBe("abandon-takeaway");
  });

  it("draft: a takeaway holding a payment gives null", () => {
    const paid = check({ total_applied_vnd: 60_000, effective_received_vnd: 60_000 });
    expect(cancelActionFor(session({ draft: draftWith(1), checks: [paid] }), "draft")).toBeNull();
  });

  it("draft: dine-in clears the draft when it has items", () => {
    expect(cancelActionFor(dineIn("Bàn 4", { draft: draftWith(2) }), "draft")).toBe("clear-draft");
  });

  it("draft: dine-in with an empty draft, or none, gives null", () => {
    expect(cancelActionFor(dineIn("Bàn 4", { draft: draftWith(0) }), "draft")).toBeNull();
    expect(cancelActionFor(dineIn("Bàn 4"), "draft")).toBeNull();
  });

  it("draft: dine-in clears the draft whatever Orders the Session already has", () => {
    const withOrder = dineIn("Bàn 4", { draft: draftWith(1), orders: [order] } as Partial<Session>);
    expect(cancelActionFor(withOrder, "draft")).toBe("clear-draft");
  });

  it("check: an unpaid takeaway abandons", () => {
    expect(cancelActionFor(session({ checks: [check()] }), "check")).toBe("abandon-takeaway");
  });

  it("check: a takeaway holding a payment gives null", () => {
    const paid = check({
      state: "SETTLED",
      balance_vnd: 0,
      total_applied_vnd: 60_000,
      effective_received_vnd: 60_000,
    });
    expect(cancelActionFor(session({ checks: [paid] }), "check")).toBeNull();
  });

  it("check: a dine-in never shows Hủy đơn on the Check panel", () => {
    expect(cancelActionFor(dineIn("Bàn 4", { checks: [check()] }), "check")).toBeNull();
  });

  it("dine-in-panel: an empty seated table can be abandoned", () => {
    expect(cancelActionFor(dineIn("Bàn 4"), "dine-in-panel")).toBe("abandon-table");
  });

  it("dine-in-panel: a dine-in with an Order gives null", () => {
    const ordered = dineIn("Bàn 4", { orders: [order], checks: [check()] } as Partial<Session>);
    expect(cancelActionFor(ordered, "dine-in-panel")).toBeNull();
  });

  it("dine-in-panel: a takeaway gives null", () => {
    expect(cancelActionFor(session(), "dine-in-panel")).toBeNull();
  });

  it("gives null without a Session", () => {
    expect(cancelActionFor(null, "draft")).toBeNull();
  });
});

describe("canWithdrawRound", () => {
  const stuck = dineIn("Bàn 4", {
    orders: [order],
    checks: [check({ allocations: [{ id: "a1", submitted: false }] })],
  } as Partial<Session>);

  it("offers withdrawal when a round is unsent and Submit failed", () => {
    expect(canWithdrawRound(stuck, "Máy chủ không phản hồi")).toBe(true);
  });

  it("needs a send error", () => {
    expect(canWithdrawRound(stuck, null)).toBe(false);
  });

  it("needs an Order on the Session", () => {
    const noOrder = dineIn("Bàn 4", {
      checks: [check({ allocations: [{ id: "a1", submitted: false }] })],
    });
    expect(canWithdrawRound(noOrder, "lỗi")).toBe(false);
  });

  it("needs unsubmitted work and dine-in", () => {
    const sent = dineIn("Bàn 4", { orders: [order], checks: [check()] } as Partial<Session>);
    expect(canWithdrawRound(sent, "lỗi")).toBe(false);
    expect(canWithdrawRound({ ...stuck, service_mode: "TAKEAWAY" }, "lỗi")).toBe(false);
    expect(canWithdrawRound(null, "lỗi")).toBe(false);
  });
});

describe("withdrawRoundIsPaid", () => {
  const unsent = [{ id: "a1", submitted: false }];

  it("is true when the Check holding the unsent round took money", () => {
    const paid = dineIn("Bàn 4", {
      orders: [order],
      checks: [check({ allocations: unsent, total_applied_vnd: 30_000, effective_received_vnd: 30_000 })],
    } as Partial<Session>);
    expect(withdrawRoundIsPaid(paid)).toBe(true);
  });

  it("is false when nothing was collected", () => {
    const unpaid = dineIn("Bàn 4", {
      orders: [order],
      checks: [check({ allocations: unsent })],
    } as Partial<Session>);
    expect(withdrawRoundIsPaid(unpaid)).toBe(false);
  });

  it("ignores money on a Check whose rounds all reached the bar", () => {
    const other = dineIn("Bàn 4", {
      orders: [order],
      checks: [
        check({ id: "c-sent", total_applied_vnd: 50_000, effective_received_vnd: 50_000 }),
        check({ id: "c-unsent", allocations: unsent }),
      ],
    } as Partial<Session>);
    expect(withdrawRoundIsPaid(other)).toBe(false);
  });

  it("ignores a withdrawn allocation and a merged Check", () => {
    const s = dineIn("Bàn 4", {
      orders: [order],
      checks: [
        check({ allocations: [{ id: "a1", submitted: false, withdrawn: true }], total_applied_vnd: 30_000, effective_received_vnd: 30_000 }),
        check({ id: "c2", state: "MERGED", allocations: unsent, total_applied_vnd: 30_000, effective_received_vnd: 30_000 }),
      ],
    } as Partial<Session>);
    expect(withdrawRoundIsPaid(s)).toBe(false);
  });

  it("is false once the money was refunded in full", () => {
    // total_applied_vnd is gross and never falls; the net figure is what is held.
    const refunded = dineIn("Bàn 4", {
      orders: [order],
      checks: [check({ allocations: unsent, total_applied_vnd: 30_000, effective_received_vnd: 0 })],
    } as Partial<Session>);
    expect(withdrawRoundIsPaid(refunded)).toBe(false);
  });

  it("is true while only part of the money was refunded", () => {
    const partly = dineIn("Bàn 4", {
      orders: [order],
      checks: [check({ allocations: unsent, total_applied_vnd: 30_000, effective_received_vnd: 10_000 })],
    } as Partial<Session>);
    expect(withdrawRoundIsPaid(partly)).toBe(true);
  });

  it("is false without a Session", () => {
    expect(withdrawRoundIsPaid(null)).toBe(false);
  });
});

describe("mergeCandidates", () => {
  const self = dineIn("Bàn 4");
  const bàn3 = dineIn("Bàn 3", {
    orders: [order, { id: "o2" }],
    checks: [check({ balance_vnd: 100_000 }), check({ id: "c2", balance_vnd: 85_000 })],
  } as Partial<Session>);

  it("excludes self, takeaway and non-ACTIVE Sessions", () => {
    const list = mergeCandidates(self, [
      self,
      bàn3,
      session({ id: "take" }),
      dineIn("Bàn 7", { state: "CLOSED" }),
      dineIn("Bàn 8", { state: "MERGED" }),
    ]);
    expect(list.map((c) => c.sessionId)).toEqual(["s-Bàn 3"]);
  });

  it("describes a candidate by label, rounds and open total", () => {
    expect(mergeCandidates(self, [bàn3])).toEqual([
      { sessionId: "s-Bàn 3", tableLabel: "Bàn 3", rounds: 2, openTotalVnd: 185_000 },
    ]);
  });

  it("sums only OPEN live Checks", () => {
    const mixed = dineIn("Bàn 9", {
      orders: [order],
      checks: [
        check({ balance_vnd: 40_000 }),
        check({ id: "c-settled", state: "SETTLED", balance_vnd: 0 }),
        check({ id: "c-merged", state: "MERGED", balance_vnd: 99_000 }),
        check({ id: "c-into", balance_vnd: 77_000, merged_into_check_id: "x" }),
      ],
    } as Partial<Session>);
    expect(toMergeCandidate(mixed).openTotalVnd).toBe(40_000);
  });
});

describe("mergeConfirmLine", () => {
  it("words the guard sentence through formatVND, including tableless dine-in sessions by number", () => {
    const from = { sessionId: "a", tableLabel: "Bàn 4", rounds: 1, openTotalVnd: 60_000 };
    const into = { sessionId: "b", tableLabel: "Bàn 3", rounds: 2, openTotalVnd: 185_000 };
    expect(mergeConfirmLine(from, into)).toBe(
      `Gộp Bàn 4 (1 đợt · ${formatVND(60_000)}) vào Bàn 3 (2 đợt · ${formatVND(185_000)})?`,
    );

    const noTableA = toMergeCandidate(
      dineIn("A", { id: "sa", service_number: "S00008", tables: [] }),
    );
    const noTableB = toMergeCandidate(
      dineIn("B", { id: "sb", service_number: "S00011", tables: [] }),
    );
    expect(noTableA.tableLabel).toBe("Chưa có bàn #S00008");
    expect(noTableB.tableLabel).toBe("Chưa có bàn #S00011");
    expect(mergeConfirmLine(noTableA, noTableB)).toContain("Chưa có bàn #S00008");
    expect(mergeConfirmLine(noTableA, noTableB)).toContain("Chưa có bàn #S00011");
  });
});

describe("nextSessionPointer", () => {
  const failure = (status: number) => new ApiError(status, "UNKNOWN", "failed");

  it("follows a MERGED Session to its survivor", () => {
    expect(
      nextSessionPointer(
        { id: "s4", state: "MERGED", merged_into_service_session_id: "s3" },
        null,
      ),
    ).toEqual({ action: "follow", sessionId: "s3" });
  });

  it("drops a MERGED Session that names no survivor", () => {
    expect(nextSessionPointer({ id: "s4", state: "MERGED" }, null)).toEqual({ action: "drop" });
  });

  it("drops an ABANDONED Session", () => {
    expect(nextSessionPointer({ id: "s4", state: "ABANDONED" }, null)).toEqual({ action: "drop" });
  });

  it("keeps ACTIVE and CLOSED Sessions", () => {
    expect(nextSessionPointer({ id: "s4", state: "ACTIVE" }, null)).toEqual({ action: "keep" });
    expect(nextSessionPointer({ id: "s4", state: "CLOSED" }, null)).toEqual({ action: "keep" });
  });

  it("keeps the pointer while the Session is loading", () => {
    expect(nextSessionPointer(null, null)).toEqual({ action: "keep" });
    expect(nextSessionPointer({ id: "s4" }, null)).toEqual({ action: "keep" });
  });

  it("drops on a read error when nothing was ever read", () => {
    for (const status of [0, 403, 404, 500]) {
      expect(nextSessionPointer(null, failure(status))).toEqual({ action: "drop" });
      expect(nextSessionPointer(undefined, failure(status))).toEqual({ action: "drop" });
    }
  });

  it("keeps a Session already read when a refresh fails", () => {
    // Offline, locked by inactivity, signed out, server restarting.
    for (const status of [0, 403, 401, 500, 503]) {
      expect(nextSessionPointer({ id: "s4", state: "ACTIVE" }, failure(status))).toEqual({ action: "keep" });
      expect(nextSessionPointer({ id: "s4", state: "CLOSED" }, failure(status))).toEqual({ action: "keep" });
    }
  });

  it("drops a Session the server no longer has", () => {
    expect(nextSessionPointer({ id: "s4", state: "ACTIVE" }, failure(404))).toEqual({ action: "drop" });
  });

  it("applies the state rules to what was last read", () => {
    expect(
      nextSessionPointer({ id: "s4", state: "MERGED", merged_into_service_session_id: "s3" }, failure(0)),
    ).toEqual({ action: "follow", sessionId: "s3" });
    expect(nextSessionPointer({ id: "s4", state: "ABANDONED" }, failure(0))).toEqual({ action: "drop" });
  });
});

describe("followNotice", () => {
  it("names the absorbed table and the survivor's tables", () => {
    expect(followNotice("Bàn 4", dineIn("Bàn 3"))).toBe("Bàn 4 đã gộp vào Bàn 3");
  });

  it("waits until the survivor is loaded and ACTIVE", () => {
    expect(followNotice("Bàn 4", null)).toBeNull();
    expect(followNotice("Bàn 4", dineIn("Bàn 3", { state: "MERGED" }))).toBeNull();
  });

  it("stays truthful when the absorbed label is unknown", () => {
    expect(followNotice(null, dineIn("Bàn 3"))).toBe("Bàn đã được gộp vào Bàn 3");
  });

  const survivor = (...names: string[]) =>
    dineIn("Bàn 3", { tables: names.map((name) => ({ id: `t-${name}`, name })) });

  it("leaves the absorbed Tables out of the survivor's label", () => {
    expect(followNotice("Bàn 4", survivor("Bàn 3", "Bàn 4"), ["t-Bàn 4"])).toBe("Bàn 4 đã gộp vào Bàn 3");
  });

  it("leaves out every Table of a merge chain", () => {
    expect(followNotice("Bàn 4", survivor("Bàn 3", "Bàn 4", "Bàn 5"), ["t-Bàn 4", "t-Bàn 5"])).toBe(
      "Bàn 4 đã gộp vào Bàn 3",
    );
  });

  it("keeps a survivor's own multiple Tables", () => {
    expect(followNotice("Bàn 4", survivor("Bàn 2", "Bàn 3", "Bàn 4"), ["t-Bàn 4"])).toBe(
      "Bàn 4 đã gộp vào Bàn 2, Bàn 3",
    );
  });

  it("falls back to the full label when nothing is left", () => {
    expect(followNotice("Bàn 4", survivor("Bàn 4"), ["t-Bàn 4"])).toBe("Bàn 4 đã gộp vào Bàn 4");
  });

  it("names a tableless dine-in session by service number", () => {
    expect(followNotice("Chưa có bàn #S00008", dineIn("Bàn 3"))).toBe(
      "Chưa có bàn #S00008 đã gộp vào Bàn 3",
    );
  });
});

describe("tableSnapshot", () => {
  it("keeps the label and the Table ids", () => {
    expect(tableSnapshot(dineIn("Bàn 4"))).toEqual({ label: "Bàn 4", tableIds: ["t-Bàn 4"] });
  });

  it("returns Chưa có bàn #number with empty tableIds for a dine-in session with no table", () => {
    expect(
      tableSnapshot(dineIn("none", { service_number: "S00008", tables: [] })),
    ).toEqual({ label: "Chưa có bàn #S00008", tableIds: [] });
  });

  it("is null for a takeaway Session with no Tables or null", () => {
    expect(tableSnapshot(session({ tables: [] }))).toBeNull();
    expect(tableSnapshot(null)).toBeNull();
  });
});

describe("extendFollow", () => {
  const four = { label: "Bàn 4", tableIds: ["t4"] };
  const five = { label: "Bàn 3, Bàn 4", tableIds: ["t3", "t4"] };

  it("starts a follow from the absorbed Session", () => {
    expect(extendFollow(null, four, "s3")).toEqual({
      fromLabel: "Bàn 4",
      absorbedTableIds: ["t4"],
      intoSessionId: "s3",
    });
  });

  it("keeps the first label and gathers Tables down a merge chain", () => {
    const first = extendFollow(null, four, "s3");
    expect(extendFollow(first, five, "s9")).toEqual({
      fromLabel: "Bàn 4",
      absorbedTableIds: ["t4", "t3"],
      intoSessionId: "s9",
    });
  });

  it("is idempotent for the same step", () => {
    const first = extendFollow(null, four, "s3");
    expect(extendFollow(first, four, "s3")).toEqual(first);
  });

  it("copes with an absorbed Session that was never seen", () => {
    expect(extendFollow(null, null, "s3")).toEqual({
      fromLabel: null,
      absorbedTableIds: [],
      intoSessionId: "s3",
    });
  });
});

describe("mergedSurvivorId", () => {
  it("names the survivor of a MERGED Session", () => {
    expect(mergedSurvivorId(dineIn("Bàn 4", { state: "MERGED", merged_into_service_session_id: "s3" }))).toBe("s3");
  });

  it("is null for an ACTIVE, CLOSED or survivor-less Session", () => {
    expect(mergedSurvivorId(dineIn("Bàn 4"))).toBeNull();
    expect(mergedSurvivorId(dineIn("Bàn 4", { state: "CLOSED" }))).toBeNull();
    expect(mergedSurvivorId(dineIn("Bàn 4", { state: "MERGED" }))).toBeNull();
    expect(mergedSurvivorId(null)).toBeNull();
  });
});

describe("hasUnsubmittedWork with withdrawn allocations", () => {
  it("is false when the only unsubmitted allocation is withdrawn", () => {
    const withdrawn = session({
      checks: [
        check({ allocations: [{ id: "a1", submitted: false, withdrawn: true }] }),
      ],
    });
    expect(hasUnsubmittedWork(withdrawn)).toBe(false);
  });

  it("is still true for an unsubmitted allocation that is not withdrawn", () => {
    const stuck = session({
      checks: [
        check({
          allocations: [
            { id: "a1", submitted: false, withdrawn: true },
            { id: "a2", submitted: false },
          ],
        }),
      ],
    });
    expect(hasUnsubmittedWork(stuck)).toBe(true);
  });
});

describe("selectCancellableQueuedUnits", () => {
  it("blocks cancelling queued units on a paid takeaway check", () => {
    const paidTakeaway = session({
      orders: [{ id: "o1", items: [{ id: "oi1", committed_item_id: "ci1" }] }],
      checks: [
        check({
          state: "SETTLED",
          balance_vnd: 0,
          total_applied_vnd: 60_000,
          effective_received_vnd: 60_000,
          allocations: [{ id: "a1", committed_item_id: "ci1", name: "Bạc xỉu", submitted: true }],
        }),
      ],
      preparation_units: [
        { id: "u1", order_item_id: "oi1", item_name: "Bạc xỉu", state: "QUEUED" },
      ],
    });

    expect(selectCancellableQueuedUnits(paidTakeaway)).toEqual([]);
  });

  it("allows cancelling queued units on an unpaid dine-in check and blocks units on a paid check", () => {
    const mixedDineIn = dineIn("Bàn 4", {
      orders: [
        { id: "o1", items: [{ id: "oi1", committed_item_id: "ci1" }] },
        { id: "o2", items: [{ id: "oi2", committed_item_id: "ci2" }] },
      ],
      checks: [
        check({
          id: "chk-paid",
          state: "SETTLED",
          balance_vnd: 0,
          effective_received_vnd: 45_000,
          allocations: [{ id: "a1", committed_item_id: "ci1", name: "Cà phê", submitted: true }],
        }),
        check({
          id: "chk-unpaid",
          state: "OPEN",
          balance_vnd: 35_000,
          effective_received_vnd: 0,
          allocations: [{ id: "a2", committed_item_id: "ci2", name: "Trà đào", submitted: true }],
        }),
      ],
      preparation_units: [
        { id: "u-paid", order_item_id: "oi1", item_name: "Cà phê", state: "QUEUED" },
        { id: "u-unpaid", order_item_id: "oi2", item_name: "Trà đào", state: "QUEUED" },
        { id: "u-prep", order_item_id: "oi2", item_name: "Trà đào", state: "IN_PREPARATION" },
      ],
    });

    const result = selectCancellableQueuedUnits(mixedDineIn);
    expect(result.map((unit) => unit.id)).toEqual(["u-unpaid"]);
  });

  it("returns empty for closed or missing sessions", () => {
    expect(selectCancellableQueuedUnits(null)).toEqual([]);
    expect(
      selectCancellableQueuedUnits(
        session({
          state: "CLOSED",
          preparation_units: [{ id: "u1", state: "QUEUED" }],
        }),
      ),
    ).toEqual([]);
  });
});
