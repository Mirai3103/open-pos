import { describe, expect, it } from "bun:test";
import { formatVND } from "@/lib/utils";
import {
  formatDeltaPct,
  formatDurationSeconds,
  formatPercent,
  formatReportTimestamp,
  formatSignedVND,
} from "./format";

describe("formatting helpers", () => {
  it("formats delta percentages safely without dividing by zero or emitting NaN", () => {
    expect(formatDeltaPct(100, 0)).toBeNull();
    expect(formatDeltaPct(100, -50)).toBeNull();
    expect(formatDeltaPct(Number.NaN, 100)).toBeNull();
    expect(formatDeltaPct(125, 100)).toEqual({ text: "+25%", direction: "up" });
    expect(formatDeltaPct(80, 100)).toEqual({ text: "-20%", direction: "down" });
    expect(formatDeltaPct(100.04, 100)).toEqual({ text: "0%", direction: "flat" });
    expect(formatDeltaPct(112.5, 100)).toEqual({ text: "+12,5%", direction: "up" });
  });

  it("formats percentages safely with em-dash fallback", () => {
    expect(formatPercent(null)).toBe("—");
    expect(formatPercent(undefined)).toBe("—");
    expect(formatPercent(Number.NaN)).toBe("—");
    expect(formatPercent(Number.POSITIVE_INFINITY)).toBe("—");
    expect(formatPercent(64.25)).toBe("64,3%");
    expect(formatPercent(0)).toBe("0%");
  });

  it("formats durations cleanly", () => {
    expect(formatDurationSeconds(null)).toBe("—");
    expect(formatDurationSeconds(-1)).toBe("—");
    expect(formatDurationSeconds(45)).toBe("45 giây");
    expect(formatDurationSeconds(125)).toBe("02:05");
  });

  it("formats report timestamps with em-dash fallback", () => {
    expect(formatReportTimestamp(undefined)).toBe("—");
    expect(formatReportTimestamp(new Date(2026, 11, 26, 8, 5))).toContain("26/12/2026");
  });

  it("formats signed VND values with em-dash fallback", () => {
    expect(formatSignedVND(undefined)).toBe("—");
    expect(formatSignedVND(Number.NaN)).toBe("—");
    expect(formatSignedVND(0)).toBe(formatVND(0));
    expect(formatSignedVND(20_000)).toBe(`+${formatVND(20_000)}`);
    expect(formatSignedVND(-20_000)).toBe(formatVND(-20_000));
  });
});
