import type { Query, QueryClient } from "@tanstack/react-query";
import {
  getGetCatalogMenuAvailabilityQueryKey,
  getGetCatalogMenuSellableQueryKey,
} from "@/api/generated/endpoints/catalog/catalog";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { getGetGuestOrdersInboxQueryKey } from "@/api/generated/endpoints/guest-orders/guest-orders";
import { getGetPreparationQueueQueryKey } from "@/api/generated/endpoints/preparation/preparation";
import { getGetReportsShiftsShiftIdDetailQueryKey } from "@/api/generated/endpoints/reports/reports";
import {
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import { getGetShiftsCurrentQueryKey } from "@/api/generated/endpoints/shifts/shifts";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import { ApiError } from "@/lib/unwrap";
import type { SessionState } from "@/stores/use-session-store";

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

export interface ChangeSignal {
  cursor: string;
  topics: string[];
  reset: boolean;
}

export interface ChangeContext {
  session: SessionState;
  token: string | null;
  serverUrl: string | null;
  visible: boolean;
}

export interface ChangeSyncDeps {
  queryClient: QueryClient;
  /** Injected adapter for GET /changes. */
  fetchChanges(cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal>;
  setHealthy(healthy: boolean): void;
  /** Reads the session after transport recovery has resolved any 403 probe. */
  isSessionUsable(): boolean;
  /** Test seam for waiting between requests; defaults to an abortable timer. */
  sleep?(ms: number, signal: AbortSignal): Promise<void>;
}

export interface ChangeSync {
  updateContext(context: ChangeContext): void;
  dispose(): void;
}

export interface ChangeInvalidator {
  invalidate(topics: readonly string[]): void;
  dispose(): void;
}

/** Keeps a busy rush, when every request answers at once, from flooding the server. */
const PAUSE_MS = 200;
const RETRY_MS = [1_000, 2_000, 5_000, 10_000];
/** A server without /changes will not gain it until it is upgraded. */
const OLD_SERVER_RETRY_MS = 60_000;

type PathMatcher = (path: string) => boolean;

/** Matches the exact route a parameterless Orval query-key factory produces. */
function exactPath(factory: () => readonly unknown[]): PathMatcher {
  const path = factory()[0];
  if (typeof path !== "string") throw new Error("Query key must start with a path");
  return (candidate) => candidate === path;
}

/**
 * Matches one non-empty path segment where an Orval factory inserts an id. The
 * placeholder travels through the real factory, so Orval owns the URL template.
 */
function segmentPath(factory: (id: string) => readonly unknown[]): PathMatcher {
  const template = factory(":id")[0];
  if (typeof template !== "string") throw new Error("Query key must start with a path");
  const parts = template.split(":id");
  if (parts.length !== 2) throw new Error(`Expected one :id segment in ${template}`);
  const [prefix, suffix] = parts;
  if (prefix === undefined || suffix === undefined) {
    throw new Error(`Expected one :id segment in ${template}`);
  }
  return (path) => {
    if (path.length <= prefix.length + suffix.length) return false;
    if (!path.startsWith(prefix) || !path.endsWith(suffix)) return false;
    return !path.slice(prefix.length, path.length - suffix.length).includes("/");
  };
}

// Session list and detail only: a Completed Sale is immutable, so no deeper
// path under a Session is ever refreshed.
const SESSION_LIST = exactPath(getGetSalesServiceSessionsQueryKey);
const SESSION_DETAIL = segmentPath(getGetSalesServiceSessionsIdQueryKey);
const SESSIONS: PathMatcher = (path) => SESSION_LIST(path) || SESSION_DETAIL(path);
const TABLE_MAP = exactPath(getGetTablesOverviewQueryKey);
const GUEST_INBOX = exactPath(getGetGuestOrdersInboxQueryKey);
const KDS_QUEUE = exactPath(getGetPreparationQueueQueryKey);
const CURRENT_SHIFT = exactPath(getGetShiftsCurrentQueryKey);
const SHIFT_DETAIL = segmentPath(getGetReportsShiftsShiftIdDetailQueryKey);
const FEATURES = exactPath(getGetFeaturesQueryKey);
// Not the management reads (/catalog/menu/manage, /catalog/modifier-groups): the
// edit forms save the difference from them, so a refetch under an open form would
// write its old values back over another terminal's change.
const SELLABLE_MENU = exactPath(getGetCatalogMenuSellableQueryKey);
const AVAILABILITY = exactPath(getGetCatalogMenuAvailabilityQueryKey);

const TOPIC_QUERIES: Record<ChangeTopic, readonly PathMatcher[]> = {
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
  return TOPIC_QUERIES[topic as ChangeTopic].some((matches) => matches(path));
}

/**
 * Invalidates the queries behind changed topics. While a command is running in
 * this tab the topics are held, so a refetch cannot overwrite its fresh result,
 * and Session detail refetches already running when it starts are cancelled and
 * run after it. Other refetches finish: cancelling them would starve the KDS
 * while commands keep coming on a slow link.
 */
export function createChangeInvalidator(client: QueryClient): ChangeInvalidator {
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
        typeof query.queryKey[0] === "string" &&
        SESSION_DETAIL(query.queryKey[0]) &&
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

function sleepFor(ms: number, signal: AbortSignal): Promise<void> {
  if (signal.aborted) return Promise.resolve();
  const { promise, resolve } = Promise.withResolvers<void>();
  let timer: ReturnType<typeof setTimeout>;
  const wake = () => {
    clearTimeout(timer);
    signal.removeEventListener("abort", wake);
    resolve();
  };
  timer = setTimeout(wake, ms);
  signal.addEventListener("abort", wake);
  return promise;
}

/**
 * Keeps this tab's queries current with what other terminals commit (ADR-079,
 * ADR-080). The controller owns one long-poll loop, the cursor and invalidator
 * of the current session scope, and applies each context snapshot.
 */
export function createChangeSync(deps: ChangeSyncDeps): ChangeSync {
  const { queryClient } = deps;
  const sleep = deps.sleep ?? sleepFor;
  let disposed = false;
  let scope: string | null = null;
  let cursor: string | undefined;
  let invalidator: ChangeInvalidator | null = null;
  let session: SessionState | null = null;
  let visible = false;
  let running: AbortController | null = null;

  function stopLoop() {
    running?.abort();
    running = null;
  }

  async function run(signal: AbortSignal) {
    let failures = 0;
    const backoff = () => RETRY_MS[Math.min(failures++, RETRY_MS.length - 1)];

    while (!signal.aborted) {
      let delay = PAUSE_MS;
      try {
        const change = await deps.fetchChanges(cursor, signal);
        if (signal.aborted) return;
        failures = 0;
        cursor = change.cursor || undefined;
        deps.setHealthy(true);
        if (change.reset) invalidator?.invalidate(ALL_TOPICS);
        else if (change.topics.length > 0) invalidator?.invalidate(change.topics);
      } catch (error) {
        // A deliberate abort says nothing about the server's health.
        if (signal.aborted) return;
        deps.setHealthy(false);
        const status = error instanceof ApiError ? error.status : 0;
        if (status === 401) return;
        if (status === 403 && !deps.isSessionUsable()) return;
        delay = status === 404 ? OLD_SERVER_RETRY_MS : backoff();
      }
      await sleep(delay, signal);
    }
  }

  function startLoop() {
    if (running !== null || disposed) return;
    const controller = new AbortController();
    running = controller;
    void run(controller.signal).finally(() => {
      if (running === controller) running = null;
    });
  }

  return {
    updateContext(next) {
      if (disposed) return;
      const nextScope = JSON.stringify([next.token, next.serverUrl]);
      const scopeChanged = nextScope !== scope;
      const hadScope = scope !== null;
      const sessionChanged = next.session !== session;

      if (scopeChanged) {
        stopLoop();
        invalidator?.dispose();
        cursor = undefined;
        invalidator = createChangeInvalidator(queryClient);
        scope = nextScope;
      }

      const unhealthy =
        (scopeChanged && hadScope) || (sessionChanged && next.session !== "authenticated");
      if (unhealthy) deps.setHealthy(false);

      session = next.session;
      visible = next.visible;

      if (session === "authenticated" && visible) startLoop();
      else stopLoop();
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      stopLoop();
      invalidator?.dispose();
      invalidator = null;
      cursor = undefined;
      scope = null;
      deps.setHealthy(false);
    },
  };
}
