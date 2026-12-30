import { describe, expect, it } from "bun:test";
import { isFeatureDisabledError } from "@/lib/recovery";
import { ApiError } from "@/lib/unwrap";
import {
  BLIND_SHIFT_COUNT_FEATURE,
  CUP_LABEL_PRINTING_FEATURE,
  GUEST_QR_ORDER_FEATURE,
  INVENTORY_FEATURE,
  KDS_FEATURE,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
  STORE_FEATURES,
  canAdministerFeatures,
  enabledFeatureKeys,
  gateDecision,
  isBlindShiftCountOn,
  isFeatureOn,
  isKdsEnabled,
  kdsDisabledRedirectTarget,
} from "./store-features";

describe("store features", () => {
  it("treats a missing or unknown key as off, as the server does", () => {
    expect(isFeatureOn(undefined, INVENTORY_FEATURE)).toBe(false);
    expect(isFeatureOn({}, INVENTORY_FEATURE)).toBe(false);
    expect(isFeatureOn({ inventory: false }, INVENTORY_FEATURE)).toBe(false);
    expect(isFeatureOn({ inventory: true }, INVENTORY_FEATURE)).toBe(true);
  });

  it("lists the keys that are on, sorted", () => {
    expect(enabledFeatureKeys({ loyalty: true, inventory: true, other: false })).toEqual(["inventory", "loyalty"]);
    expect(enabledFeatureKeys(undefined)).toEqual([]);
  });

  it("recognises FEATURE_DISABLED and nothing else", () => {
    expect(isFeatureDisabledError(new ApiError(403, "FEATURE_DISABLED", "off"))).toBe(true);
    expect(isFeatureDisabledError(new ApiError(403, "FORBIDDEN", "no"))).toBe(false);
    expect(isFeatureDisabledError(new Error("boom"))).toBe(false);
  });

  it("waits for the map, then allows or redirects", () => {
    expect(gateDecision(undefined, INVENTORY_FEATURE)).toBe("wait");
    expect(gateDecision({ inventory: true }, INVENTORY_FEATURE)).toBe("allow");
    expect(gateDecision({ inventory: false }, INVENTORY_FEATURE)).toBe("redirect");
    expect(gateDecision({}, INVENTORY_FEATURE)).toBe("redirect");
  });

  it("lets only features.administer change a switch", () => {
    expect(canAdministerFeatures(["features.administer"])).toBe(true);
    expect(canAdministerFeatures(["inventory.administer", "sales.operate"])).toBe(false);
  });

  it("describes the inventory switch with the spec copy", () => {
    const inventory = STORE_FEATURES.find((f) => f.key === INVENTORY_FEATURE);
    expect(inventory?.label).toBe("Quản lý kho & giá vốn");
    expect(inventory?.hint).toBe(
      "Áp dụng cho toàn cửa hàng. Khi tắt: ngừng ghi tiêu hao, ẩn các màn hình kho; dữ liệu vẫn được giữ.",
    );
  });

  it("describes the guest_qr_order switch with the spec copy", () => {
    expect(GUEST_QR_ORDER_FEATURE).toBe("guest_qr_order");
    const guestQr = STORE_FEATURES.find((f) => f.key === GUEST_QR_ORDER_FEATURE);
    expect(guestQr).toBeDefined();
    expect(guestQr?.label).toBe("Gọi món QR tại bàn");
    expect(guestQr?.hint).toBe(
      "Áp dụng cho toàn cửa hàng. Khi bật: khách quét QR tại bàn để gửi yêu cầu gọi món và gọi thanh toán; phục vụ xác nhận trên POS trước khi gửi pha chế.",
    );
    expect(guestQr?.offWarning).toBe(
      "Khách quét QR tại bàn sẽ không gửi được yêu cầu mới. Các đơn đã xác nhận và phiên bàn đang mở vẫn hoạt động bình thường.",
    );
  });

  it("describes preparation_stations, kitchen_ticket_printing, and cup_label_printing with Vietnamese copy", () => {
    expect(PREPARATION_STATIONS_FEATURE).toBe("preparation_stations");
    expect(KITCHEN_TICKET_PRINTING_FEATURE).toBe("kitchen_ticket_printing");
    expect(CUP_LABEL_PRINTING_FEATURE).toBe("cup_label_printing");

    for (const key of [
      PREPARATION_STATIONS_FEATURE,
      KITCHEN_TICKET_PRINTING_FEATURE,
      CUP_LABEL_PRINTING_FEATURE,
    ]) {
      const def = STORE_FEATURES.find((f) => f.key === key);
      expect(def).toBeDefined();
      expect(def!.label.trim().length).toBeGreaterThan(0);
      expect(def!.hint.trim().length).toBeGreaterThan(0);
      expect(def!.offWarning.trim().length).toBeGreaterThan(0);
      expect(def!.hint).toContain("toàn cửa hàng");
    }
  });

  it("treats blind_shift_count as fail-closed (on) unless explicitly false", () => {
    expect(BLIND_SHIFT_COUNT_FEATURE).toBe("blind_shift_count");
    expect(isBlindShiftCountOn(undefined)).toBe(true);
    expect(isBlindShiftCountOn({})).toBe(true);
    expect(isBlindShiftCountOn({ blind_shift_count: true })).toBe(true);
    expect(isBlindShiftCountOn({ blind_shift_count: false })).toBe(false);
  });

  it("describes the blind_shift_count switch with the exact spec copy", () => {
    const def = STORE_FEATURES.find((f) => f.key === BLIND_SHIFT_COUNT_FEATURE);
    expect(def).toBeDefined();
    expect(def?.label).toBe("Kiểm đếm mù trong ca");
    expect(def?.hint).toBe(
      "Áp dụng cho toàn cửa hàng. Khi bật: ẩn doanh thu, tiền trong két và danh sách đơn trên màn hình ca đang mở cho tới khi nhân viên kiểm đếm tiền mặt kết ca. Khi tắt: hiển thị chi tiết ca trực tiếp và gợi ý số dự kiến khi đóng ca.",
    );
    expect(def?.offWarning).toBe(
      "Khi tắt, thu ngân sẽ thấy trực tiếp doanh thu, tiền trong két dự kiến, thu/chi và danh sách đơn ngay trong ca đang mở, cũng như số dự kiến lúc kiểm tiền đóng ca. Quản lý vẫn luôn xem được chi tiết ca trong Báo cáo.",
    );
  });

  it("treats kds as default-true unless explicitly false", () => {
    expect(KDS_FEATURE).toBe("kds");
    expect(isKdsEnabled(undefined)).toBe(true);
    expect(isKdsEnabled({})).toBe(true);
    expect(isKdsEnabled({ kds: true })).toBe(true);
    expect(isKdsEnabled({ kds: false })).toBe(false);
  });

  it("supports defaultEnabled on gateDecision", () => {
    expect(gateDecision(undefined, KDS_FEATURE, true)).toBe("allow");
    expect(gateDecision({}, KDS_FEATURE, true)).toBe("allow");
    expect(gateDecision({ kds: true }, KDS_FEATURE, true)).toBe("allow");
    expect(gateDecision({ kds: false }, KDS_FEATURE, true)).toBe("redirect");
  });

  it("redirects disabled /kds to /orders for sellers and /no-access for barista-only staff", () => {
    expect(kdsDisabledRedirectTarget(["sales.operate"])).toBe("/orders");
    expect(kdsDisabledRedirectTarget(["preparation.operate", "sales.operate"])).toBe("/orders");
    expect(kdsDisabledRedirectTarget(["preparation.operate"])).toBe("/no-access");
  });

  it("describes the kds switch with the exact spec copy", () => {
    const def = STORE_FEATURES.find((f) => f.key === KDS_FEATURE);
    expect(def).toBeDefined();
    expect(def?.label).toBe("Bếp KDS");
    expect(def?.hint).toBe(
      "Áp dụng cho toàn cửa hàng. Khi bật: hiển thị màn hình Bếp KDS để pha chế theo 3 bước (Chờ pha → Đang pha → Đã xong → Đã giao). Khi tắt: ẩn màn hình Bếp KDS; thu ngân đánh dấu \"Đã giao khách\" trực tiếp trên màn Đơn đang chờ.",
    );
    expect(def?.offWarning).toBe(
      "Màn hình Bếp KDS và lựa chọn khu vực Pha chế KDS sẽ bị ẩn trên toàn bộ thiết bị. Các đơn đang mở vẫn tiếp tục được giao món và hoàn tất ngay trên màn Đơn đang chờ. Tài khoản chỉ có vai trò Pha chế sẽ không thấy màn hình KDS cho tới khi bật lại.",
    );
  });
});
