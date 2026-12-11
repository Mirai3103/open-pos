import { describe, expect, it } from "bun:test";
import {
  EMPTY_DINE_IN_IDS,
  commitDone,
  commitId,
  finishPayment,
  payForCheck,
  payId,
  sendFailed,
  sessionChanged,
  submitDone,
  submitId,
  type DineInIds,
} from "./dine-in-ids";

const counter = () => {
  let n = 0;
  return () => `id-${++n}`;
};

describe("dine-in ids", () => {
  it("starts empty", () => {
    expect(EMPTY_DINE_IN_IDS).toEqual({ commit: null, submit: null, pay: { id: null, method: null, checkId: null } });
  });

  it("commitId keeps its id until commitDone", () => {
    const mint = counter();
    const a = commitId(EMPTY_DINE_IN_IDS, mint);
    expect(a.id).toBe("id-1");
    const b = commitId(a.ids, mint);
    expect(b.id).toBe("id-1");
    expect(commitDone(b.ids).commit).toBeNull();
  });

  it("sendFailed draft clears commit, retry keeps it, done changes nothing", () => {
    const ids: DineInIds = { commit: "c", submit: "s", pay: { id: "p", method: "CASH", checkId: "k" } };
    expect(sendFailed(ids, "draft")).toEqual({ ...ids, commit: null });
    expect(sendFailed(ids, "retry")).toEqual(ids);
    expect(sendFailed(ids, "done")).toEqual(ids);
  });

  it("submitId keeps its id until submitDone", () => {
    const mint = counter();
    const a = submitId(EMPTY_DINE_IN_IDS, mint);
    expect(a.id).toBe("id-1");
    const b = submitId(a.ids, mint);
    expect(b.id).toBe("id-1");
    const done = submitDone(b.ids);
    expect(done.submit).toBeNull();
    expect(submitId(done, mint).id).toBe("id-2");
  });

  it("commitDone and submitDone each clear only their own id", () => {
    const ids: DineInIds = { commit: "c", submit: "s", pay: { id: "p", method: "CASH", checkId: "k" } };
    expect(commitDone(ids)).toEqual({ ...ids, commit: null });
    expect(submitDone(ids)).toEqual({ ...ids, submit: null });
  });

  it("payForCheck on an empty state mints and records the Check", () => {
    const next = payForCheck(EMPTY_DINE_IN_IDS, "c1", counter());
    expect(next.pay).toEqual({ id: "id-1", method: null, checkId: "c1" });
  });

  it("payForCheck for the same Check keeps the id and its method", () => {
    const mint = counter();
    const opened = payForCheck(EMPTY_DINE_IN_IDS, "c1", mint);
    const paid = payId(opened, "CASH", mint).ids;
    const again = payForCheck(paid, "c1", mint);
    expect(again.pay).toEqual({ id: "id-2", method: "CASH", checkId: "c1" });
    expect(mint()).toBe("id-3");
  });

  it("payForCheck for another Check mints a new id and forgets the method", () => {
    const mint = counter();
    const paid = payId(payForCheck(EMPTY_DINE_IN_IDS, "c1", mint), "CASH", mint).ids;
    const next = payForCheck(paid, "c2", mint);
    expect(next.pay).toEqual({ id: "id-3", method: null, checkId: "c2" });
  });

  it("payForCheck with no Check mints once and keeps the id on a repeat", () => {
    const mint = counter();
    const a = payForCheck(EMPTY_DINE_IN_IDS, null, mint);
    expect(a.pay).toEqual({ id: "id-1", method: null, checkId: null });
    expect(payForCheck(a, null, mint).pay.id).toBe("id-1");
  });

  it("payId follows nextPayRequestId and leaves the Check alone", () => {
    const mint = counter();
    const opened = payForCheck(EMPTY_DINE_IN_IDS, "c1", mint);
    // the id minted on open is replaced by the first method's own id, as in the hook
    const cash = payId(opened, "CASH", mint);
    expect(cash.id).toBe("id-2");
    expect(cash.ids.pay).toEqual({ id: "id-2", method: "CASH", checkId: "c1" });
    const cashAgain = payId(cash.ids, "CASH", mint);
    expect(cashAgain.id).toBe("id-2");
    const qr = payId(cashAgain.ids, "MANUAL_QR", mint);
    expect(qr.id).toBe("id-3");
    expect(qr.ids.pay).toEqual({ id: "id-3", method: "MANUAL_QR", checkId: "c1" });
  });

  it("finishPayment clears pay and keeps commit and submit", () => {
    const ids: DineInIds = { commit: "c", submit: "s", pay: { id: "p", method: "CASH", checkId: "k" } };
    expect(finishPayment(ids)).toEqual({ commit: "c", submit: "s", pay: { id: null, method: null, checkId: null } });
  });

  it("sessionChanged equals the empty state", () => {
    expect(sessionChanged()).toEqual(EMPTY_DINE_IN_IDS);
  });
});
