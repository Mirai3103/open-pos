import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { SalesDraftEstimateItem, SalesDraftItemResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { itemDiscountVnd } from "@/lib/discounts";
import { DraftItemRow } from "./draft-item-row";
import { LinePrice } from "./line-price";

const struck = (html: string) => html.match(/<s [^>]*>(.*?)<\/s>/)?.[1];
const afterStruck = (html: string) => html.split("</s>")[1] ?? "";

describe("LinePrice", () => {
  it("strikes the menu price and shows the price after the item discount", () => {
    const html = renderToString(<LinePrice menuVnd={39_000} discountVnd={8_000} />);
    expect(struck(html)).toBe(formatVND(39_000));
    expect(afterStruck(html)).toContain(formatVND(31_000));
  });

  it("shows one plain price without a discount", () => {
    const html = renderToString(<LinePrice menuVnd={39_000} discountVnd={0} />);
    expect(struck(html)).toBeUndefined();
    expect(html).toContain(formatVND(39_000));
  });

  it("shows 0 ₫ for a line that is free", () => {
    expect(afterStruck(renderToString(<LinePrice menuVnd={39_000} discountVnd={39_000} />))).toContain(formatVND(0));
  });
});

describe("DraftItemRow discounted price", () => {
  const item: SalesDraftItemResponse = { id: "i1", name: "Bạc xỉu", price_vnd: 39_000, quantity: 1, available: true };
  const row = (estimateItems?: SalesDraftEstimateItem[]) =>
    renderToString(
      <DraftItemRow item={item} estimateItems={estimateItems} onEdit={() => {}} onQuantityChange={() => {}} onRemove={() => {}} />,
    );

  it("uses the server's estimate for this item", () => {
    const html = row([{ draft_item_id: "i1", discount_vnd: 8_000, net_vnd: 31_000 }]);
    expect(struck(html)).toBe(formatVND(39_000));
    expect(afterStruck(html)).toContain(formatVND(31_000));
  });

  it("stays plain without an estimate, for another item, or for an outdated quantity", () => {
    expect(struck(row())).toBeUndefined();
    expect(struck(row([{ draft_item_id: "i2", discount_vnd: 8_000, net_vnd: 31_000 }]))).toBeUndefined();
    expect(struck(row([{ draft_item_id: "i1", discount_vnd: 16_000, net_vnd: 62_000 }]))).toBeUndefined();
  });
});

describe("itemDiscountVnd", () => {
  it("counts item promotions on the line, never its bill share", () => {
    const check = {
      discounts: [
        { scope: "ITEM", promotion_name: "A", allocations: [{ charge_allocation_id: "a1", amount_vnd: 8_000 }] },
        { scope: "BILL", promotion_name: "B", allocations: [{ charge_allocation_id: "a1", amount_vnd: 3_000 }] },
      ],
    };
    expect(itemDiscountVnd(check, "a1")).toBe(8_000);
    expect(itemDiscountVnd(check, "a2")).toBe(0);
  });
});
