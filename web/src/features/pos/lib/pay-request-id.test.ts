import { describe, expect, it } from "bun:test";
import { nextPayRequestId } from "./pay-request-id";

const mintFrom = (...ids: string[]) => {
  let i = 0;
  return () => ids[i++] ?? "exhausted";
};

describe("nextPayRequestId", () => {
  it("mints an id when none exists yet", () => {
    expect(nextPayRequestId({ id: null, method: null }, "CASH", mintFrom("a"))).toEqual({ id: "a", method: "CASH" });
  });

  it("mints an id when the method is set but the id is gone", () => {
    expect(nextPayRequestId({ id: null, method: "CASH" }, "CASH", mintFrom("a"))).toEqual({ id: "a", method: "CASH" });
  });

  it("keeps the id for a retry of the same method", () => {
    const mint = mintFrom("never");
    expect(nextPayRequestId({ id: "a", method: "MANUAL_QR" }, "MANUAL_QR", mint)).toEqual({ id: "a", method: "MANUAL_QR" });
    expect(mint()).toBe("never");
  });

  it("mints a new id when the method changes, in both directions", () => {
    expect(nextPayRequestId({ id: "a", method: "CASH" }, "MANUAL_QR", mintFrom("b"))).toEqual({ id: "b", method: "MANUAL_QR" });
    expect(nextPayRequestId({ id: "b", method: "MANUAL_QR" }, "CASH", mintFrom("c"))).toEqual({ id: "c", method: "CASH" });
  });

  it("mints a new id when an id exists but its method is unknown", () => {
    expect(nextPayRequestId({ id: "a", method: null }, "CASH", mintFrom("b"))).toEqual({ id: "b", method: "CASH" });
  });
});
