import { describe, expect, it } from "bun:test";
import { ApiError } from "@/lib/unwrap";
import { runChangeLoop, type ChangeSignal } from "./change-loop";
import { ALL_TOPICS } from "./change-topics";

type Step = ChangeSignal | number;

const signalOf = (cursor: string, topics: string[] = [], reset = false): ChangeSignal => ({
  cursor,
  topics,
  reset,
});

/**
 * Runs the loop over scripted results: a signal resolves, a number rejects with
 * that HTTP status. The loop is aborted when the script runs out.
 */
async function run(steps: Step[], options: { unusable?: boolean } = {}) {
  const controller = new AbortController();
  const cursors: (string | undefined)[] = [];
  const sleeps: number[] = [];
  const topics: string[][] = [];
  const health: boolean[] = [];

  await runChangeLoop(
    {
      cursor: { current: undefined },
      fetchChanges: async (cursor) => {
        cursors.push(cursor);
        const step = steps.shift();
        if (step === undefined) {
          controller.abort();
          throw new ApiError(0, "NETWORK_ERROR", "canceled");
        }
        if (typeof step === "number") throw new ApiError(step, "UNKNOWN", "failed");
        return step;
      },
      onTopics: (changed) => topics.push([...changed]),
      setHealthy: (healthy) => health.push(healthy),
      resolveForbidden: async () => options.unusable ?? false,
      sleep: async (ms) => {
        sleeps.push(ms);
      },
    },
    controller.signal,
  );

  return { cursors, sleeps, topics, health };
}

describe("runChangeLoop", () => {
  it("passes the cursor on and pauses 200 ms", async () => {
    const result = await run([signalOf("b.1", ["sales"]), signalOf("b.2", ["shift"])]);

    expect(result.cursors).toEqual([undefined, "b.1", "b.2"]);
    expect(result.sleeps).toEqual([200, 200]);
    expect(result.topics).toEqual([["sales"], ["shift"]]);
    expect(result.health).toEqual([true, true]);
  });

  it("refreshes everything on reset", async () => {
    const result = await run([signalOf("b.1", [], true)]);

    expect(result.topics).toEqual([[...ALL_TOPICS]]);
  });

  it("skips empty responses", async () => {
    const result = await run([signalOf("b.1")]);

    expect(result.topics).toEqual([]);
  });

  it("backs off and keeps the cursor", async () => {
    const result = await run([signalOf("b.1"), 0, 0, 0, 0, 0, signalOf("b.2"), 503]);

    expect(result.sleeps).toEqual([200, 1000, 2000, 5000, 10000, 10000, 200, 1000]);
    expect(result.cursors.slice(1, 7)).toEqual(["b.1", "b.1", "b.1", "b.1", "b.1", "b.1"]);
    expect(result.health).toEqual([true, false, false, false, false, false, true, false]);
  });

  it("waits a minute for an older server", async () => {
    const result = await run([404]);

    expect(result.sleeps).toEqual([60000]);
    expect(result.health).toEqual([false]);
  });

  it("stops on 401", async () => {
    const result = await run([401, signalOf("b.1")]);

    expect(result.cursors).toHaveLength(1);
    expect(result.sleeps).toEqual([]);
    expect(result.health).toEqual([false]);
  });

  it("stops on 403 when the session is unusable", async () => {
    const result = await run([403, signalOf("b.1")], { unusable: true });

    expect(result.cursors).toHaveLength(1);
    expect(result.sleeps).toEqual([]);
    expect(result.health).toEqual([false]);
  });

  it("retries a 403 while the session is still usable", async () => {
    const result = await run([403, signalOf("b.1")]);

    expect(result.sleeps).toEqual([1000, 200]);
    expect(result.health).toEqual([false, true]);
  });

  it("stops quietly on abort", async () => {
    const result = await run([]);

    expect(result.cursors).toHaveLength(1);
    expect(result.sleeps).toEqual([]);
    expect(result.health).toEqual([]);
  });
});
