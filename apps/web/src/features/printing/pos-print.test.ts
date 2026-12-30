import { describe, expect, it } from "bun:test";
import type {
  PreparationUnitResponse,
  SalesCompletedSaleResponse,
  SalesServiceSessionResponse,
  StoreProfileResponse,
} from "@/api/generated/models";
import type { BoardTicket, BoardUnit } from "@/features/kds/lib/board";
import { deriveDineInStatus, dineInPhase } from "@/features/pos/lib/dine-in";
import { derivePosPhase, type PosPhase } from "@/features/pos/lib/phase";
import { formatTimeHHMM, UNASSIGNED_STATION_FILTER } from "@/lib/printing/builders/kitchen-ticket";
import { createPrintService } from "@/lib/printing/service";
import type { PrintDocument, PrintOptions, PrintTransport } from "@/lib/printing/types";
import {
  ALL_STATIONS_PRINTED_KEY,
  countOrderCupLabels,
  createPosPrintController,
  deriveSessionPrintActions,
  EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE,
  EMPTY_PRE_CHECK_MESSAGE,
  EMPTY_SESSION_RECEIPT_MESSAGE,
  findNewlySubmittedOrderId,
  isKitchenPrintReprint,
  listOrderStations,
  listTicketStations,
  recordKitchenPrintKey,
  resolveOrderTicketContext,
  resolveUnitPriceByOrderItem,
  selectOrderPrintableUnits,
  type PosPrintDeps,
  type PrintNotice,
} from "./pos-print";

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
    service_number: "012",
    service_mode: "DINE_IN",
    state: "ACTIVE",
    tables: [{ id: "t-1", name: "Bàn 5" }],
    checks: [
      {
        id: "chk-1",
        state: "SETTLED",
        base_charge_vnd: 115_000,
        charge_vnd: 80_000,
        effective_received_vnd: 80_000,
        balance_vnd: 0,
        transfer_reference: "MAY000012",
        allocations: [
          {
            id: "alloc-1",
            committed_item_id: "ci-1",
            name: "Cà phê sữa",
            committed_quantity: 2,
            committed_total_vnd: 70_000,
            allocated_quantity: 2,
            amount_vnd: 70_000,
            submitted: true,
          },
          {
            id: "alloc-2",
            committed_item_id: "ci-2",
            name: "Bánh mì ốp la",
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
        submitted_at: "2026-12-27T09:15:00Z",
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
        item_name: "Cà phê sữa",
        size_name: "L",
        modifiers: [{ group_name: "Đường", option_name: "Ít đường" }],
        preparation_note: "Ít đá",
        station_name: "Quầy Cà phê",
        skip_kitchen_ticket: false,
        print_label: true,
        priority: "STANDARD",
        state: "QUEUED",
        queued_at: "2026-12-27T09:15:00Z",
      },
      {
        id: "u-2",
        order_item_id: "oi-1",
        item_name: "Cà phê sữa",
        size_name: "L",
        modifiers: [{ group_name: "Đường", option_name: "Ít đường" }],
        preparation_note: "Ít đá",
        station_name: "Quầy Cà phê",
        skip_kitchen_ticket: false,
        print_label: true,
        priority: "STANDARD",
        state: "QUEUED",
        queued_at: "2026-12-27T09:15:00Z",
      },
      {
        id: "u-3",
        order_item_id: "oi-2",
        item_name: "Bánh mì ốp la",
        size_name: "",
        modifiers: [],
        preparation_note: "",
        station_name: "Bếp đồ ăn",
        skip_kitchen_ticket: false,
        print_label: false,
        priority: "STANDARD",
        state: "QUEUED",
        queued_at: "2026-12-27T09:15:00Z",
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

interface RecordedBatch {
  docs: readonly PrintDocument[];
  options: PrintOptions;
}

function createMemoryTransport(options: { error?: Error } = {}) {
  const calls: RecordedBatch[] = [];
  const transport: PrintTransport = {
    id: "memory",
    supportedPapers: ["80mm", "58mm", "a4", "label_50x30", "label_40x30"],
    async print(doc, printOptions) {
      if (options.error) throw options.error;
      calls.push({ docs: [doc], options: printOptions });
    },
    async printBatch(docs, printOptions) {
      if (options.error) throw options.error;
      calls.push({ docs: [...docs], options: printOptions });
    },
  };
  return { transport, calls };
}

function makeDeps(overrides: Partial<PosPrintDeps> = {}) {
  const memory = createMemoryTransport();
  const notices: PrintNotice[] = [];
  const printService = createPrintService(memory.transport);
  const deps: PosPrintDeps = {
    storeProfile: STORE_PROFILE,
    canPrintKitchen: true,
    canPrintLabels: true,
    splitByStation: true,
    stationOrder: ["Quầy Cà phê", "Bếp đồ ăn"],
    kitchenAutoPrint: "kitchen",
    kitchenPaper: "80mm",
    labelPaper: "label_50x30",
    labelShowPrice: false,
    receiptAutoPrint: true,
    receiptPaper: "80mm",
    receiptShowQr: true,
    defaultActorName: "Minh",
    printService,
    onNotify: (notice) => notices.push(notice),
    ...overrides,
  };
  return { deps, calls: memory.calls, notices, printService };
}

function makeThrowingDeps(error: Error, overrides: Partial<PosPrintDeps> = {}) {
  const memory = createMemoryTransport({ error });
  const notices: PrintNotice[] = [];
  const deps: PosPrintDeps = {
    storeProfile: STORE_PROFILE,
    canPrintKitchen: true,
    canPrintLabels: true,
    splitByStation: true,
    stationOrder: ["Quầy Cà phê", "Bếp đồ ăn"],
    kitchenAutoPrint: "kitchen",
    kitchenPaper: "80mm",
    labelPaper: "label_50x30",
    labelShowPrice: false,
    receiptAutoPrint: true,
    receiptPaper: "80mm",
    receiptShowQr: true,
    defaultActorName: "Minh",
    printService: createPrintService(memory.transport),
    onNotify: (notice) => notices.push(notice),
    ...overrides,
  };
  return { deps, calls: memory.calls, notices };
}

function hasReprintBanner(doc: PrintDocument | undefined): boolean {
  return Boolean(doc?.blocks.some((b) => b.type === "banner" && b.text === "IN LẠI"));
}

function getActorMeta(doc: PrintDocument | undefined): string | undefined {
  const meta = doc?.blocks.find((b) => b.type === "meta");
  if (meta?.type !== "meta") return undefined;
  return meta.items.find((item) => item.label === "Thu ngân")?.value;
}

describe("pure print helpers", () => {
  it("resolves unit prices from allocations and selects order printable units", () => {
    const session = makeSession();
    const priceMap = resolveUnitPriceByOrderItem(session, "order-1");
    expect(priceMap.get("oi-1")).toBe(35_000);
    expect(priceMap.get("oi-2")).toBe(45_000);

    const units = selectOrderPrintableUnits(session, "order-1", { includePrice: true });
    expect(units).toHaveLength(3);
    expect(units[0]?.unitPriceVnd).toBe(35_000);
    expect(units[2]?.unitPriceVnd).toBe(45_000);

    expect(
      selectOrderPrintableUnits(session, "order-1", { includePrice: false }).every(
        (unit) => unit.unitPriceVnd === null,
      ),
    ).toBe(true);
  });

  it("distinguishes NEW_ORDER vs ADD_ON context", () => {
    expect(resolveOrderTicketContext(makeSession(), "order-1")).toBe("NEW_ORDER");
    const multi = makeSession({
      orders: [
        { id: "order-1", items: [{ id: "oi-1", committed_item_id: "ci-1" }] },
        { id: "order-2", items: [{ id: "oi-2", committed_item_id: "ci-2" }] },
      ],
    });
    expect(resolveOrderTicketContext(multi, "order-2")).toBe("ADD_ON");
  });

  it("lists distinct printable stations, counts labels, and finds newly submitted order", () => {
    const session = makeSession({
      preparation_units: [
        ...makeSession().preparation_units!,
        {
          id: "u-unassigned-active",
          order_item_id: "oi-2",
          item_name: "Trà đá",
          station_name: "",
          skip_kitchen_ticket: false,
          print_label: false,
          state: "QUEUED",
        },
        {
          id: "u-cancelled-label",
          order_item_id: "oi-2",
          item_name: "Trà chanh",
          station_name: "Quầy Nước ép",
          skip_kitchen_ticket: false,
          print_label: true,
          state: "CANCELLED",
        },
      ],
    });

    const stations = listOrderStations(session, "order-1", ["Bếp đồ ăn", "Quầy Cà phê"]);
    expect(stations.map((s) => s.value)).toEqual([
      "Bếp đồ ăn",
      "Quầy Cà phê",
      UNASSIGNED_STATION_FILTER,
    ]);
    expect(countOrderCupLabels(session, "order-1")).toBe(2);
    expect(findNewlySubmittedOrderId(new Set(["order-0"]), session)).toBe("order-1");
    expect(findNewlySubmittedOrderId(new Set(["order-1"]), session)).toBeNull();
    expect(findNewlySubmittedOrderId(new Set(), session)).toBe("order-1");
    expect(findNewlySubmittedOrderId(undefined, session)).toBe("order-1");
  });

  it("tracks printed station keys so repeat prints are marked as reprints", () => {
    let printed: ReadonlySet<string> = new Set();
    expect(isKitchenPrintReprint(printed, null)).toBe(false);
    expect(isKitchenPrintReprint(printed, "Quầy Cà phê")).toBe(false);

    printed = recordKitchenPrintKey(printed, "Quầy Cà phê");
    expect(isKitchenPrintReprint(printed, "Quầy Cà phê")).toBe(true);
    expect(isKitchenPrintReprint(printed, "Quầy Trà")).toBe(false);
    expect(isKitchenPrintReprint(printed, null)).toBe(true);

    const allPrinted = recordKitchenPrintKey(new Set(), ALL_STATIONS_PRINTED_KEY);
    expect(isKitchenPrintReprint(allPrinted, null)).toBe(true);
    expect(isKitchenPrintReprint(allPrinted, "Quầy Trà")).toBe(true);
  });

  it("lists KDS ticket stations", () => {
    const units: BoardUnit[] = [
      {
        id: "k1",
        itemName: "Trà đào",
        sizeName: null,
        modifiers: [],
        preparationNote: null,
        unitNumber: 1,
        state: "QUEUED",
        queuedAt: "2026-12-27T09:30:00Z",
        inPreparationAt: null,
        categoryName: "Trà",
        isRemake: false,
        stationName: "Quầy Trà",
        skipKitchenTicket: false,
        printLabel: false,
      },
    ];
    expect(listTicketStations(units, ["Quầy Trà"])).toEqual([
      { value: "Quầy Trà", label: "Quầy Trà", count: 1 },
    ]);
  });
});

describe("deriveSessionPrintActions", () => {
  const capabilities = { canPrintKitchen: true, canPrintLabels: true };

  function sessionWithCheck(check: SalesServiceSessionResponse["checks"][number]): SalesServiceSessionResponse {
    return makeSession({ checks: [check] });
  }

  it("enables pre-check only for a single collectible open check with positive balance and no editable draft items", () => {
    const openCheck = {
      id: "c1",
      state: "OPEN",
      balance_vnd: 45_000,
      allocations: [{ id: "a1", name: "Cà phê", allocated_quantity: 1, amount_vnd: 45_000 }],
    };
    const session = makeSession({ checks: [openCheck], draft: undefined });
    expect(deriveSessionPrintActions(session, "AWAITING_PAYMENT", capabilities)).toMatchObject({
      preCheck: true,
    });

    expect(
      deriveSessionPrintActions(
        sessionWithCheck({ ...openCheck, balance_vnd: 0 }),
        "AWAITING_PAYMENT",
        capabilities,
      ),
    ).toMatchObject({ preCheck: false });

    expect(
      deriveSessionPrintActions(
        makeSession({ checks: [openCheck, { ...openCheck, id: "c2" }] }),
        "AWAITING_PAYMENT",
        capabilities,
      ),
    ).toMatchObject({ preCheck: false });

    expect(
      deriveSessionPrintActions(
        makeSession({
          checks: [openCheck],
          draft: { state: "EDITABLE", items: [{ id: "i1", quantity: 1 }] },
        }),
        "AWAITING_PAYMENT",
        capabilities,
      ),
    ).toMatchObject({ preCheck: false });

    for (const phase of ["DRAFTING", "IN_PREPARATION", "READY_TO_CLOSE"] as const) {
      expect(deriveSessionPrintActions(session, phase, capabilities)).toMatchObject({
        preCheck: false,
      });
    }
  });

  it("enables receipt reprint only for live settled checks in post-payment phases", () => {
    const settled = { id: "c1", state: "SETTLED", balance_vnd: 0, payments: [] };
    const paid = {
      id: "c2",
      state: "OPEN",
      balance_vnd: 0,
      payments: [{ id: "p1", method: "CASH", applied_amount_vnd: 10_000 }],
    };
    const voidOnly = {
      id: "c3",
      state: "OPEN",
      balance_vnd: 0,
      payments: [{ id: "p2", method: "CASH", applied_amount_vnd: 10_000, void: true }],
    };
    const comp = {
      id: "c4",
      state: "OPEN",
      balance_vnd: 0,
      charge_adjustments: [{ id: "adj1", kind: "COMP", amount_vnd: 10_000 }],
    };
    const zeroNoSettlement = { id: "c5", state: "OPEN", balance_vnd: 0, payments: [] };
    const merged = { id: "c6", state: "SETTLED", balance_vnd: 0, merged_into_check_id: "c1" };

    for (const phase of ["AWAITING_SUBMIT", "IN_PREPARATION", "READY_TO_CLOSE"] as const) {
      expect(deriveSessionPrintActions(sessionWithCheck(settled), phase, capabilities)).toMatchObject({
        receipt: true,
      });
      expect(deriveSessionPrintActions(sessionWithCheck(paid), phase, capabilities)).toMatchObject({
        receipt: true,
      });
      expect(deriveSessionPrintActions(sessionWithCheck(comp), phase, capabilities)).toMatchObject({
        receipt: true,
      });
      expect(
        deriveSessionPrintActions(sessionWithCheck(zeroNoSettlement), phase, capabilities),
      ).toMatchObject({ receipt: false });
      expect(deriveSessionPrintActions(sessionWithCheck(voidOnly), phase, capabilities)).toMatchObject({
        receipt: false,
      });
      expect(deriveSessionPrintActions(sessionWithCheck(merged), phase, capabilities)).toMatchObject({
        receipt: false,
      });
    }

    for (const phase of ["AWAITING_PAYMENT", "DRAFTING", "NO_SESSION"] as const) {
      expect(deriveSessionPrintActions(sessionWithCheck(settled), phase, capabilities)).toMatchObject({
        receipt: false,
      });
    }
  });

  it("decides kitchen ticket and cup label availability from capabilities and submitted orders", () => {
    const withOrder = makeSession();
    const noOrders = makeSession({ orders: [] });
    expect(deriveSessionPrintActions(withOrder, "READY_TO_CLOSE", capabilities)).toMatchObject({
      kitchenTicket: true,
      cupLabel: true,
    });
    expect(
      deriveSessionPrintActions(withOrder, "READY_TO_CLOSE", {
        canPrintKitchen: true,
        canPrintLabels: false,
      }),
    ).toMatchObject({ kitchenTicket: true, cupLabel: false });
    expect(
      deriveSessionPrintActions(withOrder, "READY_TO_CLOSE", {
        canPrintKitchen: false,
        canPrintLabels: true,
      }),
    ).toMatchObject({ kitchenTicket: false, cupLabel: true });
    expect(
      deriveSessionPrintActions(noOrders, "AWAITING_PAYMENT", capabilities),
    ).toMatchObject({ kitchenTicket: false, cupLabel: false });
    expect(deriveSessionPrintActions(null, "NO_SESSION", capabilities)).toEqual({
      preCheck: false,
      receipt: false,
      kitchenTicket: false,
      cupLabel: false,
    });
  });

  it("aligns with POS and Dine-In phase derivations for 0đ settled checks", () => {
    const zeroUnsettled = makeSession({
      service_mode: "TAKEAWAY",
      checks: [{ id: "c1", state: "OPEN", balance_vnd: 0, payments: [] }],
      orders: [],
      preparation_units: [],
    });
    const takeawayPhase = derivePosPhase(zeroUnsettled);
    expect(deriveSessionPrintActions(zeroUnsettled, takeawayPhase, capabilities).receipt).toBe(false);

    const settled = makeSession({
      service_mode: "DINE_IN",
      checks: [{ id: "c1", state: "SETTLED", balance_vnd: 0, payments: [] }],
      orders: [{ id: "o1", items: [] }],
      preparation_units: [],
      draft: undefined,
    });
    const dinePhase: PosPhase = dineInPhase(deriveDineInStatus(settled));
    expect(dinePhase).toBe("READY_TO_CLOSE");
    expect(deriveSessionPrintActions(settled, dinePhase, capabilities).receipt).toBe(true);
  });
});

describe("createPosPrintController — operational printing", () => {
  it("autoPrintAfterSubmit prints kitchen tickets and emits no notice when silent", async () => {
    const { deps, calls, notices } = makeDeps({
      kitchenAutoPrint: "kitchen",
      splitByStation: true,
      kitchenPaper: "80mm",
    });
    const res = await createPosPrintController(deps).autoPrintAfterSubmit(
      makeSession(),
      "order-1",
      "Lan",
    );
    expect(res).toMatchObject({ printed: true, count: 2, kind: "kitchen" });
    expect(notices).toEqual([]);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("80mm");
    expect(calls[0]?.docs.map((d) => d.kind)).toEqual(["kitchen_ticket", "kitchen_ticket"]);
    expect(calls[0]?.docs[0]?.stationName).toBe("Quầy Cà phê");
    expect(calls[0]?.docs[1]?.stationName).toBe("Bếp đồ ăn");
  });

  it("autoPrintAfterSubmit prints cup labels when kitchenAutoPrint is label", async () => {
    const { deps, calls } = makeDeps({
      kitchenAutoPrint: "label",
      canPrintLabels: true,
      labelPaper: "label_40x30",
      labelShowPrice: true,
    });
    const res = await createPosPrintController(deps).autoPrintAfterSubmit(
      makeSession(),
      "order-1",
      "Lan",
    );
    expect(res).toMatchObject({ printed: true, count: 2, kind: "label" });
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("label_40x30");
    expect(calls[0]?.docs.every((doc) => doc.kind === "cup_label")).toBe(true);
    const block = calls[0]?.docs[0]?.blocks[0];
    expect(block?.type).toBe("cup-label");
    if (block?.type === "cup-label") {
      expect(block.priceText).toContain("35.000");
    }
  });

  it("autoPrintAfterSubmit is a silent no-op when auto-print is off or the feature is disabled", async () => {
    for (const overrides of [
      { kitchenAutoPrint: "off" as const },
      { kitchenAutoPrint: "kitchen" as const, canPrintKitchen: false },
      { kitchenAutoPrint: "label" as const, canPrintLabels: false },
    ]) {
      const { deps, calls, notices } = makeDeps(overrides);
      const res = await createPosPrintController(deps).autoPrintAfterSubmit(
        makeSession(),
        "order-1",
      );
      expect(res.printed).toBe(false);
      expect(calls).toHaveLength(0);
      expect(notices).toEqual([]);
    }
  });

  it("autoPrintAfterSubmit distinguishes ADD_ON and includes only the submitted order's units", async () => {
    const multiRound = makeSession({
      orders: [
        {
          id: "order-1",
          submitted_at: "2026-12-27T09:10:00Z",
          items: [{ id: "oi-1", committed_item_id: "ci-1" }],
        },
        {
          id: "order-2",
          submitted_at: "2026-12-27T09:25:00Z",
          items: [{ id: "oi-2", committed_item_id: "ci-2" }],
        },
      ],
    });
    const { deps, calls } = makeDeps({ kitchenAutoPrint: "kitchen", splitByStation: false });
    await createPosPrintController(deps).autoPrintAfterSubmit(multiRound, "order-2", "Lan");
    expect(calls).toHaveLength(1);
    const docs = calls[0]!.docs;
    expect(docs).toHaveLength(1);
    expect(docs[0]?.title).toContain("GỌI THÊM");
    const itemsBlock = docs[0]?.blocks.find((b) => b.type === "ticket-items");
    expect(itemsBlock?.type).toBe("ticket-items");
    if (itemsBlock?.type === "ticket-items") {
      expect(itemsBlock.items).toHaveLength(1);
      expect(itemsBlock.items[0]?.itemName).toBe("Bánh mì ốp la");
    }
  });

  it("is silent on auto-print when all items skip kitchen tickets but notifies on manual print", async () => {
    const skippedSession = makeSession({
      preparation_units: [
        {
          id: "u-skip",
          order_item_id: "oi-1",
          item_name: "Nước suối",
          skip_kitchen_ticket: true,
          print_label: false,
          state: "QUEUED",
        },
      ],
    });
    const { deps, calls, notices } = makeDeps({ kitchenAutoPrint: "kitchen" });
    const ctrl = createPosPrintController(deps);

    expect((await ctrl.autoPrintAfterSubmit(skippedSession, "order-1")).printed).toBe(false);
    expect(calls).toHaveLength(0);
    expect(notices).toEqual([]);

    expect((await ctrl.printOrderKitchenTickets(skippedSession, "order-1")).printed).toBe(false);
    expect(notices).toEqual([
      { tone: "info", message: "Đơn này không có món cần in phiếu bếp" },
    ]);

    expect((await ctrl.printOrderCupLabels(skippedSession, "order-1")).printed).toBe(false);
    expect(notices).toContainEqual({
      tone: "info",
      message: "Đơn này không có món cần in tem",
    });
  });

  it("catches print transport errors without throwing and notifies error", async () => {
    const { deps, notices } = makeThrowingDeps(new Error("Không thể mở hộp thoại in."));
    const res = await createPosPrintController(deps).autoPrintAfterSubmit(
      makeSession(),
      "order-1",
    );
    expect(res.printed).toBe(false);
    expect(res.error).toContain("Không thể mở hộp thoại in");
    expect(notices).toEqual([
      { tone: "error", message: "Không thể mở hộp thoại in." },
    ]);
  });

  it("prints KDS labels without price even when labelShowPrice is true", async () => {
    const unit: BoardUnit = {
      id: "kds-u1",
      itemName: "Trà đào",
      sizeName: "L",
      modifierSummary: "Ít đường",
      modifiers: ["Ít đường"],
      preparationNote: "Ít đá",
      unitNumber: 1,
      state: "QUEUED",
      queuedAt: "2026-12-27T09:30:00Z",
      inPreparationAt: null,
      categoryName: "Trà",
      isRemake: false,
      stationName: "Quầy Trà",
      skipKitchenTicket: false,
      printLabel: true,
    };
    const unit2: BoardUnit = {
      ...unit,
      id: "kds-u2",
      itemName: "Cà phê sữa",
      unitNumber: 2,
      queuedAt: "2026-12-27T09:42:00Z",
    };
    const unit3: BoardUnit = { ...unit, id: "kds-u3", itemName: "Bánh mì", printLabel: false };
    const multiTicket: BoardTicket = {
      serviceNumber: "015",
      serviceMode: "DINE_IN",
      tableNames: ["Bàn 3"],
      units: [unit, unit2, unit3],
    };

    const { deps, calls } = makeDeps({ labelShowPrice: true });
    const ctrl = createPosPrintController(deps);
    await ctrl.printKdsLabels(multiTicket);
    await ctrl.printSingleKdsLabel(multiTicket, unit2);

    expect(calls).toHaveLength(2);
    const batchDocs = calls[0]!.docs;
    expect(batchDocs).toHaveLength(2);
    const firstBlock = batchDocs[0]?.blocks[0];
    const secondBlock = batchDocs[1]?.blocks[0];
    expect(firstBlock?.type).toBe("cup-label");
    expect(secondBlock?.type).toBe("cup-label");
    if (firstBlock?.type === "cup-label" && secondBlock?.type === "cup-label") {
      expect(firstBlock.priceText).toBeNull();
      expect(firstBlock.indexText).toBe("1/2");
      expect(firstBlock.timeText).toBe(formatTimeHHMM(unit.queuedAt));
      expect(secondBlock.priceText).toBeNull();
      expect(secondBlock.indexText).toBe("2/2");
      expect(secondBlock.timeText).toBe(formatTimeHHMM(unit2.queuedAt));
    }

    const singleDocs = calls[1]!.docs;
    expect(singleDocs).toHaveLength(1);
    const singleBlock = singleDocs[0]?.blocks[0];
    expect(singleBlock?.type).toBe("cup-label");
    if (singleBlock?.type === "cup-label") {
      expect(singleBlock.priceText).toBeNull();
      expect(singleBlock.indexText).toBe("2/2");
      expect(singleBlock.timeText).toBe(formatTimeHHMM(unit2.queuedAt));
    }
  });

  it("prints remake kitchen tickets and labels without price", async () => {
    const { deps, calls } = makeDeps({ labelShowPrice: true, kitchenAutoPrint: "kitchen" });
    const ctrl = createPosPrintController(deps);
    const remade: PreparationUnitResponse = {
      id: "remake-1",
      item_name: "Cà phê sữa",
      size_name: "M",
      modifiers: [{ option_name: "Ít đường" }],
      station_name: "Quầy Cà phê",
      skip_kitchen_ticket: false,
      print_label: true,
      priority: "REMAKE",
    };

    await ctrl.autoPrintAfterRemake(remade, {
      serviceNumber: "015",
      serviceMode: "DINE_IN",
      tableNames: ["Bàn 3"],
      reasonLabel: "Lỗi pha chế",
    });
    await ctrl.printRemakeDocuments(
      remade,
      { serviceNumber: "015", serviceMode: "DINE_IN", tableNames: ["Bàn 3"] },
      { kind: "label" },
    );

    expect(calls).toHaveLength(2);
    expect(calls[0]?.docs[0]?.title).toContain("LÀM LẠI");
    const labelBlock = calls[1]?.docs[0]?.blocks[0];
    expect(labelBlock?.type).toBe("cup-label");
    if (labelBlock?.type === "cup-label") {
      expect(labelBlock.isRemake).toBe(true);
      expect(labelBlock.priceText).toBeNull();
    }
  });

  it("auto-prints cancellation tickets only when kitchenAutoPrint is kitchen and feature is on", async () => {
    const cancelUnit = {
      id: "u-cancel",
      itemName: "Cà phê sữa",
      sizeName: "L",
      modifiers: ["Ít đường"],
      preparationNote: null,
      stationName: "Quầy Cà phê",
      skipKitchenTicket: false,
      printLabel: true,
      state: "CANCELLED",
      unitPriceVnd: null,
    };
    const cancelInput = {
      serviceNumber: "012",
      serviceMode: "DINE_IN" as const,
      tableNames: ["Bàn 5"],
      reasonLabel: "Khách yêu cầu",
      units: [cancelUnit],
    };

    const onCase = makeDeps({ kitchenAutoPrint: "kitchen", canPrintKitchen: true });
    await createPosPrintController(onCase.deps).autoPrintCancellationTicket(cancelInput);
    expect(onCase.calls).toHaveLength(1);
    expect(onCase.calls[0]?.docs[0]?.title).toContain("HỦY MÓN");

    const offCase = makeDeps({ kitchenAutoPrint: "off", canPrintKitchen: true });
    await createPosPrintController(offCase.deps).autoPrintCancellationTicket(cancelInput);
    expect(offCase.calls).toHaveLength(0);

    const manualRes = await createPosPrintController(offCase.deps).printCancellationTicket(
      cancelInput,
    );
    expect(manualRes.printed).toBe(true);
    expect(offCase.calls).toHaveLength(1);
  });

  it("excludes CANCELLED and WASTED units when reprinting while keeping active REMAKE units", async () => {
    const session = makeSession({
      preparation_units: [
        {
          id: "u-cancelled",
          order_item_id: "oi-1",
          item_name: "Cà phê sữa",
          size_name: "L",
          station_name: "Quầy Cà phê",
          skip_kitchen_ticket: false,
          print_label: true,
          priority: "STANDARD",
          state: "CANCELLED",
        },
        {
          id: "u-wasted",
          order_item_id: "oi-2",
          item_name: "Bánh mì ốp la",
          station_name: "Bếp đồ ăn",
          skip_kitchen_ticket: false,
          print_label: false,
          priority: "STANDARD",
          state: "WASTED",
        },
        {
          id: "u-remake",
          order_item_id: "oi-2",
          item_name: "Bánh mì ốp la",
          station_name: "Bếp đồ ăn",
          skip_kitchen_ticket: false,
          print_label: false,
          priority: "REMAKE",
          state: "QUEUED",
        },
      ],
    });

    const { deps, calls } = makeDeps({ splitByStation: true });
    const ctrl = createPosPrintController(deps);
    const res = await ctrl.printOrderKitchenTickets(session, "order-1", { isReprint: true });
    expect(res.printed).toBe(true);
    expect(calls).toHaveLength(1);
    const docs = calls[0]!.docs;
    expect(docs).toHaveLength(1);
    expect(docs[0]?.stationName).toBe("Bếp đồ ăn");
    const itemsBlock = docs[0]?.blocks.find((b) => b.type === "ticket-items");
    expect(itemsBlock?.type).toBe("ticket-items");
    if (itemsBlock?.type === "ticket-items") {
      expect(itemsBlock.items).toHaveLength(1);
      expect(itemsBlock.items[0]?.quantity).toBe(1);
      expect(itemsBlock.items[0]?.badge).toBe("REMAKE");
    }
    expect(listOrderStations(session, "order-1", ["Quầy Cà phê", "Bếp đồ ăn"])).toEqual([
      { value: "Bếp đồ ăn", label: "Bếp đồ ăn", count: 1 },
    ]);
  });

  it("prints Tại chỗ wording for KDS tickets and labels when DINE_IN has no tables", async () => {
    const { deps, calls } = makeDeps({
      canPrintKitchen: true,
      canPrintLabels: true,
      splitByStation: false,
    });
    const ctrl = createPosPrintController(deps);
    const boardTicket = {
      serviceNumber: "019",
      serviceMode: "DINE_IN" as const,
      tableNames: [],
      units: [
        {
          id: "u-kds-1",
          itemName: "Trà sen vàng",
          sizeName: "L",
          modifierSummary: null,
          modifiers: [],
          preparationNote: null,
          unitNumber: 1,
          state: "QUEUED" as const,
          queuedAt: "2026-12-27T10:00:00Z",
          inPreparationAt: null,
          categoryName: "Trà",
          isRemake: false,
          stationName: "Quầy Trà",
          skipKitchenTicket: false,
          printLabel: true,
        },
      ],
    };

    await ctrl.printKdsTicket(boardTicket);
    await ctrl.printKdsLabels(boardTicket);
    await ctrl.printSingleKdsLabel(boardTicket, boardTicket.units[0]!);

    expect(calls).toHaveLength(3);
    const kitchenHeader = calls[0]?.docs[0]?.blocks.find((b) => b.type === "header");
    expect(kitchenHeader?.type).toBe("header");
    if (kitchenHeader?.type === "header") {
      expect(kitchenHeader.title).toContain("TẠI CHỖ");
      expect(kitchenHeader.title).not.toContain("MANG");
    }
    for (const callIdx of [1, 2]) {
      const labelBlock = calls[callIdx]?.docs[0]?.blocks[0];
      expect(labelBlock?.type).toBe("cup-label");
      if (labelBlock?.type === "cup-label") {
        expect(labelBlock.serviceBadge).toContain("Tại chỗ");
        expect(labelBlock.serviceBadge).not.toContain("Mang");
      }
    }
  });

  it("forwards order notes to kitchen tickets", async () => {
    const { deps, calls } = makeDeps();
    const ctrl = createPosPrintController(deps);
    await ctrl.printOrderKitchenTickets(
      makeSession({ order_note: "Bàn có em bé, ít đá" }),
      "order-1",
    );
    const noteBlock = calls[0]?.docs[0]?.blocks.find((b) => b.type === "note");
    expect(noteBlock).toEqual({
      type: "note",
      title: "Ghi chú đơn",
      lines: ["Bàn có em bé, ít đá"],
    });

    const boardTicket: BoardTicket = {
      serviceNumber: "S009",
      serviceMode: "TAKEAWAY",
      tableNames: [],
      orderNote: "Gói riêng ly trà",
      units: [
        {
          id: "u-kds-note",
          itemName: "Trà đào",
          sizeName: "M",
          modifierSummary: null,
          modifiers: [],
          preparationNote: null,
          unitNumber: 1,
          state: "QUEUED" as const,
          queuedAt: "2026-12-27T10:00:00Z",
          inPreparationAt: null,
          categoryName: "Trà",
          isRemake: false,
          stationName: "Quầy Trà",
          skipKitchenTicket: false,
          printLabel: false,
        },
      ],
    };
    await ctrl.printKdsTicket(boardTicket);
    expect(calls[1]?.docs[0]?.blocks.find((b) => b.type === "note")).toEqual({
      type: "note",
      title: "Ghi chú đơn",
      lines: ["Gói riêng ly trà"],
    });
  });
});

describe("createPosPrintController — customer bills", () => {
  it("printPreCheck prints selected check with QR at receiptPaper", async () => {
    const { deps, calls, notices } = makeDeps({ receiptPaper: "58mm", receiptShowQr: true });
    const ctrl = createPosPrintController(deps);
    const res = await ctrl.printPreCheck(makeOpenDineInSession(), { checkId: "chk-open-2" });
    expect(res).toEqual({ printed: true, count: 1 });
    expect(notices).toEqual([]);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("58mm");
    const docs = calls[0]!.docs;
    expect(docs).toHaveLength(1);
    expect(docs[0]?.kind).toBe("pre_check");
    expect(docs[0]?.id).toContain("chk-open-2");
    expect(docs[0]?.blocks.some((b) => b.type === "qr")).toBe(true);
    expect(getActorMeta(docs[0])).toBe("Minh");
  });

  it("printPreCheck notifies info and skips transport when nothing is due", async () => {
    const { deps, calls, notices } = makeDeps();
    const res = await createPosPrintController(deps).printPreCheck(makeSession());
    expect(res).toEqual({ printed: false, count: 0, empty: true });
    expect(calls).toHaveLength(0);
    expect(notices).toEqual([{ tone: "info", message: EMPTY_PRE_CHECK_MESSAGE }]);
  });

  it("printPreCheck catches transport errors without throwing", async () => {
    const { deps, notices } = makeThrowingDeps(new Error("Máy in mất kết nối"));
    const res = await createPosPrintController(deps).printPreCheck(makeOpenDineInSession());
    expect(res).toEqual({ printed: false, count: 0, error: "Máy in mất kết nối" });
    expect(notices).toEqual([{ tone: "error", message: "Máy in mất kết nối" }]);
  });

  it("printSessionReceipt prints only the requested check and respects isReprint", async () => {
    const { deps, calls } = makeDeps({ receiptPaper: "80mm" });
    const res = await createPosPrintController(deps).printSessionReceipt(
      makeMultiCheckSettledSession(),
      { checkId: "chk-settled-2", isReprint: true },
    );
    expect(res).toEqual({ printed: true, count: 1 });
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("80mm");
    const docs = calls[0]!.docs;
    expect(docs).toHaveLength(1);
    expect(docs[0]?.kind).toBe("payment_receipt");
    expect(docs[0]?.id).toContain("chk-settled-2");
    expect(hasReprintBanner(docs[0])).toBe(true);
  });

  it("printSessionReceipt notifies info when no settled check exists", async () => {
    const { deps, calls, notices } = makeDeps();
    const res = await createPosPrintController(deps).printSessionReceipt(makeOpenDineInSession());
    expect(res).toEqual({ printed: false, count: 0, empty: true });
    expect(calls).toHaveLength(0);
    expect(notices).toEqual([{ tone: "info", message: EMPTY_SESSION_RECEIPT_MESSAGE }]);
  });

  it("printSessionReceipt rejects a 0đ non-settled check with no valid payment or comp settlement", async () => {
    const zeroCheckSession = makeSession({
      checks: [
        {
          id: "chk-zero",
          state: "OPEN",
          charge_vnd: 0,
          base_charge_vnd: 50_000,
          balance_vnd: 0,
          allocations: [
            {
              id: "alloc-1",
              name: "Cà phê",
              allocated_quantity: 1,
              amount_vnd: 50_000,
              submitted: true,
            },
          ],
          payments: [{ id: "pay-void", method: "CASH", applied_amount_vnd: 50_000, void: true }],
        },
      ],
    });
    const { deps, calls, notices } = makeDeps();
    const res = await createPosPrintController(deps).printSessionReceipt(zeroCheckSession);
    expect(res).toEqual({ printed: false, count: 0, empty: true });
    expect(calls).toHaveLength(0);
    expect(notices).toEqual([{ tone: "info", message: EMPTY_SESSION_RECEIPT_MESSAGE }]);
  });

  it("printSessionReceipt catches non-Error rejections with fallback message", async () => {
    const memory = createMemoryTransport();
    const transport: PrintTransport = {
      ...memory.transport,
      async printBatch() {
        throw "unknown";
      },
    };
    const { deps, notices } = makeDeps({ printService: createPrintService(transport) });
    const res = await createPosPrintController(deps).printSessionReceipt(makeSession());
    expect(res.printed).toBe(false);
    expect(res.count).toBe(0);
    expect(res.error).toBe("Không thể in. Vui lòng kiểm tra máy in và thử lại.");
    expect(notices).toEqual([{ tone: "error", message: res.error! }]);
  });

  it("printCompletedSaleReceipt always marks reprint and preserves original cashier name", async () => {
    const { deps, calls } = makeDeps({
      receiptPaper: "80mm",
      defaultActorName: "Quản lý A",
    });
    const res = await createPosPrintController(deps).printCompletedSaleReceipt(makeCompletedSale());
    expect(res).toEqual({ printed: true, count: 1 });
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("80mm");
    const docs = calls[0]!.docs;
    expect(docs).toHaveLength(1);
    expect(docs[0]?.kind).toBe("payment_receipt");
    expect(hasReprintBanner(docs[0])).toBe(true);
    expect(getActorMeta(docs[0])).toBe("Trần Thị Thu");
  });

  it("printCompletedSaleReceipt falls back to default actor and handles empty/error cases", async () => {
    const fallback = makeDeps({ defaultActorName: "Quản lý A" });
    await createPosPrintController(fallback.deps).printCompletedSaleReceipt(
      makeCompletedSale({ completed_by_display_name: "" }),
    );
    expect(getActorMeta(fallback.calls[0]?.docs[0])).toBe("Quản lý A");

    const empty = makeDeps();
    const emptyRes = await createPosPrintController(empty.deps).printCompletedSaleReceipt(
      makeCompletedSale({ checks: [] }),
    );
    expect(emptyRes).toEqual({ printed: false, count: 0, empty: true });
    expect(empty.calls).toHaveLength(0);
    expect(empty.notices).toEqual([{ tone: "info", message: EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE }]);

    const failing = makeThrowingDeps(new Error("Print dialog failed"));
    const errorRes = await createPosPrintController(failing.deps).printCompletedSaleReceipt(
      makeCompletedSale(),
    );
    expect(errorRes).toEqual({ printed: false, count: 0, error: "Print dialog failed" });
    expect(failing.notices).toEqual([{ tone: "error", message: "Print dialog failed" }]);
  });

  it("autoPrintAfterPayment — DINE_IN prints only the requested settled receipt", async () => {
    const { deps, calls } = makeDeps({
      receiptAutoPrint: true,
      receiptPaper: "58mm",
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "58mm",
    });
    const outcome = await createPosPrintController(deps).autoPrintAfterPayment({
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
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("58mm");
    const docs = calls[0]!.docs;
    expect(docs).toHaveLength(1);
    expect(docs[0]?.kind).toBe("payment_receipt");
    expect(docs[0]?.id).toContain("chk-settled-2");
    expect(hasReprintBanner(docs[0])).toBe(false);
    expect(getActorMeta(docs[0])).toBe("Lan");
  });

  it("autoPrintAfterPayment — DINE_IN returns all-false for empty/off and catches errors", async () => {
    const empty = makeDeps({ receiptAutoPrint: true });
    const emptyOutcome = await createPosPrintController(empty.deps).autoPrintAfterPayment({
      session: makeOpenDineInSession(),
      serviceMode: "DINE_IN",
    });
    expect(emptyOutcome).toEqual({
      printedReceipt: false,
      printedKitchen: false,
      printedLabels: false,
    });
    expect(empty.calls).toHaveLength(0);

    const off = makeDeps({ receiptAutoPrint: false, kitchenAutoPrint: "kitchen" });
    const offOutcome = await createPosPrintController(off.deps).autoPrintAfterPayment({
      session: makeMultiCheckSettledSession(),
      serviceMode: "DINE_IN",
      checkId: "chk-settled-1",
      submittedOrderId: "order-1",
      submitSucceeded: true,
    });
    expect(offOutcome).toEqual({
      printedReceipt: false,
      printedKitchen: false,
      printedLabels: false,
    });
    expect(off.calls).toHaveLength(0);

    const failing = makeThrowingDeps(new Error("Printer jammed"), { receiptAutoPrint: true });
    const errorOutcome = await createPosPrintController(failing.deps).autoPrintAfterPayment({
      session: makeMultiCheckSettledSession(),
      serviceMode: "DINE_IN",
      checkId: "chk-settled-1",
    });
    expect(errorOutcome).toEqual({
      printedReceipt: false,
      printedKitchen: false,
      printedLabels: false,
      error: "Printer jammed",
    });
    expect(failing.notices).toEqual([{ tone: "error", message: "Printer jammed" }]);
  });

  it("autoPrintAfterPayment — TAKEAWAY batches [receipt, ...kitchen] in ONE transport batch on 80mm", async () => {
    const { deps, calls } = makeDeps({
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
      canPrintKitchen: true,
      splitByStation: true,
      stationOrder: ["Bếp đồ ăn", "Quầy Cà phê"],
    });
    const outcome = await createPosPrintController(deps).autoPrintAfterPayment({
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
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("80mm");
    const docs = calls[0]!.docs;
    expect(docs).toHaveLength(3);
    expect(docs[0]?.kind).toBe("payment_receipt");
    expect(hasReprintBanner(docs[0])).toBe(false);
    expect(getActorMeta(docs[0])).toBe("Lan");
    expect(docs[1]?.kind).toBe("kitchen_ticket");
    expect(docs[1]?.stationName).toBe("Bếp đồ ăn");
    expect(docs[2]?.kind).toBe("kitchen_ticket");
    expect(docs[2]?.stationName).toBe("Quầy Cà phê");
    const kMeta = docs[1]?.blocks.find((b) => b.type === "meta");
    expect(kMeta?.type).toBe("meta");
    if (kMeta?.type === "meta") {
      expect(kMeta.items.find((item) => item.label === "NV")?.value).toBe("Lan");
    }
  });

  it("autoPrintAfterPayment — TAKEAWAY batches on 58mm and respects ADD_ON & terminal exclusion", async () => {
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
    const { deps, calls } = makeDeps({
      receiptAutoPrint: true,
      receiptPaper: "58mm",
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "58mm",
      splitByStation: false,
    });
    const outcome = await createPosPrintController(deps).autoPrintAfterPayment({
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
    expect(calls).toHaveLength(1);
    expect(calls[0]?.options.paper).toBe("58mm");
    const docs = calls[0]!.docs;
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

  it("autoPrintAfterPayment — TAKEAWAY falls back to receipt-only when kitchen is skipped, mismatched, off, or submit failed", async () => {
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
    const skipped = makeDeps({
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
    });
    expect(
      await createPosPrintController(skipped.deps).autoPrintAfterPayment({
        session: skippedSession,
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      }),
    ).toEqual({ printedReceipt: true, printedKitchen: false, printedLabels: false });
    expect(skipped.calls[0]?.docs.map((d) => d.kind)).toEqual(["payment_receipt"]);

    const mismatch = makeDeps({
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "58mm",
    });
    expect(
      await createPosPrintController(mismatch.deps).autoPrintAfterPayment({
        session: makeSession(),
        serviceMode: "TAKEAWAY",
        submittedOrderId: "order-1",
        submitSucceeded: true,
      }),
    ).toEqual({ printedReceipt: true, printedKitchen: false, printedLabels: false });
    expect(mismatch.calls[0]?.docs.map((d) => d.kind)).toEqual(["payment_receipt"]);

    for (const override of [
      { kitchenAutoPrint: "label" as const },
      { kitchenAutoPrint: "off" as const },
      { kitchenAutoPrint: "kitchen" as const, canPrintKitchen: false },
      { kitchenAutoPrint: "kitchen" as const, kitchenPaper: "80mm" as const, receiptPaper: "80mm" as const },
    ]) {
      const failedOrMode = makeDeps({ receiptAutoPrint: true, ...override });
      const input =
        override.kitchenAutoPrint === "kitchen" && override.canPrintKitchen === false
          ? {
              session: makeSession(),
              serviceMode: "TAKEAWAY" as const,
              submittedOrderId: "order-1",
              submitSucceeded: true,
            }
          : override.kitchenAutoPrint === "label"
            ? {
                session: makeSession(),
                serviceMode: "TAKEAWAY" as const,
                submittedOrderId: "order-1",
                submitSucceeded: true,
              }
            : override.kitchenAutoPrint === "off"
              ? {
                  session: makeSession(),
                  serviceMode: "TAKEAWAY" as const,
                  submittedOrderId: "order-1",
                  submitSucceeded: true,
                }
              : {
                  session: makeSession(),
                  serviceMode: "TAKEAWAY" as const,
                  submittedOrderId: "order-1",
                  submitSucceeded: false,
                };
      const outcome = await createPosPrintController(failedOrMode.deps).autoPrintAfterPayment(input);
      expect(outcome).toEqual({
        printedReceipt: true,
        printedKitchen: false,
        printedLabels: false,
      });
      expect(failedOrMode.calls).toHaveLength(1);
      expect(failedOrMode.calls[0]?.docs).toHaveLength(1);
      expect(failedOrMode.calls[0]?.docs[0]?.kind).toBe("payment_receipt");
    }
  });

  it("autoPrintAfterPayment — TAKEAWAY does not print an empty batch", async () => {
    const emptySession = makeOpenDineInSession();
    emptySession.service_mode = "TAKEAWAY";
    emptySession.preparation_units = [];
    const { deps, calls } = makeDeps({
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
    });
    const outcome = await createPosPrintController(deps).autoPrintAfterPayment({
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
    expect(calls).toHaveLength(0);
  });

  it("autoPrintAfterPayment — TAKEAWAY catches batch errors without throwing", async () => {
    const failing = makeThrowingDeps(new Error("Hết giấy in"), {
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
    });
    const outcome = await createPosPrintController(failing.deps).autoPrintAfterPayment({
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
    expect(failing.notices).toEqual([{ tone: "error", message: "Hết giấy in" }]);
  });

  it("autoPrintAfterPayment — receiptAutoPrint off delegates to internal kitchen/label auto-print", async () => {
    const kitchen = makeDeps({ receiptAutoPrint: false, kitchenAutoPrint: "kitchen" });
    const kitchenOutcome = await createPosPrintController(kitchen.deps).autoPrintAfterPayment({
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
    expect(kitchen.calls).toHaveLength(1);
    expect(kitchen.calls[0]?.docs.every((d) => d.kind === "kitchen_ticket")).toBe(true);

    const label = makeDeps({
      receiptAutoPrint: false,
      kitchenAutoPrint: "label",
      canPrintLabels: true,
    });
    const labelOutcome = await createPosPrintController(label.deps).autoPrintAfterPayment({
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
    expect(label.calls).toHaveLength(1);
    expect(label.calls[0]?.docs.every((d) => d.kind === "cup_label")).toBe(true);

    const noSubmit = makeDeps({ receiptAutoPrint: false });
    const noSubmitOutcome = await createPosPrintController(noSubmit.deps).autoPrintAfterPayment({
      session: makeSession(),
      serviceMode: "TAKEAWAY",
      submittedOrderId: "order-1",
      submitSucceeded: false,
    });
    expect(noSubmitOutcome).toEqual({
      printedReceipt: false,
      printedKitchen: false,
      printedLabels: false,
    });
    expect(noSubmit.calls).toHaveLength(0);
  });

  it("autoPrintAfterPayment — receipt-only error path does not throw", async () => {
    const failing = makeThrowingDeps(new Error("Cổng in lỗi"), {
      receiptAutoPrint: true,
      kitchenAutoPrint: "label",
    });
    const outcome = await createPosPrintController(failing.deps).autoPrintAfterPayment({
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
    expect(failing.notices).toEqual([{ tone: "error", message: "Cổng in lỗi" }]);
  });
});
