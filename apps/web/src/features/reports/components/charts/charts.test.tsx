import { describe, expect, it, spyOn } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import {
  DonutShareChart,
  HorizontalRankChart,
  KdsStageChart,
  TimeSeriesChart,
} from "./index";
import {
  resolveLineDotColor,
  resolveLineStrokeSplit,
  resolveSeriesPointColor,
} from "./chart-format";

function renderWithoutWarnings(element: React.ReactElement): string {
  const warnSpy = spyOn(console, "warn").mockImplementation(() => {});
  const errorSpy = spyOn(console, "error").mockImplementation(() => {});
  try {
    const html = renderToStaticMarkup(element);
    expect(warnSpy).not.toHaveBeenCalled();
    expect(errorSpy).not.toHaveBeenCalled();
    return html;
  } finally {
    warnSpy.mockRestore();
    errorSpy.mockRestore();
  }
}

describe("shared chart primitives (SSR)", () => {
  it("renders TimeSeriesChart with data and shows empty message when all values are zero", () => {
    const html = renderToStaticMarkup(
      <TimeSeriesChart
        title="Doanh thu theo ngày"
        subtitle="7 ngày qua"
        data={[
          { key: "2026-12-25", label: "25/12", revenue: 500_000, orders: 10 },
          { key: "2026-12-26", label: "26/12", revenue: -50_000, orders: 2 },
        ]}
        series={[
          { dataKey: "revenue", label: "Doanh thu thuần", kind: "area", color: "var(--chart-1)" },
          { dataKey: "orders", label: "Số đơn", kind: "line", yAxis: "right", color: "var(--chart-3)" },
        ]}
      />,
    );
    expect(html).toContain("Doanh thu theo ngày");
    expect(html).toContain("7 ngày qua");
    expect(html).not.toContain("NaN");

    const emptyHtml = renderToStaticMarkup(
      <TimeSeriesChart
        title="Doanh thu theo ngày"
        emptyMessage="Không có dữ liệu."
        data={[{ key: "1", label: "26/12", revenue: 0 }]}
        series={[{ dataKey: "revenue", label: "Doanh thu", kind: "bar", color: "var(--chart-1)" }]}
      />,
    );
    expect(emptyHtml).toContain("Không có dữ liệu.");
  });

  it("renders DonutShareChart center KPI, side legend, and empty state on zero/negative slices", () => {
    const html = renderToStaticMarkup(
      <DonutShareChart
        title="Phương thức thanh toán"
        centerLabel="Thực thu"
        centerValue={formatVND(1_000_000)}
        slices={[
          { key: "cash", label: "Tiền mặt", value: 600_000 },
          { key: "qr", label: "VietQR", value: 400_000 },
        ]}
      />,
    );
    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Tiền mặt");
    expect(html).toContain("VietQR");
    expect(html).toContain("60%");
    expect(html).toContain("40%");
    expect(html).toContain(formatVND(1_000_000));

    const emptyHtml = renderToStaticMarkup(
      <DonutShareChart
        title="Phương thức thanh toán"
        centerLabel="Thực thu"
        centerValue="0 ₫"
        emptyMessage="Chưa có giao dịch."
        slices={[{ key: "cash", label: "Tiền mặt", value: -100 }]}
      />,
    );
    expect(emptyHtml).toContain("Chưa có giao dịch.");
  });

  it("renders HorizontalRankChart for rankings and diverging values", () => {
    const html = renderToStaticMarkup(
      <HorizontalRankChart
        title="Biến động giá nhập"
        diverging
        invertTone
        valueLabel="Biến động"
        formatValue={(v) => `${v > 0 ? "+" : ""}${v}%`}
        items={[
          { key: "milk", label: "Sữa tươi", value: 12.5 },
          { key: "beans", label: "Hạt cà phê", value: -4.2 },
        ]}
      />,
    );
    expect(html).toContain("Biến động giá nhập");
    expect(html).not.toContain("NaN");
  });

  it("renders KdsStageChart stages and P90 marker, or empty state when no timing data", () => {
    const html = renderToStaticMarkup(
      <KdsStageChart
        title="Cấu trúc thời gian pha chế (KDS)"
        waitSeconds={30}
        prepSeconds={90}
        handoffSeconds={20}
        totalSeconds={140}
        p90Seconds={210}
        wasteRatePct={1.5}
        totalUnits={40}
        fulfilledUnits={38}
      />,
    );
    expect(html).toContain("Chờ bắt đầu");
    expect(html).toContain("Pha chế");
    expect(html).toContain("Chờ giao");
    expect(html).toContain("P90");
    expect(html).toContain("03:30");

    const emptyHtml = renderToStaticMarkup(
      <KdsStageChart title="Cấu trúc thời gian pha chế (KDS)" emptyMessage="Chưa có dữ liệu KDS." />,
    );
    expect(emptyHtml).toContain("Chưa có dữ liệu KDS.");
  });

  it("scopes DonutShareChart legend layout to a local @container instead of @xl/manage", () => {
    const html = renderWithoutWarnings(
      <DonutShareChart
        title="Phương thức thanh toán"
        centerLabel="Thực thu"
        centerValue={formatVND(1_000_000)}
        slices={[
          { key: "cash", label: "Tiền mặt", value: 600_000 },
          { key: "qr", label: "VietQR", value: 400_000 },
        ]}
      />,
    );
    expect(html).toContain('class="@container"');
    expect(html).toContain("@md:grid-cols-[200px_1fr]");
    expect(html).not.toContain("@xl/manage:grid-cols-[200px_1fr]");
  });

  it("renders stacked mixed-sign bar series cleanly without warnings or NaN", () => {
    const html = renderWithoutWarnings(
      <TimeSeriesChart
        title="Thực thu theo từng ca"
        data={[
          { key: "s1", label: "Ca 1", netCash: 400_000, netQr: -150_000 },
          { key: "s2", label: "Ca 2", netCash: -80_000, netQr: -50_000 },
          { key: "s3", label: "Ca 3", netCash: 250_000, netQr: 120_000 },
        ]}
        series={[
          {
            dataKey: "netCash",
            label: "Tiền mặt",
            kind: "bar",
            color: "var(--chart-1)",
            stackId: "netSales",
          },
          {
            dataKey: "netQr",
            label: "VietQR",
            kind: "bar",
            color: "var(--chart-2)",
            stackId: "netSales",
          },
        ]}
      />,
    );
    expect(html).toContain("Thực thu theo từng ca");
    expect(html).not.toContain("NaN");
  });

  it("renders line negativeColor styling for crossing-zero, all-negative, and all-positive series", () => {
    const mixedHtml = renderWithoutWarnings(
      <TimeSeriesChart
        title="Lãi gộp theo ngày"
        data={[
          { key: "d1", label: "24/12", grossProfit: 300_000, revenue: 500_000 },
          { key: "d2", label: "25/12", grossProfit: 0, revenue: 100_000 },
          { key: "d3", label: "26/12", grossProfit: -100_000, revenue: 80_000 },
        ]}
        series={[
          { dataKey: "revenue", label: "Doanh thu", kind: "bar", color: "var(--chart-1)" },
          {
            dataKey: "grossProfit",
            label: "Lãi gộp",
            kind: "line",
            color: "var(--chart-2)",
            negativeColor: "var(--chart-5)",
          },
        ]}
      />,
    );
    expect(mixedHtml).toContain("Lãi gộp theo ngày");
    expect(mixedHtml).not.toContain("NaN");

    const allNegativeHtml = renderWithoutWarnings(
      <TimeSeriesChart
        title="Lãi gộp âm"
        data={[
          { key: "d1", label: "25/12", grossProfit: -50_000 },
          { key: "d2", label: "26/12", grossProfit: -120_000 },
        ]}
        series={[
          {
            dataKey: "grossProfit",
            label: "Lãi gộp",
            kind: "line",
            color: "var(--chart-2)",
            negativeColor: "var(--chart-5)",
          },
        ]}
      />,
    );
    expect(allNegativeHtml).toContain("Lãi gộp âm");
    expect(allNegativeHtml).not.toContain("NaN");

    const allPositiveHtml = renderWithoutWarnings(
      <TimeSeriesChart
        title="Lãi gộp dương"
        data={[
          { key: "d1", label: "25/12", grossProfit: 100_000 },
          { key: "d2", label: "26/12", grossProfit: 200_000 },
        ]}
        series={[
          {
            dataKey: "grossProfit",
            label: "Lãi gộp",
            kind: "line",
            color: "var(--chart-2)",
            negativeColor: "var(--chart-5)",
          },
        ]}
      />,
    );
    expect(allPositiveHtml).toContain("Lãi gộp dương");
    expect(allPositiveHtml).not.toContain("NaN");
  });
});

describe("TimeSeriesChart line color helpers", () => {
  it("resolves solid or zero-split gradient strokes across sign regimes", () => {
    expect(resolveLineStrokeSplit([], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "solid",
      color: "var(--chart-2)",
    });
    expect(resolveLineStrokeSplit([300, -100], "var(--chart-2)")).toEqual({
      kind: "solid",
      color: "var(--chart-2)",
    });
    expect(resolveLineStrokeSplit([0, 100], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "solid",
      color: "var(--chart-2)",
    });
    expect(resolveLineStrokeSplit([0, 0], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "solid",
      color: "var(--chart-2)",
    });
    expect(resolveLineStrokeSplit([-100, -50], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "solid",
      color: "var(--chart-5)",
    });
    expect(resolveLineStrokeSplit([-100, 0], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "solid",
      color: "var(--chart-5)",
    });
    expect(resolveLineStrokeSplit([-50, -50], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "solid",
      color: "var(--chart-5)",
    });
    expect(resolveLineStrokeSplit([300, -100], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "gradient",
      zeroOffset: 0.75,
      positiveColor: "var(--chart-2)",
      negativeColor: "var(--chart-5)",
    });
    expect(resolveLineStrokeSplit([100, -300], "var(--chart-2)", "var(--chart-5)")).toEqual({
      kind: "gradient",
      zeroOffset: 0.25,
      positiveColor: "var(--chart-2)",
      negativeColor: "var(--chart-5)",
    });
  });

  it("resolves point colors safely for negative, zero, positive, and invalid values", () => {
    expect(resolveSeriesPointColor(-1, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-5)");
    expect(resolveSeriesPointColor(0, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
    expect(resolveSeriesPointColor(42, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
    expect(resolveSeriesPointColor(-1, "var(--chart-2)")).toBe("var(--chart-2)");
    expect(resolveSeriesPointColor(null, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
    expect(resolveSeriesPointColor(undefined, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
    expect(resolveSeriesPointColor(Number.NaN, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
    expect(resolveSeriesPointColor(Number.NEGATIVE_INFINITY, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
  });

  it("skips line dots when coordinates or values are missing or non-finite", () => {
    expect(resolveLineDotColor(10, 20, -5, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-5)");
    expect(resolveLineDotColor(10, 20, 0, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
    expect(resolveLineDotColor(10, 20, 15, "var(--chart-2)", "var(--chart-5)")).toBe("var(--chart-2)");
    expect(resolveLineDotColor(Number.NaN, 20, -5, "var(--chart-2)", "var(--chart-5)")).toBeNull();
    expect(resolveLineDotColor(10, Number.POSITIVE_INFINITY, -5, "var(--chart-2)", "var(--chart-5)")).toBeNull();
    expect(resolveLineDotColor(10, 20, null, "var(--chart-2)", "var(--chart-5)")).toBeNull();
    expect(resolveLineDotColor(10, 20, Number.NaN, "var(--chart-2)", "var(--chart-5)")).toBeNull();
    expect(resolveLineDotColor(undefined, 20, 5, "var(--chart-2)", "var(--chart-5)")).toBeNull();
  });
});
