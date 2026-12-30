import { Printer } from "lucide-react";
import { useCallback, type ReactElement, type ReactNode } from "react";
import { toast } from "sonner";
import { useGetSalesCompletedSalesId } from "@/api/generated/endpoints/sales/sales";
import type {
  SalesCompletedSaleCheckResponse,
  SalesCompletedSaleResponse,
  SalesPaymentResponse,
  SalesRefundResponse,
} from "@/api/generated/models";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { DiscountLines } from "@/features/pos/components/discount-lines";
import { LinePrice } from "@/features/pos/components/line-price";
import { checkHasDiscounts, itemDiscounts, itemDiscountVnd, summaryDeductions } from "@/lib/discounts";
import { usePosPrint } from "@/features/printing/use-pos-print";
import { messageForError } from "@/lib/error-messages";
import { unwrap } from "@/lib/unwrap";
import { cn, formatVND } from "@/lib/utils";
import { compReasonLabel, refundReasonLabel, voidReasonLabel } from "../lib/correction-reasons";
import { formatSaleTime } from "../lib/period";
import { methodLabel } from "../lib/sales-filters";

const SECTION_LABEL = "text-2xs font-bold tracking-wide text-muted-foreground uppercase";

const PREPARATION_STATE_LABELS: Record<string, string> = {
  QUEUED: "Chờ pha",
  IN_PREPARATION: "Đang pha",
  READY: "Sẵn sàng",
  FULFILLED: "Đã giao",
  CANCELLED: "Đã huỷ",
  WASTED: "Hỏng",
};

function preparationStateLabel(state: string | undefined): string {
  if (!state) return "";
  return PREPARATION_STATE_LABELS[state] ?? state;
}

function placeLabel(sale: SalesCompletedSaleResponse): string {
  if (sale.service_mode === "TAKEAWAY") return "Mang về";
  const names = (sale.table_names ?? []).filter(Boolean);
  return names.length > 0 ? names.join(", ") : "Tại chỗ";
}

function SaleSection({ title, children }: { title: string; children: ReactNode }): ReactElement {
  return (
    <section className="space-y-2 border-t border-border pt-4 first:border-t-0 first:pt-0">
      <h3 className={SECTION_LABEL}>{title}</h3>
      {children}
    </section>
  );
}

function PaymentLine({ payment }: { payment: SalesPaymentResponse }): ReactElement {
  const voided = Boolean(payment.void);
  return (
    <li className="rounded-xl border border-border bg-card px-3 py-2">
      <div className={cn("flex items-baseline justify-between gap-2 text-sm", voided && "line-through opacity-60")}>
        <span className="text-foreground">{methodLabel(payment.method ?? "")}</span>
        <span className="font-mono tabular-nums font-semibold text-foreground">
          {formatVND(payment.applied_amount_vnd ?? 0)}
        </span>
      </div>
      {payment.transaction_reference && (
        <p className="mt-0.5 font-mono text-2xs text-muted-foreground">{`Mã GD ${payment.transaction_reference}`}</p>
      )}
      {payment.void && (
        <p className="mt-0.5 text-2xs font-semibold text-destructive">
          {["Đã huỷ", voidReasonLabel(payment.void.reason), payment.void.note].filter(Boolean).join(" · ")}
        </p>
      )}
    </li>
  );
}

function RefundLine({ refund }: { refund: SalesRefundResponse }): ReactElement {
  const completed = Boolean(refund.completion) || refund.state === "COMPLETED";
  return (
    <li className="rounded-xl border border-border bg-card px-3 py-2">
      <div className="flex items-baseline justify-between gap-2 text-sm">
        <span className="text-foreground">{`Hoàn tiền · ${methodLabel(refund.method ?? "")}`}</span>
        <span className="font-mono tabular-nums font-semibold text-foreground">
          {formatVND(refund.amount_vnd ?? 0)}
        </span>
      </div>
      <p className="mt-0.5 text-2xs text-muted-foreground">
        {[completed ? "Đã hoàn" : "Chưa hoàn", refundReasonLabel(refund.reason)].filter(Boolean).join(" · ")}
      </p>
      {refund.completion?.transaction_reference && (
        <p className="mt-0.5 font-mono text-2xs text-muted-foreground">
          {`Mã hoàn ${refund.completion.transaction_reference}`}
        </p>
      )}
    </li>
  );
}

function CompLine({
  amountVnd,
  reason,
  note,
  label = "Miễn phí",
}: {
  amountVnd: number | undefined;
  reason?: string;
  note?: string;
  label?: string;
}): ReactElement {
  return (
    <li className="flex items-baseline justify-between gap-2 rounded-xl border border-border bg-card px-3 py-2 text-sm">
      <span className="min-w-0 text-foreground">
        <span className="font-semibold">{label}</span>
        {(reason || note) && (
          <span className="block text-2xs text-muted-foreground">{[compReasonLabel(reason), note].filter(Boolean).join(" · ")}</span>
        )}
      </span>
      <span className="shrink-0 font-mono tabular-nums font-semibold text-foreground">
        {formatVND(amountVnd ?? 0)}
      </span>
    </li>
  );
}


function CheckBlock({
  check,
  index,
}: {
  check: SalesCompletedSaleCheckResponse;
  index: number;
}): ReactElement {
  const payments = check.payments ?? [];
  const refunds = check.refunds ?? [];
  const showDiscounts = checkHasDiscounts(check);
  // A discounted Check's summary already lists its comps; a 0 ₫ comp has no
  // summary row, so it keeps its card.
  const comps = (check.charge_adjustments ?? []).filter(
    (adjustment) => adjustment.kind === "COMP" && !(showDiscounts && (adjustment.amount_vnd ?? 0) > 0),
  );
  const deductions = summaryDeductions([check]);
  return (
    <div className="space-y-2 rounded-2xl border border-border bg-muted/20 p-3">
      <div className="flex items-baseline justify-between gap-2">
        <h3 className="text-sm font-bold text-foreground">{`Check ${index + 1}`}</h3>
        <span className="font-mono text-sm font-bold tabular-nums text-foreground">
          {`Thu ${formatVND(check.charge_vnd ?? 0)}`}
        </span>
      </div>

      {showDiscounts && (
        <div className="space-y-1 border-t border-border/60 pt-2">
          <div className="flex items-baseline justify-between text-xs text-muted-foreground">
            <span>Tạm tính</span>
            <span className="font-mono font-semibold tabular-nums text-foreground">
              {formatVND(check.base_charge_vnd ?? check.charge_vnd ?? 0)}
            </span>
          </div>
          <DiscountLines lines={deductions} />
          <div className="flex items-baseline justify-between pt-1 border-t border-border/50 text-xs font-bold text-foreground">
            <span>Phải trả</span>
            <span className="font-mono tabular-nums">{formatVND(check.charge_vnd ?? 0)}</span>
          </div>
        </div>
      )}

      {payments.length > 0 && (
        <ul className="space-y-1.5">
          {payments.map((payment, paymentIndex) => (
            <PaymentLine key={payment.id ?? `${check.id ?? index}-payment-${paymentIndex}`} payment={payment} />
          ))}
        </ul>
      )}

      {refunds.length > 0 && (
        <ul className="space-y-1.5">
          {refunds.map((refund, refundIndex) => (
            <RefundLine key={refund.id ?? `${check.id ?? index}-refund-${refundIndex}`} refund={refund} />
          ))}
        </ul>
      )}

      {comps.length > 0 && (
        <ul className="space-y-1.5">
          {comps.map((adjustment, adjustmentIndex) => (
            <CompLine
              key={adjustment.id ?? `${check.id ?? index}-comp-${adjustmentIndex}`}
              amountVnd={adjustment.amount_vnd}
            />
          ))}
        </ul>
      )}
    </div>
  );
}

export interface SaleDetailContentProps {
  sale: SalesCompletedSaleResponse;
  canInspectAudit: boolean;
  /** Opens the sale's Nhật ký in-app; without it the link still carries the real URL. */
  onOpenAudit?: (serviceSessionId: string, serviceNumber: string) => void;
  /** Reprints the customer payment receipt marked `[IN LẠI]`. */
  onPrintReceipt?: (sale: SalesCompletedSaleResponse) => void;
}

/**
 * The whole sale detail as props, free of hooks so the SSR tests can render it
 * directly. Every figure is the server's frozen record.
 */
export function SaleDetailContent({
  sale,
  canInspectAudit,
  onOpenAudit,
  onPrintReceipt,
}: SaleDetailContentProps): ReactElement {
  // A withdrawn round keeps its allocations as history; they were never sold.
  const items = (sale.checks ?? []).flatMap((check) =>
    (check.allocations ?? [])
      .filter((item) => !item.withdrawn)
      .map((item) => ({ check, item })),
  );
  const unitsById = new Map((sale.preparation_units ?? []).map((unit) => [unit.id, unit]));
  const transitions = sale.preparation_history ?? [];
  const corrections = sale.post_sale_corrections ?? [];
  // A post-sale Refund can allocate against more than one Comp, so it is
  // indexed once here instead of repeating under every correction.
  const postSaleRefunds = new Map<string, SalesRefundResponse>();
  corrections.forEach((correction, correctionIndex) => {
    (correction.refunds ?? []).forEach((refund, refundIndex) => {
      postSaleRefunds.set(refund.id ?? `post-sale-refund-${correctionIndex}-${refundIndex}`, refund);
    });
  });
  const auditHref = `/history/audit?session=${encodeURIComponent(sale.service_session_id ?? "")}&number=${encodeURIComponent(
    sale.service_number ?? "",
  )}`;

  return (
    <div className="space-y-5">
      <header className="space-y-1">
        <p className={SECTION_LABEL}>Đơn đã bán</p>
        <h2 className="text-lg font-bold text-foreground">{`Đơn ${sale.service_number ?? ""}`}</h2>
        <p className="text-sm font-semibold text-foreground">{placeLabel(sale)}</p>
        <p className="text-xs text-muted-foreground">
          {[formatSaleTime(sale.completed_at), sale.completed_by_display_name].filter(Boolean).join(" · ")}
        </p>
      </header>

      {sale.order_note?.trim() && (
        <SaleSection title="Ghi chú đơn">
          <p className="rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-sm text-foreground break-words">
            {sale.order_note.trim()}
          </p>
        </SaleSection>
      )}

      <SaleSection title="Món">
        <ul className="space-y-2">
          {items.map(({ check, item }, index) => (
            <li key={item.id ?? `item-${index}`} className="space-y-0.5 text-sm">
              <div className="flex items-baseline justify-between gap-3">
                <div className="min-w-0">
                  <p className="text-foreground">
                    <span className="mr-2 font-mono tabular-nums text-muted-foreground">{`${item.allocated_quantity ?? 0}×`}</span>
                    <span className="font-semibold">{item.name ?? ""}</span>
                    {item.size_name && <span className="ml-1.5 text-xs text-muted-foreground">{item.size_name}</span>}
                  </p>
                  {(item.modifiers ?? []).length > 0 && (
                    <p className="text-2xs text-muted-foreground">
                      {(item.modifiers ?? [])
                        .map((modifier) => [modifier.group_name, modifier.option_name].filter(Boolean).join(": "))
                        .filter(Boolean)
                        .join(" · ")}
                    </p>
                  )}
                  {item.preparation_note && (
                    <p className="text-2xs text-warning">{item.preparation_note}</p>
                  )}
                </div>
                <LinePrice
                  menuVnd={item.amount_vnd ?? 0}
                  discountVnd={itemDiscountVnd(check, item.id ?? "")}
                  className="text-sm font-semibold text-foreground"
                />
              </div>
              <DiscountLines lines={itemDiscounts(check, item.id ?? "")} className="pl-6 space-y-0.5" />
            </li>
          ))}
        </ul>
      </SaleSection>

      <SaleSection title="Thanh toán">
        <div className="space-y-2">
          {(sale.checks ?? []).map((check, index) => (
            <CheckBlock key={check.id ?? `check-${index}`} check={check} index={index} />
          ))}
        </div>
      </SaleSection>

      {corrections.length > 0 && (
        <SaleSection title="Điều chỉnh sau bán">
          <ul className="space-y-1.5">
            {corrections.map((correction, index) => (
              <CompLine
                key={correction.comp?.id ?? correction.adjustment?.id ?? `correction-${index}`}
                amountVnd={correction.comp?.amount_vnd ?? correction.adjustment?.amount_vnd}
                reason={correction.comp?.reason}
                note={correction.comp?.note}
                label="Miễn phí sau bán"
              />
            ))}
          </ul>
          {postSaleRefunds.size > 0 && (
            <ul className="space-y-1.5">
              {[...postSaleRefunds].map(([key, refund]) => (
                <RefundLine key={key} refund={refund} />
              ))}
            </ul>
          )}
          {corrections.map((correction, index) =>
            (correction.outstanding_refund_vnd ?? 0) > 0 ? (
              <p
                key={`outstanding-${index}`}
                className="flex items-baseline justify-between gap-2 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs font-semibold text-warning"
              >
                <span>Còn phải hoàn</span>
                <span className="font-mono tabular-nums">{formatVND(correction.outstanding_refund_vnd ?? 0)}</span>
              </p>
            ) : null,
          )}
        </SaleSection>
      )}

      <SaleSection title="Chuẩn bị">
        {transitions.length > 0 ? (
          <ol className="space-y-1.5">
            {transitions.map((transition, index) => {
              const unit = unitsById.get(transition.preparation_unit_id ?? "");
              return (
                <li
                  key={transition.id ?? `transition-${index}`}
                  className="flex items-baseline gap-3 rounded-xl border border-border bg-card px-3 py-2 text-xs"
                >
                  <span className="w-10 shrink-0 font-mono tabular-nums text-muted-foreground">
                    {formatSaleTime(transition.occurred_at)}
                  </span>
                  <span className="min-w-0 flex-1 truncate font-semibold text-foreground">
                    {unit?.item_name ?? ""}
                  </span>
                  <span className="shrink-0 text-muted-foreground">
                    {[preparationStateLabel(transition.prior_state), preparationStateLabel(transition.resulting_state)]
                      .filter(Boolean)
                      .join(" → ")}
                  </span>
                </li>
              );
            })}
          </ol>
        ) : (
          <ul className="space-y-1.5">
            {(sale.preparation_units ?? []).map((unit, index) => (
              <li
                key={unit.id ?? `unit-${index}`}
                className="flex items-baseline justify-between gap-3 rounded-xl border border-border bg-card px-3 py-2 text-xs"
              >
                <span className="min-w-0 truncate font-semibold text-foreground">{unit.item_name ?? ""}</span>
                <span className="shrink-0 text-muted-foreground">{preparationStateLabel(unit.state)}</span>
              </li>
            ))}
          </ul>
        )}
      </SaleSection>

      {(onPrintReceipt || (canInspectAudit && sale.service_session_id)) && (
        <div className="space-y-2 border-t border-border pt-4">
          {onPrintReceipt && (
            <button
              type="button"
              onClick={() => onPrintReceipt(sale)}
              className="inline-flex min-h-[48px] w-full cursor-pointer items-center justify-center gap-2 rounded-xl border border-border bg-card px-4 text-sm font-bold text-foreground transition hover:bg-muted active:scale-[0.98]"
            >
              <Printer aria-hidden className="h-4 w-4" />
              In lại phiếu thanh toán
            </button>
          )}
          {canInspectAudit && sale.service_session_id && (
            <a
              href={auditHref}
              onClick={(event) => {
                if (!onOpenAudit) return;
                event.preventDefault();
                onOpenAudit(sale.service_session_id ?? "", sale.service_number ?? "");
              }}
              className="inline-flex min-h-[48px] w-full items-center justify-center rounded-xl border border-border bg-card px-4 text-sm font-bold text-foreground transition hover:bg-muted"
            >
              Xem nhật ký của đơn này
            </a>
          )}
        </div>
      )}
    </div>
  );
}

export interface SaleDetailSheetProps {
  saleId: string | undefined;
  onClose: () => void;
  canInspectAudit: boolean;
  onOpenAudit?: SaleDetailContentProps["onOpenAudit"];
}

/**
 * A row's Completed Sale in a side sheet. The sheet only exists while a sale is
 * selected, so the hook wiring never runs without an id.
 */
export function SaleDetailSheet({ saleId, ...rest }: SaleDetailSheetProps): ReactElement | null {
  if (!saleId) return null;
  return <SaleDetailSheetBody saleId={saleId} {...rest} />;
}

function SaleDetailSheetBody({
  saleId,
  onClose,
  canInspectAudit,
  onOpenAudit,
}: SaleDetailSheetProps & { saleId: string }): ReactElement {
  const saleQuery = useGetSalesCompletedSalesId(saleId, { query: { select: unwrap } });
  const sale = saleQuery.data;
  const notifyPrint = useCallback((notice: { tone: "info" | "error"; message: string }) => {
    if (notice.tone === "error") toast.error(notice.message);
    else toast.info(notice.message);
  }, []);
  const customerBillPrint = usePosPrint({ onNotify: notifyPrint });

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetContent side="right" className="w-full overflow-y-auto data-[side=right]:sm:max-w-xl">
        <SheetHeader>
          <SheetTitle className="text-lg font-bold">Chi tiết đơn</SheetTitle>
          <SheetDescription>Thông tin đơn đã bán</SheetDescription>
        </SheetHeader>
        <div className="px-6 pb-6">
          {saleQuery.isPending ? (
            <p className="py-8 text-center text-sm text-muted-foreground">Đang tải đơn…</p>
          ) : saleQuery.isError ? (
            <div
              role="alert"
              className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
            >
              {messageForError(saleQuery.error)}
            </div>
          ) : sale ? (
            <SaleDetailContent
              sale={sale}
              canInspectAudit={canInspectAudit}
              onOpenAudit={onOpenAudit}
              onPrintReceipt={(target) => void customerBillPrint.printCompletedSaleReceipt(target)}
            />
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  );
}
