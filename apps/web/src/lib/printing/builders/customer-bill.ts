import type {
  SalesChargeAllocationResponse,
  SalesCheckResponse,
  SalesCompletedSaleCheckResponse,
  SalesCompletedSaleResponse,
  SalesPaymentResponse,
  SalesPostSaleCorrectionResponse,
  SalesRefundResponse,
  SalesServiceSessionResponse,
  StoreProfileResponse,
} from "@/api/generated/models";
import { checkHasDiscounts, itemDiscounts, summaryDeductions } from "@/lib/discounts";
import { compactTableLabel } from "@/lib/table-label";
import { formatVND } from "@/lib/utils";
import { buildVietQrPayload } from "@/lib/vietqr";
import type {
  PrintBlock,
  PrintDocument,
  PrintKeyValueRow,
  PrintReceiptItemRow,
} from "../types";
import { formatServiceRef } from "./kitchen-ticket";
import { buildStoreLines, formatPaymentMethodLabel } from "./labels";

/** Supported thermal roll paper widths for customer-facing bills and receipts. */
export type ReceiptPaperSize = "80mm" | "58mm";

export const DEFAULT_RECEIPT_FOOTER = "Cảm ơn quý khách & hẹn gặp lại!";
export const NON_FISCAL_DISCLAIMER = "Phiếu nội bộ — Không có giá trị thay thế hóa đơn GTGT";
export const PRE_CHECK_SUBTITLE = "Chưa thanh toán — Vui lòng kiểm tra trước khi thanh toán";

const DEFAULT_STORE_NAME = "Open POS";
const DEFAULT_SAMPLE_STORE_NAME = "Open POS Cafe";
const VN_TIME_ZONE = "Asia/Ho_Chi_Minh";

const VN_DATE_TIME_FORMATTER = new Intl.DateTimeFormat("en-GB", {
  timeZone: VN_TIME_ZONE,
  day: "2-digit",
  month: "2-digit",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
});

/** Input payload for building a customer pre-check bill (`PHIẾU TẠM TÍNH`). */
export interface PreCheckBuildInput {
  session: SalesServiceSessionResponse;
  checkId?: string | null;
  storeProfile?: StoreProfileResponse | null;
  actorName?: string | null;
  printedAt?: Date | string | number;
  paper: ReceiptPaperSize;
  showQr: boolean;
}

/** Input payload for building payment receipts from a live service session. */
export interface SessionReceiptBuildInput {
  session: SalesServiceSessionResponse;
  checkId?: string | null;
  storeProfile?: StoreProfileResponse | null;
  actorName?: string | null;
  isReprint?: boolean;
  printedAt?: Date | string | number;
  paper: ReceiptPaperSize;
}

/** Input payload for building payment receipts (reprints by default) from a completed sale. */
export interface CompletedSaleReceiptBuildInput {
  sale: SalesCompletedSaleResponse;
  storeProfile?: StoreProfileResponse | null;
  actorName?: string | null;
  isReprint?: boolean;
  printedAt?: Date | string | number;
  paper: ReceiptPaperSize;
}

type ReceiptCheck = Pick<
  SalesCheckResponse & SalesCompletedSaleCheckResponse,
  | "id"
  | "state"
  | "merged_into_check_id"
  | "allocations"
  | "base_charge_vnd"
  | "charge_vnd"
  | "effective_received_vnd"
  | "balance_vnd"
  | "charge_adjustments"
  | "discounts"
  | "payments"
  | "total_refunded_vnd"
  | "transfer_reference"
>;

interface ConsolidatedAllocation {
  quantity: number;
  itemName: string;
  sizeName: string | null;
  modifiers: string[];
  note: string | null;
  unitPriceVnd: number;
  lineTotalVnd: number;
  /** Item-Promotion amounts on this line, by Promotion name. */
  discounts: Map<string, number>;
}

function formatDateTimeVN(value: Date | string | number): string {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  const parts = VN_DATE_TIME_FORMATTER.formatToParts(date);
  const pick = (type: Intl.DateTimeFormatPartTypes): string =>
    parts.find((part) => part.type === type)?.value ?? "";
  return `${pick("day")}/${pick("month")}/${pick("year")} ${pick("hour")}:${pick("minute")}`;
}

function formatOrderSummary(
  serviceNumber: string | undefined,
  serviceMode: string | undefined,
  tableNames: readonly string[],
): string {
  const trimmedNumber = serviceNumber?.trim() ?? "";
  const ref = trimmedNumber ? formatServiceRef(trimmedNumber) : "—";
  let place: string;
  if (serviceMode === "TAKEAWAY") {
    place = "Mang về";
  } else {
    const cleanTables = tableNames.map((name) => name.trim()).filter((name) => name.length > 0);
    place = cleanTables.length > 0 ? compactTableLabel(cleanTables) : "Tại chỗ";
  }
  return `${ref} · ${place}`;
}

function buildHeaderBlock(
  profile: StoreProfileResponse | null | undefined,
  title: string,
  fallbackStoreName: string = DEFAULT_STORE_NAME,
): PrintBlock {
  const lines = buildStoreLines(profile?.address, profile?.hotline);
  return {
    type: "header",
    storeName: profile?.store_name?.trim() || fallbackStoreName,
    title,
    ...(lines.length > 0 ? { lines } : {}),
  };
}

function buildFooterBlocks(profile: StoreProfileResponse | null | undefined): PrintBlock[] {
  const noteLines: string[] = [];
  const wifiInfo = profile?.wifi_info?.trim();
  if (wifiInfo) {
    noteLines.push(`Wi-Fi: ${wifiInfo}`);
  }
  const customFooterLines = (profile?.receipt_footer ?? "")
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
  if (customFooterLines.length > 0) {
    noteLines.push(...customFooterLines);
  } else {
    noteLines.push(DEFAULT_RECEIPT_FOOTER);
  }

  return [
    { type: "divider", style: "dashed" },
    { type: "note", lines: noteLines },
    { type: "footer", text: NON_FISCAL_DISCLAIMER },
  ];
}

function normalizeUnitPriceVnd(allocation: SalesChargeAllocationResponse): number {
  const committedQty = allocation.committed_quantity ?? 0;
  if (committedQty > 0 && allocation.committed_total_vnd != null) {
    return Math.round(allocation.committed_total_vnd / committedQty);
  }
  const allocatedQty = allocation.allocated_quantity ?? 0;
  if (allocatedQty > 0) {
    return Math.round((allocation.amount_vnd ?? 0) / allocatedQty);
  }
  return 0;
}

function formatModifiers(allocation: SalesChargeAllocationResponse): string[] {
  const formatted: string[] = [];
  for (const mod of allocation.modifiers ?? []) {
    const optionName = mod.option_name?.trim() ?? "";
    if (!optionName) continue;
    const surchargeVnd = mod.surcharge_vnd ?? 0;
    formatted.push(surchargeVnd > 0 ? `${optionName} (+${formatVND(surchargeVnd)})` : optionName);
  }
  return formatted;
}

function consolidateAllocations(
  check: ReceiptCheck,
): { rows: PrintReceiptItemRow[]; totalQuantity: number } {
  const grouped = new Map<string, ConsolidatedAllocation>();

  for (const allocation of check.allocations ?? []) {
    const qty = allocation.allocated_quantity ?? 0;
    if (allocation.withdrawn === true || qty <= 0) {
      continue;
    }

    const itemName = (allocation.name ?? "").trim();
    const sizeName = allocation.size_name?.trim() || null;
    const modifiers = formatModifiers(allocation);
    const sortedModifiers = [...modifiers].sort((a, b) => a.localeCompare(b, "vi"));
    const note = allocation.preparation_note?.trim() || null;
    const unitPriceVnd = normalizeUnitPriceVnd(allocation);
    const lineTotalVnd = allocation.amount_vnd ?? 0;

    const key = JSON.stringify([itemName, sizeName ?? "", sortedModifiers, note ?? "", unitPriceVnd]);
    let line = grouped.get(key);
    if (line) {
      line.quantity += qty;
      line.lineTotalVnd += lineTotalVnd;
    } else {
      line = {
        quantity: qty,
        itemName,
        sizeName,
        modifiers,
        note,
        unitPriceVnd,
        lineTotalVnd,
        discounts: new Map(),
      };
      grouped.set(key, line);
    }
    for (const discount of itemDiscounts(check, allocation.id ?? "")) {
      line.discounts.set(discount.name, (line.discounts.get(discount.name) ?? 0) + discount.amountVnd);
    }
  }

  let totalQuantity = 0;
  const rows: PrintReceiptItemRow[] = [];
  for (const item of grouped.values()) {
    totalQuantity += item.quantity;
    rows.push({
      quantity: item.quantity,
      itemName: item.itemName,
      sizeName: item.sizeName,
      modifiers: item.modifiers,
      note: item.note,
      unitPriceText: formatVND(item.unitPriceVnd),
      lineTotalText: formatVND(item.lineTotalVnd),
      ...(item.discounts.size > 0
        ? {
            discounts: [...item.discounts].map(([label, amountVnd]) => ({
              label,
              amountText: `-${formatVND(amountVnd)}`,
            })),
          }
        : {}),
    });
  }

  return { rows, totalQuantity };
}

/**
 * The rows from "Tạm tính" down to what the Check charges. A discounted Check
 * lists the same stored amounts as the screens; without a discount the single
 * reduction row covers its Charge Adjustments.
 */
function buildReductionRows(check: ReceiptCheck, baseChargeVnd: number, chargeVnd: number): PrintKeyValueRow[] {
  const reductions = checkHasDiscounts(check)
    ? summaryDeductions([check])
    : baseChargeVnd > chargeVnd
      ? [{ name: "Miễn phí / Giảm trừ", amountVnd: baseChargeVnd - chargeVnd }]
      : [];
  if (reductions.length === 0) {
    return [];
  }
  return [
    { label: "Tạm tính", value: formatVND(baseChargeVnd) },
    ...reductions.map((row) => ({ label: row.name, value: `-${formatVND(row.amountVnd)}` })),
  ];
}

function isMergedCheck(check: ReceiptCheck): boolean {
  return check.state === "MERGED" || Boolean(check.merged_into_check_id);
}

function getValidPayments(check: ReceiptCheck): SalesPaymentResponse[] {
  return (check.payments ?? []).filter((payment) => !payment.void);
}

export function isLiveSettledCheck(check: ReceiptCheck): boolean {
  if (isMergedCheck(check)) {
    return false;
  }
  if (check.state === "SETTLED") {
    return true;
  }
  if ((check.balance_vnd ?? 0) !== 0) {
    return false;
  }
  if (getValidPayments(check).length > 0) {
    return true;
  }
  return (check.charge_adjustments ?? []).some((adjustment) => adjustment.kind === "COMP");
}

function selectPreCheckTarget(
  checks: readonly SalesCheckResponse[] | undefined,
  checkId?: string | null,
): SalesCheckResponse | undefined {
  const list = checks ?? [];
  const trimmedId = checkId?.trim();
  if (trimmedId) {
    return list.find((check) => check.id === trimmedId);
  }
  const liveChecks = list.filter((check) => !isMergedCheck(check));
  return (
    liveChecks.find((check) => check.state === "OPEN" && (check.balance_vnd ?? 0) > 0) ??
    liveChecks.find((check) => (check.balance_vnd ?? 0) > 0) ??
    liveChecks.find((check) => check.state === "OPEN")
  );
}

function resolvePaymentTimestamp(
  validPayments: readonly SalesPaymentResponse[],
  completedAt: string | undefined,
  printedAt: Date | string | number,
): Date | string | number {
  let latestValue: string | undefined;
  let latestMs = Number.NEGATIVE_INFINITY;
  for (const payment of validPayments) {
    if (!payment.received_at) continue;
    const ms = new Date(payment.received_at).getTime();
    if (!Number.isNaN(ms) && ms >= latestMs) {
      latestMs = ms;
      latestValue = payment.received_at;
    }
  }
  if (latestValue) {
    return latestValue;
  }
  if (completedAt) {
    return completedAt;
  }
  return printedAt;
}

function buildPaymentRows(check: ReceiptCheck, validPayments: readonly SalesPaymentResponse[], chargeVnd: number): PrintKeyValueRow[] {
  const rows: PrintKeyValueRow[] = [];

  for (const payment of validPayments) {
    if (payment.method === "CASH") {
      rows.push(
        {
          label: "Tiền mặt (khách đưa)",
          value: formatVND(payment.cash_tendered_vnd ?? payment.applied_amount_vnd ?? 0),
        },
        {
          label: "Tiền thối",
          value: formatVND(payment.change_due_vnd ?? 0),
        },
      );
    } else if (payment.method === "MANUAL_QR") {
      rows.push({
        label: "Chuyển khoản (VietQR)",
        value: formatVND(payment.applied_amount_vnd ?? 0),
      });
      const txRef = payment.transaction_reference?.trim();
      if (txRef) {
        rows.push({
          label: "Mã GD",
          value: txRef,
          emphasis: "muted",
        });
      }
    } else {
      rows.push({
        label: formatPaymentMethodLabel(payment.method),
        value: formatVND(payment.applied_amount_vnd ?? 0),
      });
    }
  }

  const totalRefundedVnd = check.total_refunded_vnd ?? 0;
  if (totalRefundedVnd > 0) {
    rows.push({
      label: "Đã hoàn tiền",
      value: `-${formatVND(totalRefundedVnd)}`,
    });
  }

  if (chargeVnd === 0 && validPayments.length === 0) {
    rows.push({
      label: "Thanh toán",
      value: "Miễn phí toàn bộ (0₫)",
    });
  }

  return rows;
}

function buildPostSaleCorrectionBlocks(
  corrections: readonly SalesPostSaleCorrectionResponse[],
): PrintBlock[] {
  if (corrections.length === 0) {
    return [];
  }

  const rows: PrintKeyValueRow[] = [];
  const uniqueRefunds = new Map<string, SalesRefundResponse>();
  let outstandingTotal = 0;

  corrections.forEach((correction, correctionIndex) => {
    const compAmount = correction.comp?.amount_vnd ?? correction.adjustment?.amount_vnd ?? 0;
    rows.push({
      label: "Miễn phí sau bán",
      value: formatVND(compAmount),
    });
    outstandingTotal += correction.outstanding_refund_vnd ?? 0;

    (correction.refunds ?? []).forEach((refund, refundIndex) => {
      const key = refund.id ?? `post-sale-refund-${correctionIndex}-${refundIndex}`;
      uniqueRefunds.set(key, refund);
    });
  });

  for (const refund of uniqueRefunds.values()) {
    const isCompleted = Boolean(refund.completion) || refund.state === "COMPLETED";
    const suffix = isCompleted ? "" : " (Chưa hoàn)";
    rows.push({
      label: `Hoàn tiền (${formatPaymentMethodLabel(refund.method)})`,
      value: `${formatVND(refund.amount_vnd ?? 0)}${suffix}`,
    });
  }

  if (outstandingTotal > 0) {
    rows.push({
      label: "Còn phải hoàn",
      value: formatVND(outstandingTotal),
      emphasis: "danger",
    });
  }

  return [
    { type: "divider", style: "dashed" },
    { type: "section", title: "ĐIỀU CHỈNH SAU BÁN" },
    { type: "kv", rows },
  ];
}

interface ReceiptCoreInput {
  docIdKey: string;
  serviceNumber?: string;
  serviceMode?: string;
  tableNames: readonly string[];
  check: ReceiptCheck;
  checkIndex: number;
  totalChecks: number;
  storeProfile?: StoreProfileResponse | null;
  actorName?: string | null;
  completedAt?: string;
  isReprint: boolean;
  printedAt: Date | string | number;
  paper: ReceiptPaperSize;
  postSaleCorrections?: readonly SalesPostSaleCorrectionResponse[];
}

function buildReceiptDocumentFromCheck(input: ReceiptCoreInput): PrintDocument {
  const { check, checkIndex, totalChecks, isReprint, printedAt } = input;
  const { rows: itemRows, totalQuantity } = consolidateAllocations(check);
  const validPayments = getValidPayments(check);
  const paidAt = resolvePaymentTimestamp(validPayments, input.completedAt, printedAt);
  const serviceRef = input.serviceNumber?.trim() ? formatServiceRef(input.serviceNumber) : "—";

  const chargeVnd = check.charge_vnd ?? 0;
  const baseChargeVnd = check.base_charge_vnd ?? chargeVnd;

  const metaItems: { label: string; value: string }[] = [
    {
      label: "Đơn",
      value: formatOrderSummary(input.serviceNumber, input.serviceMode, input.tableNames),
    },
  ];
  if (totalChecks > 1) {
    metaItems.push({ label: "Phiếu", value: `${checkIndex + 1}/${totalChecks}` });
  }
  metaItems.push({ label: "Thanh toán", value: formatDateTimeVN(paidAt) });
  if (isReprint) {
    metaItems.push({ label: "Giờ in lại", value: formatDateTimeVN(printedAt) });
  }
  const actor = input.actorName?.trim();
  if (actor) {
    metaItems.push({ label: "Thu ngân", value: actor });
  }

  const totalRows: PrintKeyValueRow[] = [{ label: "Tổng số món", value: `${totalQuantity} món` }];
  totalRows.push(...buildReductionRows(check, baseChargeVnd, chargeVnd));
  totalRows.push({
    label: "TỔNG THANH TOÁN",
    value: formatVND(chargeVnd),
    emphasis: "strong",
  });

  const blocks: PrintBlock[] = [buildHeaderBlock(input.storeProfile, "PHIẾU THANH TOÁN")];
  if (isReprint) {
    blocks.push({ type: "banner", tone: "alert", text: "IN LẠI" });
  }
  blocks.push(
    { type: "meta", items: metaItems },
    { type: "divider", style: "dashed" },
    { type: "receipt-items", items: itemRows },
    { type: "divider", style: "dashed" },
    { type: "kv", rows: totalRows },
  );

  const paymentRows = buildPaymentRows(check, validPayments, chargeVnd);
  if (paymentRows.length > 0) {
    blocks.push({ type: "divider", style: "dashed" }, { type: "kv", rows: paymentRows });
  }

  if (input.postSaleCorrections && input.postSaleCorrections.length > 0) {
    blocks.push(...buildPostSaleCorrectionBlocks(input.postSaleCorrections));
  }

  blocks.push(...buildFooterBlocks(input.storeProfile));

  const titleSuffix = totalChecks > 1 ? ` (${checkIndex + 1}/${totalChecks})` : "";
  return {
    id: `payment-receipt-${input.docIdKey}-${check.id ?? checkIndex + 1}`,
    title: `Phiếu thanh toán ${serviceRef}${titleSuffix}`,
    kind: "payment_receipt",
    cutAfter: true,
    defaultPaper: input.paper,
    blocks,
  };
}

/**
 * Pure builder producing a thermal pre-check bill (`PHIẾU TẠM TÍNH`) for an open check.
 * Returns `null` when no target check exists, balance is non-positive, or no billable items remain.
 */
export function buildPreCheckDocument(input: PreCheckBuildInput): PrintDocument | null {
  const targetCheck = selectPreCheckTarget(input.session.checks, input.checkId);
  if (!targetCheck) {
    return null;
  }

  const balanceVnd = targetCheck.balance_vnd ?? 0;
  if (balanceVnd <= 0) {
    return null;
  }

  const { rows: itemRows, totalQuantity } = consolidateAllocations(targetCheck);
  if (itemRows.length === 0) {
    return null;
  }

  const printedAt = input.printedAt ?? new Date();
  const tableNames = (input.session.tables ?? []).map((table) => table.name ?? "");
  const serviceRef = input.session.service_number?.trim()
    ? formatServiceRef(input.session.service_number)
    : "—";

  const metaItems: { label: string; value: string }[] = [
    {
      label: "Đơn",
      value: formatOrderSummary(input.session.service_number, input.session.service_mode, tableNames),
    },
    { label: "Giờ in", value: formatDateTimeVN(printedAt) },
  ];
  const actor = input.actorName?.trim();
  if (actor) {
    metaItems.push({ label: "Thu ngân", value: actor });
  }

  const chargeVnd = targetCheck.charge_vnd ?? balanceVnd;
  const baseChargeVnd = targetCheck.base_charge_vnd ?? chargeVnd;
  const effectiveReceivedVnd = targetCheck.effective_received_vnd ?? 0;
  const hasPartialPayments = effectiveReceivedVnd > 0;

  const totalRows: PrintKeyValueRow[] = [{ label: "Tổng số món", value: `${totalQuantity} món` }];
  const reductionRows = buildReductionRows(targetCheck, baseChargeVnd, chargeVnd);
  totalRows.push(...reductionRows);
  if (hasPartialPayments) {
    if (reductionRows.length === 0) {
      totalRows.push({ label: "Tạm tính", value: formatVND(baseChargeVnd) });
    }
    totalRows.push({
      label: "Đã thanh toán",
      value: `-${formatVND(effectiveReceivedVnd)}`,
    });
  }
  totalRows.push({
    label: hasPartialPayments ? "CÒN PHẢI THU" : "TỔNG CỘNG",
    value: formatVND(balanceVnd),
    emphasis: "strong",
  });

  const blocks: PrintBlock[] = [
    buildHeaderBlock(input.storeProfile, "PHIẾU TẠM TÍNH"),
    { type: "note", lines: [PRE_CHECK_SUBTITLE] },
    { type: "meta", items: metaItems },
    { type: "divider", style: "dashed" },
    { type: "receipt-items", items: itemRows },
    { type: "divider", style: "dashed" },
    { type: "kv", rows: totalRows },
  ];

  const bankBin = input.storeProfile?.vietqr?.bank_bin?.trim() ?? "";
  const accountNumber = input.storeProfile?.vietqr?.account_number?.trim() ?? "";
  const bankShortName = input.storeProfile?.vietqr?.bank_short_name?.trim() ?? "";
  const accountName = input.storeProfile?.vietqr?.account_name?.trim() ?? "";
  const transferReference = targetCheck.transfer_reference?.trim() ?? "";

  if (input.showQr && bankBin && accountNumber && transferReference && Number.isInteger(balanceVnd)) {
    const qrLines = [
      bankShortName ? `${bankShortName} · ${accountNumber}` : accountNumber,
      accountName,
      `Nội dung CK: ${transferReference}`,
      `Số tiền: ${formatVND(balanceVnd)}`,
    ].filter((line) => line.length > 0);

    blocks.push({
      type: "qr",
      payload: buildVietQrPayload({
        bin: bankBin,
        accountNumber,
        amountVnd: balanceVnd,
        reference: transferReference,
      }),
      title: "Quét VietQR để thanh toán",
      lines: qrLines,
    });
  }

  blocks.push(...buildFooterBlocks(input.storeProfile));

  const sessionKey = input.session.id?.trim() || serviceRef.replace(/^#/, "") || "session";
  return {
    id: `pre-check-${sessionKey}-${targetCheck.id ?? "check"}`,
    title: `Phiếu tạm tính ${serviceRef}`,
    kind: "pre_check",
    cutAfter: true,
    defaultPaper: input.paper,
    blocks,
  };
}

/**
 * Pure builder producing payment receipt documents (`PHIẾU THANH TOÁN`) for settled
 * checks on a live service session.
 */
export function buildPaymentReceiptDocuments(input: SessionReceiptBuildInput): PrintDocument[] {
  const allChecks = input.session.checks ?? [];
  const trimmedCheckId = input.checkId?.trim();
  const targetChecks = trimmedCheckId
    ? allChecks.filter((check) => check.id === trimmedCheckId && isLiveSettledCheck(check))
    : allChecks.filter(isLiveSettledCheck);

  if (targetChecks.length === 0) {
    return [];
  }

  const printedAt = input.printedAt ?? new Date();
  const tableNames = (input.session.tables ?? []).map((table) => table.name ?? "");
  const docIdKey =
    input.session.id?.trim() ||
    input.session.service_number?.trim().replace(/^#/, "") ||
    "session";
  const isReprint = input.isReprint === true;

  return targetChecks.map((check, index) =>
    buildReceiptDocumentFromCheck({
      docIdKey,
      serviceNumber: input.session.service_number,
      serviceMode: input.session.service_mode,
      tableNames,
      check,
      checkIndex: index,
      totalChecks: targetChecks.length,
      storeProfile: input.storeProfile,
      actorName: input.actorName,
      isReprint,
      printedAt,
      paper: input.paper,
    }),
  );
}

/**
 * Pure builder producing payment receipt documents for a completed sale record.
 * Defaults to reprint mode (`isReprint: true`) and appends post-sale corrections to the final check only.
 */
export function buildCompletedSaleReceiptDocuments(
  input: CompletedSaleReceiptBuildInput,
): PrintDocument[] {
  const checks = input.sale.checks ?? [];
  if (checks.length === 0) {
    return [];
  }

  const printedAt = input.printedAt ?? new Date();
  const isReprint = input.isReprint !== false;
  const actorName = input.actorName?.trim() || input.sale.completed_by_display_name;
  const tableNames = input.sale.table_names ?? [];
  const docIdKey =
    input.sale.id?.trim() ||
    input.sale.service_number?.trim().replace(/^#/, "") ||
    "sale";
  const corrections = input.sale.post_sale_corrections ?? [];

  return checks.map((check, index) =>
    buildReceiptDocumentFromCheck({
      docIdKey,
      serviceNumber: input.sale.service_number,
      serviceMode: input.sale.service_mode,
      tableNames,
      check,
      checkIndex: index,
      totalChecks: checks.length,
      storeProfile: input.storeProfile,
      actorName,
      completedAt: input.sale.completed_at,
      isReprint,
      printedAt,
      paper: input.paper,
      postSaleCorrections: index === checks.length - 1 ? corrections : undefined,
    }),
  );
}

function buildSampleStoreProfile(profile: StoreProfileResponse | null | undefined): StoreProfileResponse {
  return {
    ...profile,
    store_name: profile?.store_name?.trim() || DEFAULT_SAMPLE_STORE_NAME,
  };
}

function buildSampleAllocations(): SalesChargeAllocationResponse[] {
  return [
    {
      id: "sample-item-1",
      name: "Cà phê sữa đá",
      size_name: "L",
      allocated_quantity: 1,
      committed_quantity: 1,
      committed_total_vnd: 43_000,
      amount_vnd: 43_000,
      modifiers: [{ option_name: "Trân châu trắng", surcharge_vnd: 8_000 }],
    },
    {
      id: "sample-item-2",
      name: "Bánh sừng bò",
      allocated_quantity: 1,
      committed_quantity: 1,
      committed_total_vnd: 30_000,
      amount_vnd: 30_000,
    },
  ];
}

/**
 * Build a sample pre-check document for Settings test printing, using the live store profile
 * (falling back to `"Open POS Cafe"` when unset).
 */
export function buildSamplePreCheckDocument(
  profile: StoreProfileResponse | null | undefined,
  paper: ReceiptPaperSize,
  showQr: boolean,
): PrintDocument {
  const sampleProfile = buildSampleStoreProfile(profile);
  const transferPrefix = sampleProfile.transfer_prefix?.trim() || "POS";
  const doc = buildPreCheckDocument({
    session: {
      id: "sample",
      service_number: "01",
      service_mode: "DINE_IN",
      state: "OPEN",
      tables: [{ id: "sample-table", name: "Bàn 05" }],
      checks: [
        {
          id: "sample-check",
          state: "OPEN",
          base_charge_vnd: 73_000,
          charge_vnd: 73_000,
          effective_received_vnd: 0,
          balance_vnd: 73_000,
          transfer_reference: `${transferPrefix}000001`,
          allocations: buildSampleAllocations(),
        },
      ],
    },
    storeProfile: sampleProfile,
    actorName: "Nhân viên in thử",
    printedAt: new Date(),
    paper,
    showQr,
  });

  if (!doc) {
    throw new Error("Failed to build sample pre-check document.");
  }
  return doc;
}

/**
 * Build a sample payment receipt document for Settings test printing, using the live store profile
 * (falling back to `"Open POS Cafe"` when unset).
 */
export function buildSamplePaymentReceiptDocument(
  profile: StoreProfileResponse | null | undefined,
  paper: ReceiptPaperSize,
): PrintDocument {
  const sampleProfile = buildSampleStoreProfile(profile);
  const now = new Date();
  const docs = buildPaymentReceiptDocuments({
    session: {
      id: "sample",
      service_number: "01",
      service_mode: "DINE_IN",
      state: "OPEN",
      tables: [{ id: "sample-table", name: "Bàn 05" }],
      checks: [
        {
          id: "sample-check",
          state: "SETTLED",
          base_charge_vnd: 73_000,
          charge_vnd: 73_000,
          effective_received_vnd: 73_000,
          balance_vnd: 0,
          allocations: buildSampleAllocations(),
          payments: [
            {
              id: "sample-payment",
              method: "CASH",
              applied_amount_vnd: 73_000,
              cash_tendered_vnd: 100_000,
              change_due_vnd: 27_000,
              received_at: now.toISOString(),
            },
          ],
        },
      ],
    },
    storeProfile: sampleProfile,
    actorName: "Nhân viên in thử",
    isReprint: false,
    printedAt: now,
    paper,
  });

  const doc = docs[0];
  if (!doc) {
    throw new Error("Failed to build sample payment receipt document.");
  }
  return doc;
}
