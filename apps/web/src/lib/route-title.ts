import { BRAND_NAME } from "@/lib/brand";
import { activeTabLabel } from "@/features/manage/lib/tabs";

const APP_TITLE_SUFFIX = ` – ${BRAND_NAME}`;

const STATIC_TITLES: Record<string, string> = {
  "/": "Bán hàng",
  "/kds": "Bếp KDS",
  "/tables": "Sơ đồ bàn",
  "/orders": "Đơn đang chờ",
  "/shift": "Ca làm việc",
  "/history": "Lịch sử bán hàng",
  "/history/audit": "Nhật ký hoạt động",
  "/settings": "Cài đặt",
  "/no-access": "Không có quyền truy cập",
  "/auth/login": "Đăng nhập",
  "/auth/workspace": "Chọn trạm làm việc",
};

/** `/foo/` and `/foo` name the same screen. */
function normalizePathname(pathname: string): string {
  const trimmed = pathname.replace(/\/+$/, "");
  return trimmed === "" ? "/" : trimmed;
}

/** The Vietnamese screen label for a route, or `""` when the route has no title of its own. */
export function routeLabel(pathname: string): string {
  const normalized = normalizePathname(pathname);
  const title = STATIC_TITLES[normalized];
  if (title) return title;
  if (normalized === "/manage" || normalized.startsWith("/manage/")) {
    // Keep Quản lý titles in sync with the sidebar labels.
    return activeTabLabel(normalized);
  }
  return "";
}

/** Route-specific document title for tabs, history and screen readers (WCAG 2.4.2). */
export function documentTitle(pathname: string): string {
  const label = routeLabel(pathname);
  return label ? `${label}${APP_TITLE_SUFFIX}` : BRAND_NAME;
}
