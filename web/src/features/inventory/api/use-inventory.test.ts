import { afterEach, describe, expect, it } from "bun:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { FEATURE_DISABLED_NOTICE_MS } from "@/lib/feature-disabled";
import { ApiError } from "@/lib/unwrap";
import { runInventoryCommand, type Schedule } from "./use-inventory";

const tick = () => new Promise((r) => setTimeout(r, 0));
const PENDING = Symbol("pending");
/** The promise's value if it has settled within a few ticks, else PENDING. */
async function settled<T>(p: Promise<T>): Promise<T | typeof PENDING> {
  return Promise.race([p, tick().then(tick).then(() => PENDING)]);
}

/**
 * An inventory screen that is open: an observed /inventory read whose refetches
 * hang until released, as a refused read does while it waits for its retry.
 */
async function openInventoryScreen() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  client.setQueryData(getGetFeaturesQueryKey(), { success: true, data: { inventory: true } });
  let fetches = 0;
  let release = () => {};
  const observer = new QueryObserver(client, {
    queryKey: ["/inventory/ingredients"],
    queryFn: () => {
      fetches += 1;
      if (fetches === 1) return Promise.resolve([]);
      return new Promise<unknown[]>((resolve) => {
        release = () => resolve([]);
      });
    },
  });
  const unsubscribe = observer.subscribe(() => {});
  await tick();
  return {
    client,
    fetches: () => fetches,
    release: () => release(),
    featuresInvalidated: () => client.getQueryState(getGetFeaturesQueryKey())?.isInvalidated === true,
    close: () => {
      unsubscribe();
      client.clear();
    },
  };
}

let close = () => {};
afterEach(() => close());

describe("runInventoryCommand", () => {
  it("returns a FEATURE_DISABLED refusal at once and closes the screen one notice window later", async () => {
    const screen = await openInventoryScreen();
    close = screen.close;
    const scheduled: { fn: () => void; ms: number }[] = [];
    const schedule: Schedule = (fn, ms) => void scheduled.push({ fn, ms });

    const result = await settled(
      runInventoryCommand(screen.client, () => Promise.reject(new ApiError(403, "FEATURE_DISABLED", "off")), schedule),
    );

    // Not held back by the inventory reads, which would all be refused too.
    expect(result).toMatchObject({ ok: false, code: "FEATURE_DISABLED", message: "Tính năng này đang tắt cho toàn cửa hàng." });
    expect(screen.fetches()).toBe(1);
    // The gate only closes the screen once the refusal has been on screen for the notice window.
    expect(screen.featuresInvalidated()).toBe(false);
    expect(scheduled.map((s) => s.ms)).toEqual([FEATURE_DISABLED_NOTICE_MS]);
    scheduled[0]!.fn();
    expect(screen.featuresInvalidated()).toBe(true);
  });

  it("refetches the open inventory reads after any other result before returning", async () => {
    const screen = await openInventoryScreen();
    close = screen.close;
    const scheduled: number[] = [];
    const schedule: Schedule = (_fn, ms) => void scheduled.push(ms);

    const pending = runInventoryCommand(screen.client, () => Promise.reject(new ApiError(409, "INGREDIENT_NAME_TAKEN", "taken")), schedule);
    expect(await settled(pending)).toBe(PENDING);
    expect(screen.fetches()).toBe(2);
    screen.release();
    expect((await pending).ok).toBe(false);

    const saved = runInventoryCommand(screen.client, () => Promise.resolve("done"), schedule);
    expect(await settled(saved)).toBe(PENDING);
    screen.release();
    expect(await saved).toEqual({ ok: true, value: "done" });
    expect(scheduled).toEqual([]);
    expect(screen.featuresInvalidated()).toBe(false);
  });
});
