import { describe, expect, it } from "bun:test";
import type { CatalogAvailabilityMenuResponse } from "@/api/generated/models";
import {
  applyAvailability,
  availabilityWarning,
  hasUnavailableOptionInGroup,
  nextIntent,
  nextRestoreList,
  refsKey,
  toAvailabilityView,
  toRestoreChanges,
  type AvailabilityRef,
} from "./availability";

const sugar = (a100: boolean, a50: boolean) => ({
  id: "g-sugar",
  name: "Mức đường",
  min_selections: 1,
  max_selections: 1,
  options: [
    { id: "o-100", name: "100% đường", available: a100 },
    { id: "o-50", name: "50% đường", available: a50 },
  ],
});

const topping = {
  id: "g-top",
  name: "Topping thêm",
  min_selections: 0,
  max_selections: 3,
  options: [{ id: "o-pearl", name: "Trân châu trắng", available: false }],
};

const menu: CatalogAvailabilityMenuResponse = {
  categories: [
    {
      id: "c-coffee",
      name: "Cà phê",
      items: [
        {
          id: "i-den",
          name: "Cà phê đen",
          category_id: "c-coffee",
          available: true,
          sizes: [
            { id: "s-den-s", name: "Size S", available: true },
            { id: "s-den-l", name: "Size L", available: false },
          ],
          modifier_groups: [sugar(true, true), topping],
        },
        {
          id: "i-sua",
          name: "Cà phê sữa đá",
          category_id: "c-coffee",
          available: false,
          modifier_groups: [sugar(true, true), topping],
        },
      ],
    },
    {
      id: "c-cake",
      name: "Bánh ngọt",
      items: [{ id: "i-croissant", name: "Croissant bơ tỏi", category_id: "c-cake", available: true }],
    },
  ],
};

describe("toAvailabilityView", () => {
  const view = toAvailabilityView(menu);

  it("flattens items with their category", () => {
    expect(view.items.map((i) => i.id)).toEqual(["i-den", "i-sua", "i-croissant"]);
    expect(view.items[2].categoryName).toBe("Bánh ngọt");
    expect(view.categories).toEqual([
      { id: "c-coffee", name: "Cà phê" },
      { id: "c-cake", name: "Bánh ngọt" },
    ]);
  });

  it("deduplicates modifier groups and options repeated under each item", () => {
    expect(view.groups.map((g) => g.id)).toEqual(["g-sugar", "g-top"]);
    expect(view.groups[0].options.map((o) => o.id)).toEqual(["o-100", "o-50"]);
    expect(view.groups[1].options[0].groupName).toBe("Topping thêm");
  });

  it("counts every item, size, and option once", () => {
    // 3 items + 2 sizes + 3 options = 8; off: i-sua, s-den-l, o-pearl
    expect(view.stats).toEqual({ total: 8, available: 5, unavailable: 3 });
    expect(view.unavailableRefs).toEqual([
      { kind: "size", id: "s-den-l", name: "Cà phê đen (Size L)" },
      { kind: "item", id: "i-sua", name: "Cà phê sữa đá" },
      { kind: "modifier_option", id: "o-pearl", name: "Trân châu trắng (Topping thêm)" },
    ]);
  });

  it("is empty for a missing menu", () => {
    expect(toAvailabilityView(null).stats).toEqual({ total: 0, available: 0, unavailable: 0 });
  });
});

describe("unorderable mapping & warnings", () => {
  it("maps server-computed unorderable info directly without recomputing client-side rules", () => {
    const blocked = toAvailabilityView({
      categories: [
        {
          id: "c",
          name: "C",
          items: [
            {
              id: "i-ret",
              name: "I1",
              available: true,
              unorderable: { reason: "GROUP_RETIRED", group_id: "g-old", group_name: "Topping cũ" },
            },
            {
              id: "i-local-looks-bad",
              name: "I2",
              available: true,
              sizes: [{ id: "s", name: "S", available: false }],
              modifier_groups: [sugar(false, false)],
              // No server unorderable field -> must stay null (no client-side copy).
            },
          ],
        },
      ],
    });
    expect(blocked.items[0].unorderable).toEqual({
      reason: "GROUP_RETIRED",
      groupId: "g-old",
      groupName: "Topping cũ",
    });
    expect(blocked.items[1].unorderable).toBeNull();
  });

  it("formats warnings for active unorderable reasons and suppresses non-active ones", () => {
    expect(availabilityWarning(null)).toBeNull();
    expect(availabilityWarning({ reason: "ITEM_UNAVAILABLE", groupId: null, groupName: null })).toBeNull();
    expect(availabilityWarning({ reason: "ITEM_RETIRED", groupId: null, groupName: null })).toBeNull();
    expect(availabilityWarning({ reason: "CATEGORY_RETIRED", groupId: null, groupName: null })).toBeNull();
    expect(availabilityWarning({ reason: "NO_SIZE_AVAILABLE", groupId: null, groupName: null })).toBe(
      "Không bán được: tất cả kích cỡ đều đang tạm hết",
    );
    expect(availabilityWarning({ reason: "PRICING_INVALID", groupId: null, groupName: null })).toBe(
      "Không bán được: chưa có kích cỡ còn hoạt động",
    );
    expect(availabilityWarning({ reason: "GROUP_RETIRED", groupId: "g-1", groupName: "Trân châu" })).toBe(
      "Không bán được: nhóm bắt buộc “Trân châu” đã ngừng bán",
    );
    expect(availabilityWarning({ reason: "GROUP_RETIRED", groupId: "g-1", groupName: null })).toBe(
      "Không bán được: nhóm bắt buộc nhóm tùy chọn bắt buộc đã ngừng bán",
    );
    expect(availabilityWarning({ reason: "GROUP_UNSATISFIABLE", groupId: "g-2", groupName: "Mức đường" })).toBe(
      "Không bán được: nhóm bắt buộc “Mức đường” không đủ tùy chọn còn hàng",
    );
  });

  it("detects whether an unsatisfiable group has any active option switched off", () => {
    const view = toAvailabilityView(menu);
    expect(hasUnavailableOptionInGroup(view, "g-top")).toBe(true);
    expect(hasUnavailableOptionInGroup(view, "g-sugar")).toBe(false);
    expect(hasUnavailableOptionInGroup(view, "g-missing")).toBe(false);
    expect(hasUnavailableOptionInGroup(view, null)).toBe(false);
  });
});

describe("applyAvailability", () => {
  it("patches every occurrence of an option without mutating the input", () => {
    const next = applyAvailability(menu, "modifier_option", "o-pearl", true);
    const options = next.categories!.flatMap((c) => c.items ?? []).flatMap((i) => i.modifier_groups ?? []).flatMap((g) => g.options ?? []);
    expect(options.filter((o) => o.id === "o-pearl").every((o) => o.available)).toBe(true);
    expect(menu.categories![0].items![0].modifier_groups![1].options![0].available).toBe(false);
  });

  it("patches an item and a size", () => {
    const next = applyAvailability(applyAvailability(menu, "item", "i-sua", true), "size", "s-den-l", true);
    const view = toAvailabilityView(next);
    expect(view.unavailableRefs.map((r) => r.id)).toEqual(["o-pearl"]);
  });

  it("clears ITEM_UNAVAILABLE optimistically when turning an item back ON", () => {
    const m: CatalogAvailabilityMenuResponse = {
      categories: [
        {
          id: "c",
          name: "C",
          items: [
            { id: "i-1", name: "A", available: false, unorderable: { reason: "ITEM_UNAVAILABLE" } },
            { id: "i-2", name: "B", available: false, unorderable: { reason: "GROUP_RETIRED", group_id: "g", group_name: "G" } },
          ],
        },
      ],
    };
    const next1 = applyAvailability(m, "item", "i-1", true);
    expect(next1.categories![0].items![0].unorderable).toBeUndefined();
    const next2 = applyAvailability(m, "item", "i-2", true);
    expect(next2.categories![0].items![1].unorderable?.reason).toBe("GROUP_RETIRED");
  });
});

describe("restore helpers", () => {
  const refs = toAvailabilityView(menu).unavailableRefs;

  it("turns every ref on", () => {
    expect(toRestoreChanges(refs)).toEqual([
      { kind: "size", id: "s-den-l", available: true },
      { kind: "item", id: "i-sua", available: true },
      { kind: "modifier_option", id: "o-pearl", available: true },
    ]);
  });

  it("keeps the intent id while the list is unchanged and renews it when the list changes", () => {
    const first = nextIntent(null, refsKey(refs));
    expect(nextIntent(first, refsKey(refs))).toBe(first);
    const changed = nextIntent(first, refsKey(refs.slice(1)));
    expect(changed.id).not.toBe(first.id);
  });
});

describe("nextRestoreList", () => {
  const opened: AvailabilityRef[] = [{ kind: "item", id: "i-1", name: "Cà phê" }];
  const grown: AvailabilityRef[] = [...opened, { kind: "item", id: "i-2", name: "Trà đào" }];

  it("captures the live list when the dialog opens", () => {
    expect(nextRestoreList(null, true, opened)).toBe(opened);
  });

  it("ignores items marked sold out while the dialog is open", () => {
    expect(nextRestoreList(opened, true, grown)).toBe(opened);
  });

  it("forgets the list on close, so the next opening captures a new one", () => {
    expect(nextRestoreList(opened, false, grown)).toBeNull();
  });
});
