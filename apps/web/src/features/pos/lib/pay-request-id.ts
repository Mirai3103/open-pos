import type { PaymentMethod } from "./payment-method";

/** The pay request id in hand and the method it was minted for. */
export interface PayRequestState {
  id: string | null;
  method: PaymentMethod | null;
}

/**
 * The pay request id to send for `method`. A retry of the same method keeps
 * its id, so a replay after a lost response reproduces the original outcome;
 * a different method (or no id yet) gets a fresh one, because the server
 * would otherwise answer one method's request with the other's
 * (REQUEST_CONFLICT) or replay it.
 */
export function nextPayRequestId(
  state: PayRequestState,
  method: PaymentMethod,
  mint: () => string,
): { id: string; method: PaymentMethod } {
  if (state.method === method && state.id) return { id: state.id, method };
  return { id: mint(), method };
}
