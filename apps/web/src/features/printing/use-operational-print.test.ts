import { describe, expect, it, mock } from "bun:test";
import type {
  PreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import type { PrintDocument, PrintPaperSize } from "@/lib/printing/types";
import type { BoardTicket, BoardUnit } from "@/features/kds/lib/board";
import { UNASSIGNED_STATION_FILTER } from "@/lib/printing/builders/kitchen-ticket";
import {
  ALL_STATIONS_PRINTED_KEY,
  countOrderCupLabels,
  createOperationalPrintController,
  findNewlySubmittedOrderId,
  isKitchenPrintReprint,
  listOrderStations,
  recordKitchenPrintKey,
  resolveOrderTicketContext,
  resolveUnitPriceByOrderItem,
  selectOrderPrintableUnits,
  type OperationalPrintDeps,
} from "./use-operational-print";
import { formatTimeHHMM } from "@/lib/printing/builders/kitchen-ticket";

function makeSession(overrides: Partial<SalesServiceSessionResponse> = {}): SalesServiceSessionResponse {
  return {
    id: "sess-1",
    service_number: "012",
    service_mode: "DINE_IN",
    state: "ACTIVE",
    tables: [{ id: "t-1", name: "Bàn 5" }],
    checks: [
      {
        id: "chk-1",
        state: "OPEN",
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

function makeDeps(overrides: Partial<OperationalPrintDeps> = {}) {
  const printBatch = mock(async (_docs: readonly PrintDocument[], _paper?: PrintPaperSize) => {});
  const notifyInfo = mock((_msg: string) => {});
  const notifyError = mock((_msg: string) => {});

  const deps: OperationalPrintDeps = {
    canPrintKitchen: true,
    canPrintLabels: true,
    splitByStation: true,
    stationOrder: ["Quầy Cà phê", "Bếp đồ ăn"],
    kitchenAutoPrint: "kitchen",
    kitchenPaper: "80mm",
    labelPaper: "label_50x30",
    labelShowPrice: false,
    defaultActorName: "Minh",
    printBatch,
    notifyInfo,
    notifyError,
    ...overrides,
  };

  return { deps, printBatch, notifyInfo, notifyError };
}

describe("resolveUnitPriceByOrderItem & selectOrderPrintableUnits", () => {
  it("resolves unitPriceVnd from session.checks[].allocations via order.items[].committed_item_id", () => {
    const session = makeSession();
    const priceMap = resolveUnitPriceByOrderItem(session, "order-1");

    expect(priceMap.get("oi-1")).toBe(35_000);
    expect(priceMap.get("oi-2")).toBe(45_000);

    const units = selectOrderPrintableUnits(session, "order-1", { includePrice: true });
    expect(units).toHaveLength(3);
    expect(units[0]?.unitPriceVnd).toBe(35_000);
    expect(units[2]?.unitPriceVnd).toBe(45_000);
  });

  it("omits unitPriceVnd when includePrice is false", () => {
    const units = selectOrderPrintableUnits(makeSession(), "order-1", { includePrice: false });
    expect(units.every((u) => u.unitPriceVnd === null)).toBe(true);
  });
});

describe("resolveOrderTicketContext", () => {
  it("returns NEW_ORDER when session has a single order and ADD_ON for later rounds", () => {
    const single = makeSession();
    expect(resolveOrderTicketContext(single, "order-1")).toBe("NEW_ORDER");

    const multi = makeSession({
      orders: [
        { id: "order-1", items: [{ id: "oi-1", committed_item_id: "ci-1" }] },
        { id: "order-2", items: [{ id: "oi-2", committed_item_id: "ci-2" }] },
      ],
    });
    expect(resolveOrderTicketContext(multi, "order-2")).toBe("ADD_ON");
  });
});

describe("createOperationalPrintController", () => {
  describe("autoPrintAfterSubmit", () => {
    it("calls printBatch with kitchen tickets when kitchenAutoPrint is 'kitchen' and feature is ON", async () => {
      const { deps, printBatch } = makeDeps({
        kitchenAutoPrint: "kitchen",
        canPrintKitchen: true,
        splitByStation: true,
        kitchenPaper: "80mm",
      });
      const ctrl = createOperationalPrintController(deps);

      const res = await ctrl.autoPrintAfterSubmit(makeSession(), "order-1", "Lan");

      expect(res.printed).toBe(true);
      expect(res.count).toBe(2);
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("80mm");
      expect(docs).toHaveLength(2);
      expect(docs[0]?.kind).toBe("kitchen_ticket");
      expect(docs[0]?.stationName).toBe("Quầy Cà phê");
      expect(docs[1]?.stationName).toBe("Bếp đồ ăn");
    });

    it("calls printBatch with cup labels when kitchenAutoPrint is 'label' and feature is ON", async () => {
      const { deps, printBatch } = makeDeps({
        kitchenAutoPrint: "label",
        canPrintLabels: true,
        labelPaper: "label_40x30",
        labelShowPrice: true,
      });
      const ctrl = createOperationalPrintController(deps);

      const res = await ctrl.autoPrintAfterSubmit(makeSession(), "order-1", "Lan");

      expect(res.printed).toBe(true);
      expect(res.count).toBe(2); // u-1 & u-2 have print_label: true; u-3 is false
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs, paper] = printBatch.mock.calls[0]!;
      expect(paper).toBe("label_40x30");
      expect(docs).toHaveLength(2);
      expect(docs[0]?.kind).toBe("cup_label");
      const block = docs[0]?.blocks[0];
      expect(block?.type).toBe("cup-label");
      if (block?.type === "cup-label") {
        expect(block.priceText).toContain("35.000");
      }
    });

    it("is a silent no-op when kitchenAutoPrint is 'off' or the corresponding feature is OFF", async () => {
      const offCase = makeDeps({ kitchenAutoPrint: "off" });
      await createOperationalPrintController(offCase.deps).autoPrintAfterSubmit(makeSession(), "order-1");
      expect(offCase.printBatch).not.toHaveBeenCalled();
      expect(offCase.notifyInfo).not.toHaveBeenCalled();

      const kitchenFeatureOff = makeDeps({ kitchenAutoPrint: "kitchen", canPrintKitchen: false });
      await createOperationalPrintController(kitchenFeatureOff.deps).autoPrintAfterSubmit(makeSession(), "order-1");
      expect(kitchenFeatureOff.printBatch).not.toHaveBeenCalled();

      const labelFeatureOff = makeDeps({ kitchenAutoPrint: "label", canPrintLabels: false });
      await createOperationalPrintController(labelFeatureOff.deps).autoPrintAfterSubmit(makeSession(), "order-1");
      expect(labelFeatureOff.printBatch).not.toHaveBeenCalled();
    });

    it("distinguishes NEW_ORDER vs ADD_ON and includes ONLY units of submittedOrderId", async () => {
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

      const { deps, printBatch } = makeDeps({
        kitchenAutoPrint: "kitchen",
        splitByStation: false,
      });
      const ctrl = createOperationalPrintController(deps);

      await ctrl.autoPrintAfterSubmit(multiRound, "order-2", "Lan");

      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs] = printBatch.mock.calls[0]!;
      expect(docs).toHaveLength(1);
      expect(docs[0]?.title).toContain("GỌI THÊM");
      const itemsBlock = docs[0]?.blocks.find((b) => b.type === "ticket-items");
      expect(itemsBlock?.type).toBe("ticket-items");
      if (itemsBlock?.type === "ticket-items") {
        expect(itemsBlock.items).toHaveLength(1);
        expect(itemsBlock.items[0]?.itemName).toBe("Bánh mì ốp la");
      }
    });

    it("is a silent no-op on auto-print when all items skip kitchen ticket, but shows toast on manual print", async () => {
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

      const { deps, printBatch, notifyInfo } = makeDeps({ kitchenAutoPrint: "kitchen" });
      const ctrl = createOperationalPrintController(deps);

      const autoRes = await ctrl.autoPrintAfterSubmit(skippedSession, "order-1");
      expect(autoRes.printed).toBe(false);
      expect(printBatch).not.toHaveBeenCalled();
      expect(notifyInfo).not.toHaveBeenCalled();

      const manualKitchenRes = await ctrl.printOrderKitchenTickets(skippedSession, "order-1");
      expect(manualKitchenRes.printed).toBe(false);
      expect(notifyInfo).toHaveBeenCalledWith("Đơn này không có món cần in phiếu bếp");

      const manualLabelRes = await ctrl.printOrderCupLabels(skippedSession, "order-1");
      expect(manualLabelRes.printed).toBe(false);
      expect(notifyInfo).toHaveBeenCalledWith("Đơn này không có món cần in tem");
    });

    it("catches printBatch errors gracefully without throwing so submit/remake/cancel never break", async () => {
      const { deps, notifyError } = makeDeps({
        kitchenAutoPrint: "kitchen",
        printBatch: mock(async () => {
          throw new Error("Không thể mở hộp thoại in.");
        }),
      });
      const ctrl = createOperationalPrintController(deps);

      const res = await ctrl.autoPrintAfterSubmit(makeSession(), "order-1");
      expect(res.printed).toBe(false);
      expect(res.error).toContain("Không thể mở hộp thoại in");
      expect(notifyError).toHaveBeenCalledTimes(1);
    });
  });

  describe("KDS printing respects ADR-024 (no prices)", () => {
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

    it("prints KDS labels without price even when labelShowPrice is true", async () => {
      const unit2: BoardUnit = {
        ...unit,
        id: "kds-u2",
        itemName: "Cà phê sữa",
        unitNumber: 2,
        queuedAt: "2026-12-27T09:42:00Z",
      };
      const unit3: BoardUnit = {
        ...unit,
        id: "kds-u3",
        itemName: "Bánh mì",
        printLabel: false,
      };
      const multiTicket: BoardTicket = {
        serviceNumber: "015",
        serviceMode: "DINE_IN",
        tableNames: ["Bàn 3"],
        units: [unit, unit2, unit3],
      };

      const { deps, printBatch } = makeDeps({ labelShowPrice: true });
      const ctrl = createOperationalPrintController(deps);

      await ctrl.printKdsLabels(multiTicket);
      await ctrl.printSingleKdsLabel(multiTicket, unit2);

      expect(printBatch).toHaveBeenCalledTimes(2);
      const batchDocs = printBatch.mock.calls[0]?.[0] ?? [];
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

      // Single KDS label reprint keeps the unit's original 2/2 index and queuedAt timestamp
      const singleDocs = printBatch.mock.calls[1]?.[0] ?? [];
      expect(singleDocs).toHaveLength(1);
      const singleBlock = singleDocs[0]?.blocks[0];
      expect(singleBlock?.type).toBe("cup-label");
      if (singleBlock?.type === "cup-label") {
        expect(singleBlock.priceText).toBeNull();
        expect(singleBlock.indexText).toBe("2/2");
        expect(singleBlock.timeText).toBe(formatTimeHHMM(unit2.queuedAt));
      }
    });

    it("prints Remake kitchen ticket and label without price", async () => {
      const { deps, printBatch } = makeDeps({ labelShowPrice: true, kitchenAutoPrint: "kitchen" });
      const ctrl = createOperationalPrintController(deps);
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

      expect(printBatch).toHaveBeenCalledTimes(2);
      expect(printBatch.mock.calls[0]?.[0][0]?.title).toContain("LÀM LẠI");
      const labelBlock = printBatch.mock.calls[1]?.[0][0]?.blocks[0];
      expect(labelBlock?.type).toBe("cup-label");
      if (labelBlock?.type === "cup-label") {
        expect(labelBlock.isRemake).toBe(true);
        expect(labelBlock.priceText).toBeNull();
      }
    });
  });

  describe("cancellation tickets & order station helpers", () => {
    it("auto-prints cancellation ticket only when kitchenAutoPrint is 'kitchen' and feature is ON", async () => {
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
      await createOperationalPrintController(onCase.deps).autoPrintCancellationTicket(cancelInput);
      expect(onCase.printBatch).toHaveBeenCalledTimes(1);
      expect(onCase.printBatch.mock.calls[0]?.[0][0]?.title).toContain("HỦY MÓN");

      const offCase = makeDeps({ kitchenAutoPrint: "off", canPrintKitchen: true });
      await createOperationalPrintController(offCase.deps).autoPrintCancellationTicket(cancelInput);
      expect(offCase.printBatch).not.toHaveBeenCalled();

      const manualRes = await createOperationalPrintController(offCase.deps).printCancellationTicket(
        cancelInput,
      );
      expect(manualRes.printed).toBe(true);
      expect(offCase.printBatch).toHaveBeenCalledTimes(1);
    });

    it("excludes CANCELLED and WASTED units when reprinting an order while keeping active REMAKE units", async () => {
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

      const { deps, printBatch } = makeDeps({ splitByStation: true });
      const ctrl = createOperationalPrintController(deps);

      const res = await ctrl.printOrderKitchenTickets(session, "order-1", { isReprint: true });
      expect(res.printed).toBe(true);
      expect(printBatch).toHaveBeenCalledTimes(1);
      const [docs] = printBatch.mock.calls[0]!;
      // Only Bếp đồ ăn's active REMAKE remains; Quầy Cà phê's CANCELLED unit and the WASTED original are excluded.
      expect(docs).toHaveLength(1);
      expect(docs[0]?.stationName).toBe("Bếp đồ ăn");
      const itemsBlock = docs[0]?.blocks.find((b) => b.type === "ticket-items");
      expect(itemsBlock?.type).toBe("ticket-items");
      if (itemsBlock?.type === "ticket-items") {
        expect(itemsBlock.items).toHaveLength(1);
        expect(itemsBlock.items[0]?.quantity).toBe(1);
        expect(itemsBlock.items[0]?.badge).toBe("REMAKE");
      }

      // listOrderStations ignores CANCELLED/WASTED units so Quầy Cà phê is not listed.
      const stations = listOrderStations(session, "order-1", ["Quầy Cà phê", "Bếp đồ ăn"]);
      expect(stations).toEqual([{ value: "Bếp đồ ăn", label: "Bếp đồ ăn", count: 1 }]);
    });

    it("lists distinct printable stations ordered by active stations and excludes terminal units from counts", () => {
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
      expect(countOrderCupLabels(session, "order-1")).toBe(2); // excludes CANCELLED u-cancelled-label
      expect(findNewlySubmittedOrderId(new Set(["order-0"]), session)).toBe("order-1");
      // When previousOrderIds already contains every order in nextSession, return null so stale/raced responses never duplicate auto-print
      expect(findNewlySubmittedOrderId(new Set(["order-1"]), session)).toBeNull();
      // When previousOrderIds is empty/undefined, return the latest order
      expect(findNewlySubmittedOrderId(new Set(), session)).toBe("order-1");
      expect(findNewlySubmittedOrderId(undefined, session)).toBe("order-1");
    });

    it("tracks printed station keys so repeat prints are always marked as reprints", () => {
      let printed: ReadonlySet<string> = new Set();
      expect(isKitchenPrintReprint(printed, null)).toBe(false);
      expect(isKitchenPrintReprint(printed, "Quầy Cà phê")).toBe(false);

      // Printing one station marks that station (and subsequent Print All) as reprint,
      // while another unprinted station remains a first print.
      printed = recordKitchenPrintKey(printed, "Quầy Cà phê");
      expect(isKitchenPrintReprint(printed, "Quầy Cà phê")).toBe(true);
      expect(isKitchenPrintReprint(printed, "Quầy Trà")).toBe(false);
      expect(isKitchenPrintReprint(printed, null)).toBe(true);

      // Auto-print or Print All records __all__, marking every subsequent print as reprint.
      const allPrinted = recordKitchenPrintKey(new Set(), ALL_STATIONS_PRINTED_KEY);
      expect(isKitchenPrintReprint(allPrinted, null)).toBe(true);
      expect(isKitchenPrintReprint(allPrinted, "Quầy Trà")).toBe(true);
    });

    it("prints Tại chỗ wording for KDS ticket and labels when serviceMode is DINE_IN without tables", async () => {
      const { deps, printBatch } = makeDeps({
        canPrintKitchen: true,
        canPrintLabels: true,
        splitByStation: false,
      });
      const ctrl = createOperationalPrintController(deps);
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

      expect(printBatch).toHaveBeenCalledTimes(3);
      const kitchenHeader = printBatch.mock.calls[0]?.[0][0]?.blocks.find((b) => b.type === "header");
      expect(kitchenHeader?.type).toBe("header");
      if (kitchenHeader?.type === "header") {
        expect(kitchenHeader.title).toContain("TẠI CHỖ");
        expect(kitchenHeader.title).not.toContain("MANG");
      }

      for (const callIdx of [1, 2]) {
        const labelBlock = printBatch.mock.calls[callIdx]?.[0][0]?.blocks[0];
        expect(labelBlock?.type).toBe("cup-label");
        if (labelBlock?.type === "cup-label") {
          expect(labelBlock.serviceBadge).toContain("Tại chỗ");
          expect(labelBlock.serviceBadge).not.toContain("Mang");
        }
      }
    });

    it("forwards session.order_note and ticket.orderNote to kitchen ticket documents", async () => {
      const { deps, printBatch } = makeDeps();
      const ctrl = createOperationalPrintController(deps);

      await ctrl.printOrderKitchenTickets(
        makeSession({ order_note: "Bàn có em bé, ít đá" }),
        "order-1",
      );
      const orderNoteBlock = printBatch.mock.calls[0]?.[0][0]?.blocks.find((b) => b.type === "note");
      expect(orderNoteBlock).toEqual({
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
      const kdsNoteBlock = printBatch.mock.calls[1]?.[0][0]?.blocks.find((b) => b.type === "note");
      expect(kdsNoteBlock).toEqual({
        type: "note",
        title: "Ghi chú đơn",
        lines: ["Gói riêng ly trà"],
      });
    });
  });
});
