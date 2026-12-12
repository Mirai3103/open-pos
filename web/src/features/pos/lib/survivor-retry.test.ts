import { describe, expect, it } from "bun:test";
import { ApiError } from "@/lib/unwrap";
import { runWithSurvivorRetry } from "./survivor-retry";

const conflict = () => new ApiError(409, "SERVICE_SESSION_ALREADY_CLOSED", "closed");

function harness(outcomes: Array<string | Error>, survivor: string | null) {
  const ran: string[] = [];
  const followed: string[] = [];
  const run = async (id: string) => {
    ran.push(id);
    const outcome = outcomes.shift();
    if (outcome instanceof Error) throw outcome;
    return outcome ?? "ok";
  };
  const follow = async (id: string) => {
    followed.push(id);
    return survivor;
  };
  return { ran, followed, run, follow };
}

describe("runWithSurvivorRetry", () => {
  it("runs once and never follows when the command succeeds", async () => {
    const h = harness(["done"], "s3");
    expect(await runWithSurvivorRetry("s4", h.run, h.follow)).toEqual({
      sessionId: "s4",
      retried: false,
      value: "done",
    });
    expect(h.ran).toEqual(["s4"]);
    expect(h.followed).toEqual([]);
  });

  it("retries once on the survivor after a 409 on a merged Session", async () => {
    const h = harness([conflict(), "added"], "s3");
    expect(await runWithSurvivorRetry("s4", h.run, h.follow)).toEqual({
      sessionId: "s3",
      retried: true,
      value: "added",
    });
    expect(h.ran).toEqual(["s4", "s3"]);
    expect(h.followed).toEqual(["s4"]);
  });

  it("rethrows the original 409 when the Session was not merged", async () => {
    const original = conflict();
    const h = harness([original], null);
    await expect(runWithSurvivorRetry("s4", h.run, h.follow)).rejects.toBe(original);
    expect(h.ran).toEqual(["s4"]);
  });

  it("does not look for a merge after any other error", async () => {
    const original = new ApiError(400, "INVALID_QUANTITY", "x");
    const h = harness([original], "s3");
    await expect(runWithSurvivorRetry("s4", h.run, h.follow)).rejects.toBe(original);
    expect(h.followed).toEqual([]);
    const network = new Error("socket hang up");
    const g = harness([network], "s3");
    await expect(runWithSurvivorRetry("s4", g.run, g.follow)).rejects.toBe(network);
    expect(g.followed).toEqual([]);
  });

  it("retries only once: a second refusal is the retry's own error", async () => {
    const second = new ApiError(409, "EDITABLE_DRAFT_NOT_FOUND", "x");
    const h = harness([conflict(), second], "s3");
    await expect(runWithSurvivorRetry("s4", h.run, h.follow)).rejects.toBe(second);
    expect(h.ran).toEqual(["s4", "s3"]);
    expect(h.followed).toEqual(["s4"]);
  });
});
