// apps/web/src/features/catalog/components/item-card.test.tsx
import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import type { CatItem } from "../lib/catalog-model";
import { ItemCard } from "./item-card";

const item: CatItem = {
  id: "i",
  categoryId: "c",
  name: "Cà phê sữa đá",
  code: null,
  badge: "BEST_SELLER",
  description: null,
  imageUrl: "/media/catalog/a.webp",
  priceVnd: 29000,
  available: true,
  unorderable: null,
  sizes: [],
  directGroupIds: [],
  excludedGroupIds: [],
  retiredDirectGroupIds: [],
  retiredExcludedGroupIds: [],
};

describe("ItemCard", () => {
  it("shows the image, derived code, badge, price, and group count", () => {
    const html = renderToString(<ItemCard item={item} categoryName="Cà phê" groupCount={2} onOpen={() => {}} />);
    expect(html).toContain("/media/catalog/a.webp");
    expect(html).toContain("cfsd");
    expect(html).toContain("Bán chạy");
    expect(html).toContain(formatVND(29000));
    expect(html).toContain("2 nhóm topping");
    expect(html).toContain("border-border");
  });

  it("renders destructive badge and border for ITEM_UNAVAILABLE", () => {
    const html = renderToString(
      <ItemCard
        item={{ ...item, available: false, unorderable: { reason: "ITEM_UNAVAILABLE", groupId: null, groupName: null } }}
        categoryName="Cà phê"
        groupCount={0}
        onOpen={() => {}}
      />,
    );
    expect(html).toContain("Tạm hết hàng");
    expect(html).toContain("border-destructive/40");
  });

  it("renders warning badges and border for all non-availability unorderable reasons", () => {
    const cases: Array<[NonNullable<CatItem["unorderable"]>, string]> = [
      [{ reason: "NO_SIZE_AVAILABLE", groupId: null, groupName: null }, "Hết kích cỡ"],
      [{ reason: "PRICING_INVALID", groupId: null, groupName: null }, "Chưa có kích cỡ"],
      [{ reason: "GROUP_RETIRED", groupId: "g-1", groupName: "Topping cũ" }, "Nhóm “Topping cũ” đã ngừng bán"],
      [{ reason: "GROUP_UNSATISFIABLE", groupId: "g-2", groupName: "Mức đường" }, "Thiếu tùy chọn: Mức đường"],
    ];
    for (const [unorderable, label] of cases) {
      const html = renderToString(
        <ItemCard item={{ ...item, unorderable }} categoryName="Cà phê" groupCount={1} onOpen={() => {}} />,
      );
      expect(html).toContain(label);
      expect(html).toContain("border-warning/50");
    }
  });
});
