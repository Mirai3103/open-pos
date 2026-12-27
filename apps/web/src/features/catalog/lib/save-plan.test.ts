// apps/web/src/features/catalog/lib/save-plan.test.ts
import { describe, expect, it } from "bun:test";
import type { CatCategory, CatGroup, CatItem } from "./catalog-model";
import {
  categoryFormFrom,
  forgetCategoryGroup,
  forgetItemGroup,
  groupFormFrom,
  itemFormFrom,
  removeOptionRow,
  removeSizeRow,
} from "./forms";
import {
  NEW_ID,
  NEW_OPTION_PREFIX,
  planAssignments,
  planCategorySave,
  planDetachRetiredGroupFromCategory,
  planDetachRetiredGroupFromItem,
  planEditorDetach,
  planGroupSave,
  planItemSave,
  planNeedsPin,
  planRetire,
  type Step,
} from "./save-plan";

const types = (steps: Step[]) => steps.map((s) => s.cmd.type);
const blob = new Blob(["x"], { type: "image/webp" });
const retire = { reason: "NO_LONGER_OFFERED" as const, note: "" };

const tea: CatItem = {
  id: "i-tea",
  categoryId: "c-tea",
  name: "Trà đào",
  code: null,
  badge: null,
  description: null,
  imageUrl: null,
  priceVnd: 45000,
  available: true,
  unorderable: null,
  sizes: [],
  directGroupIds: [],
  excludedGroupIds: ["g-ice"],
  retiredDirectGroupIds: [],
  retiredExcludedGroupIds: [],
};

const latte: CatItem = {
  id: "i-latte",
  categoryId: "c-coffee",
  name: "Latte",
  code: "lt",
  badge: "HOT",
  description: "Sữa tươi",
  imageUrl: "/media/catalog/a.webp",
  priceVnd: null,
  available: true,
  unorderable: null,
  sizes: [
    { id: "s-m", name: "M", priceVnd: 39000, available: true },
    { id: "s-l", name: "L", priceVnd: 45000, available: true },
  ],
  directGroupIds: ["g-top"],
  excludedGroupIds: [],
  retiredDirectGroupIds: [],
  retiredExcludedGroupIds: [],
};

describe("planItemSave", () => {
  it("plans nothing for an unchanged item", () => {
    expect(planItemSave(tea, itemFormFrom(tea, ""))).toEqual([]);
    expect(planItemSave(latte, itemFormFrom(latte, ""))).toEqual([]);
  });

  it("creates first and targets follow-up steps at the new id", () => {
    const form = {
      ...itemFormFrom(null, "c-tea"),
      name: " Trà vải ",
      priceVnd: 42000,
      code: "tv",
      image: { kind: "upload" as const, blob, previewUrl: "blob:x" },
      directGroupIds: ["g-top"],
    };
    const steps = planItemSave(null, form);
    expect(types(steps)).toEqual(["item.create", "item.details", "item.image.set", "item.groups"]);
    expect(steps[0].cmd).toEqual({ type: "item.create", categoryId: "c-tea", name: "Trà vải", priceVnd: 42000 });
    expect(steps.slice(1).every((s) => "itemId" in s.cmd && s.cmd.itemId === NEW_ID)).toBe(true);
  });

  it("creates a sized item with its sizes and nothing else when details are empty", () => {
    const form = {
      ...itemFormFrom(null, "c-tea"),
      name: "Trà sữa",
      mode: "sizes" as const,
      sizes: [
        { key: "a", id: null, name: " M ", priceVnd: 30000 },
        { key: "b", id: null, name: "L", priceVnd: 35000 },
      ],
    };
    const steps = planItemSave(null, form);
    expect(types(steps)).toEqual(["item.create"]);
    expect(steps[0].cmd).toMatchObject({
      sizes: [
        { name: "M", priceVnd: 30000 },
        { name: "L", priceVnd: 35000 },
      ],
    });
  });

  it("orders an edit so the backend never sees an invalid intermediate state", () => {
    let form = itemFormFrom(latte, "");
    form = {
      ...form,
      name: "Latte đá",
      categoryId: "c-tea",
      sizes: [
        { key: "s-m", id: "s-m", name: "Vừa", priceVnd: 41000 },
        { key: "s-l", id: "s-l", name: "L", priceVnd: 45000 },
        { key: "k", id: null, name: "XL", priceVnd: 52000 },
      ],
      description: "",
      image: { kind: "clear" },
      directGroupIds: [],
      excludedGroupIds: ["g-ice"],
    };
    form = removeSizeRow(form, "s-l", retire);
    expect(types(planItemSave(latte, form))).toEqual([
      "item.rename",
      "item.move",
      "size.rename",
      "size.reprice",
      "size.add",
      "size.retire",
      "item.details",
      "item.image.clear",
      "item.groups",
    ]);
  });

  it("reprices a single-price item and needs a PIN for it", () => {
    const steps = planItemSave(tea, { ...itemFormFrom(tea, ""), priceVnd: 47000 });
    expect(steps.map((s) => s.cmd)).toEqual([{ type: "item.reprice", itemId: "i-tea", priceVnd: 47000 }]);
    expect(planNeedsPin(steps)).toBe(true);
  });

  it("does not need a PIN for a rename", () => {
    expect(planNeedsPin(planItemSave(tea, { ...itemFormFrom(tea, ""), name: "Trà đào cam sả" }))).toBe(false);
  });

  it("adopts a new row the server already created when re-planning", () => {
    const form = {
      ...itemFormFrom(latte, ""),
      sizes: [...itemFormFrom(latte, "").sizes, { key: "k", id: null, name: "XL", priceVnd: 52000 }],
    };
    const refreshed: CatItem = { ...latte, sizes: [...latte.sizes, { id: "s-xl", name: "XL", priceVnd: 52000, available: true }] };
    expect(planItemSave(refreshed, form)).toEqual([]);
  });

  it("skips retiring a size the refreshed snapshot no longer has", () => {
    const form = removeSizeRow(itemFormFrom(latte, ""), "s-l", retire);
    const refreshed: CatItem = { ...latte, sizes: [latte.sizes[0]] };
    expect(planItemSave(refreshed, form)).toEqual([]);
  });

  it("clears an image only when one is stored", () => {
    expect(planItemSave(tea, { ...itemFormFrom(tea, ""), image: { kind: "clear" } })).toEqual([]);
  });
});

describe("planCategorySave", () => {
  const tea: CatCategory = {
    id: "c-tea",
    name: "Trà",
    icon: "leaf",
    displayOrder: 2,
    groupIds: ["g-ice"],
    retiredGroupIds: [],
    preparationStationId: "st-bar",
    stationName: "Quầy Bar",
    skipKitchenTicket: false,
    printLabel: true,
  };

  it("creates, then sets details and groups on the new id", () => {
    const steps = planCategorySave(null, {
      name: "Bánh",
      icon: "cake",
      displayOrder: 5,
      groupIds: ["g-ice"],
      preparationStationId: null,
      skipKitchenTicket: false,
      printLabel: true,
    });
    expect(types(steps)).toEqual(["category.create", "category.details", "category.groups"]);
    expect(steps[1].cmd).toEqual({ type: "category.details", categoryId: NEW_ID, icon: "cake", displayOrder: 5 });
  });

  it("creates alone when icon, order, groups, and routing keep their defaults", () => {
    expect(
      types(
        planCategorySave(null, {
          name: "Bánh",
          icon: null,
          displayOrder: 0,
          groupIds: [],
          preparationStationId: null,
          skipKitchenTicket: false,
          printLabel: true,
        }),
      ),
    ).toEqual(["category.create"]);
  });

  it("emits category.routing targeting NEW_ID when creating with non-default routing", () => {
    const steps = planCategorySave(null, {
      name: "Bánh đóng gói",
      icon: null,
      displayOrder: 0,
      groupIds: [],
      preparationStationId: "st-pastry",
      skipKitchenTicket: true,
      printLabel: false,
    });
    expect(types(steps)).toEqual(["category.create", "category.routing"]);
    expect(steps[1].cmd).toEqual({
      type: "category.routing",
      categoryId: NEW_ID,
      preparationStationId: "st-pastry",
      skipKitchenTicket: true,
      printLabel: false,
    });
  });

  it("plans only what changed and emits 0 routing steps on a no-op save", () => {
    expect(planCategorySave(tea, categoryFormFrom(tea, []))).toEqual([]);
    const steps = planCategorySave(tea, { ...categoryFormFrom(tea, []), displayOrder: 1 });
    expect(steps.map((s) => s.cmd)).toEqual([
      { type: "category.details", categoryId: "c-tea", icon: "leaf", displayOrder: 1 },
    ]);
  });

  it("emits category.routing when any of the 3 routing fields changes", () => {
    const base = categoryFormFrom(tea, []);

    const changeStation = planCategorySave(tea, { ...base, preparationStationId: null });
    expect(changeStation.map((s) => s.cmd)).toEqual([
      {
        type: "category.routing",
        categoryId: "c-tea",
        preparationStationId: null,
        skipKitchenTicket: false,
        printLabel: true,
      },
    ]);

    const changeSkip = planCategorySave(tea, { ...base, skipKitchenTicket: true });
    expect(changeSkip.map((s) => s.cmd)).toEqual([
      {
        type: "category.routing",
        categoryId: "c-tea",
        preparationStationId: "st-bar",
        skipKitchenTicket: true,
        printLabel: true,
      },
    ]);

    const changeLabel = planCategorySave(tea, { ...base, printLabel: false });
    expect(changeLabel.map((s) => s.cmd)).toEqual([
      {
        type: "category.routing",
        categoryId: "c-tea",
        preparationStationId: "st-bar",
        skipKitchenTicket: false,
        printLabel: false,
      },
    ]);
  });

  it("preserves existing preparationStationId when preparation_stations is OFF", () => {
    const formWithToggledFlag = {
      ...categoryFormFrom(tea, []),
      preparationStationId: null,
      skipKitchenTicket: true,
    };
    const steps = planCategorySave(tea, formWithToggledFlag, { preparationStationsEnabled: false });
    expect(steps.map((s) => s.cmd)).toEqual([
      {
        type: "category.routing",
        categoryId: "c-tea",
        preparationStationId: "st-bar",
        skipKitchenTicket: true,
        printLabel: true,
      },
    ]);

    // When only non-routing fields change while preparation_stations is OFF, emit 0 routing steps.
    const renameOnly = planCategorySave(
      tea,
      { ...categoryFormFrom(tea, []), name: "Trà trái cây", preparationStationId: null },
      { preparationStationsEnabled: false },
    );
    expect(types(renameOnly)).toEqual(["category.rename"]);
  });
});

describe("planGroupSave", () => {
  const topping: CatGroup = {
    id: "g-top",
    name: "Topping",
    min: 0,
    max: 2,
    options: [
      { id: "o-pearl", name: "Trân châu", surchargeVnd: 10000, available: true },
      { id: "o-jelly", name: "Thạch", surchargeVnd: 8000, available: true },
    ],
    defaultOptionIds: ["o-jelly"],
  };

  it("creates a group in one step with default names", () => {
    const form = {
      ...groupFormFrom(null),
      name: "Mức đá",
      min: 1,
      max: 1,
      rows: [
        { key: "a", id: null, name: "100% đá", surchargeVnd: 0, isDefault: true },
        { key: "b", id: null, name: "Ít đá", surchargeVnd: 0, isDefault: false },
      ],
    };
    expect(planGroupSave(null, form).map((s) => s.cmd)).toEqual([
      {
        type: "group.create",
        name: "Mức đá",
        min: 1,
        max: 1,
        options: [
          { name: "100% đá", surchargeVnd: 0 },
          { name: "Ít đá", surchargeVnd: 0 },
        ],
        defaultOptionNames: ["100% đá"],
      },
    ]);
  });

  it("plans nothing for an unchanged group", () => {
    expect(planGroupSave(topping, groupFormFrom(topping))).toEqual([]);
  });

  it("adds options before the rule and retires after it", () => {
    let form = groupFormFrom(topping);
    form = {
      ...form,
      name: "Topping trà",
      max: 3,
      rows: [
        { ...form.rows[0], name: "Trân châu trắng", surchargeVnd: 12000 },
        form.rows[1],
        { key: "k", id: null, name: "Nha đam", surchargeVnd: 8000, isDefault: true },
      ],
    };
    form = removeOptionRow(form, "o-jelly", retire);
    const steps = planGroupSave(topping, form);
    expect(types(steps)).toEqual([
      "group.rename",
      "option.rename",
      "option.reprice",
      "option.add",
      "group.rule",
      "option.retire",
    ]);
    expect(steps[4].cmd).toEqual({
      type: "group.rule",
      groupId: "g-top",
      min: 0,
      max: 3,
      defaultOptionIds: [`${NEW_OPTION_PREFIX}Nha đam`],
    });
  });

  it("uses the adopted id for a default after re-planning", () => {
    const form = {
      ...groupFormFrom(topping),
      rows: [...groupFormFrom(topping).rows, { key: "k", id: null, name: "Nha đam", surchargeVnd: 8000, isDefault: true }],
    };
    const refreshed: CatGroup = {
      ...topping,
      options: [...topping.options, { id: "o-aloe", name: "Nha đam", surchargeVnd: 8000, available: true }],
    };
    expect(planGroupSave(refreshed, form).map((s) => s.cmd)).toEqual([
      { type: "group.rule", groupId: "g-top", min: 0, max: 2, defaultOptionIds: ["o-jelly", "o-aloe"] },
    ]);
  });
});

describe("single-command plans", () => {
  it("retires each entity kind with its own command", () => {
    expect(types(planRetire("item", "i", "Trà", retire))).toEqual(["item.retire"]);
    expect(types(planRetire("category", "c", "Trà", retire))).toEqual(["category.retire"]);
    expect(types(planRetire("group", "g", "Đá", retire))).toEqual(["group.retire"]);
    expect(planRetire("item", "i", "Trà", retire)[0].label).toBe("Ngừng bán Trà");
  });

  it("applies linker assignments only when they differ", () => {
    const current = { itemIds: ["a"], categoryIds: ["c"] };
    expect(planAssignments("g", "Đá", current, { itemIds: ["a"], categoryIds: ["c"] })).toEqual([]);
    expect(planAssignments("g", "Đá", current, { itemIds: ["a", "b"], categoryIds: [] }).map((s) => s.cmd)).toEqual([
      { type: "group.assignments", groupId: "g", itemIds: ["a", "b"], categoryIds: [] },
    ]);
  });
});

describe("retired modifier group preservation & detach", () => {
  const catWithRetired: CatCategory = {
    id: "c-tea",
    name: "Trà",
    icon: null,
    displayOrder: 1,
    groupIds: ["g-ice"],
    retiredGroupIds: ["g-old-1", "g-old-2"],
    preparationStationId: null,
    stationName: null,
    skipKitchenTicket: false,
    printLabel: true,
  };
  const itemWithRetired: CatItem = {
    ...tea,
    directGroupIds: ["g-top"],
    excludedGroupIds: [],
    retiredDirectGroupIds: ["g-old-1", "g-old-3"],
    retiredExcludedGroupIds: ["g-old-2"],
  };

  it("preserves untouched retired attachments during normal item and category edits", () => {
    const itemSteps = planItemSave(itemWithRetired, { ...itemFormFrom(itemWithRetired, ""), directGroupIds: ["g-new"] });
    expect(itemSteps.map((s) => s.cmd)).toEqual([
      {
        type: "item.groups",
        itemId: itemWithRetired.id,
        directGroupIds: ["g-new", "g-old-1", "g-old-3"],
        excludedGroupIds: ["g-old-2"],
      },
    ]);

    const catSteps = planCategorySave(catWithRetired, { ...categoryFormFrom(catWithRetired, []), groupIds: ["g-ice", "g-sugar"] });
    expect(catSteps.map((s) => s.cmd)).toEqual([
      {
        type: "category.groups",
        categoryId: "c-tea",
        groupIds: ["g-ice", "g-sugar", "g-old-1", "g-old-2"],
      },
    ]);
  });

  it("never sends an id twice when a group is retired while the editor is open", () => {
    // The form still lists g-old-1; the refetched snapshot now reports it as retired.
    const itemForm = { ...itemFormFrom(itemWithRetired, "c-tea"), directGroupIds: ["g-top", "g-old-1", "g-new"] };
    expect(planItemSave(itemWithRetired, itemForm)[0]?.cmd).toMatchObject({
      type: "item.groups",
      directGroupIds: ["g-top", "g-old-1", "g-new", "g-old-3"],
    });

    const catForm = { ...categoryFormFrom(catWithRetired, []), groupIds: ["g-ice", "g-old-1", "g-new"] };
    expect(planCategorySave(catWithRetired, catForm)[0]?.cmd).toMatchObject({
      type: "category.groups",
      groupIds: ["g-ice", "g-old-1", "g-new", "g-old-2"],
    });
  });

  it("does not resend a detached group that was still active when the editor opened", () => {
    // Opened with g-b attached and g-e excluded; both were retired elsewhere and then detached here.
    const opened: CatItem = { ...tea, directGroupIds: ["g-b", "g-top"], excludedGroupIds: ["g-e"] };
    const refetched: CatItem = { ...opened, directGroupIds: ["g-top"], excludedGroupIds: [] };
    let itemForm = itemFormFrom(opened, "c-tea");
    itemForm = forgetItemGroup(forgetItemGroup(itemForm, "g-b"), "g-e");
    const itemSteps = planItemSave(refetched, { ...itemForm, name: "Trà mới" });
    expect(itemSteps.map((s) => s.cmd.type)).toEqual(["item.rename"]);

    const openedCat: CatCategory = { ...catWithRetired, groupIds: ["g-b", "g-ice"], retiredGroupIds: [] };
    const refetchedCat: CatCategory = { ...openedCat, groupIds: ["g-ice"] };
    const catForm = forgetCategoryGroup(categoryFormFrom(openedCat, []), "g-b");
    const catSteps = planCategorySave(refetchedCat, { ...catForm, name: "Trà mới" });
    expect(catSteps.map((s) => s.cmd.type)).toEqual(["category.rename"]);
  });

  it("detaches a category row from the selected category and the banner from the saved one", () => {
    const coffee: CatCategory = { ...catWithRetired, id: "c-coffee", name: "Cà phê", groupIds: [], retiredGroupIds: ["g-old-4"] };
    const args = { item: itemWithRetired, savedCategory: catWithRetired, selectedCategory: coffee };

    const row = planEditorDetach({ ...args, groupId: "g-old-4", groupName: "Cũ 4", scope: "category" });
    expect(row.steps.map((s) => s.cmd)).toEqual([{ type: "category.groups", categoryId: "c-coffee", groupIds: [] }]);
    expect(row.message).toBe("Đã gỡ nhóm “Cũ 4” khỏi danh mục “Cà phê”");

    const banner = planEditorDetach({ ...args, groupId: "g-old-1", groupName: "Cũ 1", scope: "auto" });
    expect(banner.steps.map((s) => s.cmd.type)).toEqual(["item.groups", "category.groups"]);
    expect(banner.steps[1]?.cmd).toMatchObject({ categoryId: "c-tea" });
    expect(banner.message).toBe("Đã gỡ nhóm “Cũ 1” khỏi món và danh mục");

    const direct = planEditorDetach({ ...args, groupId: "g-old-3", groupName: "Cũ 3", scope: "item" });
    expect(direct.steps.map((s) => s.cmd.type)).toEqual(["item.groups"]);
    expect(direct.message).toBe("Đã gỡ nhóm “Cũ 3” khỏi món");
  });

  it("drops retired exclusions no longer inherited when moving category in the same save", () => {
    const otherCat: CatCategory = { ...catWithRetired, id: "c-coffee", name: "Cà phê", retiredGroupIds: [] };
    const steps = planItemSave(
      itemWithRetired,
      { ...itemFormFrom(itemWithRetired, ""), categoryId: "c-coffee", directGroupIds: ["g-new"] },
      [catWithRetired, otherCat],
    );
    expect(steps.map((s) => s.cmd)).toEqual([
      { type: "item.move", itemId: itemWithRetired.id, categoryId: "c-coffee" },
      {
        type: "item.groups",
        itemId: itemWithRetired.id,
        directGroupIds: ["g-new", "g-old-1", "g-old-3"],
        excludedGroupIds: [],
      },
    ]);
  });

  it("detaches a retired group from direct, inherited, or both without dropping other groups", () => {
    // Direct only (g-old-3)
    expect(planDetachRetiredGroupFromItem(itemWithRetired, catWithRetired, "g-old-3", "Cũ 3").map((s) => s.cmd)).toEqual([
      {
        type: "item.groups",
        itemId: itemWithRetired.id,
        directGroupIds: ["g-top", "g-old-1"],
        excludedGroupIds: ["g-old-2"],
      },
    ]);

    // Both direct and inherited (g-old-1)
    expect(planDetachRetiredGroupFromItem(itemWithRetired, catWithRetired, "g-old-1", "Cũ 1").map((s) => s.cmd)).toEqual([
      {
        type: "item.groups",
        itemId: itemWithRetired.id,
        directGroupIds: ["g-top", "g-old-3"],
        excludedGroupIds: ["g-old-2"],
      },
      {
        type: "category.groups",
        categoryId: "c-tea",
        groupIds: ["g-ice", "g-old-2"],
      },
    ]);

    // Inherited only (item has no direct g-old-4)
    const inhOnlyItem: CatItem = { ...itemWithRetired, retiredDirectGroupIds: [], retiredExcludedGroupIds: [] };
    expect(planDetachRetiredGroupFromItem(inhOnlyItem, catWithRetired, "g-old-2", "Cũ 2").map((s) => s.cmd)).toEqual([
      {
        type: "category.groups",
        categoryId: "c-tea",
        groupIds: ["g-ice", "g-old-1"],
      },
    ]);

    // Category helper directly
    expect(planDetachRetiredGroupFromCategory(catWithRetired, "g-old-2", "Cũ 2").map((s) => s.cmd)).toEqual([
      {
        type: "category.groups",
        categoryId: "c-tea",
        groupIds: ["g-ice", "g-old-1"],
      },
    ]);
  });
});
