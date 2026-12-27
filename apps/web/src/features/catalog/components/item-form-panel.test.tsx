// apps/web/src/features/catalog/components/item-form-panel.test.tsx
import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { CatCategory, CatGroup } from "../lib/catalog-model";
import { itemFormFrom } from "../lib/forms";
import { ItemFormPanel, type ItemFormPanelProps } from "./item-form-panel";

const categories: CatCategory[] = [
  {
    id: "c-tea",
    name: "Trà",
    icon: null,
    displayOrder: 1,
    groupIds: ["g-ice"],
    retiredGroupIds: [],
    preparationStationId: null,
    stationName: null,
    skipKitchenTicket: false,
    printLabel: true,
  },
];
const groups: CatGroup[] = [
  { id: "g-ice", name: "Mức đá", min: 1, max: 1, options: [], defaultOptionIds: [] },
  { id: "g-top", name: "Topping trà", min: 0, max: 3, options: [], defaultOptionIds: [] },
];

function props(patch: Partial<ItemFormPanelProps>): ItemFormPanelProps {
  return {
    form: itemFormFrom(null, "c-tea"),
    errors: {},
    isEdit: false,
    busy: false,
    results: null,
    categories,
    groups,
    storedImageUrl: null,
    onChange: () => {},
    onPickImage: () => {},
    onRemoveSize: () => {},
    onSave: () => {},
    onClose: () => {},
    ...patch,
  };
}

describe("ItemFormPanel", () => {
  it("offers the pricing mode toggle only when creating", () => {
    expect(renderToString(<ItemFormPanel {...props({})} />)).toContain("Định giá Đa Kích cỡ");
    expect(renderToString(<ItemFormPanel {...props({ isEdit: true })} />)).not.toContain("Định giá Đa Kích cỡ");
  });

  it("lists inherited groups apart from the extra group chips", () => {
    const html = renderToString(<ItemFormPanel {...props({})} />);
    expect(html).toContain("Nhóm tùy chọn Kế thừa từ Danh mục");
    expect(html).toContain("Mức đá");
    expect(html).toContain("Topping trà");
  });

  it("shows field errors and the retire button when editing", () => {
    const html = renderToString(
      <ItemFormPanel {...props({ isEdit: true, errors: { name: "Vui lòng nhập tên món" }, onRetire: () => {} })} />,
    );
    expect(html).toContain("Vui lòng nhập tên món");
    expect(html).toContain("Xóa món ăn");
    expect(html).toContain("LƯU MÓN ĂN (Ctrl+S)");
  });

  it("renders GROUP_RETIRED remediation banners for direct, inherited, and both attachments", () => {
    const retiredGrp = { id: "g-old", name: "Topping cũ", min: 1, max: 1 };
    const directHtml = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          categoryName: "Trà",
          unorderable: { reason: "GROUP_RETIRED", groupId: "g-old", groupName: "Topping cũ" },
          retiredDirectGroups: [retiredGrp],
          onDetachRetiredGroup: () => {},
        })}
      />,
    );
    expect(directHtml).toContain("nhóm tùy chọn bắt buộc “Topping cũ” đã ngừng bán. Nhóm này đang được gán trực tiếp cho món.");
    expect(directHtml).toContain("Gỡ “Topping cũ” khỏi món");

    const inhHtml = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          categoryName: "Trà",
          unorderable: { reason: "GROUP_RETIRED", groupId: "g-old", groupName: "Topping cũ" },
          retiredInheritedGroups: [retiredGrp],
          onDetachRetiredGroup: () => {},
        })}
      />,
    );
    expect(inhHtml).toContain("Nhóm này đang được kế thừa từ danh mục “Trà”.");
    expect(inhHtml).toContain("Gỡ “Topping cũ” khỏi danh mục “Trà”");

    const bothHtml = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          categoryName: "Trà",
          unorderable: { reason: "GROUP_RETIRED", groupId: "g-old", groupName: "Topping cũ" },
          retiredDirectGroups: [retiredGrp],
          retiredInheritedGroups: [retiredGrp],
          onDetachRetiredGroup: () => {},
        })}
      />,
    );
    expect(bothHtml).toContain("Nhóm này đang được gán cho cả món và danh mục “Trà”.");
    expect(bothHtml).toContain("Gỡ “Topping cũ” khỏi món và danh mục");
  });

  it("renders GROUP_UNSATISFIABLE, NO_SIZE_AVAILABLE, PRICING_INVALID, and ITEM_UNAVAILABLE with retired groups still visible", () => {
    const unsatOff = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          unorderable: { reason: "GROUP_UNSATISFIABLE", groupId: "g-ice", groupName: "Mức đá" },
          groupHasOffOption: true,
          onOpenAvailability: () => {},
        })}
      />,
    );
    expect(unsatOff).toContain("Món đang ẩn khỏi thực đơn bán hàng vì nhóm tùy chọn bắt buộc “Mức đá” không đủ lựa chọn đang còn hàng.");
    expect(unsatOff).toContain("Mở Món tạm hết để bật lại");

    const unsatRetiredOpt = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          unorderable: { reason: "GROUP_UNSATISFIABLE", groupId: "g-ice", groupName: "Mức đá" },
          groupHasOffOption: false,
          onOpenGroup: () => {},
        })}
      />,
    );
    expect(unsatRetiredOpt).toContain("Chỉnh nhóm “Mức đá”");

    const pricingHtml = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          unorderable: { reason: "PRICING_INVALID", groupId: null, groupName: null },
        })}
      />,
    );
    expect(pricingHtml).toContain("chưa có kích cỡ nào còn hoạt động");

    const noSizeHtml = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          unorderable: { reason: "NO_SIZE_AVAILABLE", groupId: null, groupName: null },
          onOpenAvailability: () => {},
        })}
      />,
    );
    expect(noSizeHtml).toContain("tất cả kích cỡ đều đang tạm hết hàng");

    const maskedHtml = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          unorderable: { reason: "ITEM_UNAVAILABLE", groupId: null, groupName: null },
          retiredDirectGroups: [{ id: "g-old", name: "Nhóm cũ", min: 1, max: 1 }],
          categories: [{ ...categories[0]!, retiredGroupIds: ["g-old-opt"] }],
          retiredGroups: [{ id: "g-old-opt", name: "Tùy chọn cũ", min: 0, max: 1 }],
          onOpenAvailability: () => {},
          onDetachRetiredGroup: () => {},
        })}
      />,
    );
    expect(maskedHtml).toContain("Món đang tạm tắt hết hàng nên không hiển thị trên thực đơn bán hàng.");
    expect(maskedHtml).toContain("Nhóm cũ");
    expect(maskedHtml).toContain("Tùy chọn cũ");
    expect(maskedHtml).toContain("Đã ngừng bán");
    expect(maskedHtml).toContain("Gỡ khỏi danh mục “Trà”");
  });

  it("follows the selected category for retired inherited rows while the banner keeps the saved one", () => {
    const saved = { id: "g-old", name: "Topping cũ", min: 1, max: 1 };
    const selected = { id: "g-coffee-old", name: "Sữa cũ", min: 1, max: 1 };
    const html = renderToString(
      <ItemFormPanel
        {...props({
          isEdit: true,
          form: itemFormFrom(null, "c-coffee"),
          categories: [
            { ...categories[0]!, retiredGroupIds: ["g-old"] },
            { ...categories[0]!, id: "c-coffee", name: "Cà phê", groupIds: [], retiredGroupIds: ["g-coffee-old"] },
          ],
          categoryName: "Trà",
          unorderable: { reason: "GROUP_RETIRED", groupId: "g-old", groupName: "Topping cũ" },
          retiredInheritedGroups: [saved],
          retiredGroups: [saved, selected],
          onDetachRetiredGroup: () => {},
        })}
      />,
    );
    expect(html).toContain("Gỡ “Topping cũ” khỏi danh mục “Trà”");
    expect(html).toContain("Sữa cũ");
    expect(html).toContain("Gỡ khỏi danh mục “Cà phê”");
    expect(html).not.toContain("Gỡ khỏi danh mục “Trà”");
  });

  it("hides a retired inherited row the saved item already excludes", () => {
    const html = renderToString(
      <ItemFormPanel
        {...props({
          categories: [{ ...categories[0]!, retiredGroupIds: ["g-old"] }],
          retiredGroups: [{ id: "g-old", name: "Nhóm cũ", min: 1, max: 1 }],
          retiredExcludedGroupIds: ["g-old"],
        })}
      />,
    );
    expect(html).not.toContain("Nhóm cũ");
  });
});
