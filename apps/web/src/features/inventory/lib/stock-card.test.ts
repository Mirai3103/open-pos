import { describe, expect, it } from "bun:test";
import { buildDateRange } from "@/lib/date-range";
import { ENTRY_LABEL, cardParams, entryDetail, listParams, toStockCard } from "./stock-card";

const range = buildDateRange(new Date(2026, 11, 1), new Date(2026, 11, 6));

describe("params", () => {
  it("sends whole local days and the client offset", () => {
    expect(cardParams(range)).toEqual({
      from: new Date(2026, 11, 1).toISOString(),
      to: new Date(2026, 11, 7).toISOString(),
      tz_offset_minutes: -new Date(2026, 11, 1).getTimezoneOffset(),
    });
    expect(listParams(range)).toEqual({ from: new Date(2026, 11, 1).toISOString(), to: new Date(2026, 11, 7).toISOString() });
  });
});

describe("entryDetail", () => {
  it("translates adjustment reasons, keeping the note", () => {
    expect(entryDetail("ADJUSTMENT_SET", "OPENING", false)).toBe("Số dư đầu kỳ");
    expect(entryDetail("ADJUSTMENT_DELTA", "DAMAGED: rơi vỡ 2 lon", false)).toBe("Hư hỏng / đổ vỡ: rơi vỡ 2 lon");
  });

  it("reads the batch count, the produced Ingredient and a void reason", () => {
    expect(entryDetail("PRODUCTION_IN", "1.500", false)).toBe("1,5 mẻ");
    expect(entryDetail("PRODUCTION_OUT", "Trân châu đen", false)).toBe("Nấu Trân châu đen");
    expect(entryDetail("RECEIPT", "nhập nhầm", true)).toBe("Đã hủy: nhập nhầm");
    expect(entryDetail("RECEIPT", "chợ Bà Chiểu", false)).toBe("chợ Bà Chiểu");
    expect(entryDetail("SALES_DAY", null, false)).toBe("");
  });
});

describe("toStockCard", () => {
  const card = toStockCard({
    ingredient_id: "milk",
    name: "Sữa đặc",
    stock_unit: "g",
    units: [{ id: "can", name: "lon", stock_quantity: 380 }],
    opening: undefined,
    closing: 1140,
    entries: [
      { at: new Date(2026, 11, 2, 8, 0).toISOString(), kind: "RECEIPT", ref_id: "r1", quantity: 1520, voided: false, balance: 1520, note: "", actor_name: "Chị Mai" },
      { at: new Date(2026, 11, 2, 23, 59).toISOString(), kind: "SALES_DAY", ref_id: "r0", quantity: -380, voided: false, balance: 1140 },
      { at: new Date(2026, 11, 3, 9, 5).toISOString(), kind: "RECEIPT", ref_id: "r2", quantity: 380, voided: true, balance: 1140, note: "nhập nhầm", actor_name: "Chị Mai" },
      { at: new Date(2026, 11, 4, 7, 0).toISOString(), kind: "ADJUSTMENT_SET", ref_id: "a1", quantity: 1140, voided: false, balance: 1140, note: "CORRECTION: đếm lại", actor_name: "Chị Mai" },
    ],
  });

  it("shows opening and closing, with no stock spelled out", () => {
    expect(card.name).toBe("Sữa đặc");
    expect(card.opening).toBe("Chưa có số dư đầu kỳ");
    expect(card.closing).toBe("1,14 kg ≈ 3 lon");
  });

  it("labels each entry, signs it, and keeps voided ones visible", () => {
    expect(card.rows.map((r) => r.label)).toEqual([ENTRY_LABEL.RECEIPT, "Bán hàng", "Nhập hàng", "Chốt tồn"]);
    expect(card.rows.map((r) => r.quantityLabel)).toEqual(["+1,52 kg", "-380 g", "+380 g", "= 1,14 kg"]);
    expect(card.rows.map((r) => r.tone)).toEqual(["in", "out", "in", "set"]);
    expect(card.rows[2]).toMatchObject({ voided: true, detail: "Đã hủy: nhập nhầm" });
    expect(card.rows[3].detail).toBe("Sửa sai sót: đếm lại");
    expect(card.rows[0]).toMatchObject({ when: "02/12 08:00", balanceLabel: "1,52 kg", actor: "Chị Mai" });
    expect(card.rows[1]).toMatchObject({ when: "02/12", actor: "" });
  });
});
