import { describe, expect, it } from "bun:test";
import { checkUnitDrafts, newUnitDraft, unitDraftsFrom } from "./unit-drafts";
import { AMBIGUOUS_QUANTITY_ERROR } from "./units";

describe("unit drafts", () => {
  it("loads existing units keyed by id", () => {
    expect(unitDraftsFrom([{ id: "can", name: "lon", stockQuantity: 380 }])).toEqual([
      { key: "can", id: "can", name: "lon", stockQuantity: "380" },
    ]);
    expect(unitDraftsFrom([{ id: "bag", name: "bao", stockQuantity: 1.125 }])[0]?.stockQuantity).toBe("1,125");
    expect(newUnitDraft(3)).toEqual({ key: "new-3", id: null, name: "", stockQuantity: "" });
  });

  it("keeps ids of existing units and sends new ones without", () => {
    const check = checkUnitDrafts([
      { key: "can", id: "can", name: " lon ", stockQuantity: "380" },
      { key: "new-0", id: null, name: "muỗng  canh", stockQuantity: "15,5" },
    ]);
    expect(check.errors).toEqual({});
    expect(check.inputs).toEqual([
      { id: "can", name: "lon", stock_quantity: 380 },
      { name: "muỗng canh", stock_quantity: 15.5 },
    ]);
  });

  it("reports empty, long and duplicate names and out-of-range quantities", () => {
    const check = checkUnitDrafts([
      { key: "a", id: null, name: "", stockQuantity: "1" },
      { key: "b", id: null, name: "x".repeat(41), stockQuantity: "1" },
      { key: "c", id: null, name: "Lon", stockQuantity: "1" },
      { key: "d", id: null, name: "lon", stockQuantity: "1" },
      { key: "e", id: null, name: "gói", stockQuantity: "0" },
      { key: "f", id: null, name: "thùng", stockQuantity: "1000001" },
      { key: "g", id: null, name: "bao", stockQuantity: "1.000" },
    ]);
    expect(check.errors).toEqual({
      a: "Nhập tên đơn vị.",
      b: "Tên tối đa 40 ký tự.",
      d: "Tên đơn vị bị trùng.",
      e: "Số lượng quy đổi phải lớn hơn 0.",
      f: "Số lượng quy đổi tối đa 1000000.",
      g: AMBIGUOUS_QUANTITY_ERROR,
    });
  });
});
