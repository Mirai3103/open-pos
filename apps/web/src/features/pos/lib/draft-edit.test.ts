import { describe, expect, it } from "bun:test";
import type { CatalogSellableItemResponse, SalesDraftItemResponse } from "@/api/generated/models";
import { applyDraftEdits, openDraftLine } from "./draft-edit";
import { isSelectionValid } from "./selection";

/** The menu as it is now: "100% đường" and "Trân châu" are gone, only size M is sold. */
const menuItem: CatalogSellableItemResponse = {
  id: "item-1",
  name: "Cà phê sữa",
  sizes: [{ id: "size-m", name: "Vừa", price_vnd: 30000 }],
  modifier_groups: [
    {
      id: "group-sugar",
      name: "Mức đường",
      min_selections: 1,
      max_selections: 1,
      options: [{ id: "sugar-70", name: "70% đường" }],
    },
    { id: "group-topping", name: "Topping", min_selections: 0, max_selections: 2, options: [{ id: "flan", name: "Flan" }] },
  ],
};

const line: SalesDraftItemResponse = {
  id: "line-1",
  menu_item_id: "item-1",
  size_id: "size-m",
  size_name: "Vừa",
  quantity: 2,
  preparation_note: "ít đá",
  selected_modifier_options: [
    { id: "sugar-100", name: "100% đường" },
    { id: "flan", name: "Flan" },
    { id: "pearl", name: "Trân châu", temporarily_unavailable: true },
  ],
};

function recorder() {
  const calls: [string, unknown][] = [];
  const record = (name: string) => async (value: unknown) => void calls.push([name, value]);
  return {
    calls,
    actions: {
      updateQuantity: record("quantity"),
      updateModifiers: record("modifiers"),
      updateNote: record("note"),
      updateSize: record("size"),
    },
  };
}

describe("openDraftLine", () => {
  it("opens with only what the menu still offers and names the rest", () => {
    const edit = openDraftLine(menuItem, line);

    expect(edit.prefill).toEqual({
      sizeId: "size-m",
      selectedOptionIds: ["flan"],
      preparationNote: "ít đá",
      quantity: 2,
    });
    expect(edit.dropped).toEqual({ size: false, gone: ["100% đường"], temporary: ["Trân châu"] });
    // The required sugar group is now empty, so staff have to choose before confirming.
    expect(isSelectionValid(menuItem, "size-m", edit.prefill.selectedOptionIds!)).toBe(false);
  });

  it("remembers what the line still holds", () => {
    expect(openDraftLine(menuItem, line).stored.selectedOptionIds).toEqual(["sugar-100", "flan", "pearl"]);
  });

  it("leaves the size unchosen when the line's size is not offered", () => {
    const retired = openDraftLine(menuItem, { ...line, size_id: "size-l", size_name: "Lớn" });
    expect(retired.prefill.sizeId).toBeUndefined();
    expect(retired.stored.sizeId).toBe("size-l");
    expect(retired.dropped.size).toBe(true);
    expect(retired.dropped.gone).toEqual(["Lớn", "100% đường"]);

    const soldOut = openDraftLine(menuItem, {
      ...line,
      size_id: "size-l",
      size_name: "Lớn",
      size_temporarily_unavailable: true,
    });
    expect(soldOut.dropped.temporary).toEqual(["Lớn", "Trân châu"]);
  });

  it("drops nothing from a line the menu still offers in full", () => {
    const edit = openDraftLine(menuItem, { ...line, selected_modifier_options: [{ id: "flan", name: "Flan" }] });
    expect(edit.dropped).toEqual({ size: false, gone: [], temporary: [] });
    expect(edit.prefill).toEqual(edit.stored);
  });
});

describe("applyDraftEdits", () => {
  it("sends the cleaned selection when staff change nothing else", async () => {
    const edit = openDraftLine(menuItem, {
      ...line,
      selected_modifier_options: [{ id: "pearl", name: "Trân châu", temporarily_unavailable: true }],
    });
    const { calls, actions } = recorder();

    await applyDraftEdits(actions, edit.stored, { ...edit.stored, ...edit.prefill });

    expect(calls).toEqual([["modifiers", []]]);
  });

  it("replaces a retired option with the one staff chose", async () => {
    const edit = openDraftLine(menuItem, line);
    const { calls, actions } = recorder();

    await applyDraftEdits(actions, edit.stored, { ...edit.stored, selectedOptionIds: ["flan", "sugar-70"] });

    expect(calls).toEqual([["modifiers", ["flan", "sugar-70"]]]);
  });

  it("clears a dropped size when the item is no longer sold by size", async () => {
    const unsized = { ...menuItem, sizes: undefined };
    const edit = openDraftLine(unsized, { ...line, selected_modifier_options: [] });
    const { calls, actions } = recorder();

    await applyDraftEdits(actions, edit.stored, { ...edit.stored, sizeId: undefined });

    expect(calls).toEqual([["size", undefined]]);
  });

  it("sends each changed attribute, size last", async () => {
    const edit = openDraftLine(menuItem, line);
    const { calls, actions } = recorder();

    await applyDraftEdits(actions, edit.stored, {
      sizeId: "size-l",
      selectedOptionIds: ["sugar-70"],
      preparationNote: "",
      quantity: 3,
    });

    expect(calls.map(([name]) => name)).toEqual(["quantity", "modifiers", "note", "size"]);
  });
});
