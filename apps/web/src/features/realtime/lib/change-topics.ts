import type { QueryClient } from "@tanstack/react-query";

export type ChangeTopic = "sales" | "preparation" | "guest_orders" | "tables" | "shift";

export const ALL_TOPICS: readonly ChangeTopic[] = [
  "sales",
  "preparation",
  "guest_orders",
  "tables",
  "shift",
];

// Session list and detail only: a Completed Sale is immutable, so no deeper
// path under a Session is ever refreshed.
const SESSIONS = /^\/sales\/service-sessions(\/[^/]+)?$/;
const TABLE_MAP = /^\/tables\/overview$/;
const GUEST_INBOX = /^\/guest-orders\/inbox$/;
const KDS_QUEUE = /^\/preparation\/queue$/;
const CURRENT_SHIFT = /^\/shifts\/current$/;

const TOPIC_QUERIES: Record<ChangeTopic, readonly RegExp[]> = {
  sales: [SESSIONS, TABLE_MAP, GUEST_INBOX],
  preparation: [KDS_QUEUE, SESSIONS, TABLE_MAP],
  guest_orders: [GUEST_INBOX, TABLE_MAP],
  tables: [TABLE_MAP, SESSIONS],
  shift: [CURRENT_SHIFT],
};

/** Whether a change on `topic` makes the query under `queryKey` stale. */
export function topicMatchesQuery(topic: string, queryKey: readonly unknown[]): boolean {
  const path = queryKey[0];
  if (typeof path !== "string" || !Object.hasOwn(TOPIC_QUERIES, topic)) return false;
  return TOPIC_QUERIES[topic as ChangeTopic].some((pattern) => pattern.test(path));
}

/**
 * Invalidates the queries behind changed topics. While a command is running in
 * this tab the topics are held, so a refetch cannot overwrite its fresh result.
 */
export function createChangeInvalidator(client: QueryClient): {
  invalidate(topics: readonly string[]): void;
  dispose(): void;
} {
  const pending = new Set<string>();
  let unsubscribe: (() => void) | undefined;

  function stopWaiting() {
    unsubscribe?.();
    unsubscribe = undefined;
  }

  function flush() {
    if (client.isMutating() > 0) {
      unsubscribe ??= client.getMutationCache().subscribe(flush);
      return;
    }
    stopWaiting();
    if (pending.size === 0) return;
    const topics = [...pending];
    pending.clear();
    void client.invalidateQueries({
      predicate: (query) => topics.some((topic) => topicMatchesQuery(topic, query.queryKey)),
    });
  }

  return {
    invalidate(topics) {
      for (const topic of topics) pending.add(topic);
      flush();
    },
    dispose() {
      stopWaiting();
      pending.clear();
    },
  };
}
