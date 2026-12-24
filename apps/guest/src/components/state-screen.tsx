import { Button } from "@base-ui/react/button";
import { Clock, Coffee, QrCode, RefreshCw, WifiOff } from "lucide-react";
import { BRAND_NAME } from "../lib/brand";
import { BrandMark } from "./guest-header";

export type StateScreenKind =
  | "loading"
  | "invalid_token"
  | "feature_disabled"
  | "table_unavailable"
  | "busy"
  | "network_error";

export interface StateScreenProps {
  kind: StateScreenKind;
  storeName?: string | null;
  tableName?: string | null;
  title?: string;
  description?: string;
  onRetry?: () => void;
  retrying?: boolean;
}

interface StateCopy {
  title: string;
  description: string;
}

const DEFAULT_COPY: Record<StateScreenKind, StateCopy> = {
  loading: {
    title: "Đang chuẩn bị thực đơn",
    description: "Xin chờ trong giây lát, hương vị hôm nay đang được tải cho bàn của bạn.",
  },
  invalid_token: {
    title: "Mã QR không còn hiệu lực",
    description:
      "Mã bàn này không tồn tại hoặc đã được thay mới. Bạn vui lòng quét lại mã QR đặt trên bàn hoặc gọi nhân viên hỗ trợ.",
  },
  feature_disabled: {
    title: "Đặt món qua QR đang tạm nghỉ",
    description:
      "Quán hiện tạm ngưng nhận đơn trực tuyến qua mã QR. Bạn vui lòng gọi trực tiếp nhân viên phục vụ tại bàn nhé.",
  },
  table_unavailable: {
    title: "Bàn hiện chưa sẵn sàng",
    description:
      "Bàn này hiện tạm ngưng phục vụ. Vui lòng liên hệ nhân viên để được sắp xếp chỗ ngồi phù hợp.",
  },
  busy: {
    title: "Quán đang có nhiều lượt truy cập",
    description:
      "Hệ thống đang bận trong giây lát. Bạn vui lòng chờ khoảng một phút rồi thử tải lại, hoặc gọi nhân viên phục vụ tại bàn.",
  },
  network_error: {
    title: "Không thể kết nối với quán",
    description:
      "Đường truyền mạng đang gián đoạn. Vui lòng kiểm tra Wi-Fi và thử tải lại — yêu cầu đặt món sẽ không được lưu ngoại tuyến.",
  },
};

function renderStateIcon(kind: StateScreenKind) {
  const iconClass = "w-6 h-6 text-primary";
  switch (kind) {
    case "loading":
      return <Coffee className={`${iconClass} animate-pulse`} strokeWidth={1.5} aria-hidden="true" />;
    case "invalid_token":
      return <QrCode className={iconClass} strokeWidth={1.5} aria-hidden="true" />;
    case "feature_disabled":
      return <Coffee className={iconClass} strokeWidth={1.5} aria-hidden="true" />;
    case "busy":
    case "table_unavailable":
      return <Clock className={iconClass} strokeWidth={1.5} aria-hidden="true" />;
    case "network_error":
      return <WifiOff className={iconClass} strokeWidth={1.5} aria-hidden="true" />;
  }
}

/**
 * Calm editorial Zen Specialty full-page states for loading, invalid QR token,
 * disabled feature, unavailable table, and network errors (never queues offline writes).
 */
export function StateScreen({
  kind,
  storeName,
  tableName,
  title,
  description,
  onRetry,
  retrying = false,
}: StateScreenProps) {
  const copy = DEFAULT_COPY[kind];
  const resolvedStore = storeName?.trim() || BRAND_NAME;
  const resolvedTable = tableName?.trim() || null;

  return (
    <div className="min-h-dvh w-full max-w-md mx-auto bg-surface text-on-surface px-page-margin py-6 flex flex-col justify-between">
      <header className="pb-4 border-b border-outline-variant flex items-center justify-between gap-3">
        <div className="flex items-center gap-2 min-w-0">
          <BrandMark className="w-6 h-6" />
          <span className="font-headline text-headline-sm text-on-surface tracking-tight truncate">
            {resolvedStore}
          </span>
        </div>
        {resolvedTable && (
          <span className="font-label text-label-md text-on-surface-variant shrink-0">
            {resolvedTable}
          </span>
        )}
      </header>

      <main
        className="flex-1 flex flex-col items-start justify-center py-section-lg"
        role={kind === "loading" ? "status" : "main"}
        aria-live={kind === "loading" ? "polite" : undefined}
      >
        <div className="w-14 h-14 rounded-card bg-surface-container border border-outline-variant flex items-center justify-center mb-6">
          {renderStateIcon(kind)}
        </div>

        {resolvedTable && (
          <p className="font-label text-label-md text-on-surface-variant mb-1.5">
            {resolvedStore} · {resolvedTable}
          </p>
        )}

        <h1 className="font-headline text-headline-md text-on-surface text-balance mb-2.5">
          {title ?? copy.title}
        </h1>

        <p className="font-body text-body-md text-on-surface-variant text-pretty max-w-[34ch]">
          {description ?? copy.description}
        </p>

        {kind === "loading" && (
          <div className="w-full mt-8 space-y-3" aria-hidden="true">
            <div className="h-3 w-2/3 rounded-xs bg-surface-container animate-pulse" />
            <div className="h-3 w-1/2 rounded-xs bg-surface-container animate-pulse" />
          </div>
        )}

        {onRetry && kind !== "loading" && (
          <Button
            type="button"
            disabled={retrying}
            onClick={onRetry}
            className="mt-7 min-h-12 px-6 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed disabled:opacity-60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center gap-2"
          >
            <RefreshCw
              className={`w-4 h-4 ${retrying ? "animate-spin" : ""}`}
              strokeWidth={1.5}
              aria-hidden="true"
            />
            <span className="font-label text-label-lg">
              {retrying ? "Đang tải lại…" : "Thử tải lại"}
            </span>
          </Button>
        )}
      </main>

      <footer className="pt-4 border-t border-outline-variant">
        <p className="font-body text-body-sm text-on-surface-variant">
          Cần hỗ trợ? Vui lòng gọi nhân viên phục vụ tại bàn.
        </p>
      </footer>
    </div>
  );
}
