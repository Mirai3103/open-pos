import { describe, expect, it, mock } from "bun:test";
import type {
  SalesCompletedSaleResponse,
  SalesServiceSessionResponse,
  StoreProfileResponse,
} from "@/api/generated/models";
import type { PrintDocument, PrintPaperSize } from "@/lib/printing/types";
import type { OperationalPrintResult } from "./use-operational-print";
import {
  createCustomerBillPrintController,
  EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE,
  EMPTY_PRE_CHECK_MESSAGE,
  EMPTY_SESSION_RECEIPT_MESSAGE,
  type CustomerBillPrintDeps,
} from "./use-customer-bill-print";

const STORE_PROFILE: StoreProfileResponse = {
  store_name: "The MAY Coffee",
  address: "123 Nguyễn Huệ, Q.1",
  hotline: "0909 123 456",
  transfer_prefix: "MAY",
  wifi_info: "TheMAY_Guest / 12345678",
  receipt_footer: "Hẹn gặp lại quý khách!",
  vietqr: {
    bank_bin: "970436",
    bank_short_name: "VCB",
    account_number: "0123456789",
    account_name: "CONG TY THE MAY",
  },
};

function makeSession(
  overrides: Partial<SalesServiceSessionResponse> = {},
): SalesServiceSessionResponse {
  return {
    id: "sess-1",
    service_number: "042",
    service_mode: "TAKEAWAY",
    state: "ACTIVE",
    tables: [],
    checks: [
      {
        id: "chk-1",
        state: "SETTLED",
        base_charge_vnd: 80_000,
        charge_vnd: 80_000,
        effective_received_vnd: 80_000,
        balance_vnd: 0,
        transfer_reference: "MAY000042",
        allocations: [
          {
            id: "alloc-1",
            committed_item_id: "ci-1",
            name: "Cà phê sữa đá",
            size_name: "L",
            committed_quantity: 1,
            committed_total_vnd: 45_000,
            allocated_quantity: 1,
            amount_vnd: 45_000,
            submitted: true,
          },
          {
            id: "alloc-2",
            committed_item_id: "ci-2",
            name: "Bánh mì ốp la",
            committed_quantity: 1,
            committed_total_vnd: 35_000,
            allocated_quantity: 1,
            amount_vnd: 35_000,
            submitted: true,
          },
        ],
        payments: [
          {
            id: "pay-1",
            method: "CASH",
            applied_amount_vnd: 80_000,
            cash_tendered_vnd: 100_000,
            change_due_vnd: 20_000,
            received_at: "2026-12-27T09:20:00Z",
          },
        ],
      },
    ],
    orders: [
      {
        id: "order-1",
        submitted_at: "2026-12-27T09:20:00Z",
        items: [
          { id: "oi-1", committed_item_id: "ci-1" },
          { id: "oi-2", committed_item_id: "ci-2" },
        ],
      },
    ],
    preparation_units: [
      {
        id: "u-1",
        order_item_id: "oi-1",
        item_name: "Cà phê sữa đá",
        size_name: "L",
        station_name: "Quầy Cà phê",
        skip_kitchen_ticket: false,
        print_label: true,
        priority: "STANDARD",
        state: "QUEUED",
      },
      {
        id: "u-2",
        order_item_id: "oi-2",
        item_name: "Bánh mì ốp la",
        station_name: "Bếp đồ ăn",
        skip_kitchen_ticket: false,
        print_label: false,
        priority: "STANDARD",
        state: "QUEUED",
      },
    ],
    ...overrides,
  };
}

function makeOpenDineInSession(): SalesServiceSessionResponse {
  return makeSession({
    service_mode: "DINE_IN",
    tables: [{ id: "t-1", name: "Bàn 5" }],
    checks: [
      {
        id: "chk-open-1",
        state: "OPEN",
        base_charge_vnd: 45_000,
        charge_vnd: 45_000,
        effective_received_vnd: 0,
        balance_vnd: 45_000,
        transfer_reference: "MAY000042A",
        allocations: [
          {
            id: "alloc-1",
            committed_item_id: "ci-1",
            name: "Cà phê sữa đá",
            committed_quantity: 1,
            committed_total_vnd: 45_000,
            allocated_quantity: 1,
            amount_vnd: 45_000,
            submitted: true,
          },
        ],
      },
      {
        id: "chk-open-2",
        state: "OPEN",
        base_charge_vnd: 35_000,
        charge_vnd: 35_000,
        effective_received_vnd: 0,
        balance_vnd: 35_000,
        transfer_reference: "MAY000042B",
        allocations: [
          {
            id: "alloc-2",
            committed_item_id: "ci-2",
            name: "Bánh mì ốp la",
            committed_quantity: 1,
            committed_total_vnd: 35_000,
            allocated_quantity: 1,
            amount_vnd: 35_000,
            submitted: true,
          },
        ],
      },
    ],
  });
}

function makeMultiCheckSettledSession(): SalesServiceSessionResponse {
  return makeSession({
    service_mode: "DINE_IN",
    tables: [{ id: "t-1", name: "Bàn 5" }],
    checks: [
      {
        id: "chk-settled-1",
        state: "SETTLED",
        base_charge_vnd: 45_000,
        charge_vnd: 45_000,
        effective_received_vnd: 45_000,
        balance_vnd: 0,
        allocations: [
          {
            id: "alloc-1",
            committed_item_id: "ci-1",
            name: "Cà phê sữa đá",
            committed_quantity: 1,
            committed_total_vnd: 45_000,
            allocated_quantity: 1,
            amount_vnd: 45_000,
            submitted: true,
          },
        ],
        payments: [
          {
            id: "pay-1",
            method: "CASH",
            applied_amount_vnd: 45_000,
            cash_tendered_vnd: 50_000,
            change_due_vnd: 5_000,
            received_at: "2026-12-27T09:15:00Z",
          },
        ],
      },
      {
        id: "chk-settled-2",
        state: "SETTLED",
        base_charge_vnd: 35_000,
        charge_vnd: 35_000,
        effective_received_vnd: 35_000,
        balance_vnd: 0,
        allocations: [
          {
            id: "alloc-2",
            committed_item_id: "ci-2",
            name: "Bánh mì ốp la",
            committed_quantity: 1,
            committed_total_vnd: 35_000,
            allocated_quantity: 1,
            amount_vnd: 35_000,
            submitted: true,
          },
        ],
        payments: [
          {
            id: "pay-2",
            method: "MANUAL_QR",
            applied_amount_vnd: 35_000,
            received_at: "2026-12-27T09:20:00Z",
          },
        ],
      },
    ],
  });
}

function makeCompletedSale(
  overrides: Partial<SalesCompletedSaleResponse> = {},
): SalesCompletedSaleResponse {
  return {
    id: "sale-1",
    service_number: "042",
    service_mode: "DINE_IN",
    table_names: ["Bàn 5"],
    completed_at: "2026-12-27T09:30:00Z",
    completed_by_display_name: "Trần Thị Thu",
    checks: [
      {
        id: "chk-1",
        state: "SETTLED",
        base_charge_vnd: 45_000,
        charge_vnd: 45_000,
        effective_received_vnd: 45_000,
        balance_vnd: 0,
        allocations: [
          {
            id: "alloc-1",
            name: "Cà phê sữa đá",
            committed_quantity: 1,
            committed_total_vnd: 45_000,
            allocated_quantity: 1,
            amount_vnd: 45_000,
          },
        ],
        payments: [
          {
            id: "pay-1",
            method: "CASH",
            applied_amount_vnd: 45_000,
            cash_tendered_vnd: 50_000,
            change_due_vnd: 5_000,
            received_at: "2026-12-27T09:25:00Z",
          },
        ],
      },
    ],
    ...overrides,
  };
}

function makeDeps(overrides: Partial<CustomerBillPrintDeps> = {}) {
  const printBatch = mock(async (_docs: readonly PrintDocument[], _paper?: PrintPaperSize) => {});
  const autoPrintAfterSubmit = mock(
    async (
      _session: SalesServiceSessionResponse,
      _submittedOrderId: string,
      _actorName?: string | null,
    ): Promise<OperationalPrintResult> => ({ printed: true, count: 1, kind: "kitchen" }),
  );
  const notifyInfo = mock((_msg: string) => {});
  const notifyError = mock((_msg: string) => {});

  const deps: CustomerBillPrintDeps = {
    storeProfile: STORE_PROFILE,
    receiptAutoPrint: true,
    receiptPaper: "80mm",
    receiptShowQr: true,
    canPrintKitchen: true,
    splitByStation: true,
    stationOrder: ["Quầy Cà phê", "Bếp đồ ăn"],
    kitchenAutoPrint: "kitchen",
    kitchenPaper: "80mm",
    defaultActorName: "Minh",
    printBatch,
    autoPrintAfterSubmit,
    notifyInfo,
    notifyError,
    ...overrides,
  };

  return { deps, printBatch, autoPrintAfterSubmit, notifyInfo, notifyError };
}

function hasReprintBanner(doc: PrintDocument | undefined): boolean {
  return Boolean(doc?.blocks.some((b) => b.type === "banner" && b.text === "IN LẠI"));
}

function getActorMeta(doc: PrintDocument | undefined): string | undefined {
  const meta = doc?.blocks.find((b) => b.type === "meta");
  if (meta?.type !== "meta") return undefined;
  return meta.items.find((item) => item.label === "Thu ngân")?.value;
}

describe("createCustomerBillPrintController", () => {
  describe("manual print methods", () => {
    it("printPreCheck prints selected check with QR at receiptPaper", async () => {
      const { deps, printBatch, notifyInfo } = makeDeps({
        receiptPaper: "58mm",
        receiptShowQr: true,
      });
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printPreCheck(makeOpenDineInSession(), { checkId: "chk-open-2" });

      expect(res).toEqual({ printed: true, count: 1 });
      expect(notifyInfo).not.toHaveBeenCalled();
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("58mm");
      expect(docs).toHaveLength(1);
      expect(docs[0]?.kind).toBe("pre_check");
      expect(docs[0]?.id).toContain("chk-open-2");
      expect(docs[0]?.blocks.some((b) => b.type === "qr")).toBe(true);
      expect(getActorMeta(docs[0])).toBe("Minh");
    });

    it("printPreCheck notifies info and skips printBatch when nothing is due", async () => {
      const { deps, printBatch, notifyInfo } = makeDeps();
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printPreCheck(makeSession()); // check is already SETTLED (balance 0)

      expect(res).toEqual({ printed: false, count: 0, empty: true });
      expect(printBatch).not.toHaveBeenCalled();
      expect(notifyInfo).toHaveBeenCalledWith(EMPTY_PRE_CHECK_MESSAGE);
    });

    it("printPreCheck catches transport errors without throwing", async () => {
      const { deps, notifyError } = makeDeps({
        printBatch: mock(async () => {
          throw new Error("Máy in mất kết nối");
        }),
      });
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printPreCheck(makeOpenDineInSession());

      expect(res).toEqual({ printed: false, count: 0, error: "Máy in mất kết nối" });
      expect(notifyError).toHaveBeenCalledWith("Máy in mất kết nối");
    });

    it("printSessionReceipt prints only requested check and respects isReprint", async () => {
      const { deps, printBatch } = makeDeps({ receiptPaper: "80mm" });
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printSessionReceipt(makeMultiCheckSettledSession(), {
        checkId: "chk-settled-2",
        isReprint: true,
      });

      expect(res).toEqual({ printed: true, count: 1 });
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("80mm");
      expect(docs).toHaveLength(1);
      expect(docs[0]?.kind).toBe("payment_receipt");
      expect(docs[0]?.id).toContain("chk-settled-2");
      expect(hasReprintBanner(docs[0])).toBe(true);
    });

    it("printSessionReceipt notifies info and skips printBatch when session has no settled checks", async () => {
      const { deps, printBatch, notifyInfo } = makeDeps();
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printSessionReceipt(makeOpenDineInSession());

      expect(res).toEqual({ printed: false, count: 0, empty: true });
      expect(printBatch).not.toHaveBeenCalled();
      expect(notifyInfo).toHaveBeenCalledWith(EMPTY_SESSION_RECEIPT_MESSAGE);
    });

    it("printSessionReceipt catches non-Error rejections with fallback message", async () => {
      const { deps, notifyError } = makeDeps({
        printBatch: mock(async () => {
          throw "unknown";
        }),
      });
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printSessionReceipt(makeSession());

      expect(res.printed).toBe(false);
      expect(res.count).toBe(0);
      expect(res.error).toBe("Không thể in. Vui lòng kiểm tra máy in và thử lại.");
      expect(notifyError).toHaveBeenCalledWith(res.error!);
    });

    it("printCompletedSaleReceipt always marks reprint and preserves original cashier name", async () => {
      const { deps, printBatch } = makeDeps({ receiptPaper: "80mm", defaultActorName: "Quản lý A" });
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printCompletedSaleReceipt(makeCompletedSale());

      expect(res).toEqual({ printed: true, count: 1 });
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("80mm");
      expect(docs).toHaveLength(1);
      expect(docs[0]?.kind).toBe("payment_receipt");
      expect(hasReprintBanner(docs[0])).toBe(true);
      expect(getActorMeta(docs[0])).toBe("Trần Thị Thu");
    });

    it("printCompletedSaleReceipt falls back to defaultActorName when completed_by_display_name is empty", async () => {
      const { deps, printBatch } = makeDeps({ defaultActorName: "Quản lý A" });
      const ctrl = createCustomerBillPrintController(deps);

      await ctrl.printCompletedSaleReceipt(makeCompletedSale({ completed_by_display_name: "" }));

      const [docs] = printBatch.mock.calls[0]!;
      expect(getActorMeta(docs[0])).toBe("Quản lý A");
    });

    it("printCompletedSaleReceipt notifies info when sale has no checks", async () => {
      const { deps, printBatch, notifyInfo } = makeDeps();
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printCompletedSaleReceipt(makeCompletedSale({ checks: [] }));

      expect(res).toEqual({ printed: false, count: 0, empty: true });
      expect(printBatch).not.toHaveBeenCalled();
      expect(notifyInfo).toHaveBeenCalledWith(EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE);
    });

    it("printCompletedSaleReceipt catches transport errors without throwing", async () => {
      const { deps, notifyError } = makeDeps({
        printBatch: mock(async () => {
          throw new Error("Print dialog failed");
        }),
      });
      const ctrl = createCustomerBillPrintController(deps);

      const res = await ctrl.printCompletedSaleReceipt(makeCompletedSale());

      expect(res).toEqual({ printed: false, count: 0, error: "Print dialog failed" });
      expect(notifyError).toHaveBeenCalledWith("Print dialog failed");
    });
  });

  describe("autoPrintAfterPayment — DINE_IN", () => {
    it("prints only the requested settled check receipt when receiptAutoPrint is true", async () => {
      const { deps, printBatch, autoPrintAfterSubmit } = makeDeps({
        receiptAutoPrint: true,
        receiptPaper: "58mm",
        kitchenAutoPrint: "kitchen",
        kitchenPaper: "58mm",
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeMultiCheckSettledSession(),
        serviceMode: "DINE_IN",
        checkId: "chk-settled-2",
        submittedOrderId: "order-1",
        submitSucceeded: true,
        actorName: "Lan",
      });

      expect(outcome).toEqual({
        printedReceipt: true,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("58mm");
      expect(docs).toHaveLength(1);
      expect(docs[0]?.kind).toBe("payment_receipt");
      expect(docs[0]?.id).toContain("chk-settled-2");
      expect(hasReprintBanner(docs[0])).toBe(false);
      expect(getActorMeta(docs[0])).toBe("Lan");
    });

    it("returns all-false without calling printBatch when receiptDocs is empty", async () => {
      const { deps, printBatch } = makeDeps({ receiptAutoPrint: true });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeOpenDineInSession(),
        serviceMode: "DINE_IN",
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(printBatch).not.toHaveBeenCalled();
    });

    it("catches printBatch errors and reports error without throwing", async () => {
      const { deps, notifyError } = makeDeps({
        receiptAutoPrint: true,
        printBatch: mock(async () => {
          throw new Error("Printer jammed");
        }),
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeMultiCheckSettledSession(),
        serviceMode: "DINE_IN",
        checkId: "chk-settled-1",
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
        error: "Printer jammed",
      });
      expect(notifyError).toHaveBeenCalledWith("Printer jammed");
    });

    it("is a silent no-op when receiptAutoPrint is false", async () => {
      const { deps, printBatch, autoPrintAfterSubmit } = makeDeps({
        receiptAutoPrint: false,
        kitchenAutoPrint: "kitchen",
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeMultiCheckSettledSession(),
        serviceMode: "DINE_IN",
        checkId: "chk-settled-1",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(printBatch).not.toHaveBeenCalled();
      expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
    });
  });

  describe("autoPrintAfterPayment — TAKEAWAY", () => {
    it("batches [receipt, ...kitchen] in ONE printBatch on 80mm when kitchenAutoPrint is 'kitchen' and papers match", async () => {
      const { deps, printBatch, autoPrintAfterSubmit } = makeDeps({
        receiptAutoPrint: true,
        receiptPaper: "80mm",
        kitchenAutoPrint: "kitchen",
        kitchenPaper: "80mm",
        canPrintKitchen: true,
        splitByStation: true,
        stationOrder: ["Bếp đồ ăn", "Quầy Cà phê"],
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
        actorName: "Lan",
      });

      expect(outcome).toEqual({
        printedReceipt: true,
        printedKitchen: true,
        printedLabels: false,
      });
      expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("80mm");
      expect(docs).toHaveLength(3);
      expect(docs[0]?.kind).toBe("payment_receipt");
      expect(hasReprintBanner(docs[0])).toBe(false);
      expect(getActorMeta(docs[0])).toBe("Lan");
      expect(docs[1]?.kind).toBe("kitchen_ticket");
      expect(docs[1]?.stationName).toBe("Bếp đồ ăn");
      expect(docs[2]?.kind).toBe("kitchen_ticket");
      expect(docs[2]?.stationName).toBe("Quầy Cà phê");
      expect(getActorMeta(docs[1])).toBeUndefined();
      const kMeta = docs[1]?.blocks.find((b) => b.type === "meta");
      expect(kMeta?.type).toBe("meta");
      if (kMeta?.type === "meta") {
        expect(kMeta.items.find((item) => item.label === "NV")?.value).toBe("Lan");
      }
    });

    it("batches [receipt, ...kitchen] in ONE printBatch on 58mm and respects ADD_ON & terminal exclusion", async () => {
      const multiRoundSession = makeSession({
        orders: [
          {
            id: "order-1",
            submitted_at: "2026-12-27T09:05:00Z",
            items: [{ id: "oi-1", committed_item_id: "ci-1" }],
          },
          {
            id: "order-2",
            submitted_at: "2026-12-27T09:20:00Z",
            items: [{ id: "oi-2", committed_item_id: "ci-2" }],
          },
        ],
        preparation_units: [
          {
            id: "u-old",
            order_item_id: "oi-1",
            item_name: "Cà phê sữa đá",
            station_name: "Quầy Cà phê",
            skip_kitchen_ticket: false,
            print_label: true,
            state: "QUEUED",
          },
          {
            id: "u-cancelled",
            order_item_id: "oi-2",
            item_name: "Trà đào",
            station_name: "Quầy Trà",
            skip_kitchen_ticket: false,
            print_label: true,
            state: "CANCELLED",
          },
          {
            id: "u-new",
            order_item_id: "oi-2",
            item_name: "Bánh mì ốp la",
            station_name: "Bếp đồ ăn",
            skip_kitchen_ticket: false,
            print_label: false,
            state: "QUEUED",
          },
        ],
      });

      const { deps, printBatch } = makeDeps({
        receiptAutoPrint: true,
        receiptPaper: "58mm",
        kitchenAutoPrint: "kitchen",
        kitchenPaper: "58mm",
        splitByStation: false,
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: multiRoundSession,
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-2",
        submitSucceeded: true,
      });

      expect(outcome).toEqual({
        printedReceipt: true,
        printedKitchen: true,
        printedLabels: false,
      });
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("58mm");
      expect(docs).toHaveLength(2);
      expect(docs[0]?.kind).toBe("payment_receipt");
      expect(docs[1]?.kind).toBe("kitchen_ticket");
      expect(docs[1]?.title).toContain("GỌI THÊM");
      expect(docs[1]?.title).not.toContain("IN LẠI");
      const itemsBlock = docs[1]?.blocks.find((b) => b.type === "ticket-items");
      expect(itemsBlock?.type).toBe("ticket-items");
      if (itemsBlock?.type === "ticket-items") {
        expect(itemsBlock.items).toHaveLength(1);
        expect(itemsBlock.items[0]?.itemName).toBe("Bánh mì ốp la");
      }
    });

    it("prints [receipt] only and reports printedKitchen: false when all items have skip_kitchen_ticket: true", async () => {
      const skippedSession = makeSession({
        preparation_units: [
          {
            id: "u-skip-1",
            order_item_id: "oi-1",
            item_name: "Nước suối",
            skip_kitchen_ticket: true,
            print_label: false,
            state: "QUEUED",
          },
        ],
      });
      const { deps, printBatch } = makeDeps({
        receiptAutoPrint: true,
        receiptPaper: "80mm",
        kitchenAutoPrint: "kitchen",
        kitchenPaper: "80mm",
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: skippedSession,
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });

      expect(outcome).toEqual({
        printedReceipt: true,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs] = printBatch.mock.calls[0]!;
      expect(docs).toHaveLength(1);
      expect(docs[0]?.kind).toBe("payment_receipt");
    });

    it("does not call printBatch in single-batch branch when both receipt and kitchen docs are empty", async () => {
      const emptySession = makeOpenDineInSession();
      emptySession.service_mode = "TAKEAWAY";
      emptySession.preparation_units = [];
      const { deps, printBatch } = makeDeps({
        receiptAutoPrint: true,
        receiptPaper: "80mm",
        kitchenAutoPrint: "kitchen",
        kitchenPaper: "80mm",
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: emptySession,
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(printBatch).not.toHaveBeenCalled();
    });

    it("catches errors in single-batch printBatch without throwing", async () => {
      const { deps, notifyError } = makeDeps({
        receiptAutoPrint: true,
        receiptPaper: "80mm",
        kitchenAutoPrint: "kitchen",
        kitchenPaper: "80mm",
        printBatch: mock(async () => {
          throw new Error("Hết giấy in");
        }),
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
        error: "Hết giấy in",
      });
      expect(notifyError).toHaveBeenCalledWith("Hết giấy in");
    });

    it("prints receipt only when receiptPaper !== kitchenPaper", async () => {
      const { deps, printBatch, autoPrintAfterSubmit } = makeDeps({
        receiptAutoPrint: true,
        receiptPaper: "80mm",
        kitchenAutoPrint: "kitchen",
        kitchenPaper: "58mm",
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });

      expect(outcome).toEqual({
        printedReceipt: true,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("80mm");
      expect(docs).toHaveLength(1);
      expect(docs[0]?.kind).toBe("payment_receipt");
    });

    it("prints receipt only when kitchenAutoPrint is 'label', 'off', or canPrintKitchen is false", async () => {
      for (const override of [
        { kitchenAutoPrint: "label" as const },
        { kitchenAutoPrint: "off" as const },
        { kitchenAutoPrint: "kitchen" as const, canPrintKitchen: false },
      ]) {
        const { deps, printBatch, autoPrintAfterSubmit } = makeDeps({
          receiptAutoPrint: true,
          receiptPaper: "80mm",
          kitchenPaper: "80mm",
          ...override,
        });
        const ctrl = createCustomerBillPrintController(deps);

        const outcome = await ctrl.autoPrintAfterPayment({
          session: makeSession(),
          serviceMode: "TAKEAWAY",
          submittedOrderId: "order-1",
          submitSucceeded: true,
        });

        expect(outcome).toEqual({
          printedReceipt: true,
          printedKitchen: false,
          printedLabels: false,
        });
        expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
        expect(printBatch).toHaveBeenCalledTimes(1);
        expect(printBatch.mock.calls[0]?.[0]).toHaveLength(1);
        expect(printBatch.mock.calls[0]?.[0][0]?.kind).toBe("payment_receipt");
      }
    });

    it("still prints receipt when submitSucceeded is false or submittedOrderId is missing", async () => {
      for (const inputOverride of [
        { submitSucceeded: false, submittedOrderId: "order-1" },
        { submitSucceeded: true, submittedOrderId: null },
        { submitSucceeded: true, submittedOrderId: undefined },
      ]) {
        const { deps, printBatch, autoPrintAfterSubmit } = makeDeps({
          receiptAutoPrint: true,
          receiptPaper: "80mm",
          kitchenAutoPrint: "kitchen",
          kitchenPaper: "80mm",
        });
        const ctrl = createCustomerBillPrintController(deps);

        const outcome = await ctrl.autoPrintAfterPayment({
          session: makeSession(),
          serviceMode: "TAKEAWAY",
          ...inputOverride,
        });

        expect(outcome).toEqual({
          printedReceipt: true,
          printedKitchen: false,
          printedLabels: false,
        });
        expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
        expect(printBatch).toHaveBeenCalledTimes(1);
        expect(printBatch.mock.calls[0]?.[0]).toHaveLength(1);
        expect(printBatch.mock.calls[0]?.[0][0]?.kind).toBe("payment_receipt");
      }
    });

    it("returns all-false when ineligible for batching and no settled check exists", async () => {
      const { deps, printBatch } = makeDeps({
        receiptAutoPrint: true,
        kitchenAutoPrint: "label",
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeOpenDineInSession(),
        serviceMode: "TAKEAWAY",
        submitSucceeded: false,
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(printBatch).not.toHaveBeenCalled();
    });

    it("catches printBatch errors in receipt-only fallback without throwing", async () => {
      const { deps, notifyError } = makeDeps({
        receiptAutoPrint: true,
        kitchenAutoPrint: "label",
        printBatch: mock(async () => {
          throw new Error("Cổng in lỗi");
        }),
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
        error: "Cổng in lỗi",
      });
      expect(notifyError).toHaveBeenCalledWith("Cổng in lỗi");
    });

    it("delegates to Spec 1 autoPrintAfterSubmit when receiptAutoPrint is false and submit succeeded", async () => {
      const kitchenAutoPrintAfterSubmit = mock(
        async (
          _session: SalesServiceSessionResponse,
          _submittedOrderId: string,
          _actorName?: string | null,
        ): Promise<OperationalPrintResult> => ({ printed: true, count: 2, kind: "kitchen" }),
      );
      const kitchenDeps = makeDeps({
        receiptAutoPrint: false,
        autoPrintAfterSubmit: kitchenAutoPrintAfterSubmit,
      });
      const kitchenOutcome = await createCustomerBillPrintController(
        kitchenDeps.deps,
      ).autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
        actorName: "Lan",
      });
      expect(kitchenOutcome).toEqual({
        printedReceipt: false,
        printedKitchen: true,
        printedLabels: false,
      });
      expect(kitchenAutoPrintAfterSubmit).toHaveBeenCalledTimes(1);
      expect(kitchenAutoPrintAfterSubmit.mock.calls[0]?.[1]).toBe("order-1");
      expect(kitchenAutoPrintAfterSubmit.mock.calls[0]?.[2]).toBe("Lan");
      expect(kitchenDeps.printBatch).not.toHaveBeenCalled();

      const labelDeps = makeDeps({
        receiptAutoPrint: false,
        autoPrintAfterSubmit: mock(async () => ({ printed: true, count: 2, kind: "label" as const })),
      });
      const labelOutcome = await createCustomerBillPrintController(
        labelDeps.deps,
      ).autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });
      expect(labelOutcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: true,
      });

      const errorDeps = makeDeps({
        receiptAutoPrint: false,
        autoPrintAfterSubmit: mock(async () => ({
          printed: false,
          count: 0,
          kind: "kitchen" as const,
          error: "Không thể in",
        })),
      });
      const errorOutcome = await createCustomerBillPrintController(
        errorDeps.deps,
      ).autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      });
      expect(errorOutcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
        error: "Không thể in",
      });
    });

    it("is a no-op when receiptAutoPrint is false and submit did not succeed", async () => {
      const { deps, printBatch, autoPrintAfterSubmit } = makeDeps({
        receiptAutoPrint: false,
      });
      const ctrl = createCustomerBillPrintController(deps);

      const outcome = await ctrl.autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: false,
      });

      expect(outcome).toEqual({
        printedReceipt: false,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(printBatch).not.toHaveBeenCalled();
      expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
    });
  });
});
