import { isConflictError } from "@/lib/unwrap";

export interface SurvivorRetry<T> {
  /** The Session the command finally ran on: `sessionId`, or its merge survivor. */
  sessionId: string;
  retried: boolean;
  value: T;
}

/**
 * Runs a command on `sessionId`. If the server refuses it with a 409 and the
 * Session turns out to have been merged by another terminal, follows the
 * merge and runs the command once more on the survivor, so a cashier's tap is
 * not lost. Every other outcome is the original error, and a failed retry
 * is not retried again. The retry is a new intent on another Session: `run`
 * must mint it a new request id.
 */
export async function runWithSurvivorRetry<T>(
  sessionId: string,
  run: (sessionId: string) => Promise<T>,
  followIfMerged: (sessionId: string) => Promise<string | null>,
): Promise<SurvivorRetry<T>> {
  try {
    return { sessionId, retried: false, value: await run(sessionId) };
  } catch (err) {
    if (!isConflictError(err)) throw err;
    const survivor = await followIfMerged(sessionId);
    if (!survivor) throw err;
    return { sessionId: survivor, retried: true, value: await run(survivor) };
  }
}
