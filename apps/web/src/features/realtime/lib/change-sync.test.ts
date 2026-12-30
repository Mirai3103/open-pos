import { describe, expect, it } from "bun:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import {
  getGetCatalogMenuAvailabilityQueryKey,
  getGetCatalogMenuManageQueryKey,
  getGetCatalogMenuSellableQueryKey,
  getGetCatalogModifierGroupsQueryKey,
} from "@/api/generated/endpoints/catalog/catalog";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { getGetGuestOrdersInboxQueryKey } from "@/api/generated/endpoints/guest-orders/guest-orders";
import { getGetPreparationQueueQueryKey } from "@/api/generated/endpoints/preparation/preparation";
import {
  getGetReportsShiftsShiftIdDetailQueryKey,
  getGetReportsShiftsShiftIdHandoverQueryKey,
} from "@/api/generated/endpoints/reports/reports";
import {
  getGetSalesServiceSessionsIdCompletedSaleQueryKey,
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import { getGetShiftsCurrentQueryKey, getGetShiftsQueryKey } from "@/api/generated/endpoints/shifts/shifts";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import { ApiError } from "@/lib/unwrap";
import {
  ALL_TOPICS,
  createChangeInvalidator,
  createChangeSync,
  topicMatchesQuery,
  type ChangeContext,
  type ChangeSignal,
} from "./change-sync";

const cases: [readonly unknown[], string[]][] = [
  [getGetSalesServiceSessionsQueryKey(), ["sales", "preparation", "tables", "catalog"]],
  [getGetSalesServiceSessionsIdQueryKey("abc"), ["sales", "preparation", "tables", "catalog"]],
  [getGetSalesServiceSessionsIdCompletedSaleQueryKey("abc"), []],
  [getGetTablesOverviewQueryKey(), ["sales", "preparation", "guest_orders", "tables"]],
  [getGetGuestOrdersInboxQueryKey(), ["sales", "guest_orders", "tables"]],
  [getGetPreparationQueueQueryKey(), ["preparation", "tables"]],
  [getGetShiftsCurrentQueryKey(), ["shift"]],
  [getGetShiftsQueryKey(), []],
  [getGetFeaturesQueryKey(), ["features"]],
  [getGetReportsShiftsShiftIdDetailQueryKey("abc-123"), ["sales", "shift"]],
  [getGetReportsShiftsShiftIdHandoverQueryKey("abc-123"), []],
  [getGetCatalogMenuSellableQueryKey(), ["catalog"]],
  [getGetCatalogMenuAvailabilityQueryKey(), ["catalog"]],
  // The catalog admin forms diff against these, so no signal refreshes them.
  [getGetCatalogMenuManageQueryKey(), []],
  [getGetCatalogModifierGroupsQueryKey(), []],
];

describe("topicMatchesQuery", () => {
  it.each(cases)("maps %p", (key, expected) => {
    expect(ALL_TOPICS.filter((topic) => topicMatchesQuery(topic, key))).toEqual(
      ALL_TOPICS.filter((topic) => expected.includes(topic)),
    );
  });

  it("matches nothing for an unknown topic", () => {
    for (const [key] of cases) expect(topicMatchesQuery("inventory", key)).toBe(false);
  });

  it("matches features and shift detail query keys for blind count realtime invalidation", () => {
    expect(topicMatchesQuery("features", ["/features"])).toBe(true);
    expect(topicMatchesQuery("sales", ["/reports/shifts/abc-123/detail"])).toBe(true);
    expect(topicMatchesQuery("shift", ["/reports/shifts/abc-123/detail"])).toBe(true);
    expect(topicMatchesQuery("sales", ["/reports/shifts/abc-123/handover"])).toBe(false);
    expect(topicMatchesQuery("shift", ["/reports/shifts/abc-123/handover"])).toBe(false);
  });

  it("requires exactly one non-empty dynamic segment", () => {
    expect(topicMatchesQuery("sales", ["/sales/service-sessions/a/b"])).toBe(false);
    expect(topicMatchesQuery("sales", ["/sales/service-sessions/"])).toBe(false);
    expect(topicMatchesQuery("shift", ["/reports/shifts//detail"])).toBe(false);
    expect(topicMatchesQuery("shift", ["/reports/shifts/a/b/detail"])).toBe(false);
  });
});

/** Lets TanStack Query deliver its scheduled cache notifications. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 10));

function setup() {
  const client = new QueryClient();
  const shift = getGetShiftsCurrentQueryKey();
  const inbox = getGetGuestOrdersInboxQueryKey();
  client.setQueryData(shift, {});
  client.setQueryData(inbox, {});
  const invalidated = (key: readonly unknown[]) => client.getQueryState(key)?.isInvalidated;

  /** Starts a mutation that stays pending until it is succeeded or failed. */
  function startMutation() {
    const gate = Promise.withResolvers<void>();
    const mutation = client.getMutationCache().build(client, { mutationFn: () => gate.promise });
    const done = mutation.execute(undefined).catch(() => {});
    return {
      succeed: async () => {
        gate.resolve();
        await done;
        await settle();
      },
      fail: async () => {
        gate.reject(new Error("refused"));
        await done;
        await settle();
      },
    };
  }

  return { invalidator: createChangeInvalidator(client), shift, inbox, invalidated, startMutation };
}

describe("createChangeInvalidator", () => {
  it("invalidates the mapped queries at once when no command is running", () => {
    const { invalidator, shift, inbox, invalidated } = setup();

    invalidator.invalidate(["shift"]);

    expect(invalidated(shift)).toBe(true);
    expect(invalidated(inbox)).toBe(false);
  });

  it.each(["succeed", "fail"] as const)(
    "holds and merges topics while a command runs, until it is done (%s)",
    async (outcome) => {
      const { invalidator, shift, inbox, invalidated, startMutation } = setup();
      const command = startMutation();

      invalidator.invalidate(["sales"]);
      invalidator.invalidate(["shift"]);
      await settle();
      expect(invalidated(shift)).toBe(false);
      expect(invalidated(inbox)).toBe(false);

      await command[outcome]();

      expect(invalidated(shift)).toBe(true);
      expect(invalidated(inbox)).toBe(true);
    },
  );

  it("drops held topics once disposed", async () => {
    const { invalidator, shift, invalidated, startMutation } = setup();
    const command = startMutation();
    invalidator.invalidate(["shift"]);

    invalidator.dispose();
    await command.succeed();

    expect(invalidated(shift)).toBe(false);
  });
});

/** A query on screen whose every request the test answers by hand. */
function watch(client: QueryClient, queryKey: readonly unknown[]) {
  const requests: PromiseWithResolvers<string>[] = [];
  /** Every value the screen showed, in order. */
  const shown: string[] = [];
  const observer = new QueryObserver<string>(client, {
    queryKey,
    queryFn: () => {
      const request = Promise.withResolvers<string>();
      requests.push(request);
      return request.promise;
    },
    retry: false,
    staleTime: Infinity,
  });
  observer.subscribe(({ data }) => {
    if (data !== undefined && shown.at(-1) !== data) shown.push(data);
  });

  return {
    requests,
    shown,
    refetch: () => void observer.refetch(),
    data: () => client.getQueryData<string>(queryKey),
    state: () => client.getQueryState(queryKey),
    async answer(index: number, value: string) {
      requests[index]?.resolve(value);
      await settle();
    },
    async refuse(index: number) {
      requests[index]?.reject(new Error("offline"));
      await settle();
    },
  };
}

function command(client: QueryClient, mutationFn?: () => Promise<void>) {
  const gate = Promise.withResolvers<void>();
  const mutation = client.getMutationCache().build(client, {
    mutationFn: mutationFn ?? (() => gate.promise),
  });
  const done = mutation.execute(undefined);
  return {
    done,
    async succeed() {
      gate.resolve();
      await done;
      await settle();
    },
  };
}

function screen(queryKey: readonly unknown[]) {
  const client = new QueryClient();
  const query = watch(client, queryKey);
  return { client, query, invalidator: createChangeInvalidator(client) };
}

describe("a signal during a first load", () => {
  const queue = getGetPreparationQueueQueryKey();

  it("reads again once the first load lands, and only once", async () => {
    const { query, invalidator } = screen(queue);

    invalidator.invalidate(["preparation"]);
    await query.answer(0, "before the change");
    expect(query.requests).toHaveLength(2);

    await query.answer(1, "after the change");
    expect(query.data()).toBe("after the change");
    expect(query.requests).toHaveLength(2);
  });

  it("keeps a failed first load's error on screen", async () => {
    const { query, invalidator } = screen(queue);

    invalidator.invalidate(["preparation"]);
    await query.refuse(0);

    expect(query.requests).toHaveLength(1);
    expect(query.state()?.status).toBe("error");
  });

  it("reaches the error state although signals keep arriving", async () => {
    const { query, invalidator } = screen(queue);

    for (let attempt = 0; attempt < 3; attempt++) invalidator.invalidate(["preparation"]);
    await query.refuse(0);
    expect(query.state()?.status).toBe("error");
    expect(query.requests).toHaveLength(1);

    // A later signal reads it again, and that failure lands too.
    invalidator.invalidate(["preparation"]);
    invalidator.invalidate(["preparation"]);
    await query.refuse(1);
    expect(query.state()?.status).toBe("error");
    expect(query.requests).toHaveLength(2);
  });

  it("holds the second read while a command runs", async () => {
    const { client, query, invalidator } = screen(queue);
    invalidator.invalidate(["preparation"]);
    const running = command(client);
    await settle();

    await query.answer(0, "before the change");
    expect(query.requests).toHaveLength(1);

    await running.succeed();
    expect(query.requests).toHaveLength(2);
  });

  it("covers a signal held by a command", async () => {
    const { client, query, invalidator } = screen(queue);
    const running = command(client);
    invalidator.invalidate(["preparation"]);
    await running.succeed();

    await query.answer(0, "before the change");

    expect(query.requests).toHaveLength(2);
  });

  it("reads nothing more once disposed", async () => {
    const { query, invalidator } = screen(queue);
    invalidator.invalidate(["preparation"]);
    await query.answer(0, "first");
    expect(query.requests).toHaveLength(2);

    const late = screen(queue);
    late.invalidator.invalidate(["preparation"]);
    late.invalidator.dispose();
    await late.query.answer(0, "first");
    expect(late.query.requests).toHaveLength(1);
  });
});

describe("a command starting during a signal refetch", () => {
  const detail = getGetSalesServiceSessionsIdQueryKey("abc");

  /** A screen showing "v1" with a signal refetch still running. */
  async function refetching() {
    const set = screen(detail);
    await set.query.answer(0, "v1");
    set.invalidator.invalidate(["sales"]);
    expect(set.query.requests).toHaveLength(2);
    return set;
  }

  it("never puts older data back over the command's result", async () => {
    const { client, query } = await refetching();

    const running = command(client);
    await settle();
    expect(query.data()).toBe("v1");
    expect(query.state()?.status).toBe("success");
    await running.succeed();
    client.setQueryData(detail, "v2");
    await query.answer(1, "v1");

    expect(query.data()).toBe("v2");
    expect(query.shown).toEqual(["v1", "v2"]);
  });

  it("holds even when the command finishes at once", async () => {
    const { client, query } = await refetching();

    await command(client, async () => {}).done;
    client.setQueryData(detail, "v2");
    await settle();
    await query.answer(1, "v1");

    expect(query.shown).toEqual(["v1", "v2"]);
  });

  it("runs the cancelled refetch again, once, when commands are done", async () => {
    const { client, query } = await refetching();

    const first = command(client);
    const second = command(client);
    await settle();
    await first.succeed();
    expect(query.requests).toHaveLength(2);
    await second.succeed();
    expect(query.requests).toHaveLength(3);

    await query.answer(2, "v2");
    expect(query.data()).toBe("v2");
    expect(query.requests).toHaveLength(3);
  });

  it("lets a KDS queue refetch finish and cancels only the Session detail", async () => {
    const { client, query, invalidator } = await refetching();
    const kds = watch(client, getGetPreparationQueueQueryKey());
    await kds.answer(0, "queue v1");
    invalidator.invalidate(["preparation"]);
    expect(kds.requests).toHaveLength(2);
    const detailReads = query.requests.length;

    const running = command(client);
    await settle();
    await kds.answer(1, "queue v2");
    expect(kds.data()).toBe("queue v2");
    await query.answer(detailReads - 1, "v1 again");
    expect(query.data()).toBe("v1");

    await running.succeed();
    expect(query.requests).toHaveLength(detailReads + 1);
    expect(kds.requests).toHaveLength(2);
  });

  it("leaves refetches it did not start", async () => {
    const { client, query } = await refetching();
    const other = watch(client, getGetShiftsCurrentQueryKey());
    await other.answer(0, "shift v1");
    other.refetch();

    const running = command(client);
    await settle();
    await other.answer(1, "shift v2");
    await running.succeed();

    expect(other.data()).toBe("shift v2");
    expect(other.requests).toHaveLength(2);
    expect(query.requests).toHaveLength(3);
  });
});

const AUTH: ChangeContext = {
  session: "authenticated",
  token: "token-a",
  serverUrl: "http://cafe:8080",
  visible: true,
};

const signalOf = (cursor: string, topics: string[] = [], reset = false): ChangeSignal => ({
  cursor,
  topics,
  reset,
});

const canceled = () => new ApiError(0, "NETWORK_ERROR", "canceled");

/** A request that stays open until the loop aborts it, like a cancelled long poll. */
function pending(signal: AbortSignal): Promise<ChangeSignal> {
  const { promise, reject } = Promise.withResolvers<ChangeSignal>();
  const abort = () => reject(canceled());
  if (signal.aborted) abort();
  else signal.addEventListener("abort", abort, { once: true });
  return promise;
}

type Reply = ChangeSignal | ((signal: AbortSignal) => Promise<ChangeSignal>);

/** Scripted fetch adapter: replies in order, then parks until aborted. */
function makeFetch(replies: Reply[]) {
  const requests: { cursor: string | undefined; signal: AbortSignal }[] = [];
  const fetchChanges = (cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal> => {
    requests.push({ cursor, signal });
    const reply = replies[requests.length - 1];
    if (reply === undefined) return pending(signal);
    return typeof reply === "function" ? reply(signal) : Promise.resolve(reply);
  };
  return { fetchChanges, requests };
}

type ScriptStep = ChangeSignal | number;

/**
 * Runs the loop over scripted results: a signal resolves, a number rejects with
 * that HTTP status. The loop parks (or stops) when the script runs out.
 */
async function runScript(steps: ScriptStep[], options: { unusable?: boolean } = {}) {
  const client = new QueryClient();
  const cursors: (string | undefined)[] = [];
  const sleeps: number[] = [];
  const health: boolean[] = [];
  const controller = createChangeSync({
    queryClient: client,
    fetchChanges: (cursor, signal) => {
      cursors.push(cursor);
      const step = steps.shift();
      if (step === undefined) return pending(signal);
      if (typeof step === "number") {
        return Promise.reject(new ApiError(step, "UNKNOWN", "failed"));
      }
      return Promise.resolve(step);
    },
    setHealthy: (healthy) => health.push(healthy),
    isSessionUsable: () => options.unusable !== true,
    sleep: async (ms) => {
      sleeps.push(ms);
    },
  });
  controller.updateContext(AUTH);
  await settle();
  const snapshot = { cursors: [...cursors], sleeps: [...sleeps], health: [...health] };
  controller.dispose();
  return snapshot;
}

describe("change sync loop", () => {
  it("passes the cursor on and pauses 200 ms", async () => {
    const result = await runScript([signalOf("b.1", ["sales"]), signalOf("b.2", ["shift"])]);

    expect(result.cursors).toEqual([undefined, "b.1", "b.2"]);
    expect(result.sleeps).toEqual([200, 200]);
    expect(result.health).toEqual([true, true]);
  });

  it("backs off and keeps the cursor", async () => {
    const result = await runScript([signalOf("b.1"), 0, 0, 0, 0, 0, signalOf("b.2"), 503]);

    expect(result.sleeps).toEqual([200, 1000, 2000, 5000, 10000, 10000, 200, 1000]);
    expect(result.cursors.slice(1, 7)).toEqual(["b.1", "b.1", "b.1", "b.1", "b.1", "b.1"]);
    expect(result.health).toEqual([true, false, false, false, false, false, true, false]);
  });

  it("waits a minute for an older server", async () => {
    const result = await runScript([404]);

    expect(result.sleeps).toEqual([60000]);
    expect(result.health).toEqual([false]);
  });

  it("stops on 401", async () => {
    const result = await runScript([401, signalOf("b.1")]);

    expect(result.cursors).toHaveLength(1);
    expect(result.sleeps).toEqual([]);
    expect(result.health).toEqual([false]);
  });

  it("stops on 403 when the session is unusable", async () => {
    const result = await runScript([403, signalOf("b.1")], { unusable: true });

    expect(result.cursors).toHaveLength(1);
    expect(result.sleeps).toEqual([]);
    expect(result.health).toEqual([false]);
  });

  it("retries a 403 while the session is still usable", async () => {
    const result = await runScript([403, signalOf("b.1")]);

    expect(result.sleeps).toEqual([1000, 200]);
    expect(result.health).toEqual([false, true]);
  });

  it("stops quietly when a request is aborted", async () => {
    const client = new QueryClient();
    const health: boolean[] = [];
    const sleeps: number[] = [];
    const requests: AbortSignal[] = [];
    const controller = createChangeSync({
      queryClient: client,
      fetchChanges: (_cursor, signal) => {
        requests.push(signal);
        return pending(signal);
      },
      setHealthy: (healthy) => health.push(healthy),
      isSessionUsable: () => true,
      sleep: async (ms) => {
        sleeps.push(ms);
      },
    });

    controller.updateContext(AUTH);
    await settle();
    expect(requests).toHaveLength(1);

    controller.updateContext({ ...AUTH, visible: false });
    await settle();

    expect(requests[0]?.aborted).toBe(true);
    expect(requests).toHaveLength(1);
    expect(health).toEqual([]);
    expect(sleeps).toEqual([]);
    controller.dispose();
  });
});

describe("change sync lifecycle", () => {
  it.each(["locked", "signed_out"] as const)(
    "starts unhealthy and does not poll when mounted %s",
    async (session) => {
      const { fetchChanges, requests } = makeFetch([]);
      const health: boolean[] = [];
      const controller = createChangeSync({
        queryClient: new QueryClient(),
        fetchChanges,
        setHealthy: (healthy) => health.push(healthy),
        isSessionUsable: () => true,
        sleep: async () => {},
      });

      controller.updateContext({
        ...AUTH,
        session,
        token: session === "signed_out" ? null : AUTH.token,
      });
      await settle();

      expect(health).toEqual([false]);
      expect(requests).toHaveLength(0);
      controller.dispose();
    },
  );

  it("pauses while hidden and resumes from the same cursor without losing health", async () => {
    const { fetchChanges, requests } = makeFetch([
      signalOf("b.1"),
      (signal) => pending(signal),
      signalOf("b.2"),
    ]);
    const health: boolean[] = [];
    const controller = createChangeSync({
      queryClient: new QueryClient(),
      fetchChanges,
      setHealthy: (healthy) => health.push(healthy),
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();
    expect(requests.map((request) => request.cursor)).toEqual([undefined, "b.1"]);
    expect(health).toEqual([true]);

    controller.updateContext({ ...AUTH, visible: false });
    await settle();
    expect(requests).toHaveLength(2);
    expect(requests[1]?.signal.aborted).toBe(true);
    expect(health).toEqual([true]);

    controller.updateContext({ ...AUTH, visible: true });
    await settle();
    expect(requests.map((request) => request.cursor)).toEqual([undefined, "b.1", "b.1", "b.2"]);
    expect(health).toEqual([true, true]);
    controller.dispose();
  });

  it.each([
    { name: "session token", overrides: { token: "token-b" } },
    { name: "server URL", overrides: { serverUrl: "http://other:8080" } },
  ] as { name: string; overrides: Partial<ChangeContext> }[])(
    "resets cursor, health, and the loop on $name switch",
    async ({ overrides }) => {
      const { fetchChanges, requests } = makeFetch([
        signalOf("b.1"),
        (signal) => pending(signal),
        signalOf("c.1"),
      ]);
      const health: boolean[] = [];
      const controller = createChangeSync({
        queryClient: new QueryClient(),
        fetchChanges,
        setHealthy: (healthy) => health.push(healthy),
        isSessionUsable: () => true,
        sleep: async () => {},
      });

      controller.updateContext(AUTH);
      await settle();
      expect(requests.map((request) => request.cursor)).toEqual([undefined, "b.1"]);

      controller.updateContext({ ...AUTH, ...overrides });
      await settle();

      expect(requests[1]?.signal.aborted).toBe(true);
      expect(requests.map((request) => request.cursor)).toEqual([undefined, "b.1", undefined, "c.1"]);
      expect(health).toEqual([true, false, true]);
      controller.dispose();
    },
  );

  it("marks unhealthy on lock, keeps the cursor, and resumes on unlock", async () => {
    const { fetchChanges, requests } = makeFetch([
      signalOf("b.1"),
      (signal) => pending(signal),
      signalOf("b.2"),
    ]);
    const health: boolean[] = [];
    const controller = createChangeSync({
      queryClient: new QueryClient(),
      fetchChanges,
      setHealthy: (healthy) => health.push(healthy),
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();
    expect(health).toEqual([true]);
    expect(requests).toHaveLength(2);

    controller.updateContext({ ...AUTH, session: "locked" });
    await settle();
    expect(requests[1]?.signal.aborted).toBe(true);
    expect(requests).toHaveLength(2);
    expect(health).toEqual([true, false]);

    controller.updateContext({ ...AUTH, session: "authenticated" });
    await settle();
    expect(requests.map((request) => request.cursor)).toEqual([undefined, "b.1", "b.1", "b.2"]);
    expect(health).toEqual([true, false, true]);
    controller.dispose();
  });

  it("clears the cursor and health on sign-out so the next sign-in starts fresh", async () => {
    const { fetchChanges, requests } = makeFetch([
      signalOf("b.1"),
      (signal) => pending(signal),
      signalOf("c.1"),
    ]);
    const health: boolean[] = [];
    const controller = createChangeSync({
      queryClient: new QueryClient(),
      fetchChanges,
      setHealthy: (healthy) => health.push(healthy),
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();
    expect(health).toEqual([true]);

    controller.updateContext({ ...AUTH, session: "signed_out", token: null });
    await settle();
    expect(requests[1]?.signal.aborted).toBe(true);
    expect(health).toEqual([true, false]);

    controller.updateContext({ ...AUTH, session: "authenticated", token: "token-c" });
    await settle();
    expect(requests.map((request) => request.cursor)).toEqual([undefined, "b.1", undefined, "c.1"]);
    expect(health).toEqual([true, false, false, true]);
    controller.dispose();
  });

  it("disposes the loop and ignores later context updates", async () => {
    const requests: AbortSignal[] = [];
    const health: boolean[] = [];
    const controller = createChangeSync({
      queryClient: new QueryClient(),
      fetchChanges: (_cursor, signal) => {
        requests.push(signal);
        return pending(signal);
      },
      setHealthy: (healthy) => health.push(healthy),
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();
    expect(requests).toHaveLength(1);

    controller.dispose();
    await settle();

    expect(requests[0]?.aborted).toBe(true);
    expect(health).toEqual([false]);

    controller.updateContext(AUTH);
    await settle();
    expect(requests).toHaveLength(1);
  });
});

describe("change sync topic invalidation", () => {
  it("invalidates the mapped queries behind a fetched topic", async () => {
    const client = new QueryClient();
    const shift = getGetShiftsCurrentQueryKey();
    const inbox = getGetGuestOrdersInboxQueryKey();
    const menu = getGetCatalogMenuSellableQueryKey();
    for (const key of [shift, inbox, menu]) client.setQueryData(key, {});
    const { fetchChanges } = makeFetch([signalOf("b.1", ["shift"])]);
    const controller = createChangeSync({
      queryClient: client,
      fetchChanges,
      setHealthy: () => {},
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();

    expect(client.getQueryState(shift)?.isInvalidated).toBe(true);
    expect(client.getQueryState(inbox)?.isInvalidated).toBe(false);
    expect(client.getQueryState(menu)?.isInvalidated).toBe(false);
    controller.dispose();
  });

  it("does not invalidate on an empty signal", async () => {
    const client = new QueryClient();
    const shift = getGetShiftsCurrentQueryKey();
    client.setQueryData(shift, {});
    const { fetchChanges } = makeFetch([signalOf("b.1")]);
    const controller = createChangeSync({
      queryClient: client,
      fetchChanges,
      setHealthy: () => {},
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();

    expect(client.getQueryState(shift)?.isInvalidated).toBe(false);
    controller.dispose();
  });

  it("refreshes every topic on reset", async () => {
    const client = new QueryClient();
    const keys = [
      getGetShiftsCurrentQueryKey(),
      getGetGuestOrdersInboxQueryKey(),
      getGetCatalogMenuSellableQueryKey(),
      getGetFeaturesQueryKey(),
      getGetPreparationQueueQueryKey(),
    ];
    for (const key of keys) client.setQueryData(key, {});
    const { fetchChanges } = makeFetch([signalOf("b.1", [], true)]);
    const controller = createChangeSync({
      queryClient: client,
      fetchChanges,
      setHealthy: () => {},
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();

    for (const key of keys) expect(client.getQueryState(key)?.isInvalidated).toBe(true);
    controller.dispose();
  });

  it("holds topics during a command and flushes them even after the tab hides", async () => {
    const client = new QueryClient();
    const shift = getGetShiftsCurrentQueryKey();
    const inbox = getGetGuestOrdersInboxQueryKey();
    client.setQueryData(shift, {});
    client.setQueryData(inbox, {});
    const gate = Promise.withResolvers<void>();
    const mutation = client.getMutationCache().build(client, { mutationFn: () => gate.promise });
    const done = mutation.execute(undefined);
    const { fetchChanges } = makeFetch([signalOf("b.1", ["shift"])]);
    const health: boolean[] = [];
    const controller = createChangeSync({
      queryClient: client,
      fetchChanges,
      setHealthy: (healthy) => health.push(healthy),
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();
    expect(client.getQueryState(shift)?.isInvalidated).toBe(false);
    expect(health).toEqual([true]);

    controller.updateContext({ ...AUTH, visible: false });
    await settle();

    gate.resolve();
    await done;
    await settle();

    expect(client.getQueryState(shift)?.isInvalidated).toBe(true);
    expect(client.getQueryState(inbox)?.isInvalidated).toBe(false);
    expect(health).toEqual([true]);
    controller.dispose();
  });

  it("drops held topics when disposed during a command", async () => {
    const client = new QueryClient();
    const shift = getGetShiftsCurrentQueryKey();
    client.setQueryData(shift, {});
    const gate = Promise.withResolvers<void>();
    const mutation = client.getMutationCache().build(client, { mutationFn: () => gate.promise });
    const done = mutation.execute(undefined);
    const { fetchChanges } = makeFetch([signalOf("b.1", ["shift"])]);
    const controller = createChangeSync({
      queryClient: client,
      fetchChanges,
      setHealthy: () => {},
      isSessionUsable: () => true,
      sleep: async () => {},
    });

    controller.updateContext(AUTH);
    await settle();
    expect(client.getQueryState(shift)?.isInvalidated).toBe(false);

    controller.dispose();
    gate.resolve();
    await done;
    await settle();

    expect(client.getQueryState(shift)?.isInvalidated).toBe(false);
  });
});
