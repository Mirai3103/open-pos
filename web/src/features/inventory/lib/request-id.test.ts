import { describe, expect, it } from "bun:test";
import { indexIngredients, toIngredientRows } from "./ingredients";
import { checkReceipt, emptyReceiptDraft, type ReceiptDraft } from "./receipt-draft";
import { attemptClock, requestIdFor, type AttemptClock, type PendingRequest } from "./request-id";

describe("requestIdFor", () => {
  it("returns the same id for the same payload", () => {
    const first = requestIdFor(null, { a: 1 }, () => "id-1");
    const second = requestIdFor(first, { a: 1 }, () => "id-2");
    expect(second.id).toBe("id-1");
    expect(second).toBe(first);
  });

  it("returns a new id when the payload changed", () => {
    const first = requestIdFor(null, { a: 1 }, () => "id-1");
    const second = requestIdFor(first, { a: 2 }, () => "id-2");
    expect(second.id).toBe("id-2");
  });

  it("returns a new id when there was no earlier attempt", () => {
    expect(requestIdFor(null, { a: 1 }, () => "id-1").id).toBe("id-1");
  });
});

describe("attemptClock", () => {
  const first = new Date(2026, 11, 6, 9, 30, 15);
  const later = new Date(2026, 11, 6, 9, 30, 20);

  it("keeps the first clock for the same draft object", () => {
    const draft = { a: 1 };
    const one = attemptClock(null, draft, () => first);
    const two = attemptClock(one, draft, () => later);
    expect(two).toBe(one);
    expect(two.now).toBe(first);
  });

  it("takes a fresh clock for a new draft object", () => {
    const one = attemptClock(null, { a: 1 }, () => first);
    expect(attemptClock(one, { a: 1 }, () => later).now).toBe(later);
  });

  it("takes a fresh clock when there was no earlier attempt", () => {
    expect(attemptClock(null, { a: 1 }, () => first).now).toBe(first);
  });
});

describe("retrying a receipt dated in the past", () => {
  const byId = indexIngredients(
    toIngredientRows([{ id: "sugar", name: "Đường", kind: "RAW", stock_unit: "g", retired: false, units: [] }]),
  );
  const start = new Date(2026, 11, 6, 9, 30, 15);
  const draft: ReceiptDraft = {
    ...emptyReceiptDraft(start),
    date: "yesterday",
    lines: [{ ingredientId: "sugar", quantity: "1000", unitKey: "sys:g", amount: "25000" }],
  };

  function submit(clock: AttemptClock<ReceiptDraft> | null, pending: PendingRequest | null, fresh: Date) {
    const next = attemptClock(clock, draft, () => fresh);
    const check = checkReceipt(draft, byId, next.now);
    if (!check.ok) throw new Error("draft should be valid");
    return { clock: next, pending: requestIdFor(pending, check.command) };
  }

  it("reuses the request id even when the clock moved on", () => {
    const one = submit(null, null, start);
    const two = submit(one.clock, one.pending, new Date(2026, 11, 6, 9, 30, 20));
    expect(two.pending.id).toBe(one.pending.id);
  });

  it("would not without the kept clock", () => {
    const at = (now: Date) => {
      const check = checkReceipt(draft, byId, now);
      if (!check.ok) throw new Error("draft should be valid");
      return check.command;
    };
    const one = requestIdFor(null, at(start));
    expect(requestIdFor(one, at(new Date(2026, 11, 6, 9, 30, 20))).id).not.toBe(one.id);
  });
});
