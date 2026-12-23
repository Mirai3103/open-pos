import { ApiError } from "@/lib/unwrap";
import { ALL_TOPICS } from "./change-topics";

/** Keeps a busy rush, when every request answers at once, from flooding the server. */
const PAUSE_MS = 200;
const RETRY_MS = [1_000, 2_000, 5_000, 10_000];
/** A server without /changes will not gain it until it is upgraded. */
const OLD_SERVER_RETRY_MS = 60_000;

export interface ChangeSignal {
  cursor: string;
  topics: string[];
  reset: boolean;
}

export interface ChangeLoopDeps {
  fetchChanges(cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal>;
  onTopics(topics: readonly string[]): void;
  setHealthy(healthy: boolean): void;
  /** Resolves true when the session can no longer be used. */
  resolveForbidden(error: ApiError): Promise<boolean>;
  sleep(ms: number, signal: AbortSignal): Promise<void>;
  cursor: { current: string | undefined };
}

/**
 * Long-polls for changes until `signal` aborts or the session stops being
 * usable. A failed request keeps the cursor, so the next one catches up.
 */
export async function runChangeLoop(deps: ChangeLoopDeps, signal: AbortSignal): Promise<void> {
  let failures = 0;
  const backoff = () => RETRY_MS[Math.min(failures++, RETRY_MS.length - 1)];

  while (!signal.aborted) {
    let delay = PAUSE_MS;
    try {
      const change = await deps.fetchChanges(deps.cursor.current, signal);
      if (signal.aborted) return;
      failures = 0;
      deps.cursor.current = change.cursor || undefined;
      deps.setHealthy(true);
      if (change.reset) deps.onTopics(ALL_TOPICS);
      else if (change.topics.length > 0) deps.onTopics(change.topics);
    } catch (error) {
      // A deliberate abort says nothing about the server's health.
      if (signal.aborted) return;
      deps.setHealthy(false);
      const status = error instanceof ApiError ? error.status : 0;
      if (status === 401) return;
      if (status === 403 && (await deps.resolveForbidden(error as ApiError))) return;
      delay = status === 404 ? OLD_SERVER_RETRY_MS : backoff();
    }
    await deps.sleep(delay, signal);
  }
}
