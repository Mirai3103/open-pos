import { describe, it, expect } from "bun:test";
import { renderToString } from "react-dom/server";

import { MenuItemCard } from "./menu-item-card";
import type { CatalogSellableItemResponse } from "@/api/generated/models";

const baseItem: CatalogSellableItemResponse = {
  id: "item-1",
  category_id: "cat-1",
  name: "Cà phê sữa đá",
  price_vnd: 29000,
  available: true,
};

const noop = () => {};

describe("MenuItemCard media well", () => {
  it("renders the item image from the API and never the placeholder service", () => {
    const html = renderToString(
      <MenuItemCard
        item={{ ...baseItem, image_url: "/media/catalog/abc.jpg" }}
        onSelect={noop}
      />,
    );
    expect(html).toContain('src="/media/catalog/abc.jpg"');
    expect(html).not.toContain("placewaifu");
  });

  it("falls back to the icon well when the item has no image", () => {
    const html = renderToString(<MenuItemCard item={baseItem} onSelect={noop} />);
    expect(html).not.toContain("<img");
    expect(html).toContain("lucide-coffee");
  });

  it("renders the item name", () => {
    const html = renderToString(<MenuItemCard item={baseItem} onSelect={noop} />);
    expect(html).toContain("Cà phê sữa đá");
  });
});

describe("MenuItemCard order hints", () => {
  it("shows the shortcut code the search box accepts", () => {
    const html = renderToString(<MenuItemCard item={baseItem} onSelect={noop} />);
    expect(html).toMatch(/data-slot="item-code"[^>]*>CFSD</);
  });

  it("omits the code when the name has no letters or digits", () => {
    const html = renderToString(<MenuItemCard item={{ ...baseItem, name: "—" }} onSelect={noop} />);
    expect(html).not.toContain('data-slot="item-code"');
  });

  it("shows how many are already in the order, and nothing at zero", () => {
    expect(renderToString(<MenuItemCard item={baseItem} onSelect={noop} orderedQuantity={2} />)).toContain(
      'aria-label="Đang có 2 trong đơn"',
    );
    expect(renderToString(<MenuItemCard item={baseItem} onSelect={noop} orderedQuantity={0} />)).not.toContain(
      "trong đơn",
    );
  });

  it("gives an item without an image a shorter well", () => {
    const bare = renderToString(<MenuItemCard item={baseItem} onSelect={noop} />);
    expect(bare).toContain("h-16");
    expect(bare).not.toContain("aspect-[16/10]");
    const pictured = renderToString(<MenuItemCard item={{ ...baseItem, image_url: "/a.jpg" }} onSelect={noop} />);
    expect(pictured).toContain("aspect-[16/10]");
  });
});
