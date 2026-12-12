import { describe, expect, it } from "bun:test";
import {
  EMPTY_CHECKOUT_IDS,
  nextCustomer,
  openPayment,
  finishPayment,
  payId,
  sessionChanged,
  submitDone,
  submitId,
  type CheckoutIds,
} from "./checkout-ids";

const counter = () => {
  let n = 0;
  return () => `id-${++n}`;
};

describe("checkout ids", () => {
  it("starts empty", () => {
    expect(EMPTY_CHECKOUT_IDS).toEqual({ commit: null, submit: null, pay: { id: null, method: null } });
  });

  it("openPayment mints the commit id once and keeps it on a second call", () => {
    const mint = counter();
    const first = openPayment(EMPTY_CHECKOUT_IDS, mint);
    expect(first.commit).toBe("id-1");
    const second = openPayment(first, mint);
    expect(second.commit).toBe("id-1");
    expect(mint()).toBe("id-2");
  });

  it("openPayment leaves submit and pay alone", () => {
    const ids: CheckoutIds = { commit: null, submit: "s", pay: { id: "p", method: "CASH" } };
    expect(openPayment(ids, counter())).toEqual({ commit: "id-1", submit: "s", pay: { id: "p", method: "CASH" } });
  });

  it("payId keeps the id for the same method and mints a new one for another", () => {
    const mint = counter();
    const a = payId(EMPTY_CHECKOUT_IDS, "CASH", mint);
    expect(a.id).toBe("id-1");
    const b = payId(a.ids, "CASH", mint);
    expect(b.id).toBe("id-1");
    expect(b.ids.pay).toEqual({ id: "id-1", method: "CASH" });
    const c = payId(b.ids, "MANUAL_QR", mint);
    expect(c.id).toBe("id-2");
    expect(c.ids.pay).toEqual({ id: "id-2", method: "MANUAL_QR" });
  });

  it("payId leaves commit and submit alone", () => {
    const ids: CheckoutIds = { commit: "c", submit: "s", pay: { id: null, method: null } };
    const r = payId(ids, "CASH", counter());
    expect(r.ids.commit).toBe("c");
    expect(r.ids.submit).toBe("s");
  });

  it("submitId keeps its id until submitDone", () => {
    const mint = counter();
    const a = submitId(EMPTY_CHECKOUT_IDS, mint);
    expect(a.id).toBe("id-1");
    const b = submitId(a.ids, mint);
    expect(b.id).toBe("id-1");
    const done = submitDone(b.ids);
    expect(done.submit).toBeNull();
    expect(submitId(done, mint).id).toBe("id-2");
  });

  it("submitDone leaves commit and pay alone", () => {
    const ids: CheckoutIds = { commit: "c", submit: "s", pay: { id: "p", method: "CASH" } };
    expect(submitDone(ids)).toEqual({ commit: "c", submit: null, pay: { id: "p", method: "CASH" } });
  });

  it("finishPayment clears commit and pay and keeps submit", () => {
    const ids: CheckoutIds = { commit: "c", submit: "s", pay: { id: "p", method: "MANUAL_QR" } };
    expect(finishPayment(ids)).toEqual({ commit: null, submit: "s", pay: { id: null, method: null } });
  });

  it("nextCustomer equals the empty state", () => {
    expect(nextCustomer()).toEqual(EMPTY_CHECKOUT_IDS);
  });

  it("sessionChanged clears every id", () => {
    const ids: CheckoutIds = { commit: "c", submit: "s", pay: { id: "p", method: "CASH" } };
    expect(sessionChanged(ids)).toEqual(EMPTY_CHECKOUT_IDS);
  });

  it("a commit id minted on one Session is not reused on the next", () => {
    const mint = counter();
    const onA = openPayment(EMPTY_CHECKOUT_IDS, mint);
    expect(onA.commit).toBe("id-1");
    const onB = openPayment(sessionChanged(onA), mint);
    expect(onB.commit).toBe("id-2");
  });

  it("never mutates its input", () => {
    const ids: CheckoutIds = { commit: null, submit: null, pay: { id: null, method: null } };
    const mint = counter();
    openPayment(ids, mint);
    payId(ids, "CASH", mint);
    submitId(ids, mint);
    expect(ids).toEqual(EMPTY_CHECKOUT_IDS);
  });
});
