import type {
  SalesDraftItemResponse,
  SalesDraftItemResponseUnavailableReason,
} from "@/api/generated/models";

export interface DraftItemWarning {
  badge: string;
  hint: string | null;
  tone: "destructive" | "warning";
  /** True when editing cannot fix the line, so only removal is offered. */
  mustRemove: boolean;
}

const OUT_OF_STOCK: DraftItemWarning = { badge: "Tạm hết hàng", hint: null, tone: "warning", mustRemove: false };

// Keyed by the generated reason union, so a new server reason fails the type check.
const WARNINGS: Record<NonNullable<SalesDraftItemResponseUnavailableReason>, DraftItemWarning> = {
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
  MENU_ITEM_UNAVAILABLE: OUT_OF_STOCK,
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

const OUT_OF_STOCK_CLOSED_HINT = "Món đang tạm hết. Xóa món hoặc chờ mở bán lại.";

// The hint for a line that cannot be opened for editing, so it must not suggest an edit.
const CLOSED_HINTS: Record<NonNullable<SalesDraftItemResponseUnavailableReason>, string | null> = {
  MODIFIER_GROUP_RETIRED: WARNINGS.MODIFIER_GROUP_RETIRED.hint,
  MODIFIER_GROUP_UNAVAILABLE: WARNINGS.MODIFIER_GROUP_UNAVAILABLE.hint,
  MENU_ITEM_RETIRED: WARNINGS.MENU_ITEM_RETIRED.hint,
  MENU_ITEM_UNAVAILABLE: OUT_OF_STOCK_CLOSED_HINT,
  SIZE_RETIRED: "Kích cỡ đã chọn đã ngừng bán. Xóa món khỏi đơn.",
  SIZE_UNAVAILABLE: "Kích cỡ đã chọn đang tạm hết. Xóa món hoặc chờ mở bán lại.",
  MODIFIER_OPTION_RETIRED: "Tùy chọn đã chọn đã ngừng bán. Xóa món khỏi đơn.",
  MODIFIER_OPTION_UNAVAILABLE: "Tùy chọn đã chọn đang tạm hết. Xóa món hoặc chờ mở bán lại.",
  MODIFIER_OPTION_INVALID: "Tùy chọn đã chọn không còn áp dụng cho món này. Xóa món khỏi đơn.",
};

/**
 * What to tell staff about a draft line, or null when it can still be ordered.
 * canEdit is false when the picker cannot open the line.
 */
export function getDraftItemWarning(
  item: Pick<SalesDraftItemResponse, "available" | "unavailable_reason">,
  canEdit = true,
): DraftItemWarning | null {
  const reason = item.unavailable_reason;
  if (item.available !== false && !reason) return null;
  const warning = (reason && WARNINGS[reason]) || OUT_OF_STOCK;
  if (canEdit) return warning;
  return { ...warning, hint: (reason && CLOSED_HINTS[reason]) || OUT_OF_STOCK_CLOSED_HINT, mustRemove: true };
}
