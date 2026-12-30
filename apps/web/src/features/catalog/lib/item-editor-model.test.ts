import { describe, expect, it } from "bun:test";
import type { CatCategory, CatGroup, CatItem, CatalogModel } from "./catalog-model";
import { itemFormFrom } from "./forms";
import {
  changeCategory,
  deriveItemRetiredGroups,
  effectiveGroupIds,
  inheritedGroupIds,
  toggleDirect,
  toggleExcluded,
} from "./item-editor-model";

const baseCategory = {
  icon: null,
  displayOrder: 1,
  preparationStationId: null,
  stationName: null,
  skipKitchenTicket: false,
  printLabel: true,
};

const categories: CatCategory[] = [
  { ...baseCategory, id: "c-tea", name: "Trà", groupIds: ["g-ice", "g-sugar"], retiredGroupIds: ["g-inh", "g-excluded"] },
  { ...baseCategory, id: "c-cake", name: "Bánh", displayOrder: 2, groupIds: ["g-sugar"], retiredGroupIds: [] },
  { ...baseCategory, id: "c-coffee", name: "Cà phê", displayOrder: 3, groupIds: [], retiredGroupIds: ["g-sel", "g-excluded"] },
];

const retiredGroups = [
  { id: "g-direct", name: "Trực tiếp cũ", min: 1, max: 1 },
  { id: "g-inh", name: "Kế thừa cũ", min: 1, max: 1 },
  { id: "g-sel", name: "Danh mục chọn cũ", min: 0, max: 2 },
  { id: "g-excluded", name: "Đã loại trừ cũ", min: 1, max: 1 },
];

const liveGroups: CatGroup[] = [
  {
    id: "g-ice",
    name: "Mức đá",
    min: 1,
    max: 1,
    options: [
      { id: "o-normal", name: "Bình thường", surchargeVnd: 0, available: true },
      { id: "o-none", name: "Không đá", surchargeVnd: 0, available: false },
    ],
    defaultOptionIds: [],
  },
];

const baseItem: CatItem = {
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
  excludedGroupIds: [],
  retiredDirectGroupIds: ["g-direct", "g-missing"],
  retiredExcludedGroupIds: ["g-excluded"],
};

function model(overrides: Partial<CatalogModel> = {}): CatalogModel {
  return { categories, items: [baseItem], groups: liveGroups, retiredGroups, ...overrides };
}

describe("item inheritance", () => {
  it("reads the category's groups", () => {
    expect(inheritedGroupIds(categories, "c-tea")).toEqual(["g-ice", "g-sugar"]);
    expect(inheritedGroupIds(categories, "missing")).toEqual([]);
  });

  it("offers inherited minus excluded, then direct groups", () => {
    expect(effectiveGroupIds(["g-ice", "g-sugar"], ["g-top", "g-sugar"], ["g-ice"])).toEqual(["g-sugar", "g-top"]);
  });

  it("drops exclusions the new category does not provide (ADR-059)", () => {
    const form = { ...itemFormFrom(null, "c-tea"), excludedGroupIds: ["g-ice", "g-sugar"] };
    expect(changeCategory(form, categories, "c-cake").excludedGroupIds).toEqual(["g-sugar"]);
  });

  it("removes a group from direct when it becomes excluded", () => {
    const form = { ...itemFormFrom(null, "c-tea"), directGroupIds: ["g-ice"] };
    const next = toggleExcluded(form, "g-ice");
    expect(next.excludedGroupIds).toEqual(["g-ice"]);
    expect(next.directGroupIds).toEqual([]);
    expect(toggleExcluded(next, "g-ice").excludedGroupIds).toEqual([]);
  });

  it("toggles a direct group", () => {
    const form = itemFormFrom(null, "c-tea");
    expect(toggleDirect(form, "g-top").directGroupIds).toEqual(["g-top"]);
    expect(toggleDirect(toggleDirect(form, "g-top"), "g-top").directGroupIds).toEqual([]);
  });
});

describe("deriveItemRetiredGroups", () => {
  it("derives direct, saved inherited, and selected inherited groups with exclusions applied", () => {
    const retired = deriveItemRetiredGroups({
      snapshot: baseItem,
      model: model(),
      selectedCategoryId: "c-coffee",
    });
    expect(retired.direct.map((g) => g.id)).toEqual(["g-direct"]);
    expect(retired.inherited.map((g) => g.id)).toEqual(["g-inh"]);
    expect(retired.selectedInherited.map((g) => g.id)).toEqual(["g-sel"]);
    expect(retired.hasOffOption).toBe(false);
  });

  it("derives selected inherited groups for a new item without a snapshot", () => {
    const retired = deriveItemRetiredGroups({
      snapshot: null,
      model: model(),
      selectedCategoryId: "c-coffee",
    });
    expect(retired.direct).toEqual([]);
    expect(retired.inherited).toEqual([]);
    expect(retired.selectedInherited.map((g) => g.id)).toEqual(["g-sel", "g-excluded"]);
  });

  it("reports when the unsatisfiable group has a switched-off option", () => {
    const snapshot: CatItem = {
      ...baseItem,
      unorderable: { reason: "GROUP_UNSATISFIABLE", groupId: "g-ice", groupName: "Mức đá" },
    };
    expect(deriveItemRetiredGroups({ snapshot, model: model(), selectedCategoryId: "c-tea" }).hasOffOption).toBe(true);
    const allOn = model({
      groups: liveGroups.map((g) => ({
        ...g,
        options: g.options.map((o) => ({ ...o, available: true })),
      })),
    });
    expect(deriveItemRetiredGroups({ snapshot, model: allOn, selectedCategoryId: "c-tea" }).hasOffOption).toBe(false);
    expect(deriveItemRetiredGroups({ snapshot: baseItem, model: model(), selectedCategoryId: "c-tea" }).hasOffOption).toBe(false);
  });

  it("passes through the detach callback", () => {
    const onDetach = () => {};
    expect(
      deriveItemRetiredGroups({ snapshot: baseItem, model: model(), selectedCategoryId: "c-tea", onDetach }).onDetach,
    ).toBe(onDetach);
  });
});
