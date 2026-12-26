import { describe, expect, it } from "bun:test";
import type { InventoryStockMovementRow } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import {
  SHRINKAGE_REASON_LABELS,
  filterStockMovementRows,
  formatSignedPercent,
  formatStockQty,
  formatUnitCost,
  shrinkageReasonLabel,
} from "./format";

const unitCost2Decimal = (value: number) =>
  new Intl.NumberFormat("vi-VN", {
    style: "currency",
    currency: "VND",
    maximumFractionDigits: 2,
  }).format(value);

describe("formatStockQty", () => {
  it("returns em-dash for null, undefined, and non-finite values", () => {
    expect(formatStockQty(null)).toBe("—");
    expect(formatStockQty(undefined)).toBe("—");
    expect(formatStockQty(Number.NaN)).toBe("—");
    expect(formatStockQty(Number.POSITIVE_INFINITY)).toBe("—");
    expect(formatStockQty(Number.NEGATIVE_INFINITY)).toBe("—");
  });

  it("formats quantities in vi-VN up to 3 fractional digits without trailing zeros", () => {
    expect(formatStockQty(1250)).toBe("1.250");
    expect(formatStockQty(12.5)).toBe("12,5");
    expect(formatStockQty(0.125)).toBe("0,125");
    expect(formatStockQty(-12.345)).toBe("-12,345");
  });

  it("normalizes -0 and values rounding to 0 at 3 decimal places to 0", () => {
    expect(formatStockQty(0)).toBe("0");
    expect(formatStockQty(-0)).toBe("0");
    expect(formatStockQty(-0.0001)).toBe("0");
    expect(formatStockQty(0.0004)).toBe("0");
  });
});

describe("formatUnitCost", () => {
  it("returns em-dash for null, undefined, and non-finite values", () => {
    expect(formatUnitCost(null)).toBe("—");
    expect(formatUnitCost(undefined)).toBe("—");
    expect(formatUnitCost(Number.NaN)).toBe("—");
  });

  it("formats VND unit cost with up to 2 fractional digits and normalizes -0", () => {
    expect(formatUnitCost(0)).toBe(formatVND(0));
    expect(formatUnitCost(-0)).toBe(formatVND(0));
    expect(formatUnitCost(-0.001)).toBe(formatVND(0));
    expect(formatUnitCost(25_000)).toBe(formatVND(25_000));
    expect(formatUnitCost(1250.5)).toBe(unitCost2Decimal(1250.5));
  });
});

describe("formatSignedPercent", () => {
  it("returns em-dash for null, undefined, and non-finite values", () => {
    expect(formatSignedPercent(null)).toBe("—");
    expect(formatSignedPercent(undefined)).toBe("—");
    expect(formatSignedPercent(Number.NaN)).toBe("—");
    expect(formatSignedPercent(Number.POSITIVE_INFINITY)).toBe("—");
  });

  it("formats signed percentages rounded to 1 decimal place and normalizes -0.0", () => {
    expect(formatSignedPercent(5.9)).toBe("+5.9%");
    expect(formatSignedPercent(-2)).toBe("-2.0%");
    expect(formatSignedPercent(0)).toBe("0.0%");
    expect(formatSignedPercent(-0)).toBe("0.0%");
    expect(formatSignedPercent(-0.04)).toBe("0.0%");
    expect(formatSignedPercent(0.04)).toBe("0.0%");
    expect(formatSignedPercent(12.34)).toBe("+12.3%");
  });
});

describe("SHRINKAGE_REASON_LABELS & shrinkageReasonLabel", () => {
  it("maps known shrinkage reason codes to Vietnamese labels", () => {
    expect(SHRINKAGE_REASON_LABELS).toEqual({
      WASTED: "Hao hụt pha chế",
      DAMAGED: "Hư hỏng",
      EXPIRED: "Hết hạn",
      CORRECTION: "Chênh lệch kiểm kê",
      OTHER: "Khác",
    });
    expect(shrinkageReasonLabel("WASTED")).toBe("Hao hụt pha chế");
    expect(shrinkageReasonLabel("DAMAGED")).toBe("Hư hỏng");
    expect(shrinkageReasonLabel("EXPIRED")).toBe("Hết hạn");
    expect(shrinkageReasonLabel("CORRECTION")).toBe("Chênh lệch kiểm kê");
    expect(shrinkageReasonLabel("OTHER")).toBe("Khác");
  });

  it("falls back to raw reason or Khác when empty/unknown", () => {
    expect(shrinkageReasonLabel("UNKNOWN_CODE")).toBe("UNKNOWN_CODE");
    expect(shrinkageReasonLabel("")).toBe("Khác");
    expect(shrinkageReasonLabel("   ")).toBe("Khác");
    expect(shrinkageReasonLabel(undefined)).toBe("Khác");
  });
});

describe("filterStockMovementRows", () => {
  const sampleRows: InventoryStockMovementRow[] = [
    {
      ingredient_id: "ing-1",
      name: "Cà phê hạt Arabica",
      kind: "RAW",
      stock_unit: "g",
      has_activity: true,
      retired: false,
    },
    {
      ingredient_id: "ing-2",
      name: "Siro đường đen",
      kind: "PREPARED",
      stock_unit: "ml",
      has_activity: false,
      retired: false,
    },
    {
      ingredient_id: "ing-3",
      name: "Sữa tươi nguyên kem",
      kind: "RAW",
      stock_unit: "ml",
      has_activity: true,
      retired: true,
    },
    {
      ingredient_id: "ing-4",
      name: "Trà ô long ủ sẵn",
      kind: "PREPARED",
      stock_unit: "ml",
      has_activity: true,
      retired: false,
    },
  ];

  it("excludes retired rows unless showRetired is true", () => {
    const activeOnly = filterStockMovementRows(sampleRows, {
      query: "",
      kind: "ALL",
      onlyWithActivity: false,
      showRetired: false,
    });
    expect(activeOnly.map((r) => r.ingredient_id)).toEqual(["ing-1", "ing-2", "ing-4"]);

    const withRetired = filterStockMovementRows(sampleRows, {
      query: "",
      kind: "ALL",
      onlyWithActivity: false,
      showRetired: true,
    });
    expect(withRetired.map((r) => r.ingredient_id)).toEqual(["ing-1", "ing-2", "ing-3", "ing-4"]);
  });

  it("filters by kind (ALL / RAW / PREPARED)", () => {
    const rawOnly = filterStockMovementRows(sampleRows, {
      query: "",
      kind: "RAW",
      onlyWithActivity: false,
      showRetired: true,
    });
    expect(rawOnly.map((r) => r.ingredient_id)).toEqual(["ing-1", "ing-3"]);

    const preparedOnly = filterStockMovementRows(sampleRows, {
      query: "",
      kind: "PREPARED",
      onlyWithActivity: false,
      showRetired: true,
    });
    expect(preparedOnly.map((r) => r.ingredient_id)).toEqual(["ing-2", "ing-4"]);
  });

  it("filters to rows with activity when onlyWithActivity is true", () => {
    const activeWithActivity = filterStockMovementRows(sampleRows, {
      query: "",
      kind: "ALL",
      onlyWithActivity: true,
      showRetired: false,
    });
    expect(activeWithActivity.map((r) => r.ingredient_id)).toEqual(["ing-1", "ing-4"]);
  });

  it("matches query case-insensitively on name and stock_unit with accent normalization", () => {
    const byName = filterStockMovementRows(sampleRows, {
      query: "  ca phe ",
      kind: "ALL",
      onlyWithActivity: false,
      showRetired: false,
    });
    expect(byName.map((r) => r.ingredient_id)).toEqual(["ing-1"]);

    const byUnit = filterStockMovementRows(sampleRows, {
      query: "ML",
      kind: "ALL",
      onlyWithActivity: false,
      showRetired: false,
    });
    expect(byUnit.map((r) => r.ingredient_id)).toEqual(["ing-2", "ing-4"]);
  });

  it("applies combined filters together", () => {
    const combined = filterStockMovementRows(sampleRows, {
      query: "tra",
      kind: "PREPARED",
      onlyWithActivity: true,
      showRetired: false,
    });
    expect(combined.map((r) => r.ingredient_id)).toEqual(["ing-4"]);
  });
});
