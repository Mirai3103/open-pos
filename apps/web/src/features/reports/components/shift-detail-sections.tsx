import { Fragment, useState, type ReactElement } from "react";
import { ChevronDown, ChevronRight, ExternalLink } from "lucide-react";
import type {
  ReportsHandoverCashMovement,
  ReportsHandoverSalesSummary,
  ReportsManualDiscountStaffRow,
  ReportsPaymentMethodBreakdown,
  ReportsServiceModeBreakdown,
  ReportsShiftCategoryBreakdown,
  ReportsShiftDetailResponse,
  ReportsShiftDetailSalesSummary,
  ReportsShiftOrderRow,
  ReportsShiftPromotionsSummary,
  ReportsShiftUnpaidSummary,
  ReportsStaffRef,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  formatPaymentMethodLabel,
  formatServiceModeLabel,
} from "@/lib/printing/builders/labels";
import { cn, formatVND } from "@/lib/utils";
import { formatReportTimestamp } from "../lib/format";

const CARD_SURFACE = "rounded-2xl border border-border bg-card p-4 shadow-2xs";
const SECTION_TITLE = "text-sm font-bold text-foreground";
const KPI_LABEL = "text-xs font-semibold text-muted-foreground";

const SHIFT_STATE_LABELS: Record<string, string> = {
  OPEN: "Đang mở",
  CLOSING: "Đang đối soát",
  CLOSED: "Đã đóng",
};

const MOVEMENT_METHOD_LABELS: Record<string, string> = {
  PAY_IN: "Thu thêm",
  PAY_OUT: "Chi ra",
};

const MOVEMENT_REASON_LABELS: Record<string, string> = {
  ADD_CHANGE_FUND: "Bổ sung tiền thối lẻ",
  REMOVE_EXCESS_FLOAT: "Rút bớt tiền mặt dư thừa",
  SAFE_DROP: "Chuyển tiền vào két an toàn",
  OTHER: "Lý do khác",
};

/** Format shift lifecycle state for UI badges. */
// oxlint-disable-next-line react/only-export-components
export function formatShiftStateLabel(state?: string): string {
  if (!state) return "—";
  return SHIFT_STATE_LABELS[state] ?? state;
}

/** Format a staff reference with display name fallback to login code. */
// oxlint-disable-next-line react/only-export-components
export function formatShiftStaff(
  staff?: ReportsStaffRef | { display_name?: string; login_code?: string },
): string {
  return staff?.display_name?.trim() || staff?.login_code?.trim() || "—";
}

/**
 * Format order/session place label obeying the repo ruling:
 * - TAKEAWAY -> "Mang về"
 * - non-empty table_names -> joined with ", "
 * - DINE_IN without table -> "Tại chỗ" (never "—")
 */
// oxlint-disable-next-line react/only-export-components
export function formatShiftPlaceLabel(
  serviceMode?: string,
  tableNames?: readonly string[],
): string {
  if (serviceMode === "TAKEAWAY") return "Mang về";
  const names = (tableNames ?? []).map((n) => n.trim()).filter(Boolean);
  if (names.length > 0) return names.join(", ");
  if (serviceMode === "DINE_IN") return "Tại chỗ";
  return "—";
}

const SUMMARY_LABEL = "text-2xs font-bold tracking-wide text-muted-foreground uppercase";

/** Compact shift revenue breakdown showing discount beside comp, order count, and AOV. */
export function ShiftSalesSummarySection({
  summary,
}: {
  summary: ReportsHandoverSalesSummary | ReportsShiftDetailSalesSummary;
}): ReactElement {
  const aov = summary.average_order_value_vnd;
  const formattedAov = aov != null && Number.isFinite(aov) ? formatVND(aov) : "—";

  return (
    <section className="space-y-2 border-t border-border pt-4">
      <h3 className={SUMMARY_LABEL}>Tổng quan bán hàng trong ca</h3>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 rounded-xl border border-border bg-card p-3 text-xs">
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Doanh thu gộp</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.gross_sales_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Doanh thu thuần</dt>
          <dd className="font-mono font-bold text-foreground">
            {formatVND(summary.net_revenue_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Giảm giá</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.discount_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Miễn tính tiền</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.comp_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Hoàn tiền</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.refunded_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Hủy món</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.cancelled_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Số hóa đơn</dt>
          <dd className="font-mono font-semibold tabular-nums text-foreground">
            {summary.completed_sales_count ?? 0}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Trung bình hóa đơn</dt>
          <dd className="font-mono font-semibold tabular-nums text-foreground">
            {formattedAov}
          </dd>
        </div>
      </dl>
    </section>
  );
}

function formatNullableMoney(amount?: number | null): string {
  if (amount == null || !Number.isFinite(amount)) return "—";
  return formatVND(amount);
}

function formatOrderNumber(serviceNumber?: string): string {
  const trimmed = serviceNumber?.trim();
  if (!trimmed) return "#—";
  return trimmed.startsWith("#") ? trimmed : `#${trimmed}`;
}

function formatMovementReason(reason?: string, note?: string | null): string {
  const base = reason ? (MOVEMENT_REASON_LABELS[reason] ?? reason) : "—";
  const trimmed = note?.trim();
  if (!trimmed) return base;
  return reason === "OTHER" ? trimmed : `${base} (${trimmed})`;
}

interface KpiTileProps {
  label: string;
  value: string;
  hint?: string;
  emphasized?: boolean;
  tone?: "default" | "success" | "destructive";
  onClick?: () => void;
}

function KpiTile({
  label,
  value,
  hint,
  emphasized = false,
  tone = "default",
  onClick,
}: KpiTileProps): ReactElement {
  const valueTone =
    tone === "success"
      ? "text-success"
      : tone === "destructive"
        ? "text-destructive"
        : emphasized
          ? "text-primary"
          : "text-foreground";

  const surfaceClass = cn(
    "flex flex-col justify-between rounded-2xl border p-3.5 text-left shadow-2xs",
    emphasized
      ? "border-primary/40 bg-primary-soft/40"
      : "border-border bg-card",
    onClick &&
      "min-h-[48px] cursor-pointer transition hover:border-primary/40 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.99]",
  );

  const inner = (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className={KPI_LABEL}>{label}</span>
        {onClick && (
          <ChevronRight
            aria-hidden
            className="h-4 w-4 shrink-0 text-muted-foreground"
          />
        )}
      </div>
      <div
        className={cn(
          "mt-1.5 font-mono text-lg font-bold tabular-nums",
          valueTone,
        )}
      >
        {value}
      </div>
      {hint && (
        <div className="mt-0.5 text-2xs text-muted-foreground">{hint}</div>
      )}
    </>
  );

  if (onClick) {
    return (
      <button type="button" onClick={onClick} className={surfaceClass}>
        {inner}
      </button>
    );
  }

  return <div className={surfaceClass}>{inner}</div>;
}

export interface ShiftDetailKpiGridProps {
  detail: ReportsShiftDetailResponse;
  onSelectPayIn?: () => void;
  onSelectPayOut?: () => void;
}

/** Two-row KPI summary (6 revenue/drawer KPIs + 5 activity/cash KPIs). */
export function ShiftDetailKpiGrid({
  detail,
  onSelectPayIn,
  onSelectPayOut,
}: ShiftDetailKpiGridProps): ReactElement {
  const drawer = detail.drawer;
  const sales = detail.sales_summary;
  const isOpen = detail.shift?.state === "OPEN";
  const cancelledVnd = sales?.cancelled_vnd ?? 0;
  const priorShiftCompVnd = sales?.prior_shift_comp_vnd ?? 0;

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6">
        <KpiTile
          label="Số dư đầu"
          value={formatVND(drawer?.opening_float_vnd ?? 0)}
        />
        <KpiTile
          label="Doanh thu gộp (Gross)"
          value={formatVND(sales?.gross_sales_vnd ?? 0)}
        />
        <KpiTile
          label="Giảm giá"
          value={formatVND(sales?.discount_vnd ?? 0)}
        />
        <KpiTile
          label="Miễn tính tiền"
          value={formatVND(sales?.comp_vnd ?? 0)}
          hint={
            priorShiftCompVnd > 0
              ? `Ca trước: ${formatVND(priorShiftCompVnd)}`
              : undefined
          }
        />
        <KpiTile
          label="Hoàn tiền / Hủy"
          value={formatVND(sales?.refunded_vnd ?? 0)}
          hint={cancelledVnd > 0 ? `Hủy: ${formatVND(cancelledVnd)}` : undefined}
        />
        <KpiTile
          label="Doanh thu thuần (NET)"
          value={formatVND(sales?.net_revenue_vnd ?? 0)}
          emphasized
        />
      </div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-5">
        <KpiTile
          label="Số hóa đơn"
          value={String(sales?.completed_sales_count ?? 0)}
        />
        <KpiTile
          label="Trung bình hóa đơn"
          value={formatNullableMoney(sales?.average_order_value_vnd)}
        />
        <KpiTile
          label="Thu"
          value={formatVND(drawer?.pay_in_vnd ?? 0)}
          tone="success"
          onClick={onSelectPayIn}
        />
        <KpiTile
          label="Chi"
          value={formatVND(drawer?.pay_out_vnd ?? 0)}
          tone="destructive"
          onClick={onSelectPayOut}
        />
        <KpiTile
          label="Tiền trong két"
          value={formatVND(drawer?.expected_cash_vnd ?? 0)}
          hint={isOpen ? "Dự kiến" : undefined}
          emphasized
        />
      </div>
    </div>
  );
}

export interface ShiftPaymentMethodsCardProps {
  paymentMethods?: readonly ReportsPaymentMethodBreakdown[];
}

/** Payment method net collection totals with transaction counts and refund sub-notes. */
export function ShiftPaymentMethodsCard({
  paymentMethods = [],
}: ShiftPaymentMethodsCardProps): ReactElement {
  return (
    <section className={cn(CARD_SURFACE, "space-y-3")}>
      <h3 className={SECTION_TITLE}>Phương thức thanh toán</h3>
      {paymentMethods.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border px-3 py-4 text-center text-xs text-muted-foreground">
          Chưa có giao dịch thanh toán.
        </p>
      ) : (
        <ul className="divide-y divide-border rounded-xl border border-border">
          {paymentMethods.map((pm, index) => {
            const label = formatPaymentMethodLabel(pm.method);
            const receivedCount = pm.received_count ?? 0;
            const refundedCount = pm.refunded_count ?? 0;
            return (
              <li
                key={pm.method ?? `pm-${index}`}
                className="flex items-center justify-between gap-3 px-3 py-2.5 text-sm"
              >
                <div className="min-w-0">
                  <div className="font-semibold text-foreground">
                    {`${label} (${receivedCount})`}
                  </div>
                  {refundedCount > 0 && (
                    <div className="text-2xs text-destructive">
                      {`Hoàn ${refundedCount} GD · ${formatVND(pm.refunded_vnd ?? 0)}`}
                    </div>
                  )}
                </div>
                <span className="shrink-0 font-mono font-bold tabular-nums text-foreground">
                  {formatVND(pm.net_collected_vnd ?? 0)}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

export interface ShiftServiceModesCardProps {
  serviceModes?: readonly ReportsServiceModeBreakdown[];
}

/** Order source breakdown (Tại chỗ / Mang về). */
export function ShiftServiceModesCard({
  serviceModes = [],
}: ShiftServiceModesCardProps): ReactElement {
  return (
    <section className={cn(CARD_SURFACE, "space-y-3")}>
      <h3 className={SECTION_TITLE}>Nguồn đơn hàng</h3>
      {serviceModes.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border px-3 py-4 text-center text-xs text-muted-foreground">
          Chưa có đơn hàng.
        </p>
      ) : (
        <ul className="divide-y divide-border rounded-xl border border-border">
          {serviceModes.map((mode, index) => (
            <li
              key={mode.service_mode ?? `mode-${index}`}
              className="flex items-center justify-between gap-3 px-3 py-2.5 text-sm"
            >
              <div className="min-w-0">
                <div className="font-semibold text-foreground">
                  {formatServiceModeLabel(mode.service_mode)}
                </div>
                <div className="text-2xs text-muted-foreground">
                  {`${mode.sales_count ?? 0} đơn · ${mode.units_sold ?? 0} món`}
                </div>
              </div>
              <span className="shrink-0 font-mono font-bold tabular-nums text-foreground">
                {formatVND(mode.net_revenue_vnd ?? 0)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export interface ShiftPromotionsCardProps {
  promotions?: ReportsShiftPromotionsSummary;
}

/** Applied promotions and non-discounted order counts for the shift. */
export function ShiftPromotionsCard({
  promotions,
}: ShiftPromotionsCardProps): ReactElement {
  const rows = promotions?.promotions ?? [];
  const noPromoCount = promotions?.no_promotion_sales_count ?? 0;
  const noPromoRevenue = promotions?.no_promotion_net_revenue_vnd ?? 0;
  const showNoPromo = noPromoCount > 0 || rows.length === 0;

  return (
    <section className={cn(CARD_SURFACE, "space-y-3")}>
      <h3 className={SECTION_TITLE}>Chương trình khuyến mãi</h3>
      <ul className="divide-y divide-border rounded-xl border border-border">
        {rows.map((promo, index) => (
          <li
            key={promo.promotion_id ?? `promo-${index}`}
            className="flex items-center justify-between gap-3 px-3 py-2.5 text-sm"
          >
            <div className="min-w-0">
              <div className="truncate font-semibold text-foreground">
                {promo.promotion_name || "Khuyến mãi"}
              </div>
              <div className="text-2xs text-muted-foreground">
                {`${promo.bill_count ?? 0} HĐ`}
              </div>
            </div>
            <span className="shrink-0 font-mono font-bold tabular-nums text-destructive">
              {`-${formatVND(promo.discount_vnd ?? 0)}`}
            </span>
          </li>
        ))}
        {showNoPromo && (
          <li className="flex items-center justify-between gap-3 px-3 py-2.5 text-sm">
            <div className="min-w-0">
              <div className="font-semibold text-muted-foreground">
                Không có CTKM
              </div>
              <div className="text-2xs text-muted-foreground">
                {`${noPromoCount} HĐ`}
              </div>
            </div>
            <span className="shrink-0 font-mono font-semibold tabular-nums text-muted-foreground">
              {noPromoCount > 0 ? formatVND(noPromoRevenue) : "—"}
            </span>
          </li>
        )}
      </ul>
    </section>
  );
}

export interface ShiftManualDiscountsCardProps {
  manualDiscounts?: readonly ReportsManualDiscountStaffRow[];
}

/** Manual discounts grouped by staff identity for the shift; hidden when empty. */
export function ShiftManualDiscountsCard({
  manualDiscounts = [],
}: ShiftManualDiscountsCardProps): ReactElement | null {
  if (manualDiscounts.length === 0) return null;

  return (
    <section className={cn(CARD_SURFACE, "space-y-3")}>
      <h3 className={SECTION_TITLE}>Giảm tay</h3>
      <div className="overflow-x-auto rounded-xl border border-border">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
            <tr>
              <th className="px-3 py-2.5">Nhân viên</th>
              <th className="px-3 py-2.5 text-right">Số bill</th>
              <th className="px-3 py-2.5 text-right">Tiền giảm</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {manualDiscounts.map((row, index) => (
              <tr key={row.staff_identity_id ?? `manual-${index}`}>
                <td className="px-3 py-2 font-semibold text-foreground">
                  {row.display_name?.trim() || "—"}
                </td>
                <td className="px-3 py-2 text-right font-mono tabular-nums text-foreground">
                  {row.bill_count ?? 0}
                </td>
                <td className="px-3 py-2 text-right font-mono font-bold tabular-nums text-destructive">
                  {formatVND(row.discount_vnd ?? 0)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

export interface ShiftCategoriesTableProps {
  categories?: readonly ReportsShiftCategoryBreakdown[];
}

/** Category breakdown table with nested item rows (expanded by default, collapsible). */
export function ShiftCategoriesTable({
  categories = [],
}: ShiftCategoriesTableProps): ReactElement {
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());

  const toggleCategory = (key: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  return (
    <section className={cn(CARD_SURFACE, "space-y-3")}>
      <h3 className={SECTION_TITLE}>Món và Nhóm món</h3>
      {categories.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border px-3 py-6 text-center text-xs text-muted-foreground">
          Chưa có dữ liệu món bán trong ca.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-3 py-2.5">Nhóm món / Món</th>
                <th className="px-3 py-2.5 text-right">SL</th>
                <th className="px-3 py-2.5 text-right">Doanh thu</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {categories.map((cat, index) => {
                const key = `${cat.category_name || "cat"}-${index}`;
                const items = cat.items ?? [];
                const isExpanded = !collapsed.has(key);
                const hasItems = items.length > 0;
                return (
                  <Fragment key={key}>
                    <tr className="bg-muted/25">
                      <td className="px-3 py-2 font-bold text-foreground">
                        {hasItems ? (
                          <button
                            type="button"
                            onClick={() => toggleCategory(key)}
                            aria-expanded={isExpanded}
                            className="inline-flex min-h-[48px] cursor-pointer items-center gap-1.5 text-left hover:text-primary"
                          >
                            {isExpanded ? (
                              <ChevronDown aria-hidden className="h-4 w-4 shrink-0" />
                            ) : (
                              <ChevronRight aria-hidden className="h-4 w-4 shrink-0" />
                            )}
                            <span>{cat.category_name || "Khác"}</span>
                          </button>
                        ) : (
                          <span>{cat.category_name || "Khác"}</span>
                        )}
                      </td>
                      <td className="px-3 py-2 text-right font-mono font-semibold tabular-nums text-foreground">
                        {cat.units_sold ?? 0}
                      </td>
                      <td className="px-3 py-2 text-right font-mono font-bold tabular-nums text-foreground">
                        {formatVND(cat.net_revenue_vnd ?? 0)}
                      </td>
                    </tr>
                    {isExpanded &&
                      items.map((item, itemIdx) => (
                        <tr key={`${key}-item-${itemIdx}-${item.item_name ?? ""}`}>
                          <td className="py-2 pr-3 pl-9 text-xs text-foreground">
                            {item.item_name || "—"}
                          </td>
                          <td className="px-3 py-2 text-right font-mono text-xs tabular-nums text-muted-foreground">
                            {item.units_sold ?? 0}
                          </td>
                          <td className="px-3 py-2 text-right font-mono text-xs font-semibold tabular-nums text-foreground">
                            {formatVND(item.net_revenue_vnd ?? 0)}
                          </td>
                        </tr>
                      ))}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export interface ShiftOrdersListProps {
  orders?: readonly ReportsShiftOrderRow[];
  onSelectSale: (completedSaleId: string) => void;
  emptyMessage?: string;
}

/** Newest-first completed sales list with mode, place, payment pills, and post-sale comp badge. */
export function ShiftOrdersList({
  orders = [],
  onSelectSale,
  emptyMessage = "Chưa có hóa đơn nào trong ca.",
}: ShiftOrdersListProps): ReactElement {
  if (orders.length === 0) {
    return (
      <p className="rounded-xl border border-dashed border-border px-3 py-6 text-center text-xs text-muted-foreground">
        {emptyMessage}
      </p>
    );
  }

  return (
    <ul className="space-y-2">
      {orders.map((order, index) => {
        const saleId = order.completed_sale_id;
        const modeLabel = formatServiceModeLabel(order.service_mode);
        const placeLabel = formatShiftPlaceLabel(
          order.service_mode,
          order.table_names,
        );
        const postSaleComp = order.post_sale_comp_vnd ?? 0;
        const methods = (order.payment_methods ?? []).filter(Boolean);

        return (
          <li key={saleId ?? `order-${index}`}>
            <button
              type="button"
              disabled={!saleId}
              onClick={() => {
                if (saleId) onSelectSale(saleId);
              }}
              className="flex min-h-[48px] w-full cursor-pointer flex-col gap-1.5 rounded-xl border border-border bg-card px-3.5 py-2.5 text-left transition hover:border-primary/40 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-default disabled:opacity-60"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge variant="outline" className="font-semibold">
                    {modeLabel}
                  </Badge>
                  <span className="font-mono text-sm font-bold text-foreground">
                    {formatOrderNumber(order.service_number)}
                  </span>
                  <span className="text-xs font-medium text-muted-foreground">
                    {placeLabel}
                  </span>
                </div>
                <span className="font-mono text-sm font-bold tabular-nums text-foreground">
                  {formatVND(order.net_total_vnd ?? 0)}
                </span>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-1.5">
                  {methods.map((method) => (
                    <Badge key={method} variant="secondary" className="text-2xs">
                      {formatPaymentMethodLabel(method)}
                    </Badge>
                  ))}
                  {postSaleComp > 0 && (
                    <Badge
                      variant="outline"
                      className="border-warning/40 bg-warning-soft text-2xs font-semibold text-warning"
                    >
                      {`Miễn phí sau bán -${formatVND(postSaleComp)}`}
                    </Badge>
                  )}
                </div>
                <span className="text-2xs text-muted-foreground">
                  {formatReportTimestamp(order.completed_at)}
                </span>
              </div>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

export interface ShiftUnpaidPanelProps {
  unpaid?: ReportsShiftUnpaidSummary;
  onNavigateSession?: (serviceSessionId: string) => void;
}

/** Active unpaid sessions list for an open shift. */
export function ShiftUnpaidPanel({
  unpaid,
  onNavigateSession,
}: ShiftUnpaidPanelProps): ReactElement {
  const sessions = unpaid?.sessions ?? [];
  if (sessions.length === 0) {
    return (
      <p className="rounded-xl border border-dashed border-border px-3 py-6 text-center text-sm text-muted-foreground">
        Không có món chưa thanh toán.
      </p>
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-muted/40 px-3.5 py-2.5 text-xs">
        <span className="font-semibold text-foreground">
          {`${unpaid?.sessions_count ?? sessions.length} bàn/đơn · ${unpaid?.items_count ?? 0} món`}
        </span>
        <span className="font-mono text-sm font-bold tabular-nums text-foreground">
          {formatVND(unpaid?.unpaid_total_vnd ?? 0)}
        </span>
      </div>

      <ul className="space-y-3">
        {sessions.map((session, index) => {
          const placeLabel = formatShiftPlaceLabel(
            session.service_mode,
            session.table_names,
          );
          const items = session.items ?? [];
          const sessionId = session.service_session_id;

          return (
            <li
              key={sessionId ?? `unpaid-${index}`}
              className="space-y-2.5 rounded-2xl border border-border bg-card p-3.5"
            >
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-bold text-foreground">
                      {placeLabel}
                    </span>
                    {session.service_number && (
                      <span className="font-mono text-xs text-muted-foreground">
                        {formatOrderNumber(session.service_number)}
                      </span>
                    )}
                  </div>
                  <p className="text-2xs text-muted-foreground">
                    {`Mở lúc ${formatReportTimestamp(session.opened_at)}`}
                  </p>
                </div>
                <span className="shrink-0 font-mono text-sm font-bold tabular-nums text-foreground">
                  {formatVND(session.unpaid_total_vnd ?? 0)}
                </span>
              </div>

              {items.length > 0 && (
                <ul className="divide-y divide-border/70 rounded-xl border border-border/70 bg-muted/20 px-3">
                  {items.map((item, itemIdx) => (
                    <li
                      key={`${sessionId ?? index}-item-${itemIdx}`}
                      className="flex items-baseline justify-between gap-3 py-2 text-xs"
                    >
                      <div className="min-w-0 text-foreground">
                        <span className="mr-1.5 font-mono tabular-nums text-muted-foreground">
                          {`${item.quantity ?? 0}×`}
                        </span>
                        <span className="font-semibold">
                          {item.item_name || "—"}
                        </span>
                        {item.size_name && (
                          <span className="ml-1.5 text-2xs text-muted-foreground">
                            {item.size_name}
                          </span>
                        )}
                      </div>
                      <span className="shrink-0 font-mono font-semibold tabular-nums text-foreground">
                        {formatVND(item.line_total_vnd ?? 0)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}

              {onNavigateSession && sessionId && (
                <div className="flex justify-end">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => onNavigateSession(sessionId)}
                    className="min-h-[44px] rounded-xl text-xs font-bold"
                  >
                    <ExternalLink aria-hidden className="mr-1.5 h-3.5 w-3.5" />
                    Mở đơn trên POS
                  </Button>
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

export interface ShiftCashMovementsListProps {
  movements?: readonly ReportsHandoverCashMovement[];
  filter?: "ALL" | "PAY_IN" | "PAY_OUT";
  isLoading?: boolean;
  hasError?: boolean;
}

/** Cash pay-in / pay-out movement list supporting optional direction filter. */
export function ShiftCashMovementsList({
  movements = [],
  filter = "ALL",
  isLoading = false,
  hasError = false,
}: ShiftCashMovementsListProps): ReactElement {
  if (isLoading) {
    return (
      <p className="py-4 text-center text-xs text-muted-foreground">
        Đang tải danh sách thu / chi…
      </p>
    );
  }

  if (hasError) {
    return (
      <p className="rounded-xl border border-dashed border-border px-3 py-4 text-center text-xs text-muted-foreground">
        Không tải được chi tiết thu / chi. Vui lòng thử in phiếu kết ca hoặc làm mới.
      </p>
    );
  }

  const filtered =
    filter === "ALL"
      ? movements
      : movements.filter((m) => m.method === filter);

  if (filtered.length === 0) {
    const emptyText =
      filter === "PAY_IN"
        ? "Không có giao dịch thu trong ca."
        : filter === "PAY_OUT"
          ? "Không có giao dịch chi trong ca."
          : "Không có giao dịch thu / chi trong ca.";
    return (
      <p className="rounded-xl border border-dashed border-border px-3 py-4 text-center text-xs text-muted-foreground">
        {emptyText}
      </p>
    );
  }

  return (
    <ul className="space-y-2">
      {filtered.map((m, index) => {
        const isPayIn = m.method === "PAY_IN";
        return (
          <li
            key={m.id ?? `movement-${index}`}
            className="flex items-start justify-between gap-3 rounded-xl border border-border bg-card px-3.5 py-2.5 text-xs"
          >
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-1.5">
                <Badge
                  variant="outline"
                  className={cn(
                    "font-bold",
                    isPayIn
                      ? "border-success/40 bg-success-soft text-success"
                      : "border-destructive/40 bg-destructive-soft text-destructive",
                  )}
                >
                  {m.method
                    ? (MOVEMENT_METHOD_LABELS[m.method] ?? m.method)
                    : "—"}
                </Badge>
                <span className="text-muted-foreground">
                  {formatReportTimestamp(m.occurred_at)}
                </span>
              </div>
              <p className="text-sm text-foreground">
                {formatMovementReason(m.reason, m.note)}
              </p>
              <p className="text-2xs text-muted-foreground">
                {`Tạo: ${formatShiftStaff(m.initiated_by)}`}
                {m.approved_by
                  ? ` · Duyệt: ${formatShiftStaff(m.approved_by)}`
                  : ""}
              </p>
            </div>
            <span
              className={cn(
                "shrink-0 font-mono text-sm font-bold tabular-nums",
                isPayIn ? "text-success" : "text-destructive",
              )}
            >
              {isPayIn ? "+" : "-"}
              {formatVND(m.amount_vnd ?? 0)}
            </span>
          </li>
        );
      })}
    </ul>
  );
}
