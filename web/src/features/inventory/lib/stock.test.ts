import { describe, expect, it } from "bun:test";
import type { InventoryStockResponse } from "@/api/generated/models";
import { largestUnit, toOwnUnits, toStockUnit } from "./units";
import {
  FEATURE_GAP_NOTICE,
  NO_STOCK_LABEL,
  checkNote,
  displayQuantity,
  filterStock,
  formatStock,
  hasFeatureGap,
  indexStock,
  movedLabel,
  namesSetAfter,
  toStockSnapshot,
  voidKeepsStockNotice,
} from "./stock";

const can = { id: "can", name: "lon", stockQuantity: 380 };

const response: InventoryStockResponse = {
  rows: [
    {
      ingredient_id: "milk",
      name: "Sữa đặc",
      kind: "RAW",
      stock_unit: "g",
      retired: false,
      quantity: 1520,
      negative: false,
      last_movement_at: "2026-12-06T02:12:00Z",
      last_set_at: "2026-12-05T01:00:00Z",
      feature_gap: false,
      units: [{ id: "can", name: "lon", stock_quantity: 380 }],
      value_vnd: 100000,
    },
    {
      ingredient_id: "pearl",
      name: "Trân châu đen",
      kind: "PREPARED",
      stock_unit: "g",
      retired: false,
      quantity: -300,
      negative: true,
      feature_gap: true,
      units: [],
    },
    { ingredient_id: "cup", name: "Ly nhựa", kind: "RAW", stock_unit: "piece", retired: true, units: [] },
  ],
  total_value_vnd: 100000,
};

describe("largestUnit", () => {
  it("picks the unit with the most Stock Units, or none", () => {
    expect(largestUnit([{ id: "a", name: "gói", stockQuantity: 100 }, can])).toEqual(can);
    expect(largestUnit([])).toBeNull();
  });
});

describe("unit readers", () => {
  it("reads Stock Units and Ingredient Units from the generated shapes", () => {
    expect(toStockUnit("ml")).toBe("ml");
    expect(toStockUnit("piece")).toBe("piece");
    expect(toStockUnit(undefined)).toBe("g");
    expect(toOwnUnits([{ id: "can", name: "lon", stock_quantity: 380 }])).toEqual([can]);
    expect(toOwnUnits(null)).toEqual([]);
  });
});

describe("checkNote", () => {
  it("trims, allows an empty optional note, and caps at 200 characters", () => {
    expect(checkNote("  chợ Bà Chiểu ", null)).toEqual({ ok: true, value: "chợ Bà Chiểu" });
    expect(checkNote("   ", null)).toEqual({ ok: true, value: undefined });
    expect(checkNote("", "Nhập lý do hủy.")).toEqual({ ok: false, error: "Nhập lý do hủy." });
    expect(checkNote("a".repeat(201), null)).toEqual({ ok: false, error: "Tối đa 200 ký tự." });
    expect(checkNote("ă".repeat(200), "x")).toEqual({ ok: true, value: "ă".repeat(200) });
  });
});

describe("displayQuantity", () => {
  it("switches g to kg and ml to l from 1000, with up to 2 decimals", () => {
    expect(displayQuantity(1520, "g").main).toBe("1,52 kg");
    expect(displayQuantity(1200, "ml").main).toBe("1,2 l");
    expect(displayQuantity(1000, "g").main).toBe("1 kg");
    expect(displayQuantity(-1500, "g").main).toBe("-1,5 kg");
  });

  it("keeps the base unit below 1000 with no decimals, and shows pieces as cái", () => {
    expect(displayQuantity(999.4, "g").main).toBe("999 g");
    expect(displayQuantity(-300, "g").main).toBe("-300 g");
    expect(displayQuantity(12, "piece").main).toBe("12 cái");
    expect(displayQuantity(-0.2, "ml").main).toBe("0 ml");
  });

  it("adds ≈ N in the largest Ingredient Unit with one decimal, when there is one", () => {
    expect(displayQuantity(1520, "g", [can]).approx).toBe("≈ 4 lon");
    expect(displayQuantity(570, "g", [can]).approx).toBe("≈ 1,5 lon");
    expect(displayQuantity(570, "g", []).approx).toBeNull();
    expect(formatStock(1520, "g", [can])).toBe("1,52 kg ≈ 4 lon");
    expect(formatStock(-300, "g")).toBe("-300 g");
  });
});

describe("toStockSnapshot", () => {
  it("maps rows and keeps no stock apart from zero", () => {
    const snap = toStockSnapshot(response);
    expect(snap.totalValueVnd).toBe(100000);
    expect(snap.items.map((i) => i.id)).toEqual(["milk", "pearl", "cup"]);
    expect(snap.items[0]).toMatchObject({ quantity: 1520, lastSetAt: "2026-12-05T01:00:00Z", valueVnd: 100000, units: [can] });
    expect(snap.items[1]).toMatchObject({ kind: "PREPARED", negative: true, featureGap: true, lastSetAt: null, valueVnd: null });
    expect(snap.items[2]).toMatchObject({ quantity: null, retired: true, stockUnit: "piece" });
  });

  it("reads a missing total as no value", () => {
    expect(toStockSnapshot({ rows: [] }).totalValueVnd).toBeNull();
    expect(toStockSnapshot(null).items).toEqual([]);
  });
});

describe("filterStock", () => {
  const items = toStockSnapshot(response).items;

  it("hides retired Ingredients unless asked", () => {
    expect(filterStock(items, { query: "", kind: "all", showRetired: false }).map((i) => i.id)).toEqual(["milk", "pearl"]);
    expect(filterStock(items, { query: "", kind: "all", showRetired: true })).toHaveLength(3);
  });

  it("filters by kind and by a Vietnamese-insensitive name search", () => {
    expect(filterStock(items, { query: "", kind: "PREPARED", showRetired: false }).map((i) => i.id)).toEqual(["pearl"]);
    expect(filterStock(items, { query: "sua", kind: "all", showRetired: false }).map((i) => i.id)).toEqual(["milk"]);
  });
});

describe("labels", () => {
  it("names the banner and the empty state as the spec does", () => {
    expect(FEATURE_GAP_NOTICE).toBe("Kho từng bị tắt; tồn kho có thể cao hơn thực tế.");
    expect(NO_STOCK_LABEL).toBe("Chưa có số dư đầu kỳ");
    expect(hasFeatureGap(toStockSnapshot(response).items)).toBe(true);
    expect(hasFeatureGap([])).toBe(false);
  });

  it("says hôm nay / hôm qua, else the date", () => {
    const now = new Date(2026, 11, 6, 15, 0);
    expect(movedLabel(new Date(2026, 11, 6, 9, 12).toISOString(), now)).toBe("hôm nay 09:12");
    expect(movedLabel(new Date(2026, 11, 5, 21, 40).toISOString(), now)).toBe("hôm qua 21:40");
    expect(movedLabel(new Date(2026, 11, 1, 8, 5).toISOString(), now)).toBe("01/12 08:05");
    expect(movedLabel(null, now)).toBe("");
  });
});

describe("void notice", () => {
  const byId = indexStock(toStockSnapshot(response).items);

  it("names the Ingredients counted after the voided record", () => {
    expect(namesSetAfter(["milk", "pearl"], "2026-12-04T00:00:00Z", byId)).toEqual(["Sữa đặc"]);
    expect(namesSetAfter(["milk"], "2026-12-05T02:00:00Z", byId)).toEqual([]);
    expect(namesSetAfter(["gone"], "2026-12-04T00:00:00Z", byId)).toEqual([]);
  });

  it("says nothing when no name is affected", () => {
    expect(voidKeepsStockNotice(["Sữa đặc", "Đường"])).toBe("Đã chốt tồn sau phiếu này; tồn hiện tại của Sữa đặc, Đường không đổi.");
    expect(voidKeepsStockNotice([])).toBeNull();
  });
});
