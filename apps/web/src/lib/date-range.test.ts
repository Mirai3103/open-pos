import { describe, expect, it } from "bun:test";
import {
  DAY_MS,
  VIETNAM_UTC_OFFSET_MINUTES,
  buildDateRange,
  calendarDayCount,
  calendarDayCountFromKeys,
  currentDate,
  dateKey,
  dateKeyAtOffset,
  dateKeyToOffsetMidnightMs,
  dateKeysInRange,
  dayLabel,
  dayStartAtOffset,
  formatFullDateKey,
  msUntilNextDayAtOffset,
  msUntilNextLocalMidnight,
  parseDateKey,
  parseDateKeyParts,
  resolveReportRange,
  resolveReportView,
  toReportApiParams,
  validateReportSearch,
} from "./date-range";

const now = new Date(2026, 10, 28, 15, 30);

describe("validateReportSearch", () => {
  it("accepts known presets and valid YYYY-MM-DD dates", () => {
    expect(validateReportSearch({ preset: "7d" })).toEqual({ preset: "7d" });
    expect(validateReportSearch({ preset: "last_month" })).toEqual({ preset: "last_month" });
    expect(
      validateReportSearch({ preset: "custom", from: "2026-11-01", to: "2026-11-15", extra: "ignored" }),
    ).toEqual({
      preset: "custom",
      from: "2026-11-01",
      to: "2026-11-15",
    });
  });

  it("strips invalid presets and malformed date strings", () => {
    expect(validateReportSearch({ preset: "quarter", from: "2026-02-30", to: 123 })).toEqual({});
    expect(validateReportSearch({ preset: "yesterday", from: "bad", to: "2026-11-20" })).toEqual({
      preset: "yesterday",
      to: "2026-11-20",
    });
  });

  it("validates chart and table view values and strips unknown ones", () => {
    expect(validateReportSearch({ preset: "7d", view: "table" })).toEqual({
      preset: "7d",
      view: "table",
    });
    expect(validateReportSearch({ preset: "7d", view: "chart" })).toEqual({
      preset: "7d",
      view: "chart",
    });
    expect(validateReportSearch({ preset: "7d", view: "grid" })).toEqual({
      preset: "7d",
    });
  });
});

describe("date keys", () => {
  it("round-trips a local calendar day and validates real dates via UTC", () => {
    expect(dateKey(now)).toBe("2026-11-28");
    expect(parseDateKey("2026-11-28")?.getTime()).toBe(new Date(2026, 10, 28).getTime());
    expect(parseDateKey("2026-02-30")).toBeNull();
    expect(parseDateKey("hôm qua")).toBeNull();
    expect(parseDateKeyParts("2024-02-29")).toEqual({ year: 2024, month: 2, day: 29 });
    expect(parseDateKeyParts("2023-02-29")).toBeNull();
    expect(dayLabel("2026-11-08")).toBe("08/11");
    expect(formatFullDateKey("2026-11-08")).toBe("08/11/2026");
  });
});

describe("resolveReportRange", () => {
  it("defaults to today when preset is omitted", () => {
    const result = resolveReportRange({}, now);
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.range).toMatchObject({
      fromKey: "2026-11-28",
      toKey: "2026-11-28",
      dayCount: 1,
    });
    expect(result.range.from.getTime()).toBe(new Date(2026, 10, 28).getTime());
    expect(result.range.to.getTime()).toBe(new Date(2026, 10, 29).getTime());
    expect(result.range.label).toContain("28/11/2026");
  });

  it("resolves yesterday across a year boundary", () => {
    const result = resolveReportRange({ preset: "yesterday" }, new Date(2026, 0, 1, 9, 0));
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.range).toMatchObject({
      fromKey: "2025-12-31",
      toKey: "2025-12-31",
      dayCount: 1,
    });
  });

  it("resolves 7d and 30d ending today", () => {
    const r7 = resolveReportRange({ preset: "7d" }, now);
    expect(r7.ok && { fromKey: r7.range.fromKey, toKey: r7.range.toKey, dayCount: r7.range.dayCount }).toEqual({
      fromKey: "2026-11-22",
      toKey: "2026-11-28",
      dayCount: 7,
    });

    const r30 = resolveReportRange({ preset: "30d" }, now);
    expect(r30.ok && { fromKey: r30.range.fromKey, toKey: r30.range.toKey, dayCount: r30.range.dayCount }).toEqual({
      fromKey: "2026-10-30",
      toKey: "2026-11-28",
      dayCount: 30,
    });
  });

  it("resolves month and last_month accurately including leap years and year boundaries", () => {
    const month = resolveReportRange({ preset: "month" }, now);
    expect(month.ok && { fromKey: month.range.fromKey, toKey: month.range.toKey, dayCount: month.range.dayCount }).toEqual({
      fromKey: "2026-11-01",
      toKey: "2026-11-28",
      dayCount: 28,
    });

    const janPrev = resolveReportRange({ preset: "last_month" }, new Date(2026, 0, 10));
    expect(janPrev.ok && { fromKey: janPrev.range.fromKey, toKey: janPrev.range.toKey, dayCount: janPrev.range.dayCount }).toEqual({
      fromKey: "2025-12-01",
      toKey: "2025-12-31",
      dayCount: 31,
    });

    const leapFeb = resolveReportRange({ preset: "last_month" }, new Date(2024, 2, 5));
    expect(leapFeb.ok && { fromKey: leapFeb.range.fromKey, toKey: leapFeb.range.toKey, dayCount: leapFeb.range.dayCount }).toEqual({
      fromKey: "2024-02-01",
      toKey: "2024-02-29",
      dayCount: 29,
    });
  });

  it("validates custom ranges against missing, invalid, reversed, and >366-day spans", () => {
    const single = resolveReportRange({ preset: "custom", from: "2026-11-10", to: "2026-11-10" }, now);
    expect(single.ok && { fromKey: single.range.fromKey, toKey: single.range.toKey, dayCount: single.range.dayCount }).toEqual({
      fromKey: "2026-11-10",
      toKey: "2026-11-10",
      dayCount: 1,
    });

    const missing = resolveReportRange({ preset: "custom", from: "2026-11-10" }, now);
    expect(missing.ok).toBe(false);

    const reversed = resolveReportRange({ preset: "custom", from: "2026-11-12", to: "2026-11-10" }, now);
    expect(reversed.ok).toBe(false);

    const maxOk = resolveReportRange({ preset: "custom", from: "2025-11-28", to: "2026-11-28" }, now);
    expect(maxOk.ok).toBe(true);
    if (maxOk.ok) expect(maxOk.range.dayCount).toBe(366);

    const tooLong = resolveReportRange({ preset: "custom", from: "2025-11-27", to: "2026-11-28" }, now);
    expect(tooLong.ok).toBe(false);
  });
});

describe("resolveReportView", () => {
  it("resolves view mode to chart by default and table when requested", () => {
    expect(resolveReportView({})).toBe("chart");
    expect(resolveReportView({ view: "chart" })).toBe("chart");
    expect(resolveReportView({ view: "table" })).toBe("table");
  });
});

describe("UTC-safe calendar range math (DST edges)", () => {
  it("counts inclusive calendar days from UTC date keys across DST transitions and leap boundaries", () => {
    // US spring-forward is 2026-03-08 and fall-back is 2026-11-01.
    expect(calendarDayCountFromKeys("2026-03-07", "2026-03-09")).toBe(3);
    expect(calendarDayCountFromKeys("2026-10-31", "2026-11-02")).toBe(3);
    expect(calendarDayCountFromKeys("2024-02-28", "2024-03-01")).toBe(3);
    expect(calendarDayCountFromKeys("2025-11-28", "2026-11-28")).toBe(366);
  });

  it("counts local Date calendar days by date components, not elapsed milliseconds", () => {
    expect(calendarDayCount(new Date(2026, 2, 7), new Date(2026, 2, 9))).toBe(3);
    expect(calendarDayCount(new Date(2026, 9, 31), new Date(2026, 10, 2))).toBe(3);
  });

  it("builds half-open ranges with UTC-safe day counts across DST dates", () => {
    const range = buildDateRange(new Date(2026, 2, 7), new Date(2026, 2, 9));
    expect(range).toMatchObject({ fromKey: "2026-03-07", toKey: "2026-03-09", dayCount: 3 });
    expect(range.from.getTime()).toBe(new Date(2026, 2, 7).getTime());
    expect(range.to.getTime()).toBe(new Date(2026, 2, 10).getTime());
  });

  it("iterates date keys from UTC calendar components", () => {
    expect(dateKeysInRange("2026-03-07", "2026-03-09")).toEqual([
      "2026-03-07",
      "2026-03-08",
      "2026-03-09",
    ]);
    expect(dateKeysInRange("2026-03-09", "2026-03-07")).toEqual([]);
  });
});

describe("toReportApiParams", () => {
  it("converts local bounds to RFC 3339 instants with client UTC offset", () => {
    const result = resolveReportRange({ preset: "today" }, now);
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(toReportApiParams(result.range)).toEqual({
      from: new Date(2026, 10, 28).toISOString(),
      to: new Date(2026, 10, 29).toISOString(),
      tz_offset_minutes: -new Date(2026, 10, 28).getTimezoneOffset(),
    });
  });
});

describe("midnight clocks", () => {
  it("counts to the next local midnight and lands on the next local date", () => {
    const at2330 = new Date(2026, 11, 13, 23, 30);
    expect(msUntilNextLocalMidnight(at2330)).toBe(30 * 60 * 1000);
    const atMidnight = new Date(2026, 11, 13, 0, 0);
    expect(msUntilNextLocalMidnight(atMidnight)).toBe(new Date(2026, 11, 14).getTime() - atMidnight.getTime());
    const landed = new Date(at2330.getTime() + msUntilNextLocalMidnight(at2330));
    expect(dateKey(landed)).toBe("2026-12-14");
  });

  it("computes fixed Vietnam (+7) day keys and boundaries regardless of device timezone", () => {
    const vn = new Date("2026-12-13T17:30:00Z");
    expect(VIETNAM_UTC_OFFSET_MINUTES).toBe(420);
    expect(dateKeyAtOffset(vn, VIETNAM_UTC_OFFSET_MINUTES)).toBe("2026-12-14");
    expect(dayStartAtOffset(vn, VIETNAM_UTC_OFFSET_MINUTES)).toBe(Date.UTC(2026, 11, 14) - 420 * 60_000);
    expect(msUntilNextDayAtOffset(new Date("2026-12-13T16:30:00Z"), VIETNAM_UTC_OFFSET_MINUTES)).toBe(
      30 * 60 * 1000,
    );
    expect(msUntilNextDayAtOffset(new Date("2026-12-13T17:00:00Z"), VIETNAM_UTC_OFFSET_MINUTES)).toBe(DAY_MS);
    expect(dateKeyToOffsetMidnightMs("2026-12-01", VIETNAM_UTC_OFFSET_MINUTES)).toBe(
      Date.UTC(2026, 11, 1) - 420 * 60_000,
    );
    expect(dateKeyToOffsetMidnightMs("2026-02-30", VIETNAM_UTC_OFFSET_MINUTES)).toBeNull();
  });

  it("currentDate reads the live clock", () => {
    expect(Math.abs(currentDate().getTime() - Date.now())).toBeLessThan(1_000);
  });
});
