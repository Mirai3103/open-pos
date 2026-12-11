export interface AttemptClock<D> {
  draft: D;
  now: Date;
}

/** Keep the first attempt's clock while the draft is the same object, so a retry rebuilds the identical command (and so reuses its request_id). */
export function attemptClock<D>(last: AttemptClock<D> | null, draft: D, fresh: () => Date = () => new Date()): AttemptClock<D> {
  if (last?.draft === draft) return last;
  return { draft, now: fresh() };
}
