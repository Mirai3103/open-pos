import { describe, expect, it } from "bun:test";
import {
  ADJUSTMENT_MODES,
  ADJUSTMENT_REASONS,
  adjustmentDraftFor,
  checkAdjustment,
  reasonLabel,
  withIngredient,
  type AdjustmentDraft,
} from "./adjustment-draft";
import type { StockItem } from "./stock";

const milk: StockItem = {
  id: "milk",
  name: "Sữa đặc",
  kind: "RAW",
  stockUnit: "g",
  retired: false,
  units: [{ id: "can", name: "lon", stockQuantity: 380 }],
  quantity: 1520,
  negative: false,
  lastMovementAt: null,
  lastSetAt: null,
  featureGap: false,
  valueVnd: null,
};
const fresh: StockItem = { ...milk, id: "sugar", name: "Đường", units: [], quantity: null };

const draft = (patch: Partial<AdjustmentDraft>): AdjustmentDraft => ({ ...adjustmentDraftFor(milk), reason: "DAMAGED", ...patch });

describe("labels", () => {
  it("names the modes and reasons as the spec does", () => {
    expect(ADJUSTMENT_MODES.map((m) => m.label)).toEqual(["Tồn đúng là", "Thêm/bớt"]);
    expect(ADJUSTMENT_REASONS.map((r) => r.label)).toEqual(["Số dư đầu kỳ", "Hư hỏng / đổ vỡ", "Hết hạn", "Sửa sai sót", "Khác"]);
    expect(ADJUSTMENT_REASONS.filter((r) => r.noteRequired).map((r) => r.key)).toEqual(["CORRECTION", "OTHER"]);
    expect(reasonLabel("EXPIRED")).toBe("Hết hạn");
    expect(reasonLabel("WHATEVER")).toBe("WHATEVER");
  });
});

describe("starting drafts", () => {
  it("defaults to Tồn đúng là in the Stock Unit, reason to pick", () => {
    expect(adjustmentDraftFor(milk)).toEqual({ ingredientId: "milk", mode: "SET", quantity: "", unitKey: "sys:g", reason: null, note: "" });
  });

  it("starts an Ingredient with no stock, or Nhập số dư, on Số dư đầu kỳ", () => {
    expect(adjustmentDraftFor(fresh).reason).toBe("OPENING");
    expect(adjustmentDraftFor(milk, true).reason).toBe("OPENING");
    expect(adjustmentDraftFor(null)).toMatchObject({ ingredientId: null, unitKey: "", reason: null });
  });

  it("switches Ingredient, resetting the unit and keeping a chosen reason", () => {
    const picked = withIngredient(adjustmentDraftFor(null), fresh);
    expect(picked).toMatchObject({ ingredientId: "sugar", unitKey: "sys:g", reason: "OPENING" });
    expect(withIngredient({ ...picked, reason: "EXPIRED" }, milk).reason).toBe("EXPIRED");
  });
});

describe("checkAdjustment", () => {
  it("sends a SET in the chosen unit and previews the change", () => {
    const result = checkAdjustment(draft({ quantity: "3", unitKey: "own:can" }), milk);
    expect(result).toEqual({
      ok: true,
      ingredientId: "milk",
      command: { mode: "SET", quantity: 3, unit: { ingredient_unit_id: "can" }, reason: "DAMAGED" },
      preview: { before: 1520, after: 1140, change: -380 },
    });
  });

  it("previews a SET on no stock without a change", () => {
    const result = checkAdjustment({ ...adjustmentDraftFor(fresh), quantity: "2,5", unitKey: "sys:kg" }, fresh);
    expect(result.ok && result.preview).toEqual({ before: null, after: 2500, change: null });
  });

  it("sends a signed DELTA and previews the new stock", () => {
    const result = checkAdjustment(draft({ mode: "DELTA", quantity: "-2", unitKey: "own:can", note: " đổ vỡ " }), milk);
    expect(result).toEqual({
      ok: true,
      ingredientId: "milk",
      command: { mode: "DELTA", quantity: -2, unit: { ingredient_unit_id: "can" }, reason: "DAMAGED", note: "đổ vỡ" },
      preview: { before: 1520, after: 760, change: -760 },
    });
  });

  it("waits quietly for a quantity, then explains what is wrong", () => {
    expect(checkAdjustment(draft({}), milk)).toEqual({ ok: false, error: null, preview: null });
    expect(checkAdjustment(adjustmentDraftFor(null), undefined)).toMatchObject({ error: "Chọn nguyên liệu." });
    expect(checkAdjustment(draft({ quantity: "1.000" }), milk).ok).toBe(false);
    expect(checkAdjustment(draft({ quantity: "abc" }), milk)).toMatchObject({ error: "Số lượng không hợp lệ." });
    expect(checkAdjustment(draft({ quantity: "-1" }), milk)).toMatchObject({ error: "Số lượng tồn không được âm." });
    expect(checkAdjustment(draft({ mode: "DELTA", quantity: "0" }), milk)).toMatchObject({ error: "Số lượng phải khác 0 (số âm để bớt)." });
    expect(checkAdjustment(draft({ quantity: "1", unitKey: "sys:ml" }), milk)).toMatchObject({ error: "Chọn đơn vị." });
  });

  it("needs a reason, and a note for Sửa sai sót and Khác, keeping the preview", () => {
    const noReason = checkAdjustment(draft({ quantity: "1000", reason: null }), milk);
    expect(noReason).toEqual({ ok: false, error: "Chọn lý do.", preview: { before: 1520, after: 1000, change: -520 } });
    expect(checkAdjustment(draft({ quantity: "1000", reason: "CORRECTION" }), milk)).toMatchObject({ error: "Lý do này cần ghi chú." });
    expect(checkAdjustment(draft({ quantity: "1000", reason: "OTHER", note: "đếm lại" }), milk).ok).toBe(true);
  });
});
