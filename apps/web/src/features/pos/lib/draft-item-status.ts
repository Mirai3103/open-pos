import type {
  SalesDraftItemResponse,
  SalesDraftItemResponseUnavailableReason,
} from "@/api/generated/models";

export interface DraftItemWarning {
  badge: string;
  hint: string | null;
  tone: "destructive" | "warning";
  /** True when the item itself cannot be fixed by editing — staff must remove the line. */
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

/** What to tell staff about a draft line, or null when it can still be ordered. */
export function getDraftItemWarning(
  item: Pick<SalesDraftItemResponse, "available" | "unavailable_reason">,
): DraftItemWarning | null {
  const reason = item.unavailable_reason;
  if (item.available !== false && !reason) return null;
  return (reason && WARNINGS[reason]) || OUT_OF_STOCK;
}
