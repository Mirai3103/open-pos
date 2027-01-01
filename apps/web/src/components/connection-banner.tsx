import { useEffect, useRef, type ReactElement } from "react";
import { RefreshCw, Server, WifiOff } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useConnectionStore } from "@/stores/use-connection-store";
import { useDesktopStore } from "@/stores/use-desktop-store";

export function ConnectionBanner(): ReactElement | null {
  const { status, checking, probeHealth, markBrowserOffline, resetForServerChange } = useConnectionStore();
  const { isDesktop, serverUrl, lockedByEnv, openChangeDialog } = useDesktopStore();
  const prevServerUrlRef = useRef(serverUrl);

  useEffect(() => {
    void probeHealth();
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") {
        void probeHealth();
      }
    }, 10_000);

    const onOffline = () => markBrowserOffline();
    const onOnline = () => void probeHealth();
    window.addEventListener("offline", onOffline);
    window.addEventListener("online", onOnline);

    return () => {
      window.clearInterval(timer);
      window.removeEventListener("offline", onOffline);
      window.removeEventListener("online", onOnline);
    };
  }, [probeHealth, markBrowserOffline]);

  useEffect(() => {
    if (prevServerUrlRef.current === serverUrl) return;
    prevServerUrlRef.current = serverUrl;
    resetForServerChange();
    void probeHealth({ force: true });
  }, [serverUrl, resetForServerChange, probeHealth]);

  if (status === "connected") return null;

  const message =
    status === "database_down"
      ? "Máy chủ POS đang mất kết nối cơ sở dữ liệu: trình duyệt không lưu đơn tạm. Kiểm tra máy chủ hoặc dùng phiếu giấy đánh số nếu sự cố kéo dài quá 5 phút."
      : "Mất kết nối máy chủ POS: trình duyệt không lưu đơn tạm khi mất mạng. Kiểm tra Wi-Fi nội bộ/máy chủ, hoặc chuyển sang phiếu giấy đánh số nếu sự cố kéo dài quá 5 phút.";

  return (
    <div
      role="alert"
      className="sticky top-0 z-50 flex shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-2 border-b border-destructive/30 bg-destructive px-4 py-2 text-sm text-destructive-foreground print:hidden sm:flex-nowrap"
    >
      <div className="flex min-w-0 items-center gap-2.5">
        <WifiOff className="h-4 w-4 shrink-0" />
        <span className="font-medium">{message}</span>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        {isDesktop && !lockedByEnv && (
          <Button size="sm" variant="secondary" onClick={openChangeDialog}>
            <Server className="mr-1.5 h-3.5 w-3.5" />
            Đổi địa chỉ máy chủ
          </Button>
        )}
        <Button size="sm" variant="secondary" disabled={checking} onClick={() => void probeHealth()}>
          <RefreshCw className={`mr-1.5 h-3.5 w-3.5 ${checking ? "animate-spin" : ""}`} />
          Thử kết nối lại
        </Button>
      </div>
    </div>
  );
}
