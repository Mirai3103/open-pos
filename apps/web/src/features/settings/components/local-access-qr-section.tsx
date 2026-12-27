import { useEffect, useRef, useState, type ReactElement } from "react";
import { createPortal } from "react-dom";
import { QRCodeSVG } from "qrcode.react";
import { Check, Copy, Printer, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useGetSystemLocalAccess } from "@/api/generated/endpoints/system/system";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { copyTextWithFallback } from "@/features/tables/lib/table-qr";

export function LocalAccessQrSection(): ReactElement {
  const { data, isPending, isError, refetch } = useGetSystemLocalAccess();
  const storeName = useStoreName();
  const [copied, setCopied] = useState(false);
  const copiedTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copiedTimerRef.current !== null) {
        window.clearTimeout(copiedTimerRef.current);
        copiedTimerRef.current = null;
      }
    };
  }, []);

  if (isPending) {
    return <p className="text-sm text-muted-foreground">Đang tải địa chỉ mạng LAN…</p>;
  }

  if (isError) {
    return (
      <div
        role="alert"
        className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
      >
        <span>Không thể tải địa chỉ truy cập mạng LAN từ máy chủ.</span>
        <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
          <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
          Thử lại
        </Button>
      </div>
    );
  }

  if (!data?.configured || !data.url) {
    return (
      <div className="space-y-1 text-sm text-muted-foreground">
        <p className="font-medium text-foreground">Chưa cấu hình mã QR truy cập nội bộ</p>
        <p>
          Đặt biến môi trường{" "}
          <code className="rounded-xs bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground">STAFF_LAN_URL</code>{" "}
          (ví dụ{" "}
          <code className="rounded-xs bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground">
            http://192.168.1.50:8080
          </code>
          ) trong tệp{" "}
          <code className="rounded-xs bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground">.env</code> trên máy chủ
          để hiển thị mã QR cho điện thoại nhân viên.
        </p>
      </div>
    );
  }

  const url = data.url;

  async function handleCopy(): Promise<void> {
    if (copiedTimerRef.current !== null) {
      window.clearTimeout(copiedTimerRef.current);
      copiedTimerRef.current = null;
    }
    const ok = await copyTextWithFallback(url);
    if (ok) {
      setCopied(true);
      copiedTimerRef.current = window.setTimeout(() => {
        setCopied(false);
        copiedTimerRef.current = null;
      }, 2000);
    }
  }

  return (
    <>
      <div className="flex flex-col items-start gap-5 sm:flex-row sm:items-center">
        <div className="rounded-xl border border-border bg-card p-3 shadow-xs">
          <QRCodeSVG value={url} size={148} level="M" includeMargin />
        </div>
        <div className="min-w-0 flex-1 space-y-3">
          <div className="space-y-1">
            <p className="text-sm font-semibold text-foreground">Quét để mở Open POS trên mạng Wi-Fi nội bộ</p>
            <p className="text-xs text-muted-foreground">
              Mã QR chỉ chứa địa chỉ máy chủ LAN, không kèm mật khẩu hay phiên đăng nhập. Mỗi nhân viên vẫn đăng nhập
              bằng mã PIN riêng.
            </p>
          </div>
          <div className="select-all truncate rounded-lg border border-border bg-muted px-3 py-2 font-mono text-sm text-foreground">
            {url}
          </div>
          <div className="flex flex-wrap gap-2 print:hidden">
            <Button type="button" variant="outline" size="sm" onClick={() => void handleCopy()}>
              {copied ? <Check className="mr-1.5 h-3.5 w-3.5" /> : <Copy className="mr-1.5 h-3.5 w-3.5" />}
              {copied ? "Đã sao chép" : "Sao chép địa chỉ"}
            </Button>
            <Button type="button" variant="outline" size="sm" onClick={() => window.print()}>
              <Printer className="mr-1.5 h-3.5 w-3.5" />
              In mã QR
            </Button>
          </div>
        </div>
      </div>

      {typeof document !== "undefined" &&
        createPortal(
          <div className="qr-print-portal" aria-hidden="true">
            <div className="qr-print-single">
              <div className="qr-print-card">
                <p className="qr-print-card-brand text-xl font-bold tracking-tight">{storeName || "Open POS"}</p>
                <div className="mx-auto my-3 h-px w-20 bg-border" />
                <div className="my-4 inline-flex overflow-hidden rounded-xl">
                  <QRCodeSVG value={url} size={240} level="M" includeMargin />
                </div>
                <p className="qr-print-card-muted mt-1 break-all font-mono text-xs">{url}</p>
                <p className="mt-4 text-sm font-medium leading-relaxed">
                  Kết nối Wi-Fi nội bộ quán, quét mã để mở Open POS và đăng nhập bằng mã PIN cá nhân
                </p>
              </div>
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}
