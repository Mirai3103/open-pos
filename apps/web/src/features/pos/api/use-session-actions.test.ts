import { describe, expect, it } from "bun:test";
import { useSessionActions } from "./use-session-actions";

describe("useSessionActions", () => {
  it("is exported", () => {
    expect(typeof useSessionActions).toBe("function");
  });
});
