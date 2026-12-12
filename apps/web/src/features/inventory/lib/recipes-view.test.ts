import { describe, expect, it } from "bun:test";
import { RECIPES_VIEW_LABEL, parseRecipesView } from "./recipes-view";

describe("parseRecipesView", () => {
  it("defaults to the menu costing", () => {
    expect(parseRecipesView("report")).toBe("report");
    expect(parseRecipesView("costing")).toBe("costing");
    expect(parseRecipesView(undefined)).toBe("costing");
    expect(parseRecipesView("other")).toBe("costing");
    expect(RECIPES_VIEW_LABEL.report).toBe("Báo cáo lãi gộp");
  });
});
