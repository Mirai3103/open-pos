// apps/web/src/features/catalog/lib/catalog-model.test.ts
import { describe, expect, it } from "bun:test";
import type {
  CatalogManagementMenuResponse,
  CatalogManagementModifierGroupResponse,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import {
  currentAssignment,
  displayCode,
  filterItems,
  formatGroupRetireWarning,
  itemUnorderableBadgeLabel,
  priceLabel,
  requiredItemsAffectedByRetiringGroup,
  ruleLabel,
  sameSet,
  toCatalogModel,
} from "./catalog-model";

const groups: CatalogManagementModifierGroupResponse[] = [
  {
    id: "g-ice",
    name: "Mức đá",
    min_selections: 1,
    max_selections: 1,
    default_option_ids: ["o-full", "o-gone"],
    options: [
      { id: "o-full", name: "100% đá", surcharge_vnd: 0, available: true },
      { id: "o-gone", name: "Đá riêng", surcharge_vnd: 0, available: true, retired: true },
    ],
  },
  { id: "g-old", name: "Nhóm cũ", min_selections: 0, max_selections: 1, retired: true, options: [] },
];

const menu: CatalogManagementMenuResponse = {
  categories: [
    {
      id: "c-tea",
      name: "Trà",
      display_order: 2,
      modifier_group_ids: ["g-ice", "g-old"],
      preparation_station_id: "st-bar",
      station_name: "Quầy Bar",
      skip_kitchen_ticket: true,
      print_label: false,
      items: [
        {
          id: "i-peach",
          category_id: "c-tea",
          name: "Trà đào cam sả",
          code: "tdcs",
          badge: "HOT",
          price_vnd: 45000,
          direct_modifier_group_ids: ["g-old"],
          excluded_modifier_group_ids: [],
        },
        { id: "i-dead", category_id: "c-tea", name: "Trà cũ", retired: true, price_vnd: 1 },
      ],
    },
    {
      id: "c-coffee",
      name: "Cà phê",
      display_order: 1,
      modifier_group_ids: [],
      items: [
        {
          id: "i-milk",
          category_id: "c-coffee",
          name: "Cà phê sữa đá",
          badge: "WHATEVER",
          sizes: [
            { id: "s-m", name: "M", price_vnd: 29000, available: true },
            { id: "s-l", name: "L", price_vnd: 35000, available: false },
            { id: "s-x", name: "XL", price_vnd: 1, retired: true },
          ],
          direct_modifier_group_ids: ["g-ice"],
          excluded_modifier_group_ids: [],
        },
      ],
    },
    { id: "c-gone", name: "Đã bỏ", retired: true, display_order: 0, items: [] },
  ],
};

describe("toCatalogModel", () => {
  const model = toCatalogModel(menu, groups);

  it("drops retired entities and orders categories by display order", () => {
    expect(model.categories.map((c) => c.id)).toEqual(["c-coffee", "c-tea"]);
    expect(model.items.map((i) => i.id)).toEqual(["i-milk", "i-peach"]);
    expect(model.items[0].sizes.map((s) => s.id)).toEqual(["s-m", "s-l"]);
    expect(model.groups.map((g) => g.id)).toEqual(["g-ice"]);
    expect(model.groups[0].options.map((o) => o.id)).toEqual(["o-full"]);
    expect(model.groups[0].defaultOptionIds).toEqual(["o-full"]);
    expect(model.retiredGroups).toEqual([{ id: "g-old", name: "Nhóm cũ", min: 0, max: 1 }]);
  });

  it("keeps retired groups separate from active picker lists", () => {
    expect(model.categories[1].groupIds).toEqual(["g-ice"]);
    expect(model.categories[1].retiredGroupIds).toEqual(["g-old"]);
    expect(model.items[1].directGroupIds).toEqual([]);
    expect(model.items[1].retiredDirectGroupIds).toEqual(["g-old"]);
    expect(model.items[1].retiredExcludedGroupIds).toEqual([]);
  });

  it("maps available and unorderable on items", () => {
    const withUnorderable = toCatalogModel(
      {
        categories: [
          {
            id: "c",
            name: "Trà",
            items: [
              {
                id: "i-1",
                category_id: "c",
                name: "Trà xanh",
                available: false,
                unorderable: { reason: "ITEM_UNAVAILABLE" },
              },
              {
                id: "i-2",
                category_id: "c",
                name: "Trà đào",
                available: true,
                unorderable: { reason: "GROUP_RETIRED", group_id: "g-old", group_name: "Nhóm cũ" },
                modifier_groups: [{ id: "g-old", name: "Nhóm cũ", min_selections: 1, max_selections: 1, retired: true }],
              },
            ],
          },
        ],
      },
      [],
    );
    expect(withUnorderable.items[0].available).toBe(false);
    expect(withUnorderable.items[0].unorderable).toEqual({
      reason: "ITEM_UNAVAILABLE",
      groupId: null,
      groupName: null,
    });
    expect(withUnorderable.items[1].available).toBe(true);
    expect(withUnorderable.items[1].unorderable).toEqual({
      reason: "GROUP_RETIRED",
      groupId: "g-old",
      groupName: "Nhóm cũ",
    });
    // Fallback retired group populated from item.modifier_groups
    expect(withUnorderable.retiredGroups).toEqual([{ id: "g-old", name: "Nhóm cũ", min: 1, max: 1 }]);
  });

  it("keeps only known badges and marks sized items with a null price", () => {
    expect(model.items[1].badge).toBe("HOT");
    expect(model.items[0].badge).toBeNull();
    expect(model.items[0].priceVnd).toBeNull();
    expect(model.items[1].priceVnd).toBe(45000);
  });

  it("maps category routing fields with defaults", () => {
    expect(model.categories[0]).toMatchObject({
      preparationStationId: null,
      stationName: null,
      skipKitchenTicket: false,
      printLabel: true,
    });
    expect(model.categories[1]).toMatchObject({
      preparationStationId: "st-bar",
      stationName: "Quầy Bar",
      skipKitchenTicket: true,
      printLabel: false,
    });
  });

  it("handles missing responses", () => {
    expect(toCatalogModel(undefined, undefined)).toEqual({ categories: [], items: [], groups: [], retiredGroups: [] });
  });
});

describe("display helpers", () => {
  const model = toCatalogModel(menu, groups);

  it("falls back to the name acronym when no code is stored", () => {
    expect(displayCode(model.items[0])).toBe("cfsd");
    expect(displayCode(model.items[1])).toBe("tdcs");
  });

  it("labels a single price, a range, and an empty size list", () => {
    expect(priceLabel(model.items[1])).toBe(formatVND(45000));
    expect(priceLabel(model.items[0])).toBe(`${formatVND(29000)} – ${formatVND(35000)}`);
    expect(priceLabel({ priceVnd: null, sizes: [] })).toBe("—");
  });

  it("describes selection rules", () => {
    expect(ruleLabel({ min: 1, max: 1 })).toBe("Chọn 1 · bắt buộc");
    expect(ruleLabel({ min: 0, max: 1 })).toBe("Chọn 1");
    expect(ruleLabel({ min: 1, max: 3 })).toBe("Chọn 1–3");
    expect(ruleLabel({ min: 0, max: 5 })).toBe("Tối đa 5");
  });

  it("filters by category, name without diacritics, and code", () => {
    expect(filterItems(model, "", "all").map((i) => i.id)).toEqual(["i-milk", "i-peach"]);
    expect(filterItems(model, "", "c-tea").map((i) => i.id)).toEqual(["i-peach"]);
    expect(filterItems(model, "sua da", "all").map((i) => i.id)).toEqual(["i-milk"]);
    expect(filterItems(model, "TDC", "all").map((i) => i.id)).toEqual(["i-peach"]);
  });

  it("reports a group's direct attachments", () => {
    expect(currentAssignment(model, "g-ice")).toEqual({ itemIds: ["i-milk"], categoryIds: ["c-tea"] });
  });

  it("compares id lists as sets", () => {
    expect(sameSet(["a", "b"], ["b", "a"])).toBe(true);
    expect(sameSet(["a"], ["a", "b"])).toBe(false);
  });

  it("computes effective active items affected by retiring a required group", () => {
    const m = toCatalogModel(
      {
        categories: [
          {
            id: "c-coffee",
            name: "Cà phê",
            modifier_group_ids: ["g-req"],
            items: [
              { id: "i-inh", category_id: "c-coffee", name: "Cà phê đen", available: true },
              { id: "i-exc", category_id: "c-coffee", name: "Bạc xỉu", available: true, excluded_modifier_group_ids: ["g-req"] },
              { id: "i-both", category_id: "c-coffee", name: "Americano", available: false, direct_modifier_group_ids: ["g-req"] },
              { id: "i-ret", category_id: "c-coffee", name: "Cũ", retired: true, direct_modifier_group_ids: ["g-req"] },
            ],
          },
          {
            id: "c-tea",
            name: "Trà",
            items: [
              { id: "i-dir", category_id: "c-tea", name: "Trà đào", available: true, direct_modifier_group_ids: ["g-req"] },
            ],
          },
          {
            id: "c-ret",
            name: "Đã bỏ",
            retired: true,
            modifier_group_ids: ["g-req"],
            items: [{ id: "i-in-ret-cat", category_id: "c-ret", name: "Ẩn", available: true }],
          },
        ],
      },
      [
        { id: "g-req", name: "Mức đường", min_selections: 1, max_selections: 1, options: [] },
        { id: "g-opt", name: "Topping", min_selections: 0, max_selections: 2, options: [] },
      ],
    );

    expect(requiredItemsAffectedByRetiringGroup(m, { id: "g-opt", min: 0 })).toEqual([]);
    expect(requiredItemsAffectedByRetiringGroup(m, { id: "g-req", min: 1 }).map((i) => i.name)).toEqual([
      "Americano",
      "Cà phê đen",
      "Trà đào",
    ]);
  });

  it("formats group retire warnings and item unorderable badge labels", () => {
    expect(formatGroupRetireWarning([])).toBeNull();
    expect(formatGroupRetireWarning([{ name: "Americano" }])).toBe(
      "Ngừng bán nhóm bắt buộc này sẽ làm ẩn 1 món khỏi thực đơn bán hàng: Americano. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.",
    );
    expect(formatGroupRetireWarning([{ name: "A" }, { name: "B" }, { name: "C" }])).toBe(
      "Ngừng bán nhóm bắt buộc này sẽ làm ẩn 3 món khỏi thực đơn bán hàng: A, B, C. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.",
    );
    expect(formatGroupRetireWarning([{ name: "A" }, { name: "B" }, { name: "C" }, { name: "D" }, { name: "E" }])).toBe(
      "Ngừng bán nhóm bắt buộc này sẽ làm ẩn 5 món khỏi thực đơn bán hàng: A, B, C và 2 món khác. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.",
    );

    expect(itemUnorderableBadgeLabel({ reason: "ITEM_UNAVAILABLE", groupId: null, groupName: null })).toBe("Tạm hết hàng");
    expect(itemUnorderableBadgeLabel({ reason: "NO_SIZE_AVAILABLE", groupId: null, groupName: null })).toBe("Hết kích cỡ");
    expect(itemUnorderableBadgeLabel({ reason: "PRICING_INVALID", groupId: null, groupName: null })).toBe("Chưa có kích cỡ");
    expect(itemUnorderableBadgeLabel({ reason: "GROUP_RETIRED", groupId: "g", groupName: "Trân châu" })).toBe(
      "Nhóm “Trân châu” đã ngừng bán",
    );
    expect(itemUnorderableBadgeLabel({ reason: "GROUP_UNSATISFIABLE", groupId: "g", groupName: "Đường" })).toBe(
      "Thiếu tùy chọn: Đường",
    );
    expect(itemUnorderableBadgeLabel({ reason: "ITEM_RETIRED", groupId: null, groupName: null })).toBeNull();
    expect(itemUnorderableBadgeLabel({ reason: "CATEGORY_RETIRED", groupId: null, groupName: null })).toBeNull();
  });
});
