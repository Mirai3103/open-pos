import type { Query, QueryClient } from "@tanstack/react-query";

export type ChangeTopic =
  | "sales"
  | "preparation"
  | "guest_orders"
  | "tables"
  | "shift"
  | "catalog"
  | "features";

export const ALL_TOPICS: readonly ChangeTopic[] = [
  "sales",
  "preparation",
  "guest_orders",
  "tables",
  "shift",
  "catalog",
  "features",
];

// Session list and detail only: a Completed Sale is immutable, so no deeper
// path under a Session is ever refreshed.
const SESSIONS = /^\/sales\/service-sessions(\/[^/]+)?$/;
// Commands write this one by hand (setQueryData). The availability toggle writes
// its own query too, but cancels that query's reads first.
const SESSION_DETAIL = /^\/sales\/service-sessions\/[^/]+$/;
const TABLE_MAP = /^\/tables\/overview$/;
const GUEST_INBOX = /^\/guest-orders\/inbox$/;
const KDS_QUEUE = /^\/preparation\/queue$/;
const CURRENT_SHIFT = /^\/shifts\/current$/;
const SHIFT_DETAIL = /^\/reports\/shifts\/[^/]+\/detail$/;
const FEATURES = /^\/features$/;
// Not the management reads (/catalog/menu/manage, /catalog/modifier-groups): the
// edit forms save the difference from them, so a refetch under an open form would
// write its old values back over another terminal's change.
const SELLABLE_MENU = /^\/catalog\/menu\/sellable$/;
const AVAILABILITY = /^\/catalog\/menu\/availability$/;

const TOPIC_QUERIES: Record<ChangeTopic, readonly RegExp[]> = {
  sales: [SESSIONS, TABLE_MAP, GUEST_INBOX, SHIFT_DETAIL],
  preparation: [KDS_QUEUE, SESSIONS, TABLE_MAP],
  guest_orders: [GUEST_INBOX, TABLE_MAP],
  // The KDS queue and the guest inbox name the Table.
  tables: [TABLE_MAP, SESSIONS, KDS_QUEUE, GUEST_INBOX],
  shift: [CURRENT_SHIFT, SHIFT_DETAIL],
  // A Session's draft shows its items' current name, price and availability.
  catalog: [SELLABLE_MENU, AVAILABILITY, SESSIONS],
  features: [FEATURES],
};

/** Whether a change on `topic` makes the query under `queryKey` stale. */
export function topicMatchesQuery(topic: string, queryKey: readonly unknown[]): boolean {
  const path = queryKey[0];
  if (typeof path !== "string" || !Object.hasOwn(TOPIC_QUERIES, topic)) return false;
  return TOPIC_QUERIES[topic as ChangeTopic].some((pattern) => pattern.test(path));
}

/**
 * Invalidates the queries behind changed topics. While a command is running in
 * this tab the topics are held, so a refetch cannot overwrite its fresh result,
 * and Session detail refetches already running when it starts are cancelled and
 * run after it. Other refetches finish: cancelling them would starve the KDS
 * while commands keep coming on a slow link.
 */
export function createChangeInvalidator(client: QueryClient): {
  invalidate(topics: readonly string[]): void;
  dispose(): void;
} {
  /** Signalled topics not yet refetched. */
  const pendingTopics = new Set<string>();
  /** Single queries owed another refetch. */
  const pendingQueries = new Set<Query>();
  /** Session detail refetches started here that may still be running. */
  const refetching = new Set<Query>();
  /** First loads a signal joined, to be read again once they land. */
  const firstLoads = new Set<Query>();
  let disposed = false;

  function flush() {
    if (disposed || client.isMutating() > 0) return;
    if (pendingTopics.size === 0 && pendingQueries.size === 0) return;
    const topics = [...pendingTopics];
    const owed = new Set(pendingQueries);
    pendingTopics.clear();
    pendingQueries.clear();

    const signalled = (query: Query) =>
      topics.some((topic) => topicMatchesQuery(topic, query.queryKey));
    const matching = new Set(
      client.getQueryCache().findAll({ predicate: (query) => owed.has(query) || signalled(query) }),
    );
    // A first load cannot be restarted: invalidating joins it, and its success
    // marks the query fresh although it may predate the change.
    const joined = [...matching].filter(
      (query) =>
        signalled(query) &&
        query.state.data === undefined &&
        query.state.fetchStatus === "fetching" &&
        !firstLoads.has(query),
    );
    for (const query of joined) firstLoads.add(query);

    const settled = client.invalidateQueries({ predicate: (query) => matching.has(query) });
    const started = [...matching].filter(
      (query) =>
        SESSION_DETAIL.test(String(query.queryKey[0])) &&
        query.state.data !== undefined &&
        query.state.fetchStatus === "fetching",
    );
    for (const query of started) refetching.add(query);

    void settled.then(() => {
      for (const query of started) {
        if (query.state.fetchStatus !== "fetching") refetching.delete(query);
      }
      for (const query of joined) {
        firstLoads.delete(query);
        // Reading a failed load again would hide its error behind a spinner.
        if (query.state.status === "success") pendingQueries.add(query);
      }
      flush();
    });
  }

  /** A refetch that predates a command could land after its result. */
  function yieldToCommand() {
    const stale = new Set(
      [...refetching].filter((query) => query.state.fetchStatus === "fetching"),
    );
    refetching.clear();
    if (stale.size === 0) return;
    for (const query of stale) pendingQueries.add(query);
    // Cancelling reverts to the latest data, including any written by hand.
    void client.cancelQueries({ predicate: (query) => stale.has(query) });
  }

  const unsubscribe = client.getMutationCache().subscribe((event) => {
    // Notifications arrive a tick late, so the command may already be over:
    // react to its start itself, not to whether it is still running.
    if (event.type === "updated" && event.action.type === "pending") yieldToCommand();
    flush();
  });

  return {
    invalidate(topics) {
      if (disposed) return;
      for (const topic of topics) pendingTopics.add(topic);
      flush();
    },
    dispose() {
      disposed = true;
      unsubscribe();
      pendingTopics.clear();
      pendingQueries.clear();
      refetching.clear();
      firstLoads.clear();
    },
  };
}
