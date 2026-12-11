import { describe, expect, it } from "bun:test";
import { indexIngredients, toIngredientRows } from "./ingredients";
import { checkReceipt, emptyReceiptDraft, type ReceiptDraft } from "./receipt-draft";
import { createRetryableRequestId } from "@/lib/command";
import { attemptClock, type AttemptClock } from "./attempt-clock";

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

  let n = 0;
  const mint = () => `id-${(n += 1)}`;

  function submit(clock: AttemptClock<ReceiptDraft> | null, ids: ReturnType<typeof createRetryableRequestId>, fresh: Date) {
    const next = attemptClock(clock, draft, () => fresh);
    const check = checkReceipt(draft, byId, next.now);
    if (!check.ok) throw new Error("draft should be valid");
    return { clock: next, id: ids.idFor(check.command) };
  }

  it("reuses the request id even when the clock moved on", () => {
    const ids = createRetryableRequestId(mint);
    const one = submit(null, ids, start);
    const two = submit(one.clock, ids, new Date(2026, 11, 6, 9, 30, 20));
    expect(two.id).toBe(one.id);
  });

  it("would not without the kept clock", () => {
    const at = (now: Date) => {
      const check = checkReceipt(draft, byId, now);
      if (!check.ok) throw new Error("draft should be valid");
      return check.command;
    };
    const ids = createRetryableRequestId(mint);
    const one = ids.idFor(at(start));
    expect(ids.idFor(at(new Date(2026, 11, 6, 9, 30, 20)))).not.toBe(one);
  });
});
