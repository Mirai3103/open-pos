import type { PaymentMethod } from "./payment-method";
import { nextPayRequestId, type PayRequestState } from "./pay-request-id";

/**
 * The request ids a seated party's flow holds, one per intent, kept across
 * retries so a replay after a lost response reproduces the original outcome
 * instead of duplicating it.
 */
export interface DineInIds {
  /** The draft commit of the round being sent. */
  commit: string | null;
  /** The submit of the round being sent. */
  submit: string | null;
  /**
   * The pay request, the method it was minted for, and the Check it belongs
   * to: a different Check (a new one, or the same id settled and reopened)
   * needs a fresh id so a stale one never collides with an unrelated payment.
   */
  pay: PayRequestState & { checkId: string | null };
}

export const EMPTY_DINE_IN_IDS: DineInIds = {
  commit: null,
  submit: null,
  pay: { id: null, method: null, checkId: null },
};

/** The commit id of the round being sent; minted once, kept until commitDone. */
export function commitId(ids: DineInIds, mint: () => string): { ids: DineInIds; id: string } {
  const id = ids.commit ?? mint();
  return { ids: { ...ids, commit: id }, id };
}

/** The commit landed: the round's submit is now the only thing left to retry. */
export function commitDone(ids: DineInIds): DineInIds {
  return { ...ids, commit: null };
}

/** The submit id of the round being sent; minted once, kept until submitDone. */
export function submitId(ids: DineInIds, mint: () => string): { ids: DineInIds; id: string } {
  const id = ids.submit ?? mint();
  return { ids: { ...ids, submit: id }, id };
}

/** The submit landed (or was already done). */
export function submitDone(ids: DineInIds): DineInIds {
  return { ...ids, submit: null };
}

/**
 * A send failed. A draft failure sends the cashier back to fix the draft,
 * which is a new intent, so the commit id goes. Anything else is retried with
 * the ids it already holds, and an already-done refusal changes nothing.
 */
export function sendFailed(ids: DineInIds, kind: "draft" | "done" | "retry"): DineInIds {
  return kind === "draft" ? { ...ids, commit: null } : ids;
}

/**
 * Pins the pay request id to `checkId`. A different Check mints a fresh id
 * and forgets the method; the same Check keeps the id it has (minting only
 * when none exists yet).
 */
export function payForCheck(ids: DineInIds, checkId: string | null, mint: () => string): DineInIds {
  if (ids.pay.checkId !== checkId) return { ...ids, pay: { id: mint(), method: null, checkId } };
  return { ...ids, pay: { ...ids.pay, id: ids.pay.id ?? mint() } };
}

/** The pay id for `method`; a retry of the same method keeps its id. */
export function payId(ids: DineInIds, method: PaymentMethod, mint: () => string): { ids: DineInIds; id: string } {
  const next = nextPayRequestId(ids.pay, method, mint);
  return { ids: { ...ids, pay: { ...ids.pay, id: next.id, method: next.method } }, id: next.id };
}

/** The payment dialog is dismissed: the pay ids go, commit and submit stay. */
export function finishPayment(ids: DineInIds): DineInIds {
  return { ...ids, pay: EMPTY_DINE_IN_IDS.pay };
}

/** Another Session carries other intents: nothing carries over. */
export function sessionChanged(): DineInIds {
  return EMPTY_DINE_IN_IDS;
}
