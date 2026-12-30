import { describe, expect, it } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { CashCountEntrySection } from "./cash-count-entry";

const noop = () => {};

describe("CashCountEntrySection", () => {
  it("renders guided expected cash, mode switcher, quick-fill, and live diff", () => {
    const html = renderToStaticMarkup(
      <CashCountEntrySection
        guided
        expectedCashVnd={1_330_500}
        countMode="quick"
        quickTotalInput="1330500"
        counts={{}}
        countedCash={1_330_500}
        totalLabel="Tổng tiền kiểm đếm:"
        onModeChange={noop}
        onQuickTotalInputChange={noop}
        onCountsChange={noop}
        onQuickFill={noop}
      />,
    );

    expect(html).toContain("Tiền mặt dự kiến trong két");
    expect(html).toContain(formatVND(1_330_500));
    expect(html).toContain("Điền bằng dự kiến");
    expect(html).toContain("Nhập tổng nhanh");
    expect(html).toContain("Đếm theo mệnh giá");
    expect(html).toContain("Khớp dự kiến");
  });

  it("renders blind denomination entry only when guided is false, ignoring expected cash", () => {
    const html = renderToStaticMarkup(
      <CashCountEntrySection
        guided={false}
        expectedCashVnd={1_330_500}
        countMode="quick"
        quickTotalInput="1330500"
        counts={{}}
        countedCash={0}
        totalLabel="Tổng tiền kiểm đếm:"
        onModeChange={noop}
        onQuickTotalInputChange={noop}
        onCountsChange={noop}
        onQuickFill={noop}
      />,
    );

    expect(html).toContain("Mệnh giá");
    expect(html).not.toContain("Tiền mặt dự kiến trong két");
    expect(html).not.toContain("Điền bằng dự kiến");
    expect(html).not.toContain("Nhập tổng nhanh");
    expect(html).not.toContain(formatVND(1_330_500));
  });
});
