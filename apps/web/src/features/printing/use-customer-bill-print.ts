import { useMemo } from "react";
import { toast } from "sonner";
import type {
  SalesCompletedSaleResponse,
  SalesServiceSessionResponse,
  StoreProfileResponse,
} from "@/api/generated/models";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import {
  buildCompletedSaleReceiptDocuments,
  buildPaymentReceiptDocuments,
  buildPreCheckDocument,
  type ReceiptPaperSize,
} from "@/lib/printing/builders/customer-bill";
import { buildKitchenTicketDocuments } from "@/lib/printing/builders/kitchen-ticket";
import { printService } from "@/lib/printing/service";
import type { PrintDocument, PrintPaperSize } from "@/lib/printing/types";
import {
  usePreferencesStore,
  type KitchenAutoPrintMode,
  type KitchenPaperSize,
} from "@/stores/use-preferences-store";
import { useSessionStore } from "@/stores/use-session-store";
import {
  extractTableNames,
  formatPrintError,
  normalizeServiceMode,
  resolveOrderTicketContext,
  selectOrderPrintableUnits,
  useOperationalPrint,
  type OperationalPrintResult,
} from "./use-operational-print";

export const EMPTY_PRE_CHECK_MESSAGE = "Đơn này chưa có khoản cần thu để in tạm tính";
export const EMPTY_SESSION_RECEIPT_MESSAGE = "Đơn này chưa được thanh toán";
export const EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE = "Không tìm thấy phiếu thanh toán để in";

export interface CustomerBillPrintResult {
  printed: boolean;
  count: number;
  empty?: boolean;
  error?: string;
}

export interface AutoPrintAfterPaymentInput {
  session: SalesServiceSessionResponse;
  serviceMode: "DINE_IN" | "TAKEAWAY";
  checkId?: string;
  submittedOrderId?: string | null;
  submitSucceeded?: boolean;
  actorName?: string | null;
}

export interface AutoPrintAfterPaymentOutcome {
  printedReceipt: boolean;
  printedKitchen: boolean;
  printedLabels: boolean;
  error?: string;
}

export interface CustomerBillPrintDeps {
  storeProfile: StoreProfileResponse | null;
  receiptAutoPrint: boolean;
  receiptPaper: ReceiptPaperSize;
  receiptShowQr: boolean;
  canPrintKitchen: boolean;
  splitByStation: boolean;
  stationOrder: readonly string[];
  kitchenAutoPrint: KitchenAutoPrintMode;
  kitchenPaper: KitchenPaperSize;
  defaultActorName: string;
  printBatch: (docs: readonly PrintDocument[], paper?: PrintPaperSize) => Promise<void>;
  autoPrintAfterSubmit: (
    session: SalesServiceSessionResponse,
    submittedOrderId: string,
    actorName?: string | null,
  ) => Promise<OperationalPrintResult>;
  notifyInfo?: (message: string) => void;
  notifyError?: (message: string) => void;
}

export interface CustomerBillPrintController {
  printPreCheck: (
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string },
  ) => Promise<CustomerBillPrintResult>;
  printSessionReceipt: (
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string; isReprint?: boolean },
  ) => Promise<CustomerBillPrintResult>;
  printCompletedSaleReceipt: (
    sale: SalesCompletedSaleResponse,
  ) => Promise<CustomerBillPrintResult>;
  autoPrintAfterPayment: (
    input: AutoPrintAfterPaymentInput,
  ) => Promise<AutoPrintAfterPaymentOutcome>;
}

const NO_OP_OUTCOME: AutoPrintAfterPaymentOutcome = {
  printedReceipt: false,
  printedKitchen: false,
  printedLabels: false,
};

/** Pure factory powering {@link useCustomerBillPrint} for deterministic unit testing. */
export function createCustomerBillPrintController(
  deps: CustomerBillPrintDeps,
): CustomerBillPrintController {
  const safePrint = async (
    docs: readonly PrintDocument[],
    paper: PrintPaperSize,
  ): Promise<CustomerBillPrintResult> => {
    try {
      await deps.printBatch(docs, paper);
      return { printed: true, count: docs.length };
    } catch (err) {
      const error = formatPrintError(err);
      deps.notifyError?.(error);
      return { printed: false, count: 0, error };
    }
  };

  const printAutoReceiptOnly = async (
    receiptDocs: readonly PrintDocument[],
  ): Promise<AutoPrintAfterPaymentOutcome> => {
    if (receiptDocs.length === 0) {
      return NO_OP_OUTCOME;
    }
    const res = await safePrint(receiptDocs, deps.receiptPaper);
    if (!res.printed) {
      return { ...NO_OP_OUTCOME, ...(res.error ? { error: res.error } : {}) };
    }
    return { printedReceipt: true, printedKitchen: false, printedLabels: false };
  };

  return {
    printPreCheck: async (session, opts) => {
      const doc = buildPreCheckDocument({
        session,
        checkId: opts?.checkId,
        storeProfile: deps.storeProfile,
        actorName: deps.defaultActorName,
        paper: deps.receiptPaper,
        showQr: deps.receiptShowQr,
      });
      if (!doc) {
        deps.notifyInfo?.(EMPTY_PRE_CHECK_MESSAGE);
        return { printed: false, count: 0, empty: true };
      }
      return safePrint([doc], deps.receiptPaper);
    },

    printSessionReceipt: async (session, opts) => {
      const docs = buildPaymentReceiptDocuments({
        session,
        checkId: opts?.checkId,
        storeProfile: deps.storeProfile,
        actorName: deps.defaultActorName,
        isReprint: opts?.isReprint ?? false,
        paper: deps.receiptPaper,
      });
      if (docs.length === 0) {
        deps.notifyInfo?.(EMPTY_SESSION_RECEIPT_MESSAGE);
        return { printed: false, count: 0, empty: true };
      }
      return safePrint(docs, deps.receiptPaper);
    },

    printCompletedSaleReceipt: async (sale) => {
      const docs = buildCompletedSaleReceiptDocuments({
        sale,
        storeProfile: deps.storeProfile,
        actorName: sale.completed_by_display_name?.trim() || deps.defaultActorName,
        isReprint: true,
        paper: deps.receiptPaper,
      });
      if (docs.length === 0) {
        deps.notifyInfo?.(EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE);
        return { printed: false, count: 0, empty: true };
      }
      return safePrint(docs, deps.receiptPaper);
    },

    autoPrintAfterPayment: async (input) => {
      const actorName = input.actorName ?? deps.defaultActorName;

      if (input.serviceMode === "DINE_IN") {
        if (!deps.receiptAutoPrint) {
          return NO_OP_OUTCOME;
        }
        const receiptDocs = buildPaymentReceiptDocuments({
          session: input.session,
          checkId: input.checkId,
          storeProfile: deps.storeProfile,
          actorName,
          isReprint: false,
          paper: deps.receiptPaper,
        });
        return printAutoReceiptOnly(receiptDocs);
      }

      // Takeaway flow: coordinate receipt and Spec 1 kitchen/label auto-printing.
      if (!deps.receiptAutoPrint) {
        if (input.submitSucceeded === true && input.submittedOrderId) {
          const res = await deps.autoPrintAfterSubmit(
            input.session,
            input.submittedOrderId,
            input.actorName,
          );
          return {
            printedReceipt: false,
            printedKitchen: res.printed && res.kind === "kitchen",
            printedLabels: res.printed && res.kind === "label",
            ...(res.error ? { error: res.error } : {}),
          };
        }
        return NO_OP_OUTCOME;
      }

      const receiptDocs = buildPaymentReceiptDocuments({
        session: input.session,
        checkId: input.checkId,
        storeProfile: deps.storeProfile,
        actorName,
        isReprint: false,
        paper: deps.receiptPaper,
      });

      const canBatchWithKitchen =
        input.submitSucceeded === true &&
        Boolean(input.submittedOrderId) &&
        deps.canPrintKitchen &&
        deps.kitchenAutoPrint === "kitchen" &&
        deps.receiptPaper === deps.kitchenPaper;

      if (!canBatchWithKitchen) {
        return printAutoReceiptOnly(receiptDocs);
      }

      const orderId = input.submittedOrderId!;
      const order = (input.session.orders ?? []).find((entry) => entry.id === orderId);
      const units = selectOrderPrintableUnits(input.session, orderId, { includePrice: false });
      const kitchenDocs = buildKitchenTicketDocuments({
        orderId,
        serviceNumber: input.session.service_number ?? "",
        serviceMode: normalizeServiceMode(input.session.service_mode),
        tableNames: extractTableNames(input.session),
        actorName,
        occurredAt: order?.submitted_at ?? new Date(),
        context: resolveOrderTicketContext(input.session, orderId),
        orderNote: input.session.order_note ?? null,
        isReprint: false,
        splitByStation: deps.splitByStation,
        stationOrder: deps.stationOrder,
        paper: deps.receiptPaper,
        units,
      });

      const batch = [...receiptDocs, ...kitchenDocs];
      if (batch.length === 0) {
        return NO_OP_OUTCOME;
      }

      const res = await safePrint(batch, deps.receiptPaper);
      if (!res.printed) {
        return { ...NO_OP_OUTCOME, ...(res.error ? { error: res.error } : {}) };
      }
      return {
        printedReceipt: receiptDocs.length > 0,
        printedKitchen: kitchenDocs.length > 0,
        printedLabels: false,
      };
    },
  };
}

export interface UseCustomerBillPrintOptions {
  onNotify?: (kind: "info" | "error", message: string) => void;
}

/**
 * Customer bill & receipt printing hook (always available store-wide, no Store Feature gate).
 * Coordinates manual pre-checks, live/completed payment receipts, and Takeaway single-batch
 * auto-printing alongside Spec 1's {@link useOperationalPrint}.
 */
export function useCustomerBillPrint(
  options?: UseCustomerBillPrintOptions,
): CustomerBillPrintController {
  const onNotify = options?.onNotify;
  const operationalPrintOptions = useMemo(
    () =>
      onNotify
        ? {
            onNotify: ({ tone, message }: { tone: "info" | "error"; message: string }) => {
              onNotify(tone, message);
            },
          }
        : undefined,
    [onNotify],
  );
  const operationalPrint = useOperationalPrint(operationalPrintOptions);
  const { profile: storeProfile } = useStoreProfile();
  const receiptAutoPrint = usePreferencesStore((s) => s.receiptAutoPrint);
  const receiptPaper = usePreferencesStore((s) => s.receiptPaper);
  const receiptShowQr = usePreferencesStore((s) => s.receiptShowQr);
  const kitchenAutoPrint = usePreferencesStore((s) => s.kitchenAutoPrint);
  const kitchenPaper = usePreferencesStore((s) => s.kitchenPaper);
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const defaultActorName = displayName || loginCode || "Nhân viên";

  return useMemo(
    () =>
      createCustomerBillPrintController({
        storeProfile,
        receiptAutoPrint,
        receiptPaper,
        receiptShowQr,
        canPrintKitchen: operationalPrint.canPrintKitchen,
        splitByStation: operationalPrint.splitByStation,
        stationOrder: operationalPrint.stationOrder,
        kitchenAutoPrint,
        kitchenPaper,
        defaultActorName,
        printBatch: (docs, paper) => printService.printBatch(docs, paper),
        autoPrintAfterSubmit: operationalPrint.autoPrintAfterSubmit,
        notifyInfo: (message) => {
          if (onNotify) onNotify("info", message);
          else toast.info(message);
        },
        notifyError: (message) => {
          if (onNotify) onNotify("error", message);
          else toast.error(message);
        },
      }),
    [
      storeProfile,
      receiptAutoPrint,
      receiptPaper,
      receiptShowQr,
      operationalPrint,
      kitchenAutoPrint,
      kitchenPaper,
      defaultActorName,
      onNotify,
    ],
  );
}
