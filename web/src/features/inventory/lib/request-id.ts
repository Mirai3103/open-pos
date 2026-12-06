import { newRequestId } from "@/lib/command";

export interface PendingRequest {
  key: string;
  id: string;
}

/** Reuse the last attempt's request_id while the payload is the same, so a retry after a lost response replays instead of recording twice. A changed payload gets a fresh id. */
export function requestIdFor(last: PendingRequest | null, payload: unknown, fresh: () => string = newRequestId): PendingRequest {
  const key = JSON.stringify(payload);
  if (last?.key === key) return last;
  return { key, id: fresh() };
}

export interface AttemptClock<D> {
  draft: D;
  now: Date;
}

/** Keep the first attempt's clock while the draft is the same object, so a retry rebuilds the identical command (and so reuses its request_id). */
export function attemptClock<D>(last: AttemptClock<D> | null, draft: D, fresh: () => Date = () => new Date()): AttemptClock<D> {
  if (last?.draft === draft) return last;
  return { draft, now: fresh() };
}
