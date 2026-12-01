import { describe, expect, it } from "bun:test";
import { formatDateTime } from "@/lib/utils";
import {
  EMPTY_FIGURES,
  REFUND_NOTE,
  completenessWarning,
  dateKey,
  dayLabel,
  disabledNotices,
  fillDays,
  parseDateKey,
  rangeForDates,
  rangeForPreset,
  reportParams,
  toFigures,
  toReportItems,
} from "./report-range";

const now = new Date(2026, 10, 28, 15, 30);

describe("date keys", () => {
  it("round-trips a local calendar day", () => {
    expect(dateKey(now)).toBe("2026-11-28");
    expect(parseDateKey("2026-11-28")?.getTime()).toBe(new Date(2026, 10, 28).getTime());
    expect(parseDateKey("2026-02-30")).toBeNull();
    expect(parseDateKey("hôm qua")).toBeNull();
    expect(dayLabel("2026-11-08")).toBe("08/11");
  });
});

describe("presets", () => {
  it("covers whole local days, ending at the next midnight", () => {
    const today = rangeForPreset("today", now);
    expect(today).toMatchObject({ fromKey: "2026-11-28", toKey: "2026-11-28" });
    expect(today.from.getTime()).toBe(new Date(2026, 10, 28).getTime());
    expect(today.to.getTime()).toBe(new Date(2026, 10, 29).getTime());
  });

  it("takes 7 days ending today, across a month boundary", () => {
    expect(rangeForPreset("7d", new Date(2026, 11, 3, 9))).toMatchObject({ fromKey: "2026-11-27", toKey: "2026-12-03" });
  });

  it("takes this month up to today", () => {
    expect(rangeForPreset("month", now)).toMatchObject({ fromKey: "2026-11-01", toKey: "2026-11-28" });
  });
});

describe("custom range", () => {
  it("accepts a valid range, including a single day", () => {
    const r = rangeForDates("2026-11-01", "2026-11-01");
    expect(r.ok && r.range.toKey).toBe("2026-11-01");
  });

  it("rejects a bad, reversed or too long range", () => {
    expect(rangeForDates("", "2026-11-01")).toEqual({ ok: false, error: "Chọn ngày bắt đầu và ngày kết thúc." });
    expect(rangeForDates("2026-11-30", "2026-11-01")).toEqual({ ok: false, error: "Ngày bắt đầu phải trước ngày kết thúc." });
    expect(rangeForDates("2025-01-01", "2026-11-01")).toEqual({ ok: false, error: "Khoảng thời gian tối đa 366 ngày." });
    expect(rangeForDates("2025-11-28", "2026-11-28").ok).toBe(true);
  });
});

describe("request params", () => {
  it("sends RFC 3339 instants and the local offset", () => {
    const r = rangeForPreset("today", now);
    expect(reportParams(r)).toEqual({
      from: new Date(2026, 10, 28).toISOString(),
      to: new Date(2026, 10, 29).toISOString(),
      tz_offset_minutes: -new Date(2026, 10, 28).getTimezoneOffset(),
    });
  });
});

describe("figures and days", () => {
  it("keeps a missing margin as null", () => {
    expect(toFigures({ revenue_vnd: 0, cost_vnd: 0, gross_profit_vnd: 0, units: 0 }).grossMarginPct).toBeNull();
    expect(toFigures(undefined)).toEqual(EMPTY_FIGURES);
  });

  it("fills the days the server left out", () => {
    const days = fillDays(rangeForPreset("7d", now), [
      { date: "2026-11-24", figures: { revenue_vnd: 50000, cost_vnd: 12000, gross_profit_vnd: 38000, gross_margin_pct: 76, units: 2 } },
    ]);
    expect(days.map((d) => d.label)).toEqual(["22/11", "23/11", "24/11", "25/11", "26/11", "27/11", "28/11"]);
    expect(days[2]?.figures.grossProfitVnd).toBe(38000);
    expect(days[0]?.figures).toEqual(EMPTY_FIGURES);
  });
});

describe("warnings", () => {
  it("names units sold without a Recipe or without costs", () => {
    expect(completenessWarning({ ...EMPTY_FIGURES, units: 10 })).toBeNull();
    expect(completenessWarning({ ...EMPTY_FIGURES, units: 10, unitsCostNone: 2, unitsCostPartial: 1 })).toBe(
      "Trong 10 phần đã bán: 2 phần chưa có công thức, 1 phần thiếu giá nguyên liệu. Giá vốn đang thấp hơn và lãi gộp đang cao hơn thực tế.",
    );
    expect(completenessWarning({ ...EMPTY_FIGURES, units: 4, unitsCostPartial: 4 })).toBe(
      "Trong 4 phần đã bán: 4 phần thiếu giá nguyên liệu. Giá vốn đang thấp hơn và lãi gộp đang cao hơn thực tế.",
    );
  });

  it("names each period the inventory switch was off", () => {
    const from = "2026-11-24T03:00:00Z";
    const to = "2026-11-25T03:00:00Z";
    expect(disabledNotices([{ from, to }])).toEqual([`Kho tắt từ ${formatDateTime(from)} đến ${formatDateTime(to)}, số liệu không đầy đủ`]);
    expect(disabledNotices(null)).toEqual([]);
  });

  it("says refunds are not deducted", () => {
    expect(REFUND_NOTE).toContain("hoàn tiền");
  });
});

describe("item rows", () => {
  it("sorts by gross profit and lists Sizes only for sized items", () => {
    const rows = toReportItems([
      { menu_item_id: "a", item_name: "Bạc xỉu", figures: { gross_profit_vnd: 10000 }, sizes: [{ size_name: "", figures: { gross_profit_vnd: 10000 } }] },
      {
        menu_item_id: "b",
        item_name: "Trà sữa",
        figures: { gross_profit_vnd: 42000 },
        sizes: [
          { size_name: "M", figures: { gross_profit_vnd: 20000 } },
          { size_name: "L", figures: { gross_profit_vnd: 22000 } },
        ],
      },
    ]);
    expect(rows.map((r) => r.name)).toEqual(["Trà sữa", "Bạc xỉu"]);
    expect(rows[0]?.sizes.map((s) => s.name)).toEqual(["M", "L"]);
    expect(rows[1]?.sizes).toEqual([]);
  });
});
