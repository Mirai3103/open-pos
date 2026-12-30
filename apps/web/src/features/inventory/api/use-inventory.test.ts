import { afterEach, describe, expect, it } from "bun:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { ApiError } from "@/lib/unwrap";
import { runInventoryCommand } from "./use-inventory";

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
    close: () => {
      unsubscribe();
      client.clear();
    },
  };
}

let close = () => {};
afterEach(() => close());

describe("runInventoryCommand", () => {
  it("returns a FEATURE_DISABLED refusal at once without refetching the open inventory reads", async () => {
    const screen = await openInventoryScreen();
    close = screen.close;

    const result = await settled(
      runInventoryCommand(screen.client, () => Promise.reject(new ApiError(403, "FEATURE_DISABLED", "off"))),
    );

    // Not held back by the inventory reads, which would all be refused too.
    expect(result).toMatchObject({ ok: false, code: "FEATURE_DISABLED", message: "Tính năng này đang tắt cho toàn cửa hàng." });
    expect(screen.fetches()).toBe(1);
  });

  it("refetches the open inventory reads after any other result before returning", async () => {
    const screen = await openInventoryScreen();
    close = screen.close;

    const pending = runInventoryCommand(screen.client, () => Promise.reject(new ApiError(409, "INGREDIENT_NAME_TAKEN", "taken")));
    expect(await settled(pending)).toBe(PENDING);
    expect(screen.fetches()).toBe(2);
    screen.release();
    expect((await pending).ok).toBe(false);

    const saved = runInventoryCommand(screen.client, () => Promise.resolve("done"));
    expect(await settled(saved)).toBe(PENDING);
    screen.release();
    expect(await saved).toEqual({ ok: true, value: "done" });
  });
});
