import { describe, expect, it } from "bun:test";
import { changeScope, shouldMarkUnhealthy, shouldRunChangeLoop } from "./change-signal-rules";

describe("shouldRunChangeLoop", () => {
  it("runs only while signed in and on screen", () => {
    expect(shouldRunChangeLoop("authenticated", true)).toBe(true);
    expect(shouldRunChangeLoop("authenticated", false)).toBe(false);
    expect(shouldRunChangeLoop("locked", true)).toBe(false);
    expect(shouldRunChangeLoop("signed_out", true)).toBe(false);
  });
});

describe("shouldMarkUnhealthy", () => {
  it("marks signals unhealthy on lock and sign-out", () => {
    expect(shouldMarkUnhealthy("locked")).toBe(true);
    expect(shouldMarkUnhealthy("signed_out")).toBe(true);
    expect(shouldMarkUnhealthy("authenticated")).toBe(false);
  });
});

describe("changeScope", () => {
  const scope = changeScope("token-a", "http://cafe:8080");

  it("is stable for one session on one server, so the cursor is kept", () => {
    expect(changeScope("token-a", "http://cafe:8080")).toBe(scope);
  });

  it("changes with the session or the server, so the cursor is cleared", () => {
    expect(changeScope("token-b", "http://cafe:8080")).not.toBe(scope);
    expect(changeScope(null, "http://cafe:8080")).not.toBe(scope);
    expect(changeScope("token-a", "http://other:8080")).not.toBe(scope);
    expect(changeScope("token-a", null)).not.toBe(scope);
  });
});
