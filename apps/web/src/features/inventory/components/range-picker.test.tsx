import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { RangePicker } from "./range-picker";

const noop = () => {};

describe("RangePicker", () => {
  it("offers the presets and shows date inputs only for a custom range", () => {
    const props = { customFrom: "2026-11-01", customTo: "2026-11-28", error: null, onPreset: noop, onCustom: noop };
    const today = renderToString(<RangePicker preset="today" {...props} />);
    for (const label of ["Hôm nay", "7 ngày", "Tháng này", "Tuỳ chọn"]) expect(today).toContain(label);
    expect(today).not.toContain('type="date"');
    const custom = renderToString(<RangePicker preset="custom" {...props} error="Khoảng thời gian tối đa 366 ngày." />);
    expect(custom).toContain('type="date"');
    expect(custom).toContain("Khoảng thời gian tối đa 366 ngày.");
  });
});
