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
import { ALL_TOPICS, createChangeInvalidator, topicMatchesQuery } from "./change-topics";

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
