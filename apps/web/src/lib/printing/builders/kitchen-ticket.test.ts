import { describe, expect, it } from "bun:test";
import { renderPrintBatchHTML } from "../transports/browser-print";
import type {
  PrintBannerBlock,
  PrintDocument,
  PrintFooterBlock,
  PrintHeaderBlock,
  PrintMetaBlock,
  PrintTicketItemsBlock,
} from "../types";
import {
  buildKitchenTicketDocuments,
  buildSampleKitchenTicketDocuments,
  UNASSIGNED_STATION_FILTER,
  UNASSIGNED_STATION_LABEL,
  type KitchenTicketBuildInput,
  type PrintablePreparationUnit,
} from "./kitchen-ticket";

const FIXED_TIME = new Date(2026, 11, 26, 9, 45, 0);

function makeUnit(overrides: Partial<PrintablePreparationUnit> = {}): PrintablePreparationUnit {
  return {
    id: overrides.id ?? "u-1",
    itemName: overrides.itemName ?? "Cà phê sữa",
    sizeName: overrides.sizeName ?? "M",
    modifiers: overrides.modifiers ?? [],
    preparationNote: overrides.preparationNote ?? null,
    stationName: overrides.stationName !== undefined ? overrides.stationName : "Quầy Cà phê",
    skipKitchenTicket: overrides.skipKitchenTicket ?? false,
    printLabel: overrides.printLabel ?? true,
    priority: overrides.priority,
    state: overrides.state,
    unitPriceVnd: overrides.unitPriceVnd,
  };
}

function makeBaseInput(overrides: Partial<KitchenTicketBuildInput> = {}): KitchenTicketBuildInput {
  return {
    storeName: "The MAY Coffee",
    orderId: "ord-100",
    serviceNumber: 12,
    serviceMode: "DINE_IN",
    tableNames: ["Bàn 05"],
    actorName: "Nguyễn Văn An",
    occurredAt: FIXED_TIME,
    context: "NEW_ORDER",
    splitByStation: true,
    paper: "80mm",
    units: [],
    ...overrides,
  };
}

function findBlock<T extends { type: string }>(
  doc: PrintDocument,
  type: T["type"],
  predicate?: (block: T) => boolean,
): T | undefined {
  return doc.blocks.find(
    (b): b is Extract<PrintDocument["blocks"][number], T> =>
      b.type === type && (!predicate || predicate(b as T)),
  ) as T | undefined;
}

describe("buildKitchenTicketDocuments", () => {
  it("splits a 4-item order into 3 station tickets in exact stationOrder with counters 1/3, 2/3, 3/3", () => {
    const units: PrintablePreparationUnit[] = [
      makeUnit({ id: "u-1", itemName: "Cà phê sữa", stationName: "Quầy Cà phê" }),
      makeUnit({ id: "u-2", itemName: "Nước cam", stationName: "Quầy Nước ép" }),
      makeUnit({
        id: "u-3",
        itemName: "Bánh mì",
        sizeName: null,
        stationName: "Bếp đồ ăn",
        printLabel: false,
      }),
      makeUnit({ id: "u-4", itemName: "Cà phê đen", stationName: "Quầy Cà phê" }),
    ];

    const docs = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationOrder: ["Quầy Cà phê", "Quầy Nước ép", "Bếp đồ ăn"],
        units,
      }),
    );

    expect(docs).toHaveLength(3);

    expect(docs.map((d) => d.stationName)).toEqual(["Quầy Cà phê", "Quầy Nước ép", "Bếp đồ ăn"]);

    for (let i = 0; i < docs.length; i += 1) {
      const doc = docs[i]!;
      expect(doc.kind).toBe("kitchen_ticket");
      expect(doc.cutAfter).toBe(true);
      expect(doc.defaultPaper).toBe("80mm");

      const stationBanner = findBlock<PrintBannerBlock>(doc, "banner", (b) => b.tone === "station");
      expect(stationBanner).toBeDefined();
      expect(stationBanner?.counter).toBe(`${i + 1}/3`);
    }

    const coffeeItems = findBlock<PrintTicketItemsBlock>(docs[0]!, "ticket-items");
    expect(coffeeItems?.items).toHaveLength(2);
    expect(coffeeItems?.items.map((r) => r.itemName)).toEqual(["Cà phê sữa", "Cà phê đen"]);

    const coffeeFooter = findBlock<PrintFooterBlock>(docs[0]!, "footer");
    expect(coffeeFooter?.text).toBe("Tổng: 2 món");

    const juiceItems = findBlock<PrintTicketItemsBlock>(docs[1]!, "ticket-items");
    expect(juiceItems?.items).toHaveLength(1);
    expect(juiceItems?.items[0]?.itemName).toBe("Nước cam");

    const foodItems = findBlock<PrintTicketItemsBlock>(docs[2]!, "ticket-items");
    expect(foodItems?.items).toHaveLength(1);
    expect(foodItems?.items[0]?.itemName).toBe("Bánh mì");
  });

  it("returns 1 combined ticket with stationName null and no 1/1 counter when splitByStation is false", () => {
    const units: PrintablePreparationUnit[] = [
      makeUnit({ id: "u-1", itemName: "Cà phê sữa", stationName: "Quầy Cà phê" }),
      makeUnit({ id: "u-2", itemName: "Nước cam", stationName: "Quầy Nước ép" }),
      makeUnit({ id: "u-3", itemName: "Bánh mì", sizeName: null, stationName: "Bếp đồ ăn" }),
      makeUnit({ id: "u-4", itemName: "Cà phê đen", stationName: "Quầy Cà phê" }),
    ];

    const docs = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: false,
        paper: "58mm",
        units,
      }),
    );

    expect(docs).toHaveLength(1);
    const doc = docs[0]!;
    expect(doc.kind).toBe("kitchen_ticket");
    expect(doc.stationName).toBeNull();
    expect(doc.cutAfter).toBe(true);
    expect(doc.defaultPaper).toBe("58mm");

    const stationBanner = findBlock<PrintBannerBlock>(doc, "banner", (b) => b.tone === "station");
    expect(stationBanner).toBeUndefined();
    expect(JSON.stringify(doc)).not.toContain("1/1");

    const items = findBlock<PrintTicketItemsBlock>(doc, "ticket-items");
    expect(items?.items).toHaveLength(4);
    expect(findBlock<PrintFooterBlock>(doc, "footer")?.text).toBe("Tổng: 4 món");
  });

  it("consolidates identical units regardless of modifier order and separates differing notes or modifiers", () => {
    const units: PrintablePreparationUnit[] = [
      makeUnit({
        id: "u-1",
        itemName: "Trà sữa",
        sizeName: "L",
        modifiers: ["Ít đường", "Thêm trân châu"],
        preparationNote: "Ít đá thôi",
      }),
      makeUnit({
        id: "u-2",
        itemName: "Trà sữa",
        sizeName: "L",
        modifiers: ["Thêm trân châu", "Ít đường"],
        preparationNote: "  Ít đá thôi  ",
      }),
      makeUnit({
        id: "u-3",
        itemName: "Trà sữa",
        sizeName: "L",
        modifiers: ["Ít đường", "Thêm trân châu"],
        preparationNote: "Không đá",
      }),
      makeUnit({
        id: "u-4",
        itemName: "Trà sữa",
        sizeName: "L",
        modifiers: ["Ít đường"],
        preparationNote: "Ít đá thôi",
      }),
    ];

    const docs = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: false,
        units,
      }),
    );

    expect(docs).toHaveLength(1);
    const items = findBlock<PrintTicketItemsBlock>(docs[0]!, "ticket-items")?.items ?? [];
    expect(items).toHaveLength(3);

    expect(items[0]).toEqual({
      quantity: 2,
      itemName: "Trà sữa",
      sizeName: "L",
      modifiers: ["Ít đường", "Thêm trân châu"],
      note: "Ít đá thôi",
    });
    expect(items[1]).toEqual({
      quantity: 1,
      itemName: "Trà sữa",
      sizeName: "L",
      modifiers: ["Ít đường", "Thêm trân châu"],
      note: "Không đá",
    });
    expect(items[2]).toEqual({
      quantity: 1,
      itemName: "Trà sữa",
      sizeName: "L",
      modifiers: ["Ít đường"],
      note: "Ít đá thôi",
    });

    expect(findBlock<PrintFooterBlock>(docs[0]!, "footer")?.text).toBe("Tổng: 4 món");
  });

  it("excludes units with skipKitchenTicket: true and returns [] when all units are skipped", () => {
    const partial = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        units: [
          makeUnit({ id: "u-1", itemName: "Nước suối", skipKitchenTicket: true }),
          makeUnit({ id: "u-2", itemName: "Cà phê sữa", skipKitchenTicket: false }),
        ],
      }),
    );
    expect(partial).toHaveLength(1);
    const items = findBlock<PrintTicketItemsBlock>(partial[0]!, "ticket-items")?.items ?? [];
    expect(items).toHaveLength(1);
    expect(items[0]?.itemName).toBe("Cà phê sữa");

    const allSkipped = buildKitchenTicketDocuments(
      makeBaseInput({
        units: [
          makeUnit({ id: "u-1", itemName: "Nước suối", skipKitchenTicket: true }),
          makeUnit({ id: "u-2", itemName: "Bánh đóng gói", skipKitchenTicket: true }),
        ],
      }),
    );
    expect(allSkipped).toEqual([]);
  });

  it("groups unassigned units into Quầy chung and always sorts Quầy chung last", () => {
    const docs = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationOrder: ["Quầy Trà"],
        units: [
          makeUnit({ id: "u-1", itemName: "Bánh quy", stationName: null }),
          makeUnit({ id: "u-2", itemName: "Cà phê đá", stationName: "Quầy Cà phê" }),
          makeUnit({ id: "u-3", itemName: "Trà đào", stationName: "Quầy Trà" }),
          makeUnit({ id: "u-4", itemName: "Khăn lạnh", stationName: "   " }),
          makeUnit({ id: "u-5", itemName: "Bánh ngọt", stationName: "Bếp bánh" }),
        ],
      }),
    );

    // stationOrder ("Quầy Trà") first, then remaining alphabetical ("Bếp bánh", "Quầy Cà phê"), then "Quầy chung" last
    expect(docs.map((d) => d.stationName)).toEqual([
      "Quầy Trà",
      "Bếp bánh",
      "Quầy Cà phê",
      UNASSIGNED_STATION_LABEL,
    ]);

    const generalItems = findBlock<PrintTicketItemsBlock>(docs[3]!, "ticket-items")?.items ?? [];
    expect(generalItems.map((i) => i.itemName)).toEqual(["Bánh quy", "Khăn lạnh"]);
  });

  it("renders proper headers, badges, service info, meta, and reprint prefix across all contexts", () => {
    const unit = makeUnit({ id: "u-1", itemName: "Bạc xỉu" });

    // NEW_ORDER + dine-in with tables
    const newDocs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "NEW_ORDER",
        splitByStation: false,
        tableNames: ["Bàn 05"],
        units: [unit],
      }),
    );
    const newHeader = findBlock<PrintHeaderBlock>(newDocs[0]!, "header");
    expect(newHeader?.storeName).toBe("PHIẾU BẾP");
    expect(newHeader?.title).toBe("BÀN 05 · #12");
    expect(newHeader?.lines).toBeUndefined();
    const newHtml = renderPrintBatchHTML(newDocs, "80mm");
    expect(newHtml.indexOf("PHIẾU BẾP")).toBeGreaterThan(-1);
    expect(newHtml.indexOf("BÀN 05 · #12")).toBeGreaterThan(newHtml.indexOf("PHIẾU BẾP"));
    expect(newHtml).not.toContain("The MAY Coffee");
    const newMeta = findBlock<PrintMetaBlock>(newDocs[0]!, "meta");
    expect(newMeta?.items).toEqual([
      { label: "Giờ", value: "09:45" },
      { label: "NV", value: "Nguyễn Văn An" },
    ]);

    // ADD_ON + takeaway
    const addOnDocs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "ADD_ON",
        serviceMode: "TAKEAWAY",
        tableNames: [],
        splitByStation: false,
        units: [unit],
      }),
    );
    const addOnHeader = findBlock<PrintHeaderBlock>(addOnDocs[0]!, "header");
    expect(addOnHeader?.storeName).toBe("GỌI THÊM");
    expect(addOnHeader?.title).toBe("MANG VỀ · #12");
    expect(addOnHeader?.lines).toBeUndefined();
    const addOnHtml = renderPrintBatchHTML(addOnDocs, "80mm");
    expect(addOnHtml.indexOf("MANG VỀ · #12")).toBeGreaterThan(addOnHtml.indexOf("GỌI THÊM"));

    // Dine-in without tables falls back to TẠI CHỖ · #12
    const noTableDocs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "NEW_ORDER",
        serviceMode: "DINE_IN",
        tableNames: [],
        splitByStation: false,
        units: [unit],
      }),
    );
    expect(findBlock<PrintHeaderBlock>(noTableDocs[0]!, "header")?.title).toBe("TẠI CHỖ · #12");

    // REMAKE with reason and alert banner + consistent header.title + REMAKE item badge
    const remakeDocs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "REMAKE",
        reasonLabel: "Pha nhầm đường",
        splitByStation: false,
        units: [unit],
      }),
    );
    const remakeBanner = findBlock<PrintBannerBlock>(remakeDocs[0]!, "banner", (b) => b.tone === "alert");
    expect(remakeBanner?.text).toBe("★ LÀM LẠI (ƯU TIÊN)");
    const remakeHeader = findBlock<PrintHeaderBlock>(remakeDocs[0]!, "header");
    expect(remakeHeader?.storeName).toBe("");
    expect(remakeHeader?.title).toBe("BÀN 05 · #12");
    const remakeHtml = renderPrintBatchHTML(remakeDocs, "80mm");
    expect(remakeHtml.indexOf("BÀN 05 · #12")).toBeGreaterThan(
      remakeHtml.indexOf("★ LÀM LẠI (ƯU TIÊN)"),
    );
    const remakeMeta = findBlock<PrintMetaBlock>(remakeDocs[0]!, "meta");
    expect(remakeMeta?.items).toContainEqual({ label: "Lý do", value: "Pha nhầm đường" });
    const remakeItem = findBlock<PrintTicketItemsBlock>(remakeDocs[0]!, "ticket-items")?.items[0];
    expect(remakeItem?.badge).toBe("REMAKE");

    // CANCELLATION with reason and alert banner + consistent header.title + CANCELLED item badge
    const cancelDocs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "CANCELLATION",
        reasonLabel: "Khách đổi ý",
        splitByStation: false,
        units: [unit],
      }),
    );
    const cancelBanner = findBlock<PrintBannerBlock>(cancelDocs[0]!, "banner", (b) => b.tone === "alert");
    expect(cancelBanner?.text).toBe("✕ HỦY MÓN");
    const cancelHeader = findBlock<PrintHeaderBlock>(cancelDocs[0]!, "header");
    expect(cancelHeader?.storeName).toBe("");
    expect(cancelHeader?.title).toBe("BÀN 05 · #12");
    const cancelHtml = renderPrintBatchHTML(cancelDocs, "80mm");
    expect(cancelHtml.indexOf("BÀN 05 · #12")).toBeGreaterThan(cancelHtml.indexOf("✕ HỦY MÓN"));
    const cancelMeta = findBlock<PrintMetaBlock>(cancelDocs[0]!, "meta");
    expect(cancelMeta?.items).toContainEqual({ label: "Lý do", value: "Khách đổi ý" });
    const cancelItem = findBlock<PrintTicketItemsBlock>(cancelDocs[0]!, "ticket-items")?.items[0];
    expect(cancelItem?.badge).toBe("CANCELLED");

    // isReprint prefixes [IN LẠI]
    const reprintDocs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "NEW_ORDER",
        isReprint: true,
        splitByStation: false,
        units: [unit],
      }),
    );
    expect(findBlock<PrintHeaderBlock>(reprintDocs[0]!, "header")?.storeName).toBe(
      "[IN LẠI] PHIẾU BẾP",
    );
    expect(findBlock<PrintHeaderBlock>(reprintDocs[0]!, "header")?.title).toBe("BÀN 05 · #12");

    const reprintRemakeDocs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "REMAKE",
        isReprint: true,
        splitByStation: false,
        units: [unit],
      }),
    );
    expect(
      findBlock<PrintBannerBlock>(reprintRemakeDocs[0]!, "banner", (b) => b.tone === "alert")?.text,
    ).toBe("[IN LẠI] ★ LÀM LẠI (ƯU TIÊN)");
    expect(findBlock<PrintHeaderBlock>(reprintRemakeDocs[0]!, "header")?.title).toBe(
      "BÀN 05 · #12",
    );
  });

  it("supports stationFilter for named stations and unassigned sentinel", () => {
    const units: PrintablePreparationUnit[] = [
      makeUnit({ id: "u-1", itemName: "Cà phê sữa", stationName: "Quầy Cà phê" }),
      makeUnit({ id: "u-2", itemName: "Nước cam", stationName: "Quầy Nước ép" }),
      makeUnit({ id: "u-3", itemName: "Bánh quy", stationName: null }),
    ];

    const filteredNamed = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationFilter: "Quầy Nước ép",
        units,
      }),
    );
    expect(filteredNamed).toHaveLength(1);
    expect(filteredNamed[0]?.stationName).toBe("Quầy Nước ép");
    const namedBanner = findBlock<PrintBannerBlock>(
      filteredNamed[0]!,
      "banner",
      (b) => b.tone === "station",
    );
    expect(namedBanner?.counter).toBeNull();
    expect(
      findBlock<PrintTicketItemsBlock>(filteredNamed[0]!, "ticket-items")?.items.map(
        (i) => i.itemName,
      ),
    ).toEqual(["Nước cam"]);

    const filteredUnassigned = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationFilter: UNASSIGNED_STATION_FILTER,
        units,
      }),
    );
    expect(filteredUnassigned).toHaveLength(1);
    expect(filteredUnassigned[0]?.stationName).toBe(UNASSIGNED_STATION_LABEL);
    expect(
      findBlock<PrintTicketItemsBlock>(filteredUnassigned[0]!, "ticket-items")?.items.map(
        (i) => i.itemName,
      ),
    ).toEqual(["Bánh quy"]);

    const filteredMissing = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationFilter: "Quầy không tồn tại",
        units,
      }),
    );
    expect(filteredMissing).toEqual([]);

    // Display label "Quầy chung" must NOT alias __unassigned__ when filtering or partitioning
    const literalLabelUnits = [
      makeUnit({ id: "u-unassigned", itemName: "Khăn lạnh", stationName: null }),
      makeUnit({ id: "u-literal", itemName: "Cà phê đặc biệt", stationName: UNASSIGNED_STATION_LABEL }),
    ];
    const onlyUnassigned = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationFilter: UNASSIGNED_STATION_FILTER,
        units: literalLabelUnits,
      }),
    );
    expect(
      findBlock<PrintTicketItemsBlock>(onlyUnassigned[0]!, "ticket-items")?.items.map(
        (i) => i.itemName,
      ),
    ).toEqual(["Khăn lạnh"]);

    const onlyLiteral = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationFilter: UNASSIGNED_STATION_LABEL,
        units: literalLabelUnits,
      }),
    );
    expect(
      findBlock<PrintTicketItemsBlock>(onlyLiteral[0]!, "ticket-items")?.items.map(
        (i) => i.itemName,
      ),
    ).toEqual(["Cà phê đặc biệt"]);

    const splitBoth = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        units: literalLabelUnits,
      }),
    );
    expect(splitBoth).toHaveLength(2);
  });

  it("keeps REMAKE priority units distinct from normal units in NEW_ORDER context and produces JSON-serializable ASTs", () => {
    const docs = buildKitchenTicketDocuments(
      makeBaseInput({
        context: "NEW_ORDER",
        splitByStation: false,
        units: [
          makeUnit({ id: "u-1", itemName: "Cà phê sữa", priority: "NORMAL" }),
          makeUnit({ id: "u-2", itemName: "Cà phê sữa", priority: undefined }),
          makeUnit({ id: "u-3", itemName: "Cà phê sữa", priority: "REMAKE" }),
        ],
      }),
    );

    expect(JSON.parse(JSON.stringify(docs))).toEqual(docs);
    const items = findBlock<PrintTicketItemsBlock>(docs[0]!, "ticket-items")?.items ?? [];
    expect(items).toHaveLength(2);
    expect(items[0]?.quantity).toBe(2);
    expect(items[0]?.badge).toBeUndefined();
    expect(items[1]?.quantity).toBe(1);
    expect(items[1]?.badge).toBe("REMAKE");
  });

  it("includes trimmed orderNote on kitchen tickets and omits it when blank", () => {
    const withNote = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: true,
        stationOrder: ["Quầy Cà phê", "Bếp đồ ăn"],
        orderNote: "  Khách ngồi sân thượng, mang lên cùng lúc  ",
        units: [
          makeUnit({ id: "u-1", itemName: "Cà phê sữa", stationName: "Quầy Cà phê" }),
          makeUnit({ id: "u-2", itemName: "Bánh mì", stationName: "Bếp đồ ăn" }),
        ],
      }),
    );

    expect(withNote).toHaveLength(2);
    for (const doc of withNote) {
      const metaIndex = doc.blocks.findIndex((b) => b.type === "meta");
      const noteIndex = doc.blocks.findIndex((b) => b.type === "note");
      const itemsIndex = doc.blocks.findIndex((b) => b.type === "ticket-items");
      expect(noteIndex).toBeGreaterThan(metaIndex);
      expect(itemsIndex).toBeGreaterThan(noteIndex);
      expect(doc.blocks[noteIndex]).toEqual({
        type: "note",
        title: "Ghi chú đơn",
        lines: ["Khách ngồi sân thượng, mang lên cùng lúc"],
      });
    }

    const html = renderPrintBatchHTML(withNote, "80mm");
    expect(html).toContain("Ghi chú đơn");
    expect(html).toContain("Khách ngồi sân thượng, mang lên cùng lúc");

    const withoutNote = buildKitchenTicketDocuments(
      makeBaseInput({
        splitByStation: false,
        orderNote: "   ",
        units: [makeUnit({ id: "u-1", itemName: "Cà phê sữa" })],
      }),
    );
    expect(withoutNote[0]?.blocks.find((b) => b.type === "note")).toBeUndefined();
  });
});

describe("buildSampleKitchenTicketDocuments", () => {
  it("builds 2 station tickets when splitByStation is true and 1 combined ticket when false", () => {
    const splitDocs = buildSampleKitchenTicketDocuments(true, "80mm");
    expect(splitDocs).toHaveLength(2);
    expect(splitDocs[0]?.kind).toBe("kitchen_ticket");
    expect(splitDocs[0]?.defaultPaper).toBe("80mm");
    expect(
      findBlock<PrintBannerBlock>(splitDocs[0]!, "banner", (b) => b.tone === "station")?.counter,
    ).toBe("1/2");
    expect(
      findBlock<PrintBannerBlock>(splitDocs[1]!, "banner", (b) => b.tone === "station")?.counter,
    ).toBe("2/2");

    const sampleHtml = renderPrintBatchHTML(splitDocs, "80mm");
    expect(sampleHtml.indexOf("PHIẾU BẾP")).toBeGreaterThan(-1);
    expect(sampleHtml.indexOf("BÀN 05 · #12")).toBeGreaterThan(sampleHtml.indexOf("PHIẾU BẾP"));
    expect(sampleHtml).not.toContain("Open POS — In thử");
    expect(sampleHtml).not.toContain("Open POS - In thử");

    const combinedDocs = buildSampleKitchenTicketDocuments(false, "58mm");
    expect(combinedDocs).toHaveLength(1);
    expect(combinedDocs[0]?.stationName).toBeNull();
    expect(combinedDocs[0]?.defaultPaper).toBe("58mm");
  });
});
