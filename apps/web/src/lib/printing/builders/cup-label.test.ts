import { describe, expect, it } from "bun:test";
import { formatVND } from "@/lib/utils";
import type { PrintCupLabelBlock, PrintDocument } from "../types";
import {
  buildCupLabelDocuments,
  buildSampleCupLabelDocuments,
  type CupLabelBuildInput,
  type PrintablePreparationUnit,
} from "./cup-label";

const FIXED_TIME = new Date(2026, 11, 26, 14, 5, 0);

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
    state: overrides.state ?? "QUEUED",
    unitPriceVnd: overrides.unitPriceVnd !== undefined ? overrides.unitPriceVnd : 35_000,
    occurredAt: overrides.occurredAt,
  };
}

function makeBaseInput(overrides: Partial<CupLabelBuildInput> = {}): CupLabelBuildInput {
  return {
    orderId: "ord-200",
    serviceNumber: 18,
    serviceMode: "DINE_IN",
    tableNames: ["Bàn 05"],
    occurredAt: FIXED_TIME,
    paper: "label_50x30",
    showPrice: false,
    units: [],
    ...overrides,
  };
}

function getCupLabelBlock(doc: PrintDocument): PrintCupLabelBlock {
  const block = doc.blocks.find((b): b is PrintCupLabelBlock => b.type === "cup-label");
  if (!block) {
    throw new Error(`Expected cup-label block in document "${doc.id}"`);
  }
  return block;
}

describe("buildCupLabelDocuments", () => {
  it("emits 1 PrintDocument per eligible unit (never consolidating identical cups) numbered 1/3, 2/3, 3/3", () => {
    const units: PrintablePreparationUnit[] = [
      makeUnit({
        id: "u-1",
        itemName: "Cà phê sữa",
        sizeName: "M",
        modifiers: ["Ít đường", "Nhiều sữa"],
        preparationNote: "Ít đá",
        printLabel: true,
      }),
      makeUnit({
        id: "u-2",
        itemName: "Cà phê sữa",
        sizeName: "M",
        modifiers: ["Ít đường", "Nhiều sữa"],
        preparationNote: "Ít đá",
        printLabel: true,
      }),
      makeUnit({
        id: "u-3",
        itemName: "Nước cam",
        sizeName: "L",
        modifiers: [],
        stationName: "Quầy Nước ép",
        printLabel: true,
      }),
      makeUnit({
        id: "u-4",
        itemName: "Bánh mì",
        sizeName: null,
        stationName: "Bếp đồ ăn",
        printLabel: false,
      }),
    ];

    const docs = buildCupLabelDocuments(makeBaseInput({ units }));

    expect(docs).toHaveLength(3);

    for (let i = 0; i < docs.length; i += 1) {
      const doc = docs[i]!;
      expect(doc.kind).toBe("cup_label");
      expect(doc.cutAfter).toBe(true);
      expect(doc.defaultPaper).toBe("label_50x30");
      const block = getCupLabelBlock(doc);
      expect(block.indexText).toBe(`${i + 1}/3`);
      expect(block.serviceBadge).toBe("#18 · Bàn 05");
      expect(block.timeText).toBe("14:05");
    }

    const first = getCupLabelBlock(docs[0]!);
    expect(first.itemName).toBe("Cà phê sữa");
    expect(first.sizeName).toBe("M");
    expect(first.modifiersText).toBe("Ít đường, Nhiều sữa");
    expect(first.note).toBe("Ít đá");
    expect(first.priceText).toBeNull();
    expect(first.isRemake).toBe(false);

    const third = getCupLabelBlock(docs[2]!);
    expect(third.itemName).toBe("Nước cam");
    expect(third.modifiersText).toBeNull();
    expect(third.note).toBeNull();
    expect(docs[2]?.stationName).toBe("Quầy Nước ép");
  });

  it("skips CANCELLED and WASTED units by default and returns [] when none eligible", () => {
    const mixed = buildCupLabelDocuments(
      makeBaseInput({
        units: [
          makeUnit({ id: "u-1", itemName: "Trà đào", state: "CANCELLED" }),
          makeUnit({ id: "u-2", itemName: "Trà vải", state: "WASTED" }),
          makeUnit({ id: "u-3", itemName: "Matcha latte", state: "IN_PROGRESS" }),
        ],
      }),
    );

    expect(mixed).toHaveLength(1);
    const block = getCupLabelBlock(mixed[0]!);
    expect(block.itemName).toBe("Matcha latte");
    expect(block.indexText).toBe("1/1");

    const noneEligible = buildCupLabelDocuments(
      makeBaseInput({
        units: [
          makeUnit({ id: "u-1", state: "CANCELLED" }),
          makeUnit({ id: "u-2", state: "WASTED" }),
          makeUnit({ id: "u-3", printLabel: false, state: "QUEUED" }),
        ],
      }),
    );
    expect(noneEligible).toEqual([]);

    const includedTerminals = buildCupLabelDocuments(
      makeBaseInput({
        includeTerminalStates: true,
        units: [
          makeUnit({ id: "u-1", itemName: "Trà đào", state: "CANCELLED" }),
          makeUnit({ id: "u-2", itemName: "Trà vải", state: "WASTED" }),
        ],
      }),
    );
    expect(includedTerminals).toHaveLength(2);
    expect(getCupLabelBlock(includedTerminals[0]!).indexText).toBe("1/2");
    expect(getCupLabelBlock(includedTerminals[1]!).indexText).toBe("2/2");
  });

  it("shows formatted whole VND price only when showPrice is true and unitPriceVnd is present", () => {
    const units = [
      makeUnit({ id: "u-1", itemName: "Bạc xỉu", unitPriceVnd: 39_000 }),
      makeUnit({ id: "u-2", itemName: "Trà sen", unitPriceVnd: null }),
    ];

    const withPrice = buildCupLabelDocuments(makeBaseInput({ showPrice: true, units }));
    expect(getCupLabelBlock(withPrice[0]!).priceText).toBe(formatVND(39_000));
    expect(getCupLabelBlock(withPrice[1]!).priceText).toBeNull();

    const withoutPrice = buildCupLabelDocuments(makeBaseInput({ showPrice: false, units }));
    expect(getCupLabelBlock(withoutPrice[0]!).priceText).toBeNull();
    expect(getCupLabelBlock(withoutPrice[1]!).priceText).toBeNull();
  });

  it("sets isRemake true on REMAKE priority units and formats service badges for takeaway and tableless dine-in", () => {
    const remakeTakeaway = buildCupLabelDocuments(
      makeBaseInput({
        serviceMode: "TAKEAWAY",
        tableNames: [],
        paper: "label_40x30",
        units: [
          makeUnit({ id: "u-1", itemName: "Americano", priority: "REMAKE" }),
          makeUnit({ id: "u-2", itemName: "Latte", priority: "NORMAL" }),
        ],
      }),
    );

    expect(remakeTakeaway).toHaveLength(2);
    expect(remakeTakeaway[0]?.defaultPaper).toBe("label_40x30");
    expect(getCupLabelBlock(remakeTakeaway[0]!).serviceBadge).toBe("#18 · Mang về");
    expect(getCupLabelBlock(remakeTakeaway[0]!).isRemake).toBe(true);
    expect(getCupLabelBlock(remakeTakeaway[1]!).isRemake).toBe(false);

    const dineInNoTables = buildCupLabelDocuments(
      makeBaseInput({
        serviceMode: "DINE_IN",
        tableNames: [],
        units: [makeUnit({ id: "u-1" })],
      }),
    );
    expect(getCupLabelBlock(dineInNoTables[0]!).serviceBadge).toBe("#18 · Tại chỗ");
  });

  it("preserves original k/N index and per-unit occurredAt when filtering to a single targetUnitId", () => {
    const t1 = new Date(2026, 11, 27, 9, 10, 0);
    const t2 = new Date(2026, 11, 27, 9, 25, 0);
    const t3 = new Date(2026, 11, 27, 9, 30, 0);

    const single = buildCupLabelDocuments(
      makeBaseInput({
        occurredAt: t1,
        targetUnitId: "u-2",
        units: [
          makeUnit({ id: "u-1", itemName: "Cà phê đen", occurredAt: t1 }),
          makeUnit({ id: "u-2", itemName: "Trà đào", occurredAt: t2 }),
          makeUnit({ id: "u-skip", itemName: "Bánh mì", printLabel: false }),
          makeUnit({ id: "u-3", itemName: "Nước cam", occurredAt: t3 }),
        ],
      }),
    );

    expect(single).toHaveLength(1);
    const block = getCupLabelBlock(single[0]!);
    expect(block.itemName).toBe("Trà đào");
    expect(block.indexText).toBe("2/3");
    expect(block.timeText).toBe("09:25");
  });
});

describe("buildSampleCupLabelDocuments", () => {
  it("builds 2 sample cup labels numbered 1/2 and 2/2 respecting paper size and showPrice", () => {
    const withPrice = buildSampleCupLabelDocuments("label_50x30", true);
    expect(withPrice).toHaveLength(2);
    expect(withPrice[0]?.kind).toBe("cup_label");
    expect(withPrice[0]?.defaultPaper).toBe("label_50x30");
    expect(getCupLabelBlock(withPrice[0]!).indexText).toBe("1/2");
    expect(getCupLabelBlock(withPrice[1]!).indexText).toBe("2/2");
    expect(getCupLabelBlock(withPrice[0]!).priceText).not.toBeNull();

    const withoutPrice = buildSampleCupLabelDocuments("label_40x30", false);
    expect(withoutPrice).toHaveLength(2);
    expect(withoutPrice[0]?.defaultPaper).toBe("label_40x30");
    expect(getCupLabelBlock(withoutPrice[0]!).priceText).toBeNull();
    expect(getCupLabelBlock(withoutPrice[1]!).priceText).toBeNull();
  });
});
