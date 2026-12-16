import * as React from "react";
import { createPortal } from "react-dom";
import { useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Check,
  Copy,
  Download,
  Globe,
  Printer,
  QrCode,
  RefreshCw,
  RotateCcw,
  X,
} from "lucide-react";
import { QRCodeCanvas, QRCodeSVG } from "qrcode.react";
import {
  getGetTablesIdQrQueryKey,
  getGetTablesQrCodesQueryKey,
  useGetTablesIdQr,
  usePostTablesIdQrRotate,
} from "@/api/generated/endpoints/tables/tables";
import type { GuestorderTableQRResponse } from "@/api/generated/models";
import { BrandLogo } from "@/components/brand/brand-logo";
import { BRAND_NAME } from "@/lib/brand";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { useRetryableRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { unwrap, type ApiError } from "@/lib/unwrap";
import type { FloorTable } from "../lib/floor";
import {
  buildGuestTableUrl,
  copyTextWithFallback,
  currentBrowserOrigin,
  GUEST_QR_CAPTION,
  isLocalhostUrl,
  loadSavedGuestBaseUrl,
  normalizeBaseUrl,
  saveGuestBaseUrl,
  slugifyTableFileName,
} from "../lib/table-qr";

export interface TableQrDialogProps {
  table: FloorTable | null;
  canAdminister: boolean;
  onClose: () => void;
}

export function TableQrDialog({
  table,
  canAdminister,
  onClose,
}: TableQrDialogProps): React.ReactElement | null {
  if (!table) return null;
  return (
    <TableQrDialogBody
      key={table.id}
      table={table}
      canAdminister={canAdminister}
      onClose={onClose}
    />
  );
}

function TableQrDialogBody({
  table,
  canAdminister,
  onClose,
}: {
  table: FloorTable;
  canAdminister: boolean;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const storeName = useStoreName();
  const qrCanvasRef = React.useRef<HTMLCanvasElement | null>(null);
  const rotateRequestId = useRetryableRequestId();

  const qrQuery = useGetTablesIdQr<GuestorderTableQRResponse, ApiError>(table.id, {
    query: { select: unwrap },
  });
  const rotateMutation = usePostTablesIdQrRotate();

  const [baseUrlInput, setBaseUrlInput] = React.useState(() =>
    loadSavedGuestBaseUrl(currentBrowserOrigin()),
  );
  const [confirmRotateOpen, setConfirmRotateOpen] = React.useState(false);
  const [rotateError, setRotateError] = React.useState<string | null>(null);
  const [statusNotice, setStatusNotice] = React.useState<string | null>(null);
  const [copied, setCopied] = React.useState(false);
  const [copyError, setCopyError] = React.useState<string | null>(null);
  const copiedTimerRef = React.useRef<number | null>(null);

  const validation = normalizeBaseUrl(baseUrlInput);
  const token = qrQuery.data?.token ?? "";
  const tableName = qrQuery.data?.table_name ?? table.name;
  const resolvedUrl = validation.ok && token ? buildGuestTableUrl(validation.url, token) : null;
  const showLocalhostHint = validation.ok && isLocalhostUrl(validation.url);

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      if (rotateMutation.isPending) return;
      if (confirmRotateOpen) {
        setConfirmRotateOpen(false);
      } else {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [confirmRotateOpen, onClose, rotateMutation.isPending]);

  React.useEffect(() => {
    return () => {
      if (copiedTimerRef.current !== null) {
        window.clearTimeout(copiedTimerRef.current);
        copiedTimerRef.current = null;
      }
    };
  }, []);

  const handleBaseUrlChange = (nextValue: string) => {
    setBaseUrlInput(nextValue);
    setCopyError(null);
    const check = normalizeBaseUrl(nextValue);
    if (check.ok) {
      saveGuestBaseUrl(check.url);
    }
  };

  const handleCopyUrl = async () => {
    if (!resolvedUrl) return;
    setCopyError(null);
    if (copiedTimerRef.current !== null) {
      window.clearTimeout(copiedTimerRef.current);
      copiedTimerRef.current = null;
    }

    const ok = await copyTextWithFallback(resolvedUrl);
    if (ok) {
      setCopied(true);
      copiedTimerRef.current = window.setTimeout(() => {
        setCopied(false);
        copiedTimerRef.current = null;
      }, 2000);
    } else {
      setCopied(false);
      setCopyError(
        "Không thể sao chép tự động trên trình duyệt này. Vui lòng chọn và sao chép đường dẫn thủ công.",
      );
    }
  };

  const handlePrint = () => {
    if (!resolvedUrl) return;
    window.print();
  };

  const handleDownloadPng = () => {
    const qrCanvas = qrCanvasRef.current;
    if (!qrCanvas || !resolvedUrl) return;

    const fileName = slugifyTableFileName(tableName, table.id);
    const dataUrl = composeTentCardPng(qrCanvas, storeName, tableName, resolvedUrl);

    const link = document.createElement("a");
    link.download = fileName;
    link.href = dataUrl;
    document.body.appendChild(link);
    link.click();
    link.remove();

    setStatusNotice(`Đã tải ảnh ${fileName}`);
  };

  const handleConfirmRotate = async () => {
    if (rotateMutation.isPending) return;
    setRotateError(null);
    try {
      const requestId = rotateRequestId.idFor(`rotate-${table.id}`);
      const res = await rotateMutation.mutateAsync({
        id: table.id,
        data: { request_id: requestId },
      });
      unwrap(res);
      queryClient.setQueryData(getGetTablesIdQrQueryKey(table.id), res);
      void queryClient.invalidateQueries({ queryKey: getGetTablesIdQrQueryKey(table.id) });
      void queryClient.invalidateQueries({ queryKey: getGetTablesQrCodesQueryKey() });
      rotateRequestId.reset();
      setConfirmRotateOpen(false);
      setStatusNotice("Đã tạo mã QR mới. Hãy in và thay thế thẻ QR cũ tại bàn.");
    } catch (err) {
      setRotateError(messageForError(err));
    }
  };

  const rotatedLabel = formatRotatedAt(qrQuery.data?.rotated_at);

  return (
    <>
      <div className="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs">
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby="table-qr-dialog-title"
          className="flex max-h-[92vh] w-full max-w-lg flex-col overflow-hidden rounded-3xl border border-border bg-card shadow-2xl"
        >
          {/* Header */}
          <div className="flex items-center justify-between border-b border-border px-5 py-4">
            <div className="flex items-center gap-3 min-w-0">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-primary/30 bg-primary-soft text-primary">
                <QrCode className="size-5" />
              </div>
              <div className="min-w-0">
                <h2
                  id="table-qr-dialog-title"
                  className="truncate text-base font-bold text-foreground"
                >
                  {`Mã QR gọi món — ${tableName}`}
                </h2>
                <p className="text-xs text-muted-foreground">
                  In thẻ đặt bàn hoặc tải ảnh PNG cho khách tự gọi món
                </p>
              </div>
            </div>
            <button
              type="button"
              aria-label="Đóng"
              onClick={onClose}
              disabled={rotateMutation.isPending}
              className="flex size-11 shrink-0 items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground"
            >
              <X className="size-5" />
            </button>
          </div>

          {/* Body */}
          <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4">
            {/* Base URL Config */}
            <div className="space-y-1.5">
              <label
                htmlFor="table-qr-base-url"
                className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-muted-foreground"
              >
                <Globe className="size-3.5" />
                <span>Địa chỉ gốc (Base URL)</span>
              </label>
              <Input
                id="table-qr-base-url"
                type="text"
                inputMode="url"
                value={baseUrlInput}
                onChange={(e) => handleBaseUrlChange(e.target.value)}
                placeholder="http://192.168.1.50:8080"
                className="h-11 rounded-xl font-mono text-xs font-semibold"
              />
              {!validation.ok && (
                <p role="alert" className="text-xs font-semibold text-destructive">
                  {validation.error}
                </p>
              )}
              {showLocalhostHint && (
                <div
                  role="note"
                  className="flex items-start gap-2 rounded-xl border border-warning/35 bg-warning-soft px-3 py-2 text-xs text-warning"
                >
                  <AlertTriangle className="mt-0.5 size-4 shrink-0" />
                  <span>
                    Đang dùng địa chỉ cục bộ (<code>localhost</code>) — điện thoại khách trên Wi-Fi
                    sẽ không mở được. Nhập IP mạng LAN của máy chủ (ví dụ{" "}
                    <code className="font-mono font-bold">http://192.168.1.50:8080</code>).
                  </span>
                </div>
              )}
            </div>

            {statusNotice && (
              <div
                role="status"
                className="flex items-center gap-2 rounded-xl border border-success/35 bg-success-soft px-3 py-2 text-xs font-semibold text-success"
              >
                <Check className="size-4 shrink-0" />
                <span>{statusNotice}</span>
              </div>
            )}

            {/* Tent Card Preview */}
            {qrQuery.isLoading ? (
              <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-border bg-muted/30 py-14">
                <div className="size-44 animate-pulse rounded-2xl bg-muted" />
                <p className="text-xs font-medium text-muted-foreground">Đang tải mã QR của bàn...</p>
              </div>
            ) : qrQuery.isError ? (
              <div className="flex flex-col items-center gap-3 rounded-2xl border border-destructive/30 bg-destructive-soft/50 px-4 py-10 text-center">
                <p className="text-sm font-semibold text-destructive">
                  {messageForError(qrQuery.error)}
                </p>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => void qrQuery.refetch()}
                  className="h-11 rounded-xl"
                >
                  <RefreshCw className="mr-2 size-4" />
                  Thử lại
                </Button>
              </div>
            ) : (
              <div className="rounded-2xl border border-border bg-background/60 p-4">
                <div className="mx-auto flex max-w-xs flex-col items-center rounded-2xl border border-border bg-card px-5 py-6 text-center shadow-card">
                  <BrandLogo variant="full" className="h-12 w-auto text-brand" />
                  <div className="my-3 h-px w-16 bg-border" />
                  <p className="font-mono text-xl font-extrabold tracking-tight text-foreground">
                    {tableName}
                  </p>

                  <div className="my-4 inline-flex overflow-hidden rounded-2xl border border-border shadow-2xs">
                    {resolvedUrl ? (
                      <QRCodeCanvas
                        ref={qrCanvasRef}
                        value={resolvedUrl}
                        size={512}
                        level="M"
                        marginSize={4}
                        bgColor="#ffffff"
                        fgColor="#000000"
                        title={`Mã QR ${tableName}`}
                        style={{ width: 208, height: 208 }}
                      />
                    ) : (
                      <div className="flex size-52 items-center justify-center bg-muted text-xs text-muted-foreground">
                        Địa chỉ gốc chưa hợp lệ
                      </div>
                    )}
                  </div>

                  <p className="text-xs font-semibold text-foreground">{GUEST_QR_CAPTION}</p>

                  {resolvedUrl && (
                    <div className="mt-2.5 flex w-full items-center justify-center gap-1.5 rounded-xl border border-border bg-muted/50 px-2.5 py-1.5">
                      <span className="truncate font-mono text-3xs text-muted-foreground">
                        {resolvedUrl}
                      </span>
                      <button
                        type="button"
                        onClick={() => void handleCopyUrl()}
                        title="Sao chép đường dẫn"
                        aria-label="Sao chép đường dẫn"
                        className="shrink-0 rounded-md p-1 text-muted-foreground transition hover:bg-card hover:text-foreground"
                      >
                        {copied ? (
                          <Check className="size-3.5 text-success" />
                        ) : (
                          <Copy className="size-3.5" />
                        )}
                      </button>
                    </div>
                  )}

                  {copyError && (
                    <p
                      role="alert"
                      className="mt-2 rounded-xl border border-destructive/30 bg-destructive-soft px-2.5 py-1.5 text-3xs font-semibold text-destructive"
                    >
                      {copyError}
                    </p>
                  )}

                  {rotatedLabel && (
                    <p className="mt-2 text-3xs text-muted-foreground">
                      {`Cập nhật mã: ${rotatedLabel}`}
                    </p>
                  )}
                </div>
              </div>
            )}
          </div>

          {/* Footer Actions */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-card px-5 py-4">
            {canAdminister ? (
              <Button
                type="button"
                variant="outline"
                disabled={qrQuery.isLoading || qrQuery.isError || rotateMutation.isPending}
                onClick={() => {
                  setRotateError(null);
                  setConfirmRotateOpen(true);
                }}
                className="h-11 min-h-[44px] rounded-xl border-destructive/35 text-xs font-bold text-destructive hover:bg-destructive-soft hover:text-destructive"
              >
                <RotateCcw className="mr-1.5 size-4" />
                Đổi mã QR mới
              </Button>
            ) : (
              <div />
            )}

            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={!resolvedUrl}
                onClick={handleDownloadPng}
                className="h-11 min-h-[44px] rounded-xl text-xs font-bold"
              >
                <Download className="mr-1.5 size-4" />
                Tải PNG
              </Button>
              <Button
                type="button"
                disabled={!resolvedUrl}
                onClick={handlePrint}
                className="h-11 min-h-[44px] rounded-xl px-5 text-xs font-bold"
              >
                <Printer className="mr-1.5 size-4" />
                In thẻ QR
              </Button>
            </div>
          </div>
        </div>
      </div>

      {/* Manager-only Destructive Rotate Confirmation */}
      {confirmRotateOpen && canAdminister && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-scrim/70 p-4 backdrop-blur-xs">
          <div
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="rotate-qr-confirm-title"
            aria-describedby="rotate-qr-confirm-desc"
            className="w-full max-w-sm space-y-4 rounded-3xl border border-border bg-card p-6 shadow-2xl"
          >
            <div className="flex items-start gap-3">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft text-destructive">
                <AlertTriangle className="size-5" />
              </div>
              <div className="space-y-1">
                <h3 id="rotate-qr-confirm-title" className="text-base font-bold text-foreground">
                  {`Đổi mã QR cho ${tableName}?`}
                </h3>
                <p id="rotate-qr-confirm-desc" className="text-xs leading-relaxed text-muted-foreground">
                  Mã QR cũ đã in tại bàn sẽ ngừng hoạt động ngay lập tức. Bạn chắc chắn muốn tạo mã
                  mới?
                </p>
              </div>
            </div>

            {rotateError && (
              <p role="alert" className="text-xs font-semibold text-destructive">
                {rotateError}
              </p>
            )}

            <div className="flex items-center justify-end gap-2 pt-2 border-t border-border">
              <Button
                type="button"
                variant="outline"
                disabled={rotateMutation.isPending}
                onClick={() => setConfirmRotateOpen(false)}
                className="h-11 min-h-[44px] rounded-xl text-xs font-bold"
              >
                Hủy bỏ
              </Button>
              <Button
                type="button"
                variant="destructive"
                disabled={rotateMutation.isPending}
                onClick={() => void handleConfirmRotate()}
                className="h-11 min-h-[44px] rounded-xl px-5 text-xs font-bold"
              >
                {rotateMutation.isPending ? "Đang đổi mã..." : "Xác nhận đổi mã"}
              </Button>
            </div>
          </div>
        </div>
      )}

      {/* Isolated Print Portal (visible only in @media print) */}
      {resolvedUrl &&
        typeof document !== "undefined" &&
        createPortal(
          <div className="qr-print-portal" aria-hidden="true">
            <div className="qr-print-single">
              <div className="qr-print-card">
                <BrandLogo variant="full" className="qr-print-card-brand mx-auto h-16 w-auto" />
                <div className="mx-auto my-4 h-px w-20 bg-border" />
                <p className="font-mono text-2xl font-extrabold tracking-tight">{tableName}</p>
                <div className="my-5 inline-flex overflow-hidden rounded-xl">
                  <QRCodeSVG
                    value={resolvedUrl}
                    size={260}
                    level="M"
                    marginSize={4}
                    bgColor="#ffffff"
                    fgColor="#000000"
                  />
                </div>
                <p className="text-sm font-semibold">{GUEST_QR_CAPTION}</p>
                <p className="qr-print-card-muted mt-2 break-all font-mono text-3xs">
                  {resolvedUrl}
                </p>
              </div>
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}

/**
 * Composites a crisp high-resolution printable table tent card PNG from the live
 * QRCodeCanvas so staff can send it straight to a print shop or label printer.
 */
function composeTentCardPng(
  qrCanvas: HTMLCanvasElement,
  storeName: string,
  tableName: string,
  resolvedUrl: string,
): string {
  const width = 840;
  const height = 1080;
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    return qrCanvas.toDataURL("image/png");
  }

  // White paper background
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, width, height);

  // Subtle warm roast frame
  ctx.strokeStyle = "#d8c9b6";
  ctx.lineWidth = 4;
  ctx.strokeRect(32, 32, width - 64, height - 64);

  // Store brand header
  ctx.fillStyle = "#4a2310";
  ctx.textAlign = "center";
  ctx.font = '600 40px "Cormorant Garamond", Georgia, serif';
  ctx.fillText(storeName.trim() || BRAND_NAME, width / 2, 118, width - 120);

  // Divider line
  ctx.fillStyle = "#e2d6c6";
  ctx.fillRect(width / 2 - 70, 146, 140, 2);

  // Table name
  ctx.fillStyle = "#2b1810";
  ctx.font = '800 54px "Be Vietnam Pro", -apple-system, sans-serif';
  ctx.fillText(tableName, width / 2, 224, width - 120);

  // Crisp QR code (disable smoothing so modules stay razor-sharp)
  const qrSize = 540;
  const qrX = (width - qrSize) / 2;
  const qrY = 266;
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(qrCanvas, qrX, qrY, qrSize, qrSize);

  // Instruction line
  ctx.fillStyle = "#2b1810";
  ctx.font = '600 30px "Be Vietnam Pro", -apple-system, sans-serif';
  ctx.fillText(GUEST_QR_CAPTION, width / 2, 878, width - 120);

  // URL caption
  ctx.fillStyle = "#6f5a4b";
  ctx.font = '500 20px "JetBrains Mono", monospace';
  ctx.fillText(resolvedUrl, width / 2, 944, width - 120);

  return canvas.toDataURL("image/png");
}

function formatRotatedAt(iso?: string): string | null {
  if (!iso) return null;
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return null;
  return new Intl.DateTimeFormat("vi-VN", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}
