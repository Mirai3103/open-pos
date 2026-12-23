import { describe, expect, it } from "bun:test";
import { QueryClient } from "@tanstack/react-query";
import { getGetCatalogMenuSellableQueryKey } from "@/api/generated/endpoints/catalog/catalog";
import { getGetGuestOrdersInboxQueryKey } from "@/api/generated/endpoints/guest-orders/guest-orders";
import { getGetPreparationQueueQueryKey } from "@/api/generated/endpoints/preparation/preparation";
import {
  getGetSalesServiceSessionsIdCompletedSaleQueryKey,
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import { getGetShiftsCurrentQueryKey, getGetShiftsQueryKey } from "@/api/generated/endpoints/shifts/shifts";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import { ALL_TOPICS, createChangeInvalidator, topicMatchesQuery } from "./change-topics";

const cases: [readonly unknown[], string[]][] = [
  [getGetSalesServiceSessionsQueryKey(), ["sales", "preparation", "tables"]],
  [getGetSalesServiceSessionsIdQueryKey("abc"), ["sales", "preparation", "tables"]],
  [getGetSalesServiceSessionsIdCompletedSaleQueryKey("abc"), []],
  [getGetTablesOverviewQueryKey(), ["sales", "preparation", "guest_orders", "tables"]],
  [getGetGuestOrdersInboxQueryKey(), ["sales", "guest_orders"]],
  [getGetPreparationQueueQueryKey(), ["preparation"]],
  [getGetShiftsCurrentQueryKey(), ["shift"]],
  [getGetShiftsQueryKey(), []],
  [getGetCatalogMenuSellableQueryKey(), []],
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
