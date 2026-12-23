import { describe, expect, it } from "bun:test";
import { quantityByMenuItem } from "./draft-quantities";

describe("quantityByMenuItem", () => {
  it("sums every line of the same menu item and skips lines without one", () => {
    expect(
      quantityByMenuItem([
        { menu_item_id: "a", size_id: "m", quantity: 2 },
        { menu_item_id: "a", size_id: "l", quantity: 1 },
        { menu_item_id: "b" },
        { quantity: 3 },
      ]),
    ).toEqual(new Map([["a", 3], ["b", 1]]));
  });
});
