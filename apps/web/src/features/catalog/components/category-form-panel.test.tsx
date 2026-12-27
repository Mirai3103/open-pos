// apps/web/src/features/catalog/components/category-form-panel.test.tsx
import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { CategoryForm } from "../lib/forms";
import { CategoryFormPanel } from "./category-form-panel";

const baseForm: CategoryForm = {
  name: "Trà",
  icon: "leaf",
  displayOrder: 2,
  groupIds: ["g-ice"],
  preparationStationId: "st-bar",
  skipKitchenTicket: false,
  printLabel: true,
};

const stations = [
  { id: "st-bar", name: "Quầy Bar", displayOrder: 1 },
  { id: "st-kitchen", name: "Bếp nóng", displayOrder: 2 },
];

describe("CategoryFormPanel", () => {
  it("renders the fields, default-group chips, and footer, hiding routing when all 3 features are OFF", () => {
    const html = renderToString(
      <CategoryFormPanel
        form={baseForm}
        errors={{ displayOrder: "Thứ tự hiển thị từ 0 đến 9999" }}
        isEdit
        busy={false}
        results={null}
        groups={[{ id: "g-ice", name: "Mức đá", min: 1, max: 1, options: [], defaultOptionIds: [] }]}
        stations={stations}
        features={{ preparationStations: false, kitchenTicketPrinting: false, cupLabelPrinting: false }}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
        onRetire={() => {}}
      />,
    );
    expect(html).toContain("Tên danh mục");
    expect(html).toContain("Biểu tượng danh mục");
    expect(html).toContain("Mức đá");
    expect(html).toContain("Thứ tự hiển thị từ 0 đến 9999");
    expect(html).toContain("Xóa danh mục");
    expect(html).toContain("LƯU DANH MỤC");
    expect(html).not.toContain("Chế biến &amp; In ấn");
    expect(html).not.toContain("Quầy pha chế / bếp");
    expect(html).not.toContain("Bỏ qua in phiếu bếp");
    expect(html).not.toContain("In tem dán ly");
  });

  it("renders only the controls whose corresponding Store Feature is ON", () => {
    const onlyKitchen = renderToString(
      <CategoryFormPanel
        form={baseForm}
        errors={{}}
        isEdit
        busy={false}
        results={null}
        groups={[]}
        stations={stations}
        features={{ preparationStations: false, kitchenTicketPrinting: true, cupLabelPrinting: false }}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
      />,
    );
    expect(onlyKitchen).toContain("Chế biến &amp; In ấn");
    expect(onlyKitchen).toContain("Bỏ qua in phiếu bếp");
    expect(onlyKitchen).not.toContain("Quầy pha chế / bếp");
    expect(onlyKitchen).not.toContain("In tem dán ly");

    const allOn = renderToString(
      <CategoryFormPanel
        form={baseForm}
        errors={{}}
        isEdit
        busy={false}
        results={null}
        groups={[]}
        stations={stations}
        features={{ preparationStations: true, kitchenTicketPrinting: true, cupLabelPrinting: true }}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
      />,
    );
    expect(allOn).toContain("Chế biến &amp; In ấn");
    expect(allOn).toContain("Quầy pha chế / bếp");
    expect(allOn).toContain("Quầy chung (mặc định)");
    expect(allOn).toContain("Quầy Bar");
    expect(allOn).toContain("Bếp nóng");
    expect(allOn).toContain("Bỏ qua in phiếu bếp");
    expect(allOn).toContain("In tem dán ly");
    expect(allOn).not.toContain("Nhóm đã ngừng bán vẫn đang gắn với danh mục");
  });

  it("renders retired attached groups warning box with detach button when present", () => {
    const html = renderToString(
      <CategoryFormPanel
        form={baseForm}
        errors={{}}
        isEdit
        busy={false}
        results={null}
        groups={[]}
        retiredGroups={[
          { id: "g-old-req", name: "Topping cũ", min: 1, max: 1 },
          { id: "g-old-opt", name: "Sốt cũ", min: 0, max: 1 },
        ]}
        onDetachRetiredGroup={() => {}}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
      />,
    );
    expect(html).toContain("Nhóm đã ngừng bán vẫn đang gắn với danh mục");
    expect(html).toContain("Topping cũ");
    expect(html).toContain("bắt buộc");
    expect(html).toContain("Sốt cũ");
    expect(html).toContain("Gỡ khỏi danh mục");
  });
});
