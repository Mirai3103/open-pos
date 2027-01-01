import * as React from "react";
import { Link } from "@tanstack/react-router";
import {
  X,
  Banknote,
  QrCode,
  AlertCircle,
  CheckCircle2,
  ChefHat,
  Loader2,
  Receipt,
} from "lucide-react";
import { changeDue, isTenderSufficient, suggestTenders } from "../lib/payment";
import { formatVND } from "@/lib/utils";
import { Modal } from "@/components/ui/modal";
import { useKeypadHotkeys } from "@/hooks/use-keypad-hotkeys";
import { playTapChirp, playSuccessChirp } from "@/lib/sound";
import { VietQrCode } from "@/components/vietqr/vietqr-code";
import type { SubmitStatus } from "../lib/phase";
import type { PaymentMethod } from "../lib/payment-method";
import type { PaymentQr } from "../lib/payment-qr";
import { decideQrAction, QR_CONFIRM_GUARD_MS } from "../lib/qr-confirm";

export interface PaymentDialogProps {
  isOpen: boolean;
  serviceNumber?: string;
  /** "Đơn mang về" (default) or "Tại chỗ" for a seated party's bill. */
  modeLabel?: string;
  /** The amount owed: the draft subtotal before commit, the Check balance after. */
  totalVnd: number;
  /** True when the draft is already committed, so confirming only takes money. */
  isCommitted: boolean;
  /** The draft needs no money: it is still being drafted and estimated at 0 ₫. */
  isZeroBill?: boolean;
  isSubmitting: boolean;
  errorMessage: string | null;
  /** Server-reported change. Non-null switches the dialog to its result screen. */
  changeDueVnd: number | null;
  /** The tab the dialog opens on (the draft panel's choice). */
  initialMethod: PaymentMethod;
  qr: PaymentQr;
  /** How the payment shown on the result screen was taken. */
  paidMethod: PaymentMethod | null;
  /** The amount the last payment applied; shown on the transfer result screen. */
  paidAmountVnd?: number | null;
  /** The party's table name(s), shown beside the Transfer Reference for dine-in. */
  tableLabel?: string;
  /** The automatic submit that follows payment; shown on the result screen only. */
  submitStatus: SubmitStatus;
  submitError: string | null;
  /** Optional quick payment-receipt actions rendered unconditionally once paid. */
  postPaymentActions?: React.ReactNode;
  /** Optional quick print buttons shown on the takeaway result screen once submitted. */
  postSubmitActions?: React.ReactNode;
  /** Optional handler to print a pre-check bill while unpaid and committed. */
  onPrintPreCheck?: () => void;
  onClose: () => void;
  onConfirm: (tenderedVnd: number) => void;
  onPrepareQr: () => void;
  onConfirmQr: () => void;
  onDone: () => void;
  /** How long a freshly shown QR cannot be confirmed as received; tests inject 0. */
  qrConfirmGuardMs?: number;
  /** Disables keypad hotkeys when another modal (e.g. zero-bill confirm) is stacked on top. */
  hotkeysDisabled?: boolean;
}

function parseTendered(raw: string): number {
  const digits = raw.replace(/\D/g, "");
  if (digits === "") return 0;
  return Number.parseInt(digits, 10);
}

export function PaymentDialog({
  isOpen,
  serviceNumber,
  modeLabel = "Đơn mang về",
  totalVnd,
  isCommitted,
  isZeroBill = false,
  isSubmitting,
  errorMessage,
  changeDueVnd,
  initialMethod,
  qr,
  paidMethod,
  paidAmountVnd = null,
  tableLabel,
  submitStatus,
  submitError,
  postPaymentActions,
  postSubmitActions,
  onPrintPreCheck,
  onClose,
  onConfirm,
  onPrepareQr,
  onConfirmQr,
  onDone,
  qrConfirmGuardMs = QR_CONFIRM_GUARD_MS,
  hotkeysDisabled = false,
}: PaymentDialogProps) {
  const [rawTendered, setRawTendered] = React.useState("");
  const [method, setMethod] = React.useState<PaymentMethod>(initialMethod);
  const prevIsOpenRef = React.useRef(isOpen);

  // Reset the entry each time the dialog opens, never while it is open.
  React.useEffect(() => {
    if (isOpen && !prevIsOpenRef.current) {
      // oxlint-disable-next-line react/set-state-in-effect
      setRawTendered("");
      // oxlint-disable-next-line react/set-state-in-effect
      setMethod(initialMethod);
    }
    prevIsOpenRef.current = isOpen;
  }, [isOpen, initialMethod]);

  // The guard runs per shown QR (its payload carries the Check's reference and
  // amount), so a QR that changes to another Check restarts the window.
  const readyQrKey = isOpen && qr.status === "ready" ? qr.payload : null;
  const [settledQrKey, setSettledQrKey] = React.useState<string | null>(null);
  React.useEffect(() => {
    if (readyQrKey === null || qrConfirmGuardMs <= 0) return;
    const timer = setTimeout(() => setSettledQrKey(readyQrKey), qrConfirmGuardMs);
    return () => {
      clearTimeout(timer);
      setSettledQrKey(null);
    };
  }, [readyQrKey, qrConfirmGuardMs]);
  const qrGuarded = readyQrKey !== null && qrConfirmGuardMs > 0 && settledQrKey !== readyQrKey;

  const isQr = method === "MANUAL_QR";
  const isPaid = changeDueVnd !== null;
  // If Commit returns a different balance than the estimate (or dine-in balance
  // drifts while open), clear entered cash so the cashier must confirm the new
  // total and updated quick-cash buttons.
  const prevTotalVndRef = React.useRef(totalVnd);
  React.useEffect(() => {
    if (isOpen && !isPaid && prevTotalVndRef.current !== totalVnd) {
      // oxlint-disable-next-line react/set-state-in-effect
      setRawTendered("");
    }
    prevTotalVndRef.current = totalVnd;
  }, [isOpen, isPaid, totalVnd]);

  const tendered = parseTendered(rawTendered);
  const canConfirm = (isZeroBill || isTenderSufficient(tendered, totalVnd)) && !isSubmitting;

  const handleConfirm = (repeat = false) => {
    if (isPaid) {
      playSuccessChirp();
      onDone();
      return;
    }
    if (isSubmitting) return;
    if (isZeroBill) {
      if (repeat) return;
      playTapChirp();
      onConfirm(0);
      return;
    }
    if (isQr) {
      const action = decideQrAction({ status: qr.status, isCommitted, guarded: qrGuarded, repeat });
      if (action === "prepare") {
        playTapChirp();
        onPrepareQr();
      } else if (action === "confirm") {
        playTapChirp();
        onConfirmQr();
      }
      return;
    }
    if (!canConfirm) return;
    playTapChirp();
    onConfirm(tendered);
  };

  const handleClose = () => {
    if (isSubmitting) return;
    playTapChirp();
    if (isPaid) onDone();
    else onClose();
  };

  // Digits, Backspace and C fire only when focus is outside the input, so the
  // field types naturally while the dialog still behaves like a keypad.
  useKeypadHotkeys({
    onDigit: (digit) => {
      if (!isQr && !isZeroBill) setRawTendered((prev) => prev + digit);
    },
    onBackspace: () => {
      if (!isQr && !isZeroBill) setRawTendered((prev) => prev.slice(0, -1));
    },
    onClear: () => {
      if (!isQr && !isZeroBill) setRawTendered("");
    },
    onSubmit: (event) => handleConfirm(event.repeat),
    onClose: handleClose,
    enabled: isOpen && !hotkeysDisabled,
  });

  if (!isOpen) return null;

  const shortfall = Math.max(0, totalVnd - tendered);
  const previewChange = changeDue(tendered, totalVnd);

  return (
    <Modal
      labelledBy="payment-dialog-title"
      onClose={handleClose}
      dismissible={!isSubmitting}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/40 backdrop-blur-xs animate-in fade-in duration-150"
      panelClassName="flex flex-col w-full max-w-md rounded-2xl border border-border bg-card shadow-2xl overflow-hidden animate-in fade-in zoom-in-95 duration-150"
    >
        {/* Header */}
        <div className="flex items-center justify-between border-b border-border p-4 bg-muted/20">
          <div className="flex items-center gap-3">
            <div className="h-10 w-10 rounded-xl bg-primary-soft text-primary flex items-center justify-center">
              {isQr ? <QrCode className="h-5 w-5" /> : <Banknote className="h-5 w-5" />}
            </div>
            <div>
              <h2 id="payment-dialog-title" className="text-base font-bold text-foreground">
                Thanh toán
              </h2>
              <p className="text-2xs text-muted-foreground">
                {serviceNumber ? `${modeLabel} #${serviceNumber}` : modeLabel}
                {isCommitted ? " · Đã chốt đơn" : ""}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={handleClose}
            aria-label="Đóng"
            className="h-12 w-12 min-h-[48px] min-w-[48px] rounded-xl text-muted-foreground hover:text-foreground hover:bg-muted flex items-center justify-center select-none active:scale-[0.98] transition"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {isPaid ? (
          /* Result screen: the cashier counts the change off this number. */
          <div className="p-6 space-y-4 text-center">
            <div className="mx-auto h-12 w-12 rounded-2xl bg-success-soft text-success flex items-center justify-center">
              <CheckCircle2 className="h-6 w-6" />
            </div>
            {paidAmountVnd === 0 ? (
              <>
                <p className="text-sm font-bold text-foreground">Không cần thu tiền</p>
                <p className="font-mono text-4xl font-bold text-success tabular-nums">{formatVND(0)}</p>
              </>
            ) : paidMethod === "MANUAL_QR" ? (
              <>
                <p className="text-sm font-bold text-foreground">Đã nhận chuyển khoản</p>
                <p className="font-mono text-4xl font-bold text-success tabular-nums">
                  {formatVND(paidAmountVnd ?? totalVnd)}
                </p>
              </>
            ) : (
              <>
                <p className="text-sm font-bold text-foreground">Đã thu tiền</p>
                <div className="space-y-1">
                  <p className="text-xs uppercase tracking-wider text-muted-foreground">Tiền thối</p>
                  <p className="font-mono text-4xl font-bold text-success tabular-nums">{formatVND(changeDueVnd)}</p>
                </div>
              </>
            )}
            <SubmitOutcome status={submitStatus} error={submitError} collected={paidAmountVnd !== 0} />
            {postPaymentActions}
            {submitStatus === "submitted" && postSubmitActions}
          </div>
        ) : isZeroBill ? (
          <div className="p-5 space-y-4">
            <div className="rounded-xl border border-border bg-muted/20 p-4 text-center space-y-1">
              <p className="text-xs uppercase tracking-wider text-muted-foreground">
                Tổng cộng
              </p>
              <p className="font-mono text-3xl font-bold text-success tabular-nums">
                {formatVND(0)}
              </p>
            </div>
            <p className="rounded-xl bg-muted/30 p-4 text-center text-sm text-muted-foreground">
              Đơn dự kiến 0 ₫, không cần thu tiền. Bấm xác nhận để chốt đơn và gửi bếp.
            </p>
          </div>
        ) : (
          <div className="p-5 space-y-5">
            <div
              role="group"
              aria-label="Phương thức thanh toán"
              className="grid grid-cols-2 gap-1.5 rounded-xl border border-border bg-muted p-1"
            >
              {(["CASH", "MANUAL_QR"] as const).map((m) => (
                <button
                  key={m}
                  type="button"
                  aria-pressed={method === m}
                  onClick={() => {
                    playTapChirp();
                    setMethod(m);
                  }}
                  className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-lg text-xs font-bold outline-none focus-visible:ring-2 focus-visible:ring-ring ${
                    method === m ? "bg-card text-foreground shadow-2xs" : "text-muted-foreground"
                  }`}
                >
                  {m === "CASH" ? <Banknote className="h-3.5 w-3.5" /> : <QrCode className="h-3.5 w-3.5" />}
                  <span>{m === "CASH" ? "Tiền mặt" : "VietQR"}</span>
                </button>
              ))}
            </div>

            {/* Amount owed */}
            <div className="rounded-xl border border-border bg-muted/20 p-4 text-center space-y-1">
              <p className="text-xs uppercase tracking-wider text-muted-foreground">
                Tổng cộng
              </p>
              <p className="font-mono text-3xl font-bold text-success tabular-nums">
                {formatVND(totalVnd)}
              </p>
              {isCommitted && totalVnd > 0 && onPrintPreCheck && (
                <div className="pt-2">
                  <button
                    type="button"
                    onClick={() => {
                      playTapChirp();
                      onPrintPreCheck();
                    }}
                    disabled={isSubmitting}
                    className="inline-flex h-9 min-h-[36px] items-center justify-center gap-1.5 rounded-lg border border-border bg-card px-3 text-xs font-semibold text-foreground hover:bg-muted disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition cursor-pointer pointer-coarse:h-12 pointer-coarse:min-h-[48px]"
                  >
                    <Receipt aria-hidden className="h-3.5 w-3.5" />
                    <span>In tạm tính</span>
                  </button>
                </div>
              )}
            </div>

            {!isQr && (
              <>
                {/* Quick tender */}
                <div className="grid grid-cols-2 gap-2">
                  {suggestTenders(totalVnd).map((amount, index) => (
                    <button
                      key={amount}
                      type="button"
                      onClick={() => {
                        playTapChirp();
                        setRawTendered(String(amount));
                      }}
                      className="min-h-[48px] rounded-xl border border-border bg-card px-3 text-sm font-bold text-foreground hover:bg-muted select-none active:scale-[0.98] transition"
                    >
                      {index === 0 ? (
                        "Đúng tiền"
                      ) : (
                        <span className="font-mono tabular-nums">{formatVND(amount)}</span>
                      )}
                    </button>
                  ))}
                </div>

                {/* Tendered entry */}
                <div className="space-y-1.5">
                  <label
                    htmlFor="cash-tendered"
                    className="text-xs font-bold uppercase tracking-wider text-muted-foreground"
                  >
                    Tiền khách đưa
                  </label>
                  <input
                    id="cash-tendered"
                    inputMode="numeric"
                    autoFocus
                    value={rawTendered}
                    onChange={(e) => setRawTendered(e.target.value.replace(/\D/g, ""))}
                    placeholder="0"
                    className="w-full min-h-[48px] rounded-xl border border-border bg-card px-4 font-mono text-2xl font-bold text-foreground tabular-nums text-right outline-none focus:border-primary focus-visible:ring-2 focus-visible:ring-ring"
                  />
                </div>

                {/* Change preview */}
                <div className="flex items-baseline justify-between rounded-xl bg-muted/30 px-4 py-3">
                  {shortfall > 0 ? (
                    <>
                      <span className="text-sm font-bold text-destructive">Còn thiếu</span>
                      <span className="font-mono text-xl font-bold text-destructive tabular-nums">
                        {formatVND(shortfall)}
                      </span>
                    </>
                  ) : (
                    <>
                      <span className="text-sm font-bold text-foreground">Tiền thối</span>
                      <span className="font-mono text-xl font-bold text-success tabular-nums">
                        {formatVND(previewChange)}
                      </span>
                    </>
                  )}
                </div>
              </>
            )}

            {isQr && (
              <QrPanel
                qr={qr}
                isCommitted={isCommitted}
                orderLabel={tableLabel ?? (serviceNumber ? `Đơn #${serviceNumber}` : undefined)}
              />
            )}
          </div>
        )}

        {errorMessage && (
          <div
            role="alert"
            className="mx-5 mb-4 flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive-soft text-destructive px-3 py-2.5 text-xs font-semibold"
          >
            <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
            <span>{errorMessage}</span>
          </div>
        )}

        {/* Footer */}
        <div className="border-t border-border bg-muted/20 p-4 flex gap-2">
          {!isPaid && (
            <button
              type="button"
              onClick={handleClose}
              disabled={isSubmitting}
              className="min-h-[48px] flex-1 rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50 select-none active:scale-[0.98] transition"
            >
              Hủy (Esc)
            </button>
          )}
          <button
            type="button"
            onClick={() => handleConfirm()}
            disabled={
              !isPaid &&
              (isZeroBill
                ? isSubmitting
                : isQr
                  ? qr.status === "unconfigured" ||
                    isSubmitting ||
                    (qr.status === "needs-commit" && isCommitted) ||
                    qrGuarded
                  : !canConfirm)
            }
            className="min-h-[48px] flex-1 rounded-xl bg-primary text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
          >
            {isPaid
              ? "Xong (Enter)"
              : isSubmitting
                ? "Đang xử lý..."
                : isZeroBill
                  ? "Chốt & gửi bếp (Enter)"
                  : isQr
                    ? qr.status === "ready"
                      ? "Đã nhận tiền (Enter)"
                      : "Chốt đơn & tạo mã QR"
                    : "Xác nhận (Enter)"}
          </button>
        </div>
    </Modal>
  );
}

function QrPanel({ qr, isCommitted, orderLabel }: { qr: PaymentQr; isCommitted: boolean; orderLabel?: string }) {
  if (qr.status === "unconfigured") {
    return (
      <div className="space-y-2 rounded-xl border border-border bg-muted/30 p-4 text-center text-sm">
        <p className="font-bold text-foreground">Chưa cấu hình VietQR</p>
        {qr.canConfigure && (
          <Link to="/manage/store" className="text-xs font-semibold text-primary underline">
            Mở Thông tin Quán & VietQR
          </Link>
        )}
      </div>
    );
  }
  if (qr.status === "needs-commit" || !isCommitted) {
    return (
      <p className="rounded-xl bg-muted/30 p-4 text-center text-xs text-muted-foreground">
        Chốt đơn để tạo mã QR với đúng số tiền và mã chuyển khoản.
      </p>
    );
  }
  return (
    <div className="space-y-3 text-center">
      <VietQrCode payload={qr.payload} size={208} className="mx-auto" />
      <div className="space-y-0.5 text-xs">
        <p className="font-bold text-foreground">{qr.bankShortName}</p>
        <p className="font-mono text-foreground">{qr.accountNumber}</p>
        <p className="font-semibold text-foreground">{qr.accountName}</p>
      </div>
      <div className="rounded-xl border border-border bg-muted/30 px-3 py-2">
        <p className="text-2xs uppercase tracking-wider text-muted-foreground">Nội dung chuyển khoản</p>
        <p className="font-mono text-2xl font-bold tracking-wider text-foreground">{qr.reference}</p>
        {orderLabel && <p className="mt-0.5 text-xs font-semibold text-muted-foreground">{orderLabel}</p>}
      </div>
    </div>
  );
}

function SubmitOutcome({
  status,
  error,
  collected,
}: {
  status: SubmitStatus;
  error: string | null;
  /** False for a 0 ₫ bill: the copy must not claim money was taken. */
  collected: boolean;
}) {
  if (status === "submitting") {
    return (
      <p className="flex items-center justify-center gap-2 text-xs font-semibold text-muted-foreground">
        <Loader2 className="h-4 w-4 animate-spin" />
        Đang gửi bếp...
      </p>
    );
  }
  if (status === "submitted") {
    return (
      <p className="flex items-center justify-center gap-2 text-xs font-semibold text-success">
        <ChefHat className="h-4 w-4" />
        Đã gửi bếp
      </p>
    );
  }
  if (status === "failed") {
    return (
      <div
        role="alert"
        className="flex items-start gap-2 rounded-xl bg-warning-soft text-warning px-3 py-2.5 text-left text-xs font-semibold"
      >
        <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
        <span>
          {collected ? "Đã thu tiền nhưng chưa gửi được bếp." : "Đơn 0 ₫ đã chốt nhưng chưa gửi được bếp."} {error} Bấm "Gửi bếp" ở hóa đơn để thử lại.
        </span>
      </div>
    );
  }
  return null;
}
