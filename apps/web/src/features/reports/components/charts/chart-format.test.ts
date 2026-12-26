import { describe, expect, it } from "bun:test";
import {
  CHART_PALETTE,
  formatCompactNumber,
  formatCompactVND,
  rollupTopSlices,
  safeFinite,
  shouldAnimate,
  truncateLabel,
  xAxisTickInterval,
} from "./chart-format";

describe("safeFinite", () => {
  it("returns finite numbers and falls back on nullish/NaN/Infinity", () => {
    expect(safeFinite(120)).toBe(120);
    expect(safeFinite(-50)).toBe(-50);
    expect(safeFinite(undefined)).toBe(0);
    expect(safeFinite(null, 5)).toBe(5);
    expect(safeFinite(Number.NaN)).toBe(0);
    expect(safeFinite(Number.POSITIVE_INFINITY)).toBe(0);
  });
});

describe("formatCompactVND", () => {
  it("formats zero, thousands, millions, billions, and negative values compactly", () => {
    expect(formatCompactVND(0)).toBe("0");
    expect(formatCompactVND(850)).toBe("850");
    expect(formatCompactVND(500_000)).toBe("500k");
    expect(formatCompactVND(1_250_000)).toBe("1,3tr");
    expect(formatCompactVND(2_000_000)).toBe("2tr");
    expect(formatCompactVND(1_500_000_000)).toBe("1,5tỷ");
    expect(formatCompactVND(-250_000)).toBe("-250k");
  });
});

describe("formatCompactNumber", () => {
  it("formats small counts verbatim and large counts compactly", () => {
    expect(formatCompactNumber(0)).toBe("0");
    expect(formatCompactNumber(42)).toBe("42");
    expect(formatCompactNumber(1_500)).toBe("1,5k");
  });
});

describe("rollupTopSlices", () => {
  it("ignores non-positive slices, sorts descending, groups tail beyond limit into Khác, and sums to ~100%", () => {
    const result = rollupTopSlices(
      [
        { key: "a", label: "Cà phê", value: 500 },
        { key: "b", label: "Trà", value: 300 },
        { key: "c", label: "Đá xay", value: 100 },
        { key: "d", label: "Bánh", value: 60 },
        { key: "e", label: "Topping", value: 40 },
        { key: "neg", label: "Âm", value: -20 },
        { key: "zero", label: "Không", value: 0 },
      ],
      { limit: 3 },
    );

    expect(result.map((s) => ({ key: s.key, label: s.label, value: s.value }))).toEqual([
      { key: "a", label: "Cà phê", value: 500 },
      { key: "b", label: "Trà", value: 300 },
      { key: "c", label: "Đá xay", value: 100 },
      { key: "__other__", label: "Khác", value: 100 },
    ]);
    expect(result[0]?.sharePct).toBeCloseTo(50, 2);
    expect(result[3]?.sharePct).toBeCloseTo(10, 2);
    expect(result[0]?.color).toBe(CHART_PALETTE[0]);
  });

  it("returns empty array when all values are zero or negative", () => {
    expect(rollupTopSlices([{ key: "a", label: "A", value: 0 }, { key: "b", label: "B", value: -5 }])).toEqual([]);
  });
});

describe("xAxisTickInterval & shouldAnimate & truncateLabel", () => {
  it("calculates Recharts interval (number of ticks skipped between labels)", () => {
    expect(xAxisTickInterval(7, 8)).toBe(0);
    expect(xAxisTickInterval(24, 8)).toBe(2);
    expect(xAxisTickInterval(366, 8)).toBe(45);
  });

  it("disables animation above 90 points", () => {
    expect(shouldAnimate(30)).toBe(true);
    expect(shouldAnimate(90)).toBe(true);
    expect(shouldAnimate(91)).toBe(false);
  });

  it("truncates long labels with ellipsis", () => {
    expect(truncateLabel("Cà phê sữa", 20)).toBe("Cà phê sữa");
    expect(truncateLabel("Trà sữa trân châu đường đen kem cheese", 18)).toBe("Trà sữa trân châu…");
  });
});
