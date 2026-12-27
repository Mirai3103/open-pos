import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { EMPTY_CATALOG } from "@/features/catalog/lib/catalog-model";
import { PROMOTION_ERROR_MESSAGES, promotionErrorMessage } from "../lib/errors";
import { createEmptyPromotionForm } from "../lib/promotion-form";
import { ApiError } from "@/lib/unwrap";
import { PromotionFormPanel } from "./promotion-form-modal";

const catalog = {
  ...EMPTY_CATALOG,
  categories: [{ id: "cat-1", name: "Cà phê", icon: null, displayOrder: 0, groupIds: [], preparationStationId: null, stationName: null, skipKitchenTicket: false, printLabel: true }],
  items: [{ id: "item-1", categoryId: "cat-1", name: "Cà phê sữa", code: "CFS", badge: null, description: null, imageUrl: null, priceVnd: 50_000, sizes: [], directGroupIds: [], excludedGroupIds: [] }],
};

describe("PromotionFormPanel", () => {
  it("shows target picker and hides maxDiscount for ITEM PERCENT", () => {
    const html = renderToString(
      <PromotionFormPanel
        form={{ ...createEmptyPromotionForm(), scope: "ITEM", kind: "PERCENT" }}
        errors={{}}
        serverError={null}
        catalog={catalog}
        isEdit={false}
        busy={false}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
      />,
    );
    expect(html).toContain("Giảm trên giá món");
    expect(html).toContain("Giảm trên toàn bill");
    expect(html).toContain("Phần trăm");
    expect(html).toContain("Số tiền cố định");
    expect(html).toContain("Áp dụng cho toàn menu");
    expect(html).toContain("Tổng bill từ");
    expect(html).toContain("Ngày áp dụng");
    expect(html).toContain("Khung giờ hằng tuần");
    expect(html).toContain("Để trống là áp dụng cả ngày");
    expect(html).not.toContain("Giảm tối đa");
  });

  it("shows maxDiscount and hides target picker for BILL PERCENT", () => {
    const html = renderToString(
      <PromotionFormPanel
        form={{ ...createEmptyPromotionForm(), scope: "BILL", kind: "PERCENT" }}
        errors={{}}
        serverError={null}
        catalog={catalog}
        isEdit={false}
        busy={false}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
      />,
    );
    expect(html).toContain("Giảm tối đa");
    expect(html).not.toContain("Áp dụng cho toàn menu");
  });

  it("hides both target picker and maxDiscount for BILL FIXED", () => {
    const html = renderToString(
      <PromotionFormPanel
        form={{ ...createEmptyPromotionForm(), scope: "BILL", kind: "FIXED" }}
        errors={{}}
        serverError={null}
        catalog={catalog}
        isEdit
        busy={false}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
        onArchive={() => {}}
      />,
    );
    expect(html).not.toContain("Giảm tối đa");
    expect(html).not.toContain("Áp dụng cho toàn menu");
    expect(html).toContain("Lưu trữ");
  });

  it("renders Vietnamese message for server error codes", () => {
    const msg = promotionErrorMessage(new ApiError(400, "PROMOTION_DATES_OUTSIDE_CAMPAIGN", "English backend text"));
    expect(msg).toBe(PROMOTION_ERROR_MESSAGES.PROMOTION_DATES_OUTSIDE_CAMPAIGN);
    const html = renderToString(
      <PromotionFormPanel
        form={createEmptyPromotionForm()}
        errors={{}}
        serverError={msg}
        catalog={catalog}
        isEdit={false}
        busy={false}
        onChange={() => {}}
        onSave={() => {}}
        onClose={() => {}}
      />,
    );
    expect(html).toContain(PROMOTION_ERROR_MESSAGES.PROMOTION_DATES_OUTSIDE_CAMPAIGN);
  });
});
