import { describe, expect, it } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { resolveReportRange } from "@/lib/date-range";
import { PromotionsReportPanel } from "./promotions-report-view";

function makeRange(preset: "today" | "7d") {
  const resolved = resolveReportRange({ preset }, new Date(2026, 11, 26, 12, 0));
  if (!resolved.ok) throw new Error("expected valid range");
  return resolved.range;
}

describe("PromotionsReportPanel", () => {
  it("renders summary totals and Campaign rows with nested Promotions, bill counts, and amounts", () => {
    const html = renderToStaticMarkup(
      <PromotionsReportPanel
        range={makeRange("7d")}
        report={{
          from: "2026-12-20T00:00:00+07:00",
          to: "2026-12-27T00:00:00+07:00",
          total_discount_vnd: 120_000,
          bill_count: 5,
          campaigns: [
            {
              campaign_id: "camp-1",
              campaign_name: "Mừng khai trương",
              bill_count: 4,
              discount_vnd: 90_000,
              promotions: [
                {
                  promotion_id: "promo-1",
                  promotion_name: "Cà phê -20%",
                  bill_count: 3,
                  discount_vnd: 60_000,
                },
                {
                  promotion_id: "promo-2",
                  promotion_name: "Bill lớn -10%",
                  bill_count: 2,
                  discount_vnd: 30_000,
                },
              ],
            },
            {
              campaign_id: "camp-2",
              campaign_name: "Giờ vàng buổi trưa",
              bill_count: 1,
              discount_vnd: 30_000,
              promotions: [
                {
                  promotion_id: "promo-3",
                  promotion_name: "Trà đào -30.000đ",
                  bill_count: 1,
                  discount_vnd: 30_000,
                },
              ],
            },
          ],
        }}
      />,
    );

    expect(html).toContain("Tổng giảm giá");
    expect(html).toContain(formatVND(120_000));
    expect(html).toContain("Số bill được giảm");
    expect(html).toContain("Mừng khai trương");
    expect(html).toContain(formatVND(90_000));
    expect(html).toContain("Cà phê -20%");
    expect(html).toContain(formatVND(60_000));
    expect(html).toContain("Bill lớn -10%");
    expect(html).toContain("Giờ vàng buổi trưa");
    expect(html).toContain("Trà đào -30.000đ");
    expect(html).toContain(formatVND(30_000));
    expect(html).toContain(">4<");
    expect(html).toContain(">3<");
    expect(html).toContain(">2<");
    expect(html).toContain(">5<");
    expect(html).not.toContain("Không có bill nào được giảm giá trong kỳ này");
  });

  it("renders empty state when there are no discounted bills in the period", () => {
    const html = renderToStaticMarkup(
      <PromotionsReportPanel
        range={makeRange("today")}
        report={{
          from: "2026-12-26T00:00:00+07:00",
          to: "2026-12-27T00:00:00+07:00",
          total_discount_vnd: 0,
          bill_count: 0,
          campaigns: [],
        }}
      />,
    );

    expect(html).toContain("Không có bill nào được giảm giá trong kỳ này");
    expect(html).toContain(formatVND(0));
  });

  it("renders the Giảm tay staff table even when campaigns are empty", () => {
    const html = renderToStaticMarkup(
      <PromotionsReportPanel
        range={makeRange("7d")}
        report={{
          from: "2026-12-20T00:00:00+07:00",
          to: "2026-12-27T00:00:00+07:00",
          total_discount_vnd: 45_000,
          bill_count: 2,
          campaigns: [],
          manual_discounts: [
            {
              staff_identity_id: "staff-1",
              display_name: "Nguyễn An",
              bill_count: 2,
              discount_vnd: 45_000,
            },
          ],
        }}
      />,
    );

    expect(html).toContain("Giảm tay");
    expect(html).toContain("Nguyễn An");
    expect(html).toContain(">2<");
    expect(html).toContain(formatVND(45_000));
    expect(html).not.toContain("Không có bill nào được giảm giá trong kỳ này");
  });
});
