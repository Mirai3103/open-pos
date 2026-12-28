export { FEATURE_DISABLED_NOTICE_MS, isFeatureDisabledError } from "@/lib/feature-disabled";

/** The Store Feature key INV-1 owns (internal/inventory FeatureKey). */
export const INVENTORY_FEATURE = "inventory";

/** The Store Feature key for guest QR table ordering (internal/guestorder FeatureKey). */
export const GUEST_QR_ORDER_FEATURE = "guest_qr_order";

/** The Store Feature key BA-3 owns (Preparation Stations). */
export const PREPARATION_STATIONS_FEATURE = "preparation_stations";

/** The Store Feature key for thermal kitchen ticket printing. */
export const KITCHEN_TICKET_PRINTING_FEATURE = "kitchen_ticket_printing";

/** The Store Feature key for per-cup thermal sticker label printing. */
export const CUP_LABEL_PRINTING_FEATURE = "cup_label_printing";

/** The Store Feature key for blind cash count during an open shift. */
export const BLIND_SHIFT_COUNT_FEATURE = "blind_shift_count";

/** The Store Feature key for the Kitchen Display System (KDS). */
export const KDS_FEATURE = "kds";

/** Required by PUT /features/:key (spec §6.1). Manager only. */
export const FEATURES_ADMIN_CAPABILITY = "features.administer";

export type FeatureMap = Readonly<Record<string, boolean>>;

/** An unknown key is off, as on the server (spec §4.6). */
export function isFeatureOn(map: FeatureMap | undefined, key: string): boolean {
  return map?.[key] === true;
}

/** Fail-closed: unloaded, missing, or errored maps keep blind count enabled. */
export function isBlindShiftCountOn(map: FeatureMap | undefined): boolean {
  return map?.[BLIND_SHIFT_COUNT_FEATURE] !== false;
}

/** Default-true: unloaded or missing maps keep KDS enabled so existing terminals never flicker. */
export function isKdsEnabled(map: FeatureMap | undefined): boolean {
  return map?.[KDS_FEATURE] !== false;
}

/** Loop-free redirect target when /kds is disabled: sellers go to /orders, barista-only to /no-access. */
export function kdsDisabledRedirectTarget(capabilities: readonly string[]): "/orders" | "/no-access" {
  return capabilities.includes("sales.operate") ? "/orders" : "/no-access";
}

export function enabledFeatureKeys(map: FeatureMap | undefined): string[] {
  return Object.entries(map ?? {})
    .filter(([, on]) => on)
    .map(([key]) => key)
    .sort();
}

/** What a gated screen does with the current map. */
export function gateDecision(
  map: FeatureMap | undefined,
  key: string,
  defaultEnabled = false,
): "wait" | "allow" | "redirect" {
  if (map === undefined) return defaultEnabled ? "allow" : "wait";
  const enabled = map[key] === undefined ? defaultEnabled : map[key] === true;
  return enabled ? "allow" : "redirect";
}

export function canAdministerFeatures(capabilities: readonly string[]): boolean {
  return capabilities.includes(FEATURES_ADMIN_CAPABILITY);
}

export interface StoreFeatureDef {
  key: string;
  label: string;
  hint: string;
  /** Shown before turning the feature off. */
  offWarning: string;
}

/** Rows of the Settings "Tính năng cửa hàng" section (spec §8.1). */
export const STORE_FEATURES: readonly StoreFeatureDef[] = [
  {
    key: INVENTORY_FEATURE,
    label: "Quản lý kho & giá vốn",
    hint: "Áp dụng cho toàn cửa hàng. Khi tắt: ngừng ghi tiêu hao, ẩn các màn hình kho; dữ liệu vẫn được giữ.",
    offWarning:
      "Món bán ra trong lúc tắt sẽ không có giá vốn, kể cả khi bật lại sau đó. Nguyên liệu, công thức và số liệu cũ vẫn được giữ.",
  },
  {
    key: GUEST_QR_ORDER_FEATURE,
    label: "Gọi món QR tại bàn",
    hint: "Áp dụng cho toàn cửa hàng. Khi bật: khách quét QR tại bàn để gửi yêu cầu gọi món và gọi thanh toán; phục vụ xác nhận trên POS trước khi gửi pha chế.",
    offWarning:
      "Khách quét QR tại bàn sẽ không gửi được yêu cầu mới. Các đơn đã xác nhận và phiên bàn đang mở vẫn hoạt động bình thường.",
  },
  {
    key: PREPARATION_STATIONS_FEATURE,
    label: "Trạm pha chế / bếp",
    hint: "Áp dụng cho toàn cửa hàng. Khi bật: quản lý các quầy/trạm (Quầy Cà phê, Bếp nóng…), gán trạm cho món, lọc màn hình Bếp KDS và tách phiếu bếp theo từng trạm.",
    offWarning:
      "Màn hình quản lý trạm và bộ lọc theo trạm trên Bếp KDS sẽ bị ẩn, phiếu bếp sẽ in gộp chung một phiếu. Danh sách trạm và thiết lập gán món vẫn được giữ nguyên.",
  },
  {
    key: KITCHEN_TICKET_PRINTING_FEATURE,
    label: "In phiếu bếp / quầy",
    hint: "Áp dụng cho toàn cửa hàng. Khi bật: cho phép in phiếu bếp nhiệt (80mm/58mm) khi gửi đơn, gọi thêm, làm lại hoặc hủy món, và in lại từ màn hình Bếp KDS.",
    offWarning:
      "Các tùy chọn tự động in phiếu bếp và nút in phiếu bếp trên toàn bộ thiết bị sẽ bị ẩn. Thiết lập máy in cục bộ trên từng thiết bị vẫn được giữ lại.",
  },
  {
    key: CUP_LABEL_PRINTING_FEATURE,
    label: "In tem dán ly",
    hint: "Áp dụng cho toàn cửa hàng. Khi bật: cho phép in tem dán từng ly (50×30mm / 40×30mm) hiển thị số thứ tự, kích cỡ, tùy chọn và ghi chú của từng món.",
    offWarning:
      "Các tùy chọn tự động in tem dán ly và nút in tem trên toàn bộ thiết bị sẽ bị ẩn. Thiết lập khổ tem trên từng thiết bị vẫn được giữ lại.",
  },
  {
    key: BLIND_SHIFT_COUNT_FEATURE,
    label: "Kiểm đếm mù trong ca",
    hint: "Áp dụng cho toàn cửa hàng. Khi bật: ẩn doanh thu, tiền trong két và danh sách đơn trên màn hình ca đang mở cho tới khi nhân viên kiểm đếm tiền mặt kết ca. Khi tắt: hiển thị chi tiết ca trực tiếp và gợi ý số dự kiến khi đóng ca.",
    offWarning:
      "Khi tắt, thu ngân sẽ thấy trực tiếp doanh thu, tiền trong két dự kiến, thu/chi và danh sách đơn ngay trong ca đang mở, cũng như số dự kiến lúc kiểm tiền đóng ca. Quản lý vẫn luôn xem được chi tiết ca trong Báo cáo.",
  },
  {
    key: KDS_FEATURE,
    label: "Bếp KDS",
    hint: "Áp dụng cho toàn cửa hàng. Khi bật: hiển thị màn hình Bếp KDS để pha chế theo 3 bước (Chờ pha → Đang pha → Đã xong → Đã giao). Khi tắt: ẩn màn hình Bếp KDS; thu ngân đánh dấu \"Đã giao khách\" trực tiếp trên màn Đơn đang chờ.",
    offWarning:
      "Màn hình Bếp KDS và lựa chọn khu vực Pha chế KDS sẽ bị ẩn trên toàn bộ thiết bị. Các đơn đang mở vẫn tiếp tục được giao món và hoàn tất ngay trên màn Đơn đang chờ. Tài khoản chỉ có vai trò Pha chế sẽ không thấy màn hình KDS cho tới khi bật lại.",
  },
];
