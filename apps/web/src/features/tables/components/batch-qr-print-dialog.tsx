import * as React from "react";
import { createPortal } from "react-dom";
import { AlertTriangle, Globe, Printer, QrCode, RefreshCw, X } from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import { useGetTablesQrCodes } from "@/api/generated/endpoints/tables/tables";
import type { GuestorderTableQRResponse } from "@/api/generated/models";
import { BrandLogo } from "@/components/brand/brand-logo";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { messageForError } from "@/lib/error-messages";
import { unwrap, type ApiError } from "@/lib/unwrap";
import type { FloorTable } from "../lib/floor";
import {
  buildGuestTableUrl,
  chunkForPrintPages,
  currentBrowserOrigin,
  GUEST_QR_CAPTION,
  isLocalhostUrl,
  loadSavedGuestBaseUrl,
  normalizeBaseUrl,
  saveGuestBaseUrl,
} from "../lib/table-qr";

export interface BatchQrPrintDialogProps {
  open: boolean;
  tables?: FloorTable[];
  onClose: () => void;
}

export function BatchQrPrintDialog({
  open,
  tables,
  onClose,
}: BatchQrPrintDialogProps): React.ReactElement | null {
  if (!open) return null;
  return <BatchQrPrintDialogBody tables={tables} onClose={onClose} />;
}

interface PrintableTableQr {
  tableId: string;
  tableName: string;
  token: string;
  url: string;
}

function BatchQrPrintDialogBody({
  tables,
  onClose,
}: {
  tables?: FloorTable[];
  onClose: () => void;
}) {
  const qrCodesQuery = useGetTablesQrCodes<GuestorderTableQRResponse[], ApiError>({
    query: { select: unwrap },
  });

  const [baseUrlInput, setBaseUrlInput] = React.useState(() =>
    loadSavedGuestBaseUrl(currentBrowserOrigin()),
  );
  const [includeUnavailable, setIncludeUnavailable] = React.useState(false);

  const validation = normalizeBaseUrl(baseUrlInput);
  const showLocalhostHint = validation.ok && isLocalhostUrl(validation.url);

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  const unavailableIds = React.useMemo(() => {
    const ids = new Set<string>();
    for (const t of tables ?? []) {
      if (t.state === "UNAVAILABLE") ids.add(t.id);
    }
    return ids;
  }, [tables]);

  const allItems = React.useMemo(() => {
    const rows = qrCodesQuery.data ?? [];
    return rows.filter(
      (row): row is GuestorderTableQRResponse & { table_id: string; token: string } =>
        Boolean(row.table_id && row.token),
    );
  }, [qrCodesQuery.data]);

  const unavailableCount = React.useMemo(
    () => allItems.filter((item) => unavailableIds.has(item.table_id)).length,
    [allItems, unavailableIds],
  );

  const printableItems: PrintableTableQr[] = React.useMemo(() => {
    if (!validation.ok) return [];
    return allItems
      .filter((item) => includeUnavailable || !unavailableIds.has(item.table_id))
      .map((item) => ({
        tableId: item.table_id,
        tableName: item.table_name || item.table_id,
        token: item.token,
        url: buildGuestTableUrl(validation.url, item.token),
      }));
  }, [allItems, includeUnavailable, unavailableIds, validation]);

  const pages = React.useMemo(() => chunkForPrintPages(printableItems, 4), [printableItems]);

  const handleBaseUrlChange = (nextValue: string) => {
    setBaseUrlInput(nextValue);
    const check = normalizeBaseUrl(nextValue);
    if (check.ok) {
      saveGuestBaseUrl(check.url);
    }
  };

  const handlePrintAll = () => {
    if (!validation.ok || printableItems.length === 0) return;
    window.print();
  };

  return (
    <>
      <div className="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs">
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby="batch-qr-dialog-title"
          className="flex max-h-[92vh] w-full max-w-4xl flex-col overflow-hidden rounded-3xl border border-border bg-card shadow-2xl"
        >
          {/* Header */}
          <div className="flex items-center justify-between border-b border-border px-5 py-4">
            <div className="flex items-center gap-3 min-w-0">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-primary/30 bg-primary-soft text-primary">
                <QrCode className="size-5" />
              </div>
              <div className="min-w-0">
                <h2
                  id="batch-qr-dialog-title"
                  className="truncate text-base font-bold text-foreground"
                >
                  In tất cả mã QR bàn
                </h2>
                <p className="text-xs text-muted-foreground">
                  {`Bố cục 2×2 thẻ mỗi trang A4 • ${printableItems.length} bàn (${pages.length} trang)`}
                </p>
              </div>
            </div>
            <button
              type="button"
              aria-label="Đóng"
              onClick={onClose}
              className="flex size-11 shrink-0 items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground"
            >
              <X className="size-5" />
            </button>
          </div>

          {/* Shared Base URL + Filter Strip */}
          <div className="space-y-2.5 border-b border-border bg-muted/25 px-5 py-3.5">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
              <div className="flex-1 space-y-1.5">
                <label
                  htmlFor="batch-qr-base-url"
                  className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-muted-foreground"
                >
                  <Globe className="size-3.5" />
                  <span>Địa chỉ gốc (Base URL)</span>
                </label>
                <Input
                  id="batch-qr-base-url"
                  type="text"
                  inputMode="url"
                  value={baseUrlInput}
                  onChange={(e) => handleBaseUrlChange(e.target.value)}
                  placeholder="http://192.168.1.50:8080"
                  className="h-11 rounded-xl bg-card font-mono text-xs font-semibold"
                />
              </div>

              {unavailableCount > 0 && (
                <label className="flex min-h-[44px] cursor-pointer items-center gap-2 rounded-xl border border-border bg-card px-3 py-2 text-xs font-semibold text-foreground select-none">
                  <Checkbox
                    checked={includeUnavailable}
                    onCheckedChange={(checked) => setIncludeUnavailable(Boolean(checked))}
                  />
                  <span>{`Bao gồm bàn tạm ngưng (${unavailableCount})`}</span>
                </label>
              )}
            </div>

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
                  Đang dùng địa chỉ cục bộ (<code>localhost</code>) — hãy nhập IP mạng LAN (ví dụ{" "}
                  <code className="font-mono font-bold">http://192.168.1.50:8080</code>) trước khi
                  in hàng loạt.
                </span>
              </div>
            )}
          </div>

          {/* 2x2 Page Preview */}
          <div className="flex-1 overflow-y-auto bg-background/60 p-5">
            {qrCodesQuery.isLoading ? (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {Array.from({ length: 4 }, (_, idx) => (
                  <div
                    key={idx}
                    className="h-72 animate-pulse rounded-2xl border border-border bg-muted/40"
                  />
                ))}
              </div>
            ) : qrCodesQuery.isError ? (
              <div className="flex flex-col items-center gap-3 rounded-2xl border border-destructive/30 bg-destructive-soft/50 px-4 py-12 text-center">
                <p className="text-sm font-semibold text-destructive">
                  {messageForError(qrCodesQuery.error)}
                </p>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => void qrCodesQuery.refetch()}
                  className="h-11 rounded-xl"
                >
                  <RefreshCw className="mr-2 size-4" />
                  Thử lại
                </Button>
              </div>
            ) : !validation.ok ? (
              <div className="flex flex-col items-center justify-center py-16 text-center text-xs font-medium text-muted-foreground">
                Nhập địa chỉ gốc hợp lệ để xem trước thẻ QR của các bàn.
              </div>
            ) : printableItems.length === 0 ? (
              <div className="flex flex-col items-center justify-center py-16 text-center text-sm font-medium text-muted-foreground">
                Chưa có bàn hoạt động nào để in mã QR.
              </div>
            ) : (
              <div className="space-y-6">
                {pages.map((pageItems, pageIndex) => (
                  <section key={pageIndex} className="space-y-2.5">
                    <div className="flex items-center justify-between px-1 text-2xs font-bold uppercase tracking-wider text-muted-foreground">
                      <span>{`Trang ${pageIndex + 1} / ${pages.length}`}</span>
                      <span>{`${pageItems.length} thẻ`}</span>
                    </div>
                    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                      {pageItems.map((item) => (
                        <div
                          key={item.tableId}
                          className="flex flex-col items-center rounded-2xl border border-border bg-card px-4 py-5 text-center shadow-card"
                        >
                          <BrandLogo variant="full" className="h-9 w-auto text-brand" />
                          <div className="my-2.5 h-px w-12 bg-border" />
                          <p className="font-mono text-lg font-extrabold tracking-tight text-foreground">
                            {item.tableName}
                          </p>
                          <div className="my-3 inline-flex overflow-hidden rounded-xl border border-border">
                            <QRCodeSVG
                              value={item.url}
                              size={168}
                              level="M"
                              marginSize={4}
                              bgColor="#ffffff"
                              fgColor="#000000"
                              title={`Mã QR ${item.tableName}`}
                            />
                          </div>
                          <p className="text-xs font-semibold text-foreground">{GUEST_QR_CAPTION}</p>
                          <p className="mt-1 max-w-full truncate font-mono text-3xs text-muted-foreground">
                            {item.url}
                          </p>
                        </div>
                      ))}
                    </div>
                  </section>
                ))}
              </div>
            )}
          </div>

          {/* Footer */}
          <div className="flex items-center justify-between gap-3 border-t border-border bg-card px-5 py-4">
            <span className="text-xs text-muted-foreground">
              Mẹo: Chọn khổ giấy <strong>A4</strong> và tắt tiêu đề/chân trang trình duyệt khi in.
            </span>
            <div className="flex items-center gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={onClose}
                className="h-11 min-h-[44px] rounded-xl text-xs font-bold"
              >
                Đóng
              </Button>
              <Button
                type="button"
                disabled={!validation.ok || printableItems.length === 0}
                onClick={handlePrintAll}
                className="h-11 min-h-[44px] rounded-xl px-5 text-xs font-bold"
              >
                <Printer className="mr-1.5 size-4" />
                {`In tất cả (${printableItems.length})`}
              </Button>
            </div>
          </div>
        </div>
      </div>

      {/* Isolated 2x2-per-page A4 Print Portal (visible only in @media print) */}
      {validation.ok &&
        pages.length > 0 &&
        typeof document !== "undefined" &&
        createPortal(
          <div className="qr-print-portal" aria-hidden="true">
            {pages.map((pageItems, pageIndex) => (
              <div key={pageIndex} className="qr-print-page">
                <div className="qr-print-grid">
                  {pageItems.map((item) => (
                    <div key={item.tableId} className="qr-print-card">
                      <BrandLogo variant="full" className="qr-print-card-brand mx-auto h-12 w-auto" />
                      <div className="mx-auto my-3 h-px w-16 bg-border" />
                      <p className="font-mono text-xl font-extrabold tracking-tight">
                        {item.tableName}
                      </p>
                      <div className="my-3.5 inline-flex overflow-hidden rounded-lg">
                        <QRCodeSVG
                          value={item.url}
                          size={196}
                          level="M"
                          marginSize={4}
                          bgColor="#ffffff"
                          fgColor="#000000"
                        />
                      </div>
                      <p className="text-xs font-semibold">{GUEST_QR_CAPTION}</p>
                      <p className="qr-print-card-muted mt-1.5 break-all font-mono text-3xs">
                        {item.url}
                      </p>
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </div>,
          document.body,
        )}
    </>
  );
}
