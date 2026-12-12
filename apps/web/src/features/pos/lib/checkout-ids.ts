import type { PaymentMethod } from "./payment-method";
import { nextPayRequestId, type PayRequestState } from "./pay-request-id";

/**
 * The request ids takeaway checkout holds, one per intent. Each is retained
 * across retries so a replay after a lost response reproduces the original
 * outcome instead of charging or submitting twice.
 */
export interface CheckoutIds {
  /** The draft commit, minted when the payment dialog opens. */
  commit: string | null;
  /** The send-to-bar submit; kept until it lands. */
  submit: string | null;
  /** The pay request and the method it was minted for. */
  pay: PayRequestState;
}

export const EMPTY_CHECKOUT_IDS: CheckoutIds = { commit: null, submit: null, pay: { id: null, method: null } };

/** The payment dialog opened: the commit id is minted once and kept. */
export function openPayment(ids: CheckoutIds, mint: () => string): CheckoutIds {
  return { ...ids, commit: ids.commit ?? mint() };
}

/** The pay id for `method`; a retry of the same method keeps its id. */
export function payId(ids: CheckoutIds, method: PaymentMethod, mint: () => string): { ids: CheckoutIds; id: string } {
  const next = nextPayRequestId(ids.pay, method, mint);
  return { ids: { ...ids, pay: next }, id: next.id };
}

/** The submit id; kept across failed attempts until submitDone. */
export function submitId(ids: CheckoutIds, mint: () => string): { ids: CheckoutIds; id: string } {
  const id = ids.submit ?? mint();
  return { ids: { ...ids, submit: id }, id };
}

/** The submit landed (or was already done): the next one is a new intent. */
export function submitDone(ids: CheckoutIds): CheckoutIds {
  return { ...ids, submit: null };
}

/** The payment dialog is dismissed: commit and pay ids go, an unlanded submit stays. */
export function finishPayment(ids: CheckoutIds): CheckoutIds {
  return { ...ids, commit: null, pay: EMPTY_CHECKOUT_IDS.pay };
}

/** The next customer starts from nothing. */
export function nextCustomer(): CheckoutIds {
  return EMPTY_CHECKOUT_IDS;
}

/**
 * Another Session carries other work: every id is forgotten. A commit or pay
 * id kept from an abandoned (Hủy đơn) or merged Session would be replayed
 * against the next one and answer REQUEST_CONFLICT.
 */
export function sessionChanged(_ids: CheckoutIds): CheckoutIds {
  return EMPTY_CHECKOUT_IDS;
}
