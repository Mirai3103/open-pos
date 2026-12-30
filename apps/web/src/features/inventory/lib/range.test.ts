import { describe, expect, it } from "bun:test";
import { rangeForDates, rangeForPreset } from "./range";

const now = new Date(2026, 10, 28, 15, 30);

describe("presets", () => {
  it("covers whole local days, ending at the next midnight", () => {
    const today = rangeForPreset("today", now);
    expect(today).toMatchObject({ fromKey: "2026-11-28", toKey: "2026-11-28", dayCount: 1 });
    expect(today.from.getTime()).toBe(new Date(2026, 10, 28).getTime());
    expect(today.to.getTime()).toBe(new Date(2026, 10, 29).getTime());
  });

  it("takes 7 days ending today, across a month boundary", () => {
    expect(rangeForPreset("7d", new Date(2026, 11, 3, 9))).toMatchObject({
      fromKey: "2026-11-27",
      toKey: "2026-12-03",
      dayCount: 7,
    });
  });

  it("takes this month up to today", () => {
    expect(rangeForPreset("month", now)).toMatchObject({
      fromKey: "2026-11-01",
      toKey: "2026-11-28",
      dayCount: 28,
    });
  });
});

describe("custom range", () => {
  it("accepts a valid range, including a single day", () => {
    const r = rangeForDates("2026-11-01", "2026-11-01");
    expect(r.ok && r.range.toKey).toBe("2026-11-01");
    expect(r.ok && r.range.dayCount).toBe(1);
  });

  it("rejects a bad, reversed or too long range", () => {
    expect(rangeForDates("", "2026-11-01")).toEqual({ ok: false, error: "Chọn ngày bắt đầu và ngày kết thúc." });
    expect(rangeForDates("2026-11-30", "2026-11-01")).toEqual({ ok: false, error: "Ngày bắt đầu phải trước ngày kết thúc." });
    expect(rangeForDates("2025-01-01", "2026-11-01")).toEqual({ ok: false, error: "Khoảng thời gian tối đa 366 ngày." });
    expect(rangeForDates("2025-11-28", "2026-11-28").ok).toBe(true);
  });

  it("counts calendar days UTC-safely across DST transitions", () => {
    const spring = rangeForDates("2026-03-07", "2026-03-09");
    expect(spring.ok && spring.range.dayCount).toBe(3);
    const fall = rangeForDates("2026-10-31", "2026-11-02");
    expect(fall.ok && fall.range.dayCount).toBe(3);
  });
});
