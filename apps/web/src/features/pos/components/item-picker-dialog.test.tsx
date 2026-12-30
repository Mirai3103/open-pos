import { describe, it, expect, mock } from "bun:test";
import { renderToString } from "react-dom/server";
import { ItemPickerDialog, ItemPickerBody, PickerStockNotice } from "./item-picker-dialog";
import type { CatalogSellableItemResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import type { DroppedSelection } from "../api/sales-session-command";

const mockItemWithSizesAndModifiers: CatalogSellableItemResponse = {
  id: "item-1",
  name: "Cà phê sữa đá",
  price_vnd: 25000,
  is_available: true,
  category_id: "cat-coffee",
  sizes: [
    { id: "size-s", name: "Nhỏ (S)", price_vnd: 25000 },
    { id: "size-m", name: "Vừa (M)", price_vnd: 30000 },
    { id: "size-l", name: "Lớn (L)", price_vnd: 35000 },
  ],
  modifier_groups: [
    {
      id: "group-sweetness",
      name: "Độ ngọt",
      min_selections: 1,
      max_selections: 1,
      default_option_ids: ["opt-sugar-100"],
      options: [
        { id: "opt-sugar-100", name: "100% đường", surcharge_vnd: 0 },
        { id: "opt-sugar-50", name: "50% đường", surcharge_vnd: 0 },
        { id: "opt-sugar-0", name: "Không đường", surcharge_vnd: 0 },
      ],
    },
    {
      id: "group-toppings",
      name: "Topping thêm",
      min_selections: 0,
      max_selections: 3,
      options: [
        { id: "opt-flan", name: "Bánh Flan", surcharge_vnd: 8000 },
        { id: "opt-jelly", name: "Thạch cà phê", surcharge_vnd: 5000 },
      ],
    },
  ],
};

const mockSimpleItem: CatalogSellableItemResponse = {
  id: "item-2",
  name: "Bánh mì que",
  price_vnd: 15000,
  is_available: true,
  category_id: "cat-food",
};

describe("ItemPickerDialog", () => {
  it("exports ItemPickerDialog component function", () => {
    expect(typeof ItemPickerDialog).toBe("function");
  });

  it("renders nothing when isOpen is false", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={mockItemWithSizesAndModifiers}
        isOpen={false}
        onClose={mock()}
        onConfirm={mock()}
      />,
    );
    expect(html).toBe("");
  });

  it("renders nothing when item is null", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={null}
        isOpen={true}
        onClose={mock()}
        onConfirm={mock()}
      />,
    );
    expect(html).toBe("");
  });

  it("renders dialog with header, sizes, modifier groups, and initial calculations", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={mockItemWithSizesAndModifiers}
        isOpen={true}
        onClose={mock()}
        onConfirm={mock()}
      />,
    );

    // Header checks
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Tùy chọn kích cỡ, topping &amp; ghi chú");
    expect(html).toContain("picker-dialog-title");

    // Size section checks
    expect(html).toContain("Kích cỡ");
    expect(html).toContain("Bắt buộc chọn 1");
    expect(html).toContain("Nhỏ (S)");
    expect(html).toContain("Vừa (M)");
    expect(html).toContain("Lớn (L)");

    // Modifier group checks
    expect(html).toContain("Độ ngọt");
    expect(html).toContain("100% đường");
    expect(html).toContain("50% đường");
    expect(html).toContain("Topping thêm");
    expect(html).toContain("Bánh Flan");
    expect(html).toContain("Thạch cà phê");

    // Stepper and CTA
    expect(html).toContain("Thêm vào đơn");
    expect(html).toContain("Ghi chú pha chế");
    expect(html).toContain("min-h-[48px]");
  });

  it("renders simple item without size or modifier sections", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={mockSimpleItem}
        isOpen={true}
        onClose={mock()}
        onConfirm={mock()}
      />,
    );

    expect(html).toContain("Bánh mì que");
    expect(html).not.toContain("Kích cỡ");
    expect(html).not.toContain("Topping thêm");
    expect(html).toContain("Thêm vào đơn");
  });

  it("renders default selections when initialValues are omitted", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={mockItemWithSizesAndModifiers}
        isOpen={true}
        onClose={mock()}
        onConfirm={mock()}
      />,
    );

    // Default size is size-s (Nhỏ S)
    expect(html).toContain("Nhỏ (S)");
    expect(html).toContain("0/200");
    expect(html).toContain('>1</span>');
    // Unit price = 25000 + 0, qty = 1 => 25,000 VND
    expect(html).toContain(formatVND(25000));
  });

  it("respects custom confirmLabel and initial values for size, modifier, note, quantity, and total", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={mockItemWithSizesAndModifiers}
        initialValues={{
          sizeId: "size-m",
          selectedOptionIds: ["opt-flan"],
          preparationNote: "Giao gấp",
          quantity: 3,
        }}
        isOpen={true}
        onClose={mock()}
        onConfirm={mock()}
        confirmLabel="Cập nhật món"
      />,
    );

    // Custom confirm label
    expect(html).toContain("Cập nhật món");

    // Note value and counter
    expect(html).toContain('value="Giao gấp"');
    expect(html).toContain("8/200");

    // Quantity display
    expect(html).toContain('>3</span>');

    // Unit price: 30,000 (size M) + 8,000 (flan) = 38,000; total for 3 = 114,000 VND
    expect(html).toContain(formatVND(114000));

    // Size M should be selected with primary highlight ring
    expect(html).toMatch(
      /class="[^"]*ring-2 ring-primary\/20[^"]*"[^>]*><span[^>]*>Vừa \(M\)/,
    );

    // Flan option should be selected with primary highlight ring
    expect(html).toMatch(
      /class="[^"]*ring-2 ring-primary\/20[^"]*"[^>]*><span[^>]*>Bánh Flan/,
    );
  });

  it("enforces minimum touch targets >= 48px on all interactive elements", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={mockItemWithSizesAndModifiers}
        isOpen={true}
        onClose={mock()}
        onConfirm={mock()}
      />,
    );

    // All buttons should have min-h-[48px]
    const buttonMatches = html.match(/<button[^>]*>/g) ?? [];
    expect(buttonMatches.length).toBeGreaterThan(0);
    for (const btn of buttonMatches) {
      expect(btn).toContain("min-h-[48px]");
    }
  });

  it("uses font-mono for whole VND prices and numbers", () => {
    const html = renderToString(
      <ItemPickerDialog
        item={mockItemWithSizesAndModifiers}
        isOpen={true}
        onClose={mock()}
        onConfirm={mock()}
      />,
    );

    expect(html).toContain("font-mono");
    expect(html).toContain("tabular-nums");
  });
});

describe("ItemPickerBody", () => {
  it("renders the picker controls without the dialog chrome", () => {
    const html = renderToString(
      <ItemPickerBody item={mockItemWithSizesAndModifiers} onConfirm={() => {}} confirmLabel="Xem trước" />,
    );
    expect(html).toContain("Nhỏ (S)");
    expect(html).toContain("Độ ngọt");
    expect(html).toContain("Xem trước");
    expect(html).not.toContain('role="dialog"');
  });
});

describe("PickerStockNotice", () => {
  it("renders nothing while the selection is still sold", () => {
    expect(renderToString(<PickerStockNotice soldOut={false} lost={{ options: [] }} onDropOptions={() => {}} />)).toBe("");
  });

  it("asks for another size and offers to drop the sold out options", () => {
    const html = renderToString(
      <PickerStockNotice
        soldOut={false}
        lost={{ sizeName: "Size L", options: [{ id: "a", name: "Bánh flan" }, { id: "b", name: "Thạch" }] }}
        onDropOptions={() => {}}
      />,
    );
    expect(html).toContain('role="alert"');
    expect(html).toContain("Size L vừa hết");
    expect(html).toContain("Bánh flan, Thạch vừa hết");
    expect(html).toContain("min-h-[48px]");
  });

  it("says when the whole item is gone", () => {
    const html = renderToString(<PickerStockNotice soldOut lost={{ options: [] }} onDropOptions={() => {}} />);
    expect(html).toContain("Món này vừa hết");
  });
});

describe("ItemPickerBody for an item that left the menu", () => {
  it("disables the confirm button", () => {
    const html = renderToString(<ItemPickerBody item={mockSimpleItem} soldOut onConfirm={() => {}} confirmLabel="Thêm" />);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*><span>Thêm<\/span>/);
  });
});

describe("ItemPickerBody opened on a draft line with dropped choices", () => {
  const render = (dropped: DroppedSelection, initialValues: Parameters<typeof ItemPickerBody>[0]["initialValues"]) =>
    renderToString(
      <ItemPickerBody
        item={mockItemWithSizesAndModifiers}
        initialValues={initialValues}
        dropped={dropped}
        onConfirm={() => {}}
        confirmLabel="Cập nhật món"
      />,
    );
  const confirm = (html: string) => html.match(/<button[^>]*><span>Cập nhật món<\/span>/)?.[0] ?? "";

  it("names what is no longer sold and what is only out of stock", () => {
    const html = render(
      { size: false, gone: ["70% đường"], temporary: ["Trân châu", "Flan"] },
      { sizeId: "size-m", selectedOptionIds: ["opt-sugar-50"] },
    );

    expect(html).toContain('role="alert"');
    expect(html).toContain("“70% đường” không còn bán. Vui lòng chọn lại.");
    expect(html).toContain("“Trân châu”, “Flan” tạm hết. Vui lòng chọn lại.");
    expect(confirm(html)).not.toContain('disabled=""');
  });

  it("keeps confirm disabled until a dropped required choice is made again", () => {
    const html = render(
      { size: false, gone: ["70% đường"], temporary: [] },
      { sizeId: "size-m", selectedOptionIds: [] },
    );
    expect(confirm(html)).toContain('disabled=""');
  });

  it("chooses no size for staff when the line's size was dropped", () => {
    const html = render(
      { size: true, gone: ["XL"], temporary: [] },
      { sizeId: undefined, selectedOptionIds: ["opt-sugar-50"] },
    );
    expect(html).not.toMatch(/ring-2 ring-primary\/20[^"]*"[^>]*><span[^>]*>Nhỏ/);
    expect(confirm(html)).toContain('disabled=""');
  });

  it("shows no notice when nothing was dropped", () => {
    const html = render({ size: false, gone: [], temporary: [] }, { sizeId: "size-m", selectedOptionIds: ["opt-sugar-50"] });
    expect(html).not.toContain("Vui lòng chọn lại");
  });
});
