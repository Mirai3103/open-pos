import { CheckCircle2, ChefHat, Printer } from "lucide-react";
import { useHotkeys } from "react-hotkeys-hook";
import { Modal } from "@/components/ui/modal";
import type { SalesCompletedSaleResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { playSuccessChirp, playTapChirp } from "@/lib/sound";
import {
  completedSaleTotals,
  completedSalePayments,
  summarizePreparation,
  formatCompletedAt,
} from "../lib/completed-sale";
import { checkHasDiscounts, itemDiscounts, itemDiscountVnd, summaryDeductions } from "@/lib/discounts";
import { DiscountLines } from "./discount-lines";
import { LinePrice } from "./line-price";

export interface CompletedSaleDialogProps {
  sale: SalesCompletedSaleResponse | null;
  onDone: () => void;
  onPrintReceipt?: () => void;
}

/** The immutable record of a closed sale, shown once before the next customer. */
export function CompletedSaleDialog({ sale, onDone, onPrintReceipt }: CompletedSaleDialogProps) {
  const handleDone = () => {
    playSuccessChirp();
    onDone();
  };

  useHotkeys(
    "enter, f9",
    (event) => {
      event.preventDefault();
      handleDone();
    },
    { enabled: sale !== null, enableOnFormTags: true },
  );

  if (!sale) return null;

  const checks = sale.checks ?? [];
  const items = checks.flatMap((check) =>
    (check.allocations ?? []).map((item) => ({ check, item })),
  );
  const deductions = summaryDeductions(checks);
  const showDiscounts = checks.some((check) => checkHasDiscounts(check));
  const baseChargeVnd = checks.reduce(
    (sum, check) => sum + (check.base_charge_vnd ?? check.charge_vnd ?? 0),
    0,
  );
  const totals = completedSaleTotals(sale);
  const payments = completedSalePayments(sale);
  const byline = [formatCompletedAt(sale.completed_at), sale.completed_by_display_name]
    .filter(Boolean)
    .join(" · ");

  return (
    <Modal
      labelledBy="completed-sale-title"
      onClose={handleDone}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/40 backdrop-blur-xs animate-in fade-in duration-150"
      panelClassName="flex flex-col w-full max-w-md max-h-[90vh] rounded-2xl border border-border bg-card shadow-2xl overflow-hidden animate-in fade-in zoom-in-95 duration-150"
    >
        <div className="flex items-center gap-3 border-b border-border p-4 bg-muted/20 shrink-0">
          <div className="h-10 w-10 rounded-xl bg-success-soft text-success flex items-center justify-center">
            <CheckCircle2 className="h-5 w-5" />
          </div>
          <div>
            <h2 id="completed-sale-title" className="text-base font-bold text-foreground">
              {`Đơn #${sale.service_number ?? ""} đã hoàn tất`}
            </h2>
            {byline && <p className="text-2xs text-muted-foreground">{byline}</p>}
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-4 space-y-2">
          {items.map(({ check, item }) => (
            <div key={item.id} className="space-y-0.5">
              <div className="flex items-baseline justify-between gap-2 text-sm">
                <span className="text-foreground">
                  <span className="font-mono tabular-nums text-muted-foreground mr-2">
                    {item.allocated_quantity ?? 0}x
                  </span>
                  {item.name}
                </span>
                <LinePrice
                  menuVnd={item.amount_vnd ?? 0}
                  discountVnd={itemDiscountVnd(check, item.id ?? "")}
                  className="font-semibold text-foreground"
                />
              </div>
              <DiscountLines lines={itemDiscounts(check, item.id ?? "")} className="pl-6 space-y-0.5" />
            </div>
          ))}
        </div>

        <div className="border-t border-border p-4 space-y-1.5 shrink-0">
          {showDiscounts ? (
            <>
              <div className="flex items-baseline justify-between text-xs text-muted-foreground">
                <span>Tạm tính</span>
                <span className="font-mono tabular-nums font-semibold text-foreground">
                  {formatVND(baseChargeVnd)}
                </span>
              </div>
              <DiscountLines lines={deductions} />
              <div className="flex items-baseline justify-between pt-1 border-t border-border/50">
                <span className="text-sm font-bold text-foreground">Phải trả</span>
                <span className="font-mono text-xl font-bold text-success tabular-nums">
                  {formatVND(totals.chargeVnd)}
                </span>
              </div>
            </>
          ) : (
            <div className="flex items-baseline justify-between">
              <span className="text-sm font-bold text-foreground">Tổng cộng</span>
              <span className="font-mono text-xl font-bold text-success tabular-nums">
                {formatVND(totals.chargeVnd)}
              </span>
            </div>
          )}
          <div className="flex items-baseline justify-between text-xs text-muted-foreground">
            <span>Đã nhận</span>
            <span className="font-mono tabular-nums font-semibold text-foreground">
              {formatVND(totals.receivedVnd)}
            </span>
          </div>
          {payments.map((payment) => (
            <div
              key={payment.id}
              className="flex items-baseline justify-between text-xs text-muted-foreground"
            >
              <span>{payment.method === "CASH" ? "Tiền mặt" : "Chuyển khoản"}</span>
              <span className="font-mono tabular-nums">
                {`Khách đưa ${formatVND(payment.cash_tendered_vnd ?? payment.applied_amount_vnd ?? 0)} · Thối ${formatVND(payment.change_due_vnd ?? 0)}`}
              </span>
            </div>
          ))}
          <p className="flex items-center gap-1.5 pt-1 text-xs text-muted-foreground">
            <ChefHat className="h-3.5 w-3.5" />
            {summarizePreparation(sale.preparation_units)}
          </p>
        </div>

        <div className="border-t border-border bg-muted/20 p-4 space-y-2 shrink-0">
          {onPrintReceipt && (
            <button
              type="button"
              onClick={() => {
                playTapChirp();
                onPrintReceipt();
              }}
              className="min-h-[48px] w-full rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted flex items-center justify-center gap-2 select-none active:scale-[0.98] transition cursor-pointer"
            >
              <Printer aria-hidden className="h-4 w-4" />
              In lại phiếu thanh toán
            </button>
          )}
          <button
            type="button"
            onClick={handleDone}
            className="min-h-[48px] w-full rounded-xl bg-primary text-sm font-bold text-primary-foreground hover:bg-primary-hover select-none active:scale-[0.98] transition"
          >
            Xong (Enter)
          </button>
        </div>
    </Modal>
  );
}
