import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { StockCard, type StockCardProps } from "./availability-item-card";
import type { StockCard as StockCardData } from "../lib/availability-cards";

const base: StockCardData = {
  kind: "item",
  id: "i",
  name: "Cà phê đen",
  code: "CFD",
  groupName: "Cà phê Việt",
  scope: "c",
  detail: "S / L",
  available: true,
  sizes: [
    { id: "s", name: "Size S", available: true },
    { id: "l", name: "Size L", available: false },
  ],
  unorderable: null,
  icon: "coffee",
  priceVnd: 25_000,
  imageUrl: null,
};

const render = (card: StockCardData, extra: Partial<StockCardProps> = {}) =>
  renderToString(<StockCard card={card} onToggle={() => {}} {...extra} />);

describe("StockCard", () => {
  it("shows name, code, price, group with sizes, state, and one switch per size", () => {
    const html = render(base);
    expect(html).toContain("Cà phê đen");
    expect(html).toContain("CFD");
    expect(html).toMatch(/25\.000/);
    expect(html).toContain("Cà phê Việt (S / L)");
    expect(html).toContain(">Còn hàng<");
    expect(html).toContain('aria-label="Size S"');
    expect(html).toContain(">S<");
    expect(html).toContain('aria-label="Size L"');
    expect(html).toContain(">L<");
    expect(html.match(/role="switch"/g)).toHaveLength(3);
    expect(html).toContain('aria-checked="false"');
  });

  it("marks a card that is off without a redundant amber banner", () => {
    const html = render({
      ...base,
      available: false,
      unorderable: { reason: "ITEM_UNAVAILABLE", groupId: null, groupName: null },
    });
    expect(html).toContain(">Tạm hết<");
    expect(html).toContain("border-destructive/40");
    expect(html).not.toContain("bg-warning-soft");
  });

  it("is as tall with sizes as without", () => {
    for (const html of [render(base), render({ ...base, sizes: [] })]) {
      expect(html).toContain("min-h-[138px]");
      expect(html).not.toContain("border-t");
    }
  });

  it("shows a dash when no price is known", () => {
    expect(render({ ...base, priceVnd: null })).toContain("—");
  });

  it("renders NO_SIZE_AVAILABLE warning without extra action button", () => {
    const html = render({
      ...base,
      unorderable: { reason: "NO_SIZE_AVAILABLE", groupId: null, groupName: null },
    });
    expect(html).toContain("border-warning/50");
    expect(html).toContain("Không bán được: tất cả kích cỡ đều đang tạm hết");
    expect(html).not.toContain("Mở trong Thực đơn");
    expect(html).not.toContain("Liên hệ Quản lý");
  });

  it("gates PRICING_INVALID and GROUP_RETIRED catalog links by canAdministerCatalog", () => {
    const pricingCard: StockCardData = {
      ...base,
      unorderable: { reason: "PRICING_INVALID", groupId: null, groupName: null },
    };
    const mgrPricing = render(pricingCard, { canAdministerCatalog: true, onOpenCatalog: () => {} });
    expect(mgrPricing).toContain("Không bán được: chưa có kích cỡ còn hoạt động");
    expect(mgrPricing).toContain("Mở trong Thực đơn");
    const staffPricing = render(pricingCard, { canAdministerCatalog: false });
    expect(staffPricing).toContain("Liên hệ Quản lý để thêm kích cỡ");
    expect(staffPricing).not.toContain("Mở trong Thực đơn");

    const retiredCard: StockCardData = {
      ...base,
      unorderable: { reason: "GROUP_RETIRED", groupId: "g-old", groupName: "Topping cũ" },
    };
    const mgrRetired = render(retiredCard, { canAdministerCatalog: true, onOpenCatalog: () => {} });
    expect(mgrRetired).toContain("Không bán được: nhóm bắt buộc “Topping cũ” đã ngừng bán");
    expect(mgrRetired).toContain("Mở trong Thực đơn");
    const staffRetired = render(retiredCard, { canAdministerCatalog: false });
    expect(staffRetired).toContain("Liên hệ Quản lý để gỡ nhóm đã ngừng bán");
    expect(staffRetired).not.toContain("Mở trong Thực đơn");
  });

  it("shows inspect-options button when GROUP_UNSATISFIABLE has off options and catalog link/hint otherwise", () => {
    const card: StockCardData = {
      ...base,
      unorderable: { reason: "GROUP_UNSATISFIABLE", groupId: "g-sugar", groupName: "Mức đường" },
    };
    const withOff = render(card, {
      canAdministerCatalog: false,
      hasOffOptionForGroup: true,
      onInspectGroupOptions: () => {},
    });
    expect(withOff).toContain("Không bán được: nhóm bắt buộc “Mức đường” không đủ tùy chọn còn hàng");
    expect(withOff).toContain("Xem tùy chọn “Mức đường”");

    const mgrNoOff = render(card, {
      canAdministerCatalog: true,
      hasOffOptionForGroup: false,
      onOpenCatalog: () => {},
    });
    expect(mgrNoOff).toContain("Chỉnh nhóm trong Thực đơn");

    const staffNoOff = render(card, {
      canAdministerCatalog: false,
      hasOffOptionForGroup: false,
    });
    expect(staffNoOff).toContain("Liên hệ Quản lý để chỉnh nhóm tùy chọn");
    expect(staffNoOff).not.toContain("Chỉnh nhóm trong Thực đơn");
  });

  it("renders a topping without size switches", () => {
    const html = render({ ...base, kind: "modifier_option", sizes: [], code: "TOP-TCT", detail: "1 phần thêm", groupName: "Topping thêm" });
    expect(html).toContain("Topping thêm (1 phần thêm)");
    expect(html.match(/role="switch"/g)).toHaveLength(1);
  });
});
