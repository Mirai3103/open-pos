import { describe, expect, it } from "bun:test";
import { ApiError } from "./unwrap";
import { staleSessionId } from "./session-staleness";

const conflict = new ApiError(409, "EDITABLE_DRAFT_NOT_FOUND", "x");

describe("staleSessionId", () => {
  it("names the Session of a refused Session-scoped command", () => {
    for (const key of [
      "postSalesServiceSessionsIdDraftItems",
      "patchSalesServiceSessionsIdDraftItemsItemIdQuantity",
      "deleteSalesServiceSessionsIdDraftItemsItemId",
      "putSalesServiceSessionsIdTables",
      "postSalesServiceSessionsIdDraftCommit",
      "postSalesServiceSessionsIdMerge",
    ]) {
      expect(staleSessionId(conflict, { id: "s-4", data: {} }, [key])).toBe("s-4");
    }
  });

  it("ignores refusals that are not a 409", () => {
    const key = ["postSalesServiceSessionsIdDraftItems"];
    expect(staleSessionId(new ApiError(400, "INVALID_QUANTITY", "x"), { id: "s-4" }, key)).toBeNull();
    expect(staleSessionId(new ApiError(403, "FORBIDDEN", "x"), { id: "s-4" }, key)).toBeNull();
    expect(staleSessionId(new Error("network"), { id: "s-4" }, key)).toBeNull();
  });

  it("ignores commands that are not scoped to a Session", () => {
    expect(staleSessionId(conflict, { id: "s-4" }, ["postSalesServiceSessionsTakeaway"])).toBeNull();
    expect(staleSessionId(conflict, { id: "s-4" }, ["postSalesServiceSessionsDineIn"])).toBeNull();
    expect(staleSessionId(conflict, { checkId: "c-1" }, ["postSalesChecksCheckIdPaymentsCash"])).toBeNull();
    expect(staleSessionId(conflict, { id: "s-4" }, undefined)).toBeNull();
  });

  it("ignores variables that carry no Session id", () => {
    const key = ["postSalesServiceSessionsIdDraftItems"];
    expect(staleSessionId(conflict, undefined, key)).toBeNull();
    expect(staleSessionId(conflict, { data: {} }, key)).toBeNull();
    expect(staleSessionId(conflict, { id: "" }, key)).toBeNull();
    expect(staleSessionId(conflict, { id: 4 }, key)).toBeNull();
  });
});
