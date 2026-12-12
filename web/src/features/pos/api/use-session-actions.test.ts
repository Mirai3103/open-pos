import { describe, expect, it } from "bun:test";
import { createRequestIds, useSessionActions } from "./use-session-actions";

describe("createRequestIds", () => {
  it("reuses the id for a retry of the same command", () => {
    const ids = createRequestIds();
    expect(ids.forCommand("CUSTOMER_LEFT")).toBe(ids.forCommand("CUSTOMER_LEFT"));
  });

  it("issues a new id when the command changes", () => {
    const ids = createRequestIds();
    expect(ids.forCommand("CUSTOMER_LEFT")).not.toBe(ids.forCommand("CUSTOMER_REQUEST"));
  });

  it("issues a new id after a success clears it", () => {
    const ids = createRequestIds();
    const first = ids.forCommand("s2");
    ids.clear();
    expect(ids.forCommand("s2")).not.toBe(first);
  });
});

describe("useSessionActions", () => {
  it("is exported", () => {
    expect(typeof useSessionActions).toBe("function");
  });
});
