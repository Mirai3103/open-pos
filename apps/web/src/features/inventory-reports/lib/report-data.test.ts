import { describe, expect, it } from "bun:test";
import { formatDateTime } from "@/lib/utils";
import { rangeForPreset } from "@/features/inventory/lib/range";
import {
  EMPTY_FIGURES,
  REFUND_NOTE,
  completenessWarning,
  disabledNotices,
  fillDays,
  toFigures,
  toReportItems,
} from "./report-data";

const now = new Date(2026, 10, 28, 15, 30);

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

  it("fills days across a DST transition with UTC calendar keys", () => {
    const days = fillDays(
      { fromKey: "2026-03-07", toKey: "2026-03-09", from: new Date(2026, 2, 7), to: new Date(2026, 2, 10), dayCount: 3 },
      [],
    );
    expect(days.map((d) => d.date)).toEqual(["2026-03-07", "2026-03-08", "2026-03-09"]);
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
