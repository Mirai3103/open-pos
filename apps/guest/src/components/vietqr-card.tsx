import { Button } from "@base-ui/react/button";
import { Check, Copy } from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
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

type CopyField = "account" | "reference";

/**
 * Offline-rendered VietQR card matching `.stitch/designs/zen-specialty/don-cua-ban.html`.
 * Builds the EMVCo / NAPAS payload locally via `buildVietQrPayload` and renders a vector
 * SVG matrix with `qrcode.react` (zero external image or API calls).
 */
export function VietQrCard({ vietqr, storeName }: VietQrCardProps) {
  const [copiedField, setCopiedField] = useState<CopyField | null>(null);
  const [copyError, setCopyError] = useState<string | null>(null);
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

        {/* Offline Vector VietQR Matrix */}
        {payload && (
          <div className="p-3 bg-surface-container-lowest border border-outline-variant rounded-sm">
            <QRCodeSVG
              value={payload}
              size={176}
              level="M"
              fgColor="#261710"
              bgColor="#FFFFFF"
              title={`Mã VietQR thanh toán ${storeName?.trim() || BRAND_NAME}`}
            />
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

          <div className="pt-2.5 flex items-center justify-between gap-3">
            <span className="font-body text-body-sm text-on-surface-variant shrink-0">
              Số tiền đã xác nhận
            </span>
            <span className="font-title text-title-md text-primary tabular-nums">
              {formatVND(vietqr.amount_vnd)}
            </span>
          </div>
        </div>

        <span className="sr-only" role="status" aria-live="polite" aria-atomic="true">
          {copiedField === "account"
            ? "Đã sao chép số tài khoản"
            : copiedField === "reference"
              ? "Đã sao chép nội dung chuyển khoản"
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
