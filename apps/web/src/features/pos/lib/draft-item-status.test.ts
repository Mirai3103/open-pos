import { describe, expect, it } from "bun:test";
import { SalesDraftItemResponseUnavailableReason } from "@/api/generated/models";
import { getDraftItemWarning, type DraftItemWarning } from "./draft-item-status";

type Reason = NonNullable<SalesDraftItemResponseUnavailableReason>;

const EXPECTED: Record<Reason, DraftItemWarning> = {
  MODIFIER_GROUP_RETIRED: {
    badge: "Nhóm tùy chọn ngừng bán",
    hint: "Nhóm tùy chọn bắt buộc đã ngừng bán. Xóa món khỏi đơn.",
    tone: "destructive",
    mustRemove: true,
  },
  MODIFIER_GROUP_UNAVAILABLE: {
    badge: "Hết tùy chọn bắt buộc",
    hint: "Không đủ tùy chọn bắt buộc còn hàng. Xóa món hoặc chờ mở bán lại.",
    tone: "warning",
    mustRemove: false,
  },
  MENU_ITEM_RETIRED: {
    badge: "Món đã ngừng bán",
    hint: "Món này đã ngừng bán. Xóa món khỏi đơn.",
    tone: "destructive",
    mustRemove: true,
  },
  MENU_ITEM_UNAVAILABLE: { badge: "Tạm hết hàng", hint: null, tone: "warning", mustRemove: false },
  SIZE_RETIRED: {
    badge: "Kích cỡ ngừng bán",
    hint: "Kích cỡ đã chọn đã ngừng bán. Chọn kích cỡ khác hoặc xóa món.",
    tone: "destructive",
    mustRemove: false,
  },
  SIZE_UNAVAILABLE: {
    badge: "Kích cỡ tạm hết",
    hint: "Kích cỡ đã chọn đang tạm hết. Chọn kích cỡ khác hoặc xóa món.",
    tone: "warning",
    mustRemove: false,
  },
  MODIFIER_OPTION_RETIRED: {
    badge: "Tùy chọn ngừng bán",
    hint: "Tùy chọn đã chọn đã ngừng bán. Chạm vào món để sửa hoặc xóa món.",
    tone: "destructive",
    mustRemove: false,
  },
  MODIFIER_OPTION_UNAVAILABLE: {
    badge: "Tùy chọn tạm hết",
    hint: "Tùy chọn đã chọn đang tạm hết. Chạm vào món để sửa hoặc xóa món.",
    tone: "warning",
    mustRemove: false,
  },
  MODIFIER_OPTION_INVALID: {
    badge: "Tùy chọn không còn áp dụng",
    hint: "Tùy chọn đã chọn không còn áp dụng cho món này. Chạm vào món để sửa hoặc xóa món.",
    tone: "destructive",
    mustRemove: false,
  },
};

const FALLBACK: DraftItemWarning = { badge: "Tạm hết hàng", hint: null, tone: "warning", mustRemove: false };

describe("getDraftItemWarning", () => {
  it("returns no warning for an orderable line", () => {
    expect(getDraftItemWarning({ available: true, unavailable_reason: null })).toBeNull();
    expect(getDraftItemWarning({ available: true })).toBeNull();
    expect(getDraftItemWarning({})).toBeNull();
  });

  it("maps every reason the server can send", () => {
    for (const reason of Object.values(SalesDraftItemResponseUnavailableReason)) {
      expect(getDraftItemWarning({ available: false, unavailable_reason: reason })).toEqual(EXPECTED[reason]);
    }
  });

  it("falls back to the temporary stockout badge when an unavailable line has no known reason", () => {
    expect(getDraftItemWarning({ available: false })).toEqual(FALLBACK);
    expect(getDraftItemWarning({ available: false, unavailable_reason: null })).toEqual(FALLBACK);
    const unknown = "SOMETHING_NEW" as Reason;
    expect(getDraftItemWarning({ available: false, unavailable_reason: unknown })).toEqual(FALLBACK);
  });
});

// The hint when the sellable menu no longer offers the item, so the picker cannot open it.
const OFF_MENU_HINTS: Record<Reason, string> = {
  MODIFIER_GROUP_RETIRED: "Nhóm tùy chọn bắt buộc đã ngừng bán. Xóa món khỏi đơn.",
  MODIFIER_GROUP_UNAVAILABLE: "Không đủ tùy chọn bắt buộc còn hàng. Xóa món hoặc chờ mở bán lại.",
  MENU_ITEM_RETIRED: "Món này đã ngừng bán. Xóa món khỏi đơn.",
  MENU_ITEM_UNAVAILABLE: "Món đang tạm hết. Xóa món hoặc chờ mở bán lại.",
  SIZE_RETIRED: "Kích cỡ đã chọn đã ngừng bán. Xóa món khỏi đơn.",
  SIZE_UNAVAILABLE: "Kích cỡ đã chọn đang tạm hết. Xóa món hoặc chờ mở bán lại.",
  MODIFIER_OPTION_RETIRED: "Tùy chọn đã chọn đã ngừng bán. Xóa món khỏi đơn.",
  MODIFIER_OPTION_UNAVAILABLE: "Tùy chọn đã chọn đang tạm hết. Xóa món hoặc chờ mở bán lại.",
  MODIFIER_OPTION_INVALID: "Tùy chọn đã chọn không còn áp dụng cho món này. Xóa món khỏi đơn.",
};

describe("getDraftItemWarning for a line that cannot be opened", () => {
  it("leaves only removal for every reason, keeping what is wrong", () => {
    for (const reason of Object.values(SalesDraftItemResponseUnavailableReason)) {
      expect(getDraftItemWarning({ available: false, unavailable_reason: reason }, false)).toEqual({
        ...EXPECTED[reason],
        hint: OFF_MENU_HINTS[reason],
        mustRemove: true,
      });
    }
  });

  it("covers an unavailable line with no known reason", () => {
    expect(getDraftItemWarning({ available: false }, false)).toEqual({
      ...FALLBACK,
      hint: "Món đang tạm hết. Xóa món hoặc chờ mở bán lại.",
      mustRemove: true,
    });
  });

  it("leaves an unmarked line alone", () => {
    expect(getDraftItemWarning({ available: true }, false)).toBeNull();
  });
});
