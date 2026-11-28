import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { RecipeCostSummary } from "./recipe-sheet";

describe("RecipeCostSummary", () => {
  it("shows cost, margin and % of a base Recipe against the selling price", () => {
    const html = renderToString(<RecipeCostSummary mode="base" priceVnd={25000} costVnd={6250} complete hasLines />);
    for (const text of ["Giá bán", formatVND(25000), "Giá vốn", formatVND(6250), "Lãi", formatVND(18750), "75%"]) {
      expect(html).toContain(text);
    }
  });

  it("warns when a line has no cost, and says when there is no Recipe yet", () => {
    expect(renderToString(<RecipeCostSummary mode="base" priceVnd={25000} costVnd={1200} complete={false} hasLines />)).toContain(
      "Thiếu giá nguyên liệu: giá vốn đang thấp hơn thực tế.",
    );
    expect(renderToString(<RecipeCostSummary mode="base" priceVnd={25000} costVnd={0} complete hasLines={false} />)).toContain(
      "Chưa có công thức",
    );
  });

  it("shows a Topping's surcharge against its signed cost delta", () => {
    const html = renderToString(<RecipeCostSummary mode="delta" priceVnd={5000} costVnd={-120} complete hasLines />);
    expect(html).toContain("Phụ thu");
    expect(html).toContain("Chênh giá vốn");
    expect(html).toContain(formatVND(-120));
  });

  it("shows no cost while the draft has invalid lines, rather than a figure that drops them", () => {
    const base = renderToString(<RecipeCostSummary mode="base" priceVnd={25000} costVnd={1200} complete hasLines draftInvalid />);
    expect(base).toContain("Sửa các dòng chưa hợp lệ để xem giá vốn.");
    expect(base).not.toContain(formatVND(1200));
    expect(base).not.toContain("Chưa có công thức");
    const delta = renderToString(<RecipeCostSummary mode="delta" priceVnd={5000} costVnd={-120} complete hasLines draftInvalid />);
    expect(delta).toContain("Sửa các dòng chưa hợp lệ để xem giá vốn.");
    expect(delta).not.toContain(formatVND(-120));
  });
});
