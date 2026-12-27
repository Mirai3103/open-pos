import { Button } from "@base-ui/react/button";
import {
  AlertCircle,
  ArrowLeft,
  Clock,
  ConciergeBell,
  Loader2,
  Minus,
  Plus,
} from "lucide-react";
import type { CartItem } from "../lib/cart-store";
import { calculateCartTotals } from "../lib/cart-store";
import { formatVND } from "../lib/format";
import { formatOrderItemDetails } from "../lib/guest-helpers";
import { MAX_ITEM_QUANTITY, MAX_UNITS_PER_ROUND } from "../lib/pricing";

export interface CartViewProps {
  tableName: string;
  items: readonly CartItem[];
  acceptingOrders: boolean;
  submitting: boolean;
  submitError: string | null;
  canEditItem: (menuItemId: string) => boolean;
  onBack: () => void;
  onEditItem: (item: CartItem) => void;
  onUpdateQuantity: (key: string, quantity: number) => void;
  onSubmit: () => void;
}

/**
 * Zen Specialty Cart screen matching `.stitch/designs/zen-specialty/gio-hang.html`:
 * airy header, hairline-framed server confirmation notice, flat hairline-divided
 * cart rows with edit + inline stepper, inline error preservation, and sticky submit footer.
 */
export function CartView({
  tableName,
  items,
  acceptingOrders,
  submitting,
  submitError,
  canEditItem,
  onBack,
  onEditItem,
  onUpdateQuantity,
  onSubmit,
}: CartViewProps) {
  const { totalItems, totalVnd } = calculateCartTotals(items);
  const exceedsUnitLimit = totalItems > MAX_UNITS_PER_ROUND;
  const canSubmit = items.length > 0 && acceptingOrders && !exceedsUnitLimit && !submitting;

  return (
    <div className="min-h-dvh w-full max-w-md mx-auto bg-surface text-on-surface flex flex-col">
      {/* Airy Header */}
      <header className="sticky top-0 z-20 bg-surface px-page-margin pt-4 pb-4 flex items-center justify-between gap-3">
        <div className="flex items-center gap-2 min-w-0">
          <Button
            type="button"
            onClick={onBack}
            disabled={submitting}
            aria-label="Quay lại thực đơn"
            className="w-11 h-11 -ml-2.5 rounded-sm text-on-surface hover:bg-surface-container disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center shrink-0"
          >
            <ArrowLeft className="w-5 h-5" strokeWidth={1.5} aria-hidden="true" />
          </Button>
          <h1 className="font-headline text-headline-md text-on-surface truncate">
            Giỏ hàng · {tableName}
          </h1>
        </div>
        <span className="font-label text-label-md text-on-surface-variant tabular-nums shrink-0">
          {totalItems} món
        </span>
      </header>

      <main className="flex-1 flex flex-col px-page-margin pb-6">
        {/* Calm Inline Notice Separated by Hairlines */}
        <div className="py-3.5 border-y border-outline-variant flex items-start gap-3">
          <ConciergeBell
            className="w-[18px] h-[18px] text-primary mt-0.5 shrink-0"
            strokeWidth={1.5}
            aria-hidden="true"
          />
          <p className="font-body text-body-sm text-on-surface-variant text-pretty">
            Phục vụ sẽ lại {tableName} xác nhận cùng bạn trước khi gửi pha chế.
          </p>
        </div>

        {/* Paused ordering notice */}
        {!acceptingOrders && (
          <div
            role="status"
            className="mt-4 px-3.5 py-3 rounded-card bg-warning-container border border-warning/25 text-on-warning-container flex items-start gap-2.5"
          >
            <Clock
              className="w-4 h-4 text-warning mt-0.5 shrink-0"
              strokeWidth={1.5}
              aria-hidden="true"
            />
            <p className="font-body text-body-sm text-pretty">
              Quán hiện tạm ngưng nhận đơn qua QR. Bạn có thể giữ giỏ hàng hoặc gọi trực tiếp nhân viên phục vụ.
            </p>
          </div>
        )}

        {/* Unit limit inline hint */}
        {exceedsUnitLimit && (
          <div
            role="alert"
            className="mt-4 px-3.5 py-3 rounded-card bg-error-container border border-error/25 text-on-error-container flex items-start gap-2.5"
          >
            <AlertCircle
              className="w-4 h-4 text-error mt-0.5 shrink-0"
              strokeWidth={1.5}
              aria-hidden="true"
            />
            <p className="font-body text-body-sm text-pretty tabular-nums">
              Mỗi lượt gọi tối đa {MAX_UNITS_PER_ROUND} món (hiện có {totalItems} món). Vui lòng giảm bớt số lượng trước khi gửi.
            </p>
          </div>
        )}

        {/* Submit Error Banner (preserves cart intact) */}
        {submitError && (
          <div
            role="alert"
            className="mt-4 px-3.5 py-3 rounded-card bg-error-container border border-error/25 text-on-error-container flex items-start gap-2.5"
          >
            <AlertCircle
              className="w-4 h-4 text-error mt-0.5 shrink-0"
              strokeWidth={1.5}
              aria-hidden="true"
            />
            <p className="font-body text-body-sm text-pretty">{submitError}</p>
          </div>
        )}

        {items.length === 0 ? (
          <div className="flex-1 flex flex-col items-start justify-center py-section-lg">
            <h2 className="font-headline text-headline-md text-on-surface mb-2">
              Giỏ hàng đang trống
            </h2>
            <p className="font-body text-body-md text-on-surface-variant text-pretty mb-6 max-w-[32ch]">
              Chọn những món bạn thích từ thực đơn để gửi cho phục vụ tại {tableName}.
            </p>
            <Button
              type="button"
              onClick={onBack}
              className="min-h-12 px-6 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change ease-state-change inline-flex items-center justify-center"
            >
              <span className="font-label text-label-lg">Quay lại thực đơn</span>
            </Button>
          </div>
        ) : (
          <>
            {/* Flat Hairline-Divided Cart Rows */}
            <ul className="divide-y divide-outline-variant">
              {items.map((item) => {
                const detailSummary = formatOrderItemDetails(
                  item.sizeName,
                  item.modifiers,
                  item.preparationNote,
                );
                const lineTotalVnd = item.unitPriceVnd * item.quantity;
                const editable = canEditItem(item.menuItemId);

                return (
                  <li key={item.key} className="py-5 flex flex-col gap-3">
                    <div className="flex items-start justify-between gap-4">
                      <div className="flex flex-col gap-1 min-w-0">
                        <h2 className="font-title text-title-md text-on-surface">
                          {item.itemName}
                        </h2>
                        {detailSummary && (
                          <p className="font-body text-body-sm text-on-surface-variant text-pretty">
                            {detailSummary}
                          </p>
                        )}
                      </div>
                      <span className="font-title text-title-sm text-on-surface tabular-nums shrink-0">
                        {formatVND(lineTotalVnd)}
                      </span>
                    </div>

                    <div className="flex items-center justify-between gap-3">
                      {editable ? (
                        <Button
                          type="button"
                          disabled={submitting}
                          onClick={() => onEditItem(item)}
                          className="min-h-11 px-2 -ml-2 py-2 text-on-surface-variant hover:text-primary disabled:opacity-50 underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary rounded-xs transition-colors duration-state-change"
                        >
                          <span className="font-label text-label-md">Chỉnh sửa</span>
                        </Button>
                      ) : (
                        <span className="font-body text-body-sm text-on-surface-variant">
                          Món đã thay đổi
                        </span>
                      )}

                      <div className="flex items-center gap-3">
                        {item.quantity > 1 && (
                          <span className="font-body text-body-sm text-on-surface-variant tabular-nums">
                            {formatVND(item.unitPriceVnd)}/món
                          </span>
                        )}
                        <div className="min-h-11 rounded-sm border border-outline-variant flex items-center bg-surface-container-lowest">
                          <Button
                            type="button"
                            disabled={submitting}
                            onClick={() => onUpdateQuantity(item.key, item.quantity - 1)}
                            aria-label={
                              item.quantity <= 1
                                ? `Xóa ${item.itemName}`
                                : `Giảm ${item.itemName}`
                            }
                            className="w-11 h-11 rounded-xs inline-flex items-center justify-center text-on-surface-variant hover:text-on-surface active:bg-surface-container disabled:opacity-40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change"
                          >
                            <Minus className="w-4 h-4" strokeWidth={1.5} aria-hidden="true" />
                          </Button>
                          <span
                            aria-live="polite"
                            aria-atomic="true"
                            className="w-7 text-center font-label text-label-md text-on-surface tabular-nums"
                          >
                            <span className="sr-only">Số lượng {item.itemName}: </span>
                            {item.quantity}
                          </span>
                          <Button
                            type="button"
                            disabled={submitting || item.quantity >= MAX_ITEM_QUANTITY}
                            onClick={() => onUpdateQuantity(item.key, item.quantity + 1)}
                            aria-label={`Tăng ${item.itemName}`}
                            className="w-11 h-11 rounded-xs inline-flex items-center justify-center text-on-surface hover:text-primary active:bg-surface-container disabled:opacity-40 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-colors duration-state-change"
                          >
                            <Plus className="w-4 h-4" strokeWidth={1.5} aria-hidden="true" />
                          </Button>
                        </div>
                      </div>
                    </div>
                  </li>
                );
              })}
            </ul>

            {/* Add More Link */}
            <div className="py-4 border-t border-outline-variant">
              <Button
                type="button"
                disabled={submitting}
                onClick={onBack}
                className="min-h-11 inline-flex items-center gap-2 text-primary hover:text-primary-pressed disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary rounded-xs transition-colors duration-state-change"
              >
                <Plus className="w-[18px] h-[18px]" strokeWidth={1.5} aria-hidden="true" />
                <span className="font-label text-label-md">Chọn thêm món khác</span>
              </Button>
            </div>
          </>
        )}
      </main>

      {/* Clean Sticky Bottom Summary & Primary CTA */}
      {items.length > 0 && (
        <footer className="sticky bottom-0 z-20 px-page-margin py-5 pb-[max(20px,env(safe-area-inset-bottom))] border-t border-outline-variant bg-surface-container-lowest flex flex-col gap-4">
          <div className="flex flex-col gap-0.5">
            <div className="flex items-baseline justify-between gap-4">
              <span className="font-body text-body-md text-on-surface-variant">
                Tạm tính lượt này
              </span>
              <span className="font-headline text-headline-sm text-on-surface tabular-nums">
                {formatVND(totalVnd)}
              </span>
            </div>
            <p className="font-body text-body-sm text-on-surface-variant">
              Giá trước khuyến mãi
            </p>
          </div>

          <Button
            type="button"
            disabled={!canSubmit}
            onClick={onSubmit}
            className="w-full min-h-12 px-6 rounded-card bg-primary text-on-primary hover:bg-primary-pressed active:bg-primary-pressed active:scale-[0.98] disabled:opacity-50 disabled:cursor-not-allowed focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary transition-[color,background-color,border-color,transform] duration-state-change ease-state-change inline-flex items-center justify-center gap-2"
          >
            {submitting && (
              <Loader2 className="w-4 h-4 animate-spin" strokeWidth={1.5} aria-hidden="true" />
            )}
            <span className="font-label text-label-lg">
              {submitting ? "Đang gửi yêu cầu…" : "Gửi yêu cầu gọi món"}
            </span>
          </Button>
        </footer>
      )}
    </div>
  );
}
