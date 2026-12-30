import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { CheckTotalBreakdown } from "./check-total-breakdown";

describe("CheckTotalBreakdown", () => {
  it("renders subtotal, discount lines, and rows in order", () => {
    const html = renderToString(
      <CheckTotalBreakdown
        subtotal={{ valueVnd: 200_000 }}
        discountLines={[
          { name: "Giảm giá món", amountVnd: 20_000 },
          { name: "Bill lớn -10%", amountVnd: 18_000, isAdjustment: true },
        ]}
        rows={[
          { label: "Phải trả", valueVnd: 162_000, variant: "total", tone: "warning", divider: true },
          { label: "Còn phải thu", valueVnd: 62_000, variant: "secondary", tone: "warning", weight: "bold" },
        ]}
      />,
    );
    expect(html).toContain("Tạm tính");
    expect(html).toContain("200.000");
    expect(html).toContain("-20.000");
    expect(html).toContain("-18.000");
    expect(html).toContain("Phải trả");
    expect(html).toContain("162.000");
    expect(html).toContain("Còn phải thu");
    expect(html).toContain("62.000");
    expect(html.indexOf("Tạm tính")).toBeLessThan(html.indexOf("Giảm giá món"));
    expect(html.indexOf("Giảm giá món")).toBeLessThan(html.indexOf("Phải trả"));
    expect(html.indexOf("Phải trả")).toBeLessThan(html.indexOf("Còn phải thu"));
  });

  it("supports a custom subtotal label and omits absent blocks", () => {
    const html = renderToString(
      <CheckTotalBreakdown
        subtotal={{ label: "Tổng", valueVnd: 50_000 }}
        rows={[{ label: "Còn phải thu", valueVnd: 50_000 }]}
      />,
    );
    expect(html).toContain("Tổng");
    expect(html).not.toContain("Tạm tính");
  });

  it("renders row variants, tones, weights, dividers and dimming", () => {
    const html = renderToString(
      <CheckTotalBreakdown
        rows={[
          { label: "Total warning", valueVnd: 1, variant: "total", tone: "warning", divider: true },
          { label: "Total success", valueVnd: 2, variant: "total", tone: "success" },
          { label: "Total foreground", valueVnd: 3, variant: "total", tone: "foreground", dimmed: true },
          { label: "Compact", valueVnd: 4, variant: "totalCompact", divider: true },
          { label: "Strong secondary", valueVnd: 5, variant: "secondary", tone: "warning", weight: "bold" },
          { label: "Normal secondary", valueVnd: 6 },
        ]}
      />,
    );
    expect(html).toContain("text-warning");
    expect(html).toContain("text-success");
    expect(html).toContain("text-foreground");
    expect(html).toContain("border-t");
    expect(html).toContain("opacity-50");
    expect(html).toContain("text-2xl");
    expect(html).toContain("text-xs");
    expect(html).toContain("font-bold");
    expect(html).toContain("font-semibold");
    // Compact row uses text-sm bold and has no 2xl amount.
    const compactClass =
      /<div class="([^"]*)"><span>Compact<\/span>/.exec(html)?.[1] ?? "";
    expect(compactClass).toContain("text-sm");
    expect(compactClass).not.toContain("text-2xl");
  });
});
