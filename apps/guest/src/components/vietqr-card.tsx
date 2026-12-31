import { Button } from "@base-ui/react/button";
import { Check, Copy, Download } from "lucide-react";
import { QRCodeCanvas } from "qrcode.react";
import { useEffect, useMemo, useRef, useState } from "react";
import type { GuestVietQR } from "../lib/api";
import { BRAND_NAME } from "../lib/brand";
import { formatVND } from "../lib/format";
import { copyTextWithFallback } from "../lib/guest-helpers";
import { buildVietQrPayload } from "../lib/vietqr";

export interface VietQrCardProps {
  vietqr: GuestVietQR;
  storeName?: string;
}

type CopyField = "account" | "reference" | "amount";

/**
 * Offline-rendered VietQR card matching `.stitch/designs/zen-specialty/don-cua-ban.html`.
 * Builds the EMVCo / NAPAS payload locally via `buildVietQrPayload` (zero external image or
 * API calls). The QR is shown as a PNG `<img>` so guests can press and hold to save it, then
 * pick it in their bank app: they cannot scan their own screen.
 */
export function VietQrCard({ vietqr, storeName }: VietQrCardProps) {
  const [copiedField, setCopiedField] = useState<CopyField | null>(null);
  const [copyError, setCopyError] = useState<string | null>(null);
  const [qrImage, setQrImage] = useState<string | null>(null);
  const qrCanvasRef = useRef<HTMLCanvasElement>(null);
  const resetTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (resetTimerRef.current !== null) {
        clearTimeout(resetTimerRef.current);
      }
    };
  }, []);

  const payload = useMemo(() => {
    try {
      return buildVietQrPayload({
        bin: vietqr.bank_bin,
        accountNumber: vietqr.account_number,
        amountVnd: vietqr.amount_vnd,
        reference: vietqr.transfer_reference,
      });
    } catch {
      return null;
    }
  }, [vietqr.bank_bin, vietqr.account_number, vietqr.amount_vnd, vietqr.transfer_reference]);

  useEffect(() => {
    setQrImage(payload ? (qrCanvasRef.current?.toDataURL("image/png") ?? null) : null);
  }, [payload]);

  function handleSaveQr() {
    if (!qrImage) return;
    const link = document.createElement("a");
    link.href = qrImage;
    link.download = `vietqr-${vietqr.transfer_reference}.png`;
    document.body.appendChild(link);
    link.click();
    link.remove();
  }

  async function handleCopy(field: CopyField, value: string) {
    const ok = await copyTextWithFallback(value);
    if (!ok) {
      setCopyError("Không thể tự sao chép — vui lòng chạm giữ để chép.");
      return;
    }
    setCopyError(null);
    setCopiedField(field);
    if (resetTimerRef.current !== null) {
      clearTimeout(resetTimerRef.current);
    }
    resetTimerRef.current = setTimeout(() => {
      setCopiedField((current) => (current === field ? null : current));
    }, 2000);
  }

  const bankHeadline = [vietqr.bank_short_name?.trim(), vietqr.account_name?.trim()]
    .filter(Boolean)
    .join(" · ");

  return (
    <section aria-label="Chuyển khoản VietQR" className="pt-section-md flex flex-col gap-4">
      <div className="bg-surface-container-lowest border border-outline-variant rounded-md p-5 flex flex-col items-center gap-4">
        <div className="w-full flex items-center justify-between gap-3 border-b border-outline-variant pb-3">
          <span className="font-label text-label-md text-primary">VietQR</span>
          <span className="font-label text-label-sm text-on-surface-variant">
            Chuyển khoản nhanh 24/7
          </span>
        </div>

        {payload && (
          <div className="w-full flex flex-col items-center gap-3">
            <QRCodeCanvas
              ref={qrCanvasRef}
              value={payload}
              size={720}
              level="M"
              marginSize={4}
              fgColor="#000000"
              bgColor="#FFFFFF"
              hidden
            />
            <div className="size-52 bg-white border border-outline-variant rounded-sm overflow-hidden">
              {qrImage && (
                <img
                  src={qrImage}
                  alt={`Mã VietQR thanh toán ${storeName?.trim() || BRAND_NAME}`}
                  className="size-full"
                />
              )}
            </div>
            <Button
              type="button"
              onClick={handleSaveQr}
              className="w-full min-h-12 px-6 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change inline-flex items-center justify-center gap-2"
            >
              <Download className="w-4 h-4" strokeWidth={1.5} aria-hidden="true" />
              <span className="font-label text-label-lg">Lưu mã QR</span>
            </Button>
            <p className="font-body text-body-sm text-on-surface-variant text-center text-pretty">
              Hoặc nhấn giữ mã để lưu ảnh, rồi chọn ảnh trong app ngân hàng hoặc MoMo.
            </p>
          </div>
        )}

        <div className="w-full divide-y divide-outline-variant">
          {bankHeadline && (
            <div className="py-2.5 flex items-center justify-between gap-3">
              <span className="font-body text-body-sm text-on-surface-variant shrink-0">
                Ngân hàng
              </span>
              <span className="font-title text-title-sm text-on-surface text-right text-pretty">
                {bankHeadline}
              </span>
            </div>
          )}

          <div className="py-1.5 flex items-center justify-between gap-2">
            <span className="font-body text-body-sm text-on-surface-variant shrink-0">
              Số tài khoản
            </span>
            <div className="flex items-center gap-1.5 min-w-0">
              <span className="font-title text-title-sm text-on-surface tabular-nums text-right break-all">
                {vietqr.account_number}
              </span>
              <Button
                type="button"
                onClick={() => void handleCopy("account", vietqr.account_number)}
                aria-label="Sao chép số tài khoản"
                className="min-h-11 px-2.5 -mr-1.5 rounded-xs text-primary hover:bg-primary-container focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change inline-flex items-center gap-1 shrink-0"
              >
                {copiedField === "account" ? (
                  <>
                    <Check className="w-3.5 h-3.5 text-success" strokeWidth={1.5} aria-hidden="true" />
                    <span className="font-label text-label-sm text-success">Đã chép</span>
                  </>
                ) : (
                  <>
                    <Copy className="w-3.5 h-3.5" strokeWidth={1.5} aria-hidden="true" />
                    <span className="font-label text-label-sm">Chép</span>
                  </>
                )}
              </Button>
            </div>
          </div>

          <div className="py-1.5 flex items-center justify-between gap-2">
            <span className="font-body text-body-sm text-on-surface-variant shrink-0">
              Nội dung
            </span>
            <div className="flex items-center gap-1.5 min-w-0">
              <span className="font-title text-title-sm text-on-surface tabular-nums text-right [overflow-wrap:anywhere]">
                {vietqr.transfer_reference}
              </span>
              <Button
                type="button"
                onClick={() => void handleCopy("reference", vietqr.transfer_reference)}
                aria-label="Sao chép nội dung chuyển khoản"
                className="min-h-11 px-2.5 -mr-1.5 rounded-xs text-primary hover:bg-primary-container focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change inline-flex items-center gap-1 shrink-0"
              >
                {copiedField === "reference" ? (
                  <>
                    <Check className="w-3.5 h-3.5 text-success" strokeWidth={1.5} aria-hidden="true" />
                    <span className="font-label text-label-sm text-success">Đã chép</span>
                  </>
                ) : (
                  <>
                    <Copy className="w-3.5 h-3.5" strokeWidth={1.5} aria-hidden="true" />
                    <span className="font-label text-label-sm">Chép</span>
                  </>
                )}
              </Button>
            </div>
          </div>

          <div className="pt-1.5 flex items-center justify-between gap-2">
            <span className="font-body text-body-sm text-on-surface-variant shrink-0">
              Số tiền đã xác nhận
            </span>
            <div className="flex items-center gap-1.5 min-w-0">
              <span className="font-title text-title-md text-primary tabular-nums">
                {formatVND(vietqr.amount_vnd)}
              </span>
              <Button
                type="button"
                onClick={() => void handleCopy("amount", String(vietqr.amount_vnd))}
                aria-label="Sao chép số tiền"
                className="min-h-11 px-2.5 -mr-1.5 rounded-xs text-primary hover:bg-primary-container focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change inline-flex items-center gap-1 shrink-0"
              >
                {copiedField === "amount" ? (
                  <>
                    <Check className="w-3.5 h-3.5 text-success" strokeWidth={1.5} aria-hidden="true" />
                    <span className="font-label text-label-sm text-success">Đã chép</span>
                  </>
                ) : (
                  <>
                    <Copy className="w-3.5 h-3.5" strokeWidth={1.5} aria-hidden="true" />
                    <span className="font-label text-label-sm">Chép</span>
                  </>
                )}
              </Button>
            </div>
          </div>
        </div>

        <span className="sr-only" role="status" aria-live="polite" aria-atomic="true">
          {copiedField === "account"
            ? "Đã sao chép số tài khoản"
            : copiedField === "reference"
              ? "Đã sao chép nội dung chuyển khoản"
              : copiedField === "amount"
                ? "Đã sao chép số tiền"
                : ""}
        </span>

        {copyError && (
          <p role="alert" className="w-full font-body text-body-sm text-error text-center">
            {copyError}
          </p>
        )}
      </div>

      <p className="font-body text-body-sm text-on-surface-variant text-center text-pretty px-2">
        Vui lòng giữ màn hình chuyển khoản để nhân viên xác nhận.
      </p>
    </section>
  );
}
