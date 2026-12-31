import { Button } from "@base-ui/react/button";
import {
  AlertCircle,
  CheckCircle2,
  ConciergeBell,
  Loader2,
  ReceiptText,
} from "lucide-react";
import type {
  GuestConfirmedOrderItem,
  GuestTableStatusResponse,
} from "../lib/api";
import { formatTimeHHMM, formatVND } from "../lib/format";
import {
  type PreparationBadgeTone,
  formatGuestRejectionReason,
  formatOrderItemDetails,
  summarizePreparationUnits,
} from "../lib/guest-helpers";
import { VietQrCard } from "./vietqr-card";

export interface TableOrdersViewProps {
  storeName: string;
  tableName: string;
  status: GuestTableStatusResponse;
  requestingBill: boolean;
  billError: string | null;
  /** The guest asked to pay on this phone; keeps the QR up after staff acknowledge. */
  qrRevealed: boolean;
  onRequestBill: () => void;
  onGoToMenu: () => void;
}

function preparationPillClass(tone: PreparationBadgeTone): string {
  switch (tone) {
    case "success":
      return "bg-success-container text-on-success-container";
    case "info":
      return "bg-primary-container text-primary";
    case "warning":
      return "bg-warning-container text-on-warning-container";
    case "neutral":
    default:
      return "bg-surface-container text-on-surface-variant";
  }
}

/**
 * Zen Specialty Table Orders & Payment tracker matching
 * `.stitch/designs/zen-specialty/don-cua-ban.html`.
 */
export function TableOrdersView({
  storeName,
  tableName,
  status,
  requestingBill,
  billError,
  qrRevealed,
  onRequestBill,
  onGoToMenu,
}: TableOrdersViewProps) {
  const confirmedItems: GuestConfirmedOrderItem[] = [];
  const confirmedDiscounts: { promotion_name: string; amount_vnd: number }[] = [];
  for (const session of status.active_sessions) {
    for (const order of session.orders) {
      for (const item of order.items) {
        confirmedItems.push(item);
      }
    }
    for (const discount of session.discounts ?? []) {
      if (discount.amount_vnd > 0) {
        confirmedDiscounts.push(discount);
      }
    }
  }

  const hasPending = status.pending_requests.length > 0;
  const hasRejected = status.recent_rejected_requests.length > 0;
  const hasConfirmed = confirmedItems.length > 0;
  const hasActiveOrders = hasPending || hasConfirmed;
  const isCompletelyEmpty =
    !hasActiveOrders && !hasRejected && !status.bill_request.open && status.vietqr === null;

  const { confirmed_total_vnd, pending_total_vnd, discount_vnd, paid_vnd, unpaid_balance_vnd } = status.totals;
  const grandEstimatedVnd = confirmed_total_vnd + pending_total_vnd;
  const isFullyPaid = paid_vnd > 0 && unpaid_balance_vnd === 0 && !hasPending;
  const hasQr = status.vietqr !== null;
  const showQr = hasQr && (status.bill_request.open || qrRevealed);
  const billRequestedTime = status.bill_request.created_at
    ? formatTimeHHMM(status.bill_request.created_at)
    : "";

  if (isCompletelyEmpty) {
    return (
      <main className="flex-1 flex flex-col items-start justify-center px-page-margin py-section-lg">
        <div className="w-14 h-14 rounded-card bg-surface-container border border-outline-variant flex items-center justify-center mb-6">
          <ReceiptText className="w-6 h-6 text-primary" strokeWidth={1.5} aria-hidden="true" />
        </div>
        <h1 className="font-headline text-headline-md text-on-surface mb-2">
          Bàn chưa có món nào
        </h1>
        <p className="font-body text-body-md text-on-surface-variant text-pretty max-w-[34ch] mb-7">
          Các món bạn gửi tại {tableName} sẽ hiển thị tại đây cùng trạng thái pha chế và tạm tính.
        </p>
        <Button
          type="button"
          onClick={onGoToMenu}
          className="min-h-12 px-6 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center"
        >
          <span className="font-label text-label-lg">Xem thực đơn</span>
        </Button>
      </main>
    );
  }

  return (
    <main className="flex-1 flex flex-col px-page-margin pb-10">
      <h1 className="sr-only">Đơn của bàn {tableName}</h1>

      {/* Section 1: Chờ phục vụ xác nhận */}
      {hasPending && (
        <section className="pt-section-md pb-6 border-b border-outline-variant">
          <div className="flex items-center justify-between gap-3 mb-4">
            <h2 className="font-headline text-headline-sm text-on-surface">
              Chờ phục vụ xác nhận
            </h2>
            {status.pending_requests.length === 1 && (
              <span className="px-2.5 py-1 rounded-xs bg-warning-container text-on-warning-container font-label text-label-sm tabular-nums shrink-0">
                Lượt {formatTimeHHMM(status.pending_requests[0].created_at) || "mới"}
              </span>
            )}
          </div>

          <div className="flex flex-col gap-5">
            {status.pending_requests.map((round) => {
              const roundTime = formatTimeHHMM(round.created_at);
              return (
                <div key={round.id} className="flex flex-col gap-2.5">
                  {status.pending_requests.length > 1 && (
                    <div className="flex items-center justify-between gap-2">
                      <span className="px-2.5 py-1 rounded-xs bg-warning-container text-on-warning-container font-label text-label-sm tabular-nums">
                        Lượt {roundTime || "mới"}
                      </span>
                    </div>
                  )}

                  {round.items.map((item) => {
                    const details = formatOrderItemDetails(
                      item.size_name,
                      item.modifiers,
                      item.preparation_note,
                    );
                    return (
                      <div key={item.id} className="flex items-baseline justify-between gap-4">
                        <div className="min-w-0 flex-1">
                          <p className="font-body text-body-md text-on-surface">
                            {item.item_name}{" "}
                            <span className="text-on-surface-variant tabular-nums">
                              x{item.quantity}
                            </span>
                          </p>
                          {details && (
                            <p className="font-body text-body-sm text-on-surface-variant mt-0.5 text-pretty">
                              {details}
                            </p>
                          )}
                        </div>
                        <span className="font-body text-body-md text-on-surface tabular-nums shrink-0">
                          {formatVND(item.line_total_vnd)}
                        </span>
                      </div>
                    );
                  })}

                  <div className="pt-2 border-t border-outline-variant flex items-baseline justify-between gap-4">
                    <div className="min-w-0">
                      <span className="font-body text-body-sm text-on-surface-variant">
                        {roundTime ? `Tạm tính lượt ${roundTime}` : "Tạm tính lượt này"}
                      </span>
                      <p className="font-body text-body-sm text-on-surface-variant">
                        Giá trước khuyến mãi
                      </p>
                    </div>
                    <span className="font-title text-title-sm text-on-surface tabular-nums">
                      {formatVND(round.estimated_total_vnd)}
                    </span>
                  </div>
                </div>
              );
            })}
          </div>

          <div className="mt-4 flex items-center gap-2 text-on-surface-variant">
            <ConciergeBell className="w-4 h-4 text-primary shrink-0" strokeWidth={1.5} aria-hidden="true" />
            <p className="font-body text-body-sm">
              Phục vụ đang trên đường tới xác nhận.
            </p>
          </div>
        </section>
      )}

      {/* Recently Rejected Rounds Notice */}
      {hasRejected && (
        <section
          aria-label="Lượt gọi chưa được xác nhận"
          className="py-5 border-b border-outline-variant flex flex-col gap-3"
        >
          {status.recent_rejected_requests.map((req) => {
            const roundTime = formatTimeHHMM(req.created_at);
            const reason = formatGuestRejectionReason(
              req.rejection_reason_code,
              req.rejection_note,
            );
            const itemSummary = req.items
              .map((item) => `${item.item_name} x${item.quantity}`)
              .join(", ");

            return (
              <div
                key={req.id}
                role="status"
                className="rounded-card bg-error-container/75 border border-error/20 px-4 py-3.5 flex flex-col gap-2"
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-2 min-w-0">
                    <AlertCircle
                      className="w-4 h-4 text-error shrink-0"
                      strokeWidth={1.5}
                      aria-hidden="true"
                    />
                    <span className="font-title text-title-sm text-on-error-container truncate">
                      Lượt chưa được xác nhận
                    </span>
                  </div>
                  {roundTime && (
                    <span className="font-label text-label-sm text-on-error-container/80 tabular-nums shrink-0">
                      Lượt {roundTime}
                    </span>
                  )}
                </div>

                {itemSummary && (
                  <p className="font-body text-body-sm text-on-error-container/90 text-pretty">
                    {itemSummary}
                  </p>
                )}

                <p className="font-body text-body-sm text-on-error-container text-pretty">
                  <span className="font-medium">Lý do: {reason.label}</span>
                  {reason.note && <span> — {reason.note}</span>}
                </p>
              </div>
            );
          })}
        </section>
      )}

      {/* Section 2: Đã xác nhận tại Bàn */}
      {hasConfirmed && (
        <section className="py-section-md border-b border-outline-variant">
          <h2 className="font-headline text-headline-sm text-on-surface mb-3">
            Đã xác nhận tại {tableName}
          </h2>

          <ul className="divide-y divide-outline-variant">
            {confirmedItems.map((item) => {
              const details = formatOrderItemDetails(
                item.size_name,
                item.modifiers,
                item.preparation_note,
              );
              const unitBadges = summarizePreparationUnits(item.units);
              const showUnitCounts = unitBadges.length > 1;

              return (
                <li key={item.id} className="py-3.5 flex items-start justify-between gap-4">
                  <div className="flex flex-col gap-1.5 min-w-0 flex-1">
                    <span className="font-title text-title-sm text-on-surface">
                      {item.item_name}
                      {item.quantity > 1 && (
                        <span className="font-body text-body-sm text-on-surface-variant tabular-nums">
                          {" "}
                          x{item.quantity}
                        </span>
                      )}
                    </span>

                    {details && (
                      <p className="font-body text-body-sm text-on-surface-variant text-pretty">
                        {details}
                      </p>
                    )}

                    <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                      {unitBadges.length > 0 ? (
                        unitBadges.map((badge) => (
                          <span
                            key={badge.status}
                            className={`px-2 py-0.5 rounded-xs font-label text-label-sm tabular-nums ${preparationPillClass(badge.tone)}`}
                          >
                            {showUnitCounts ? `${badge.count} ${badge.label}` : badge.label}
                          </span>
                        ))
                      ) : (
                        <span className="px-2 py-0.5 rounded-xs bg-surface-container text-on-surface-variant font-label text-label-sm">
                          Đã xác nhận
                        </span>
                      )}
                    </div>
                  </div>

                  <span className="font-body text-body-md text-on-surface tabular-nums shrink-0 pt-0.5">
                    {formatVND(item.total_vnd)}
                  </span>
                </li>
              );
            })}
          </ul>

          {confirmedDiscounts.length > 0 && (
            <div className="pt-3 border-t border-outline-variant flex flex-col gap-1.5">
              {confirmedDiscounts.map((discount, index) => (
                <div
                  key={`${discount.promotion_name}-${index}`}
                  className="flex items-baseline justify-between gap-4 font-body text-body-sm text-success"
                >
                  <span className="min-w-0 truncate">{discount.promotion_name}</span>
                  <span className="tabular-nums shrink-0">{`-${formatVND(discount.amount_vnd)}`}</span>
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {/* Section 3: Tạm tính & Thanh toán */}
      {(hasActiveOrders || status.bill_request.open || status.vietqr !== null) && (
        <section className="py-section-md border-b border-outline-variant flex flex-col gap-4">
          <div className="flex flex-col gap-2">
            <div className="flex items-baseline justify-between gap-4">
              <span className="font-title text-title-md text-on-surface">
                {paid_vnd > 0
                  ? pending_total_vnd > 0
                    ? "Còn lại (đã xác nhận)"
                    : "Còn lại"
                  : "Tổng tạm tính"}
              </span>
              <span className="font-headline text-headline-md text-on-surface tabular-nums">
                {formatVND(paid_vnd > 0 ? unpaid_balance_vnd : grandEstimatedVnd)}
              </span>
            </div>

            <div className="flex flex-col gap-1 pt-1">
              <div className="flex items-baseline justify-between gap-4 font-body text-body-sm text-on-surface-variant">
                <span>Đã xác nhận</span>
                <span className="tabular-nums">{formatVND(confirmed_total_vnd)}</span>
              </div>

              {discount_vnd > 0 && (
                <div className="flex items-baseline justify-between gap-4 font-body text-body-sm text-success">
                  <span>Đã bao gồm giảm giá</span>
                  <span className="tabular-nums">{formatVND(discount_vnd)}</span>
                </div>
              )}

              {pending_total_vnd > 0 && (
                <div className="flex items-baseline justify-between gap-4 font-body text-body-sm text-on-surface-variant">
                  <span>Chờ xác nhận (giá trước khuyến mãi)</span>
                  <span className="tabular-nums">{formatVND(pending_total_vnd)}</span>
                </div>
              )}

              {paid_vnd > 0 && (
                <>
                  <div className="flex items-baseline justify-between gap-4 font-body text-body-sm text-on-surface-variant">
                    <span>Tổng tạm tính</span>
                    <span className="tabular-nums">{formatVND(grandEstimatedVnd)}</span>
                  </div>
                  <div className="flex items-baseline justify-between gap-4 font-body text-body-sm text-success">
                    <span>Đã thanh toán</span>
                    <span className="tabular-nums">-{formatVND(paid_vnd)}</span>
                  </div>
                </>
              )}
            </div>
          </div>

          {billError && (
            <div
              role="alert"
              className="px-3.5 py-3 rounded-card bg-error-container border border-error/25 text-on-error-container flex items-start gap-2.5"
            >
              <AlertCircle
                className="w-4 h-4 text-error mt-0.5 shrink-0"
                strokeWidth={1.5}
                aria-hidden="true"
              />
              <p className="font-body text-body-sm text-pretty">{billError}</p>
            </div>
          )}

          {isFullyPaid ? (
            <div
              role="status"
              className="px-4 py-3.5 rounded-card bg-success-container border border-success/25 text-on-success-container flex items-center gap-3"
            >
              <CheckCircle2
                className="w-5 h-5 text-success shrink-0"
                strokeWidth={1.5}
                aria-hidden="true"
              />
              <p className="font-label text-label-md text-pretty">Đã thanh toán đủ. Cảm ơn bạn!</p>
            </div>
          ) : status.bill_request.open ? (
            <div
              role="status"
              className="px-4 py-3.5 rounded-card bg-success-container border border-success/25 text-on-success-container flex items-start gap-3"
            >
              <CheckCircle2
                className="w-5 h-5 text-success mt-0.5 shrink-0"
                strokeWidth={1.5}
                aria-hidden="true"
              />
              <div className="min-w-0">
                <p className="font-label text-label-md text-pretty">
                  {hasQr
                    ? "Đã báo nhân viên tới xác nhận — bạn có thể chuyển khoản theo mã bên dưới"
                    : "Đã báo nhân viên thanh toán — vui lòng chờ trong giây lát"}
                </p>
                {billRequestedTime && (
                  <p className="font-body text-body-sm opacity-85 mt-0.5 tabular-nums">
                    Đã gửi lúc {billRequestedTime}
                  </p>
                )}
              </div>
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              <Button
                type="button"
                disabled={requestingBill}
                onClick={onRequestBill}
                className="w-full min-h-12 px-6 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed active:scale-[0.98] disabled:opacity-55 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-[color,background-color,border-color,transform] duration-state-change ease-state-change inline-flex items-center justify-center gap-2"
              >
                {requestingBill && (
                  <Loader2 className="w-4 h-4 animate-spin" strokeWidth={1.5} aria-hidden="true" />
                )}
                <span className="font-label text-label-lg">
                  {requestingBill
                    ? "Đang báo nhân viên…"
                    : showQr
                      ? "Gọi lại nhân viên"
                      : hasQr
                        ? "Thanh toán"
                        : "Gọi nhân viên thanh toán"}
                </span>
              </Button>
              {hasQr && !showQr && (
                <p className="font-body text-body-sm text-on-surface-variant text-center text-pretty">
                  Hiện mã QR và báo nhân viên tới xác nhận
                </p>
              )}
            </div>
          )}
        </section>
      )}

      {/* Section 4: Offline VietQR Card */}
      {showQr && status.vietqr && <VietQrCard vietqr={status.vietqr} storeName={storeName} />}

      {/* Helpful menu link when only rejected rounds were shown */}
      {!hasActiveOrders && hasRejected && (
        <div className="pt-6">
          <Button
            type="button"
            onClick={onGoToMenu}
            className="w-full min-h-12 px-6 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center"
          >
            <span className="font-label text-label-lg">Quay lại thực đơn</span>
          </Button>
        </div>
      )}
    </main>
  );
}
