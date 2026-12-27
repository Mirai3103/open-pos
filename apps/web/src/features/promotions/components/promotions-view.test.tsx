import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { PromotionsCampaignResponse } from "@/api/generated/models";
import { EMPTY_CATALOG } from "@/features/catalog/lib/catalog-model";
import { ApiError } from "@/lib/unwrap";
import { ArchivePanel } from "./archive-dialog";
import { PromotionsBoard } from "./promotions-view";

const sampleCampaign: PromotionsCampaignResponse = {
  id: "c1",
  name: "Mừng khai trương",
  starts_on: "2027-01-01",
  ends_on: "2027-01-31",
  enabled: true,
  status: "RUNNING",
  promotions: [
    {
      id: "p1",
      name: "Cà phê -20%",
      enabled: true,
      scope: "ITEM",
      kind: "PERCENT",
      value: 20,
      whole_menu: true,
      windows: [{ weekday: 3, start_minute: 660, end_minute: 900 }],
    },
    {
      id: "p-archived",
      name: "KM cũ đã lưu trữ",
      enabled: false,
      scope: "BILL",
      kind: "FIXED",
      value: 5_000,
      archived_at: "2027-01-02T00:00:00Z",
    },
  ],
};

const baseBoard = {
  campaigns: [] as PromotionsCampaignResponse[],
  catalog: EMPTY_CATALOG,
  isPending: false,
  error: null as ApiError | null,
  showArchived: false,
  busyId: null as string | null,
  onToggleShowArchived: () => {},
  onRetry: () => {},
  onNewCampaign: () => {},
  onEditCampaign: () => {},
  onToggleCampaign: () => {},
  onArchiveCampaign: () => {},
  onNewPromotion: () => {},
  onEditPromotion: () => {},
  onTogglePromotion: () => {},
  onArchivePromotion: () => {},
};

describe("PromotionsBoard", () => {
  it("renders empty state when there are no campaigns", () => {
    const html = renderToString(<PromotionsBoard {...baseBoard} />);
    expect(html).toContain("Chưa có chương trình khuyến mãi");
    expect(html).toContain("+ Tạo chương trình");
  });

  it("renders load error state with retry action", () => {
    const html = renderToString(
      <PromotionsBoard {...baseBoard} error={new ApiError(500, "INTERNAL_ERROR", "boom")} />,
    );
    expect(html).toContain("Máy chủ gặp sự cố");
    expect(html).toContain("Thử lại");
  });

  it("renders a campaign's promotions as table rows and hides archived ones by default", () => {
    const html = renderToString(<PromotionsBoard {...baseBoard} campaigns={[sampleCampaign]} />);
    for (const heading of ["Mức giảm", "Áp dụng cho", "Điều kiện", "Thời gian"]) expect(html).toContain(heading);
    expect(html).toContain("Mừng khai trương");
    expect(html).toContain("01/01 – 31/01/2027");
    expect(html).toContain("Đang chạy");
    expect(html).toContain("Cà phê -20%");
    expect(html).toContain("Toàn bộ thực đơn");
    expect(html).toContain("Mọi bill");
    expect(html).toContain("11:00–15:00");
    expect(html).toContain("+ Thêm khuyến mãi");
    expect(html).not.toContain("KM cũ đã lưu trữ");
  });

  it("names every control after what it acts on", () => {
    const html = renderToString(<PromotionsBoard {...baseBoard} campaigns={[sampleCampaign]} />);
    expect(html).toContain('aria-label="Bật chương trình Mừng khai trương"');
    expect(html).toContain('aria-label="Thao tác khác với chương trình Mừng khai trương"');
    expect(html).toContain('aria-label="Bật khuyến mãi Cà phê -20%"');
    expect(html).toContain('aria-label="Thao tác khác với khuyến mãi Cà phê -20%"');
    expect(html).toContain('aria-label="Sửa khuyến mãi Cà phê -20%"');
  });

  it("shows a promotion's own dates", () => {
    const campaign = {
      ...sampleCampaign,
      promotions: [{ ...sampleCampaign.promotions![0], starts_on: "2027-01-10", ends_on: "2027-01-12" }],
    };
    expect(renderToString(<PromotionsBoard {...baseBoard} campaigns={[campaign]} />)).toContain("10/01 – 12/01/2027");
  });

  it("offers no controls on an archived campaign", () => {
    const campaign: PromotionsCampaignResponse = {
      ...sampleCampaign,
      status: "ARCHIVED",
      archived_at: "2027-01-02T00:00:00Z",
    };
    const html = renderToString(<PromotionsBoard {...baseBoard} campaigns={[campaign]} showArchived />);
    expect(html).toContain("Mừng khai trương");
    expect(html).not.toContain("Thao tác khác");
    expect(html).not.toContain("Sửa khuyến mãi");
    expect(html).not.toContain("+ Thêm khuyến mãi");
  });

  it("offers status filters only when campaigns differ in status", () => {
    const ended: PromotionsCampaignResponse = { ...sampleCampaign, id: "c2", name: "Noel", status: "ENDED" };
    const mixed = renderToString(<PromotionsBoard {...baseBoard} campaigns={[sampleCampaign, ended]} />);
    expect(mixed).toContain('aria-label="Lọc theo trạng thái"');
    const single = renderToString(<PromotionsBoard {...baseBoard} campaigns={[sampleCampaign]} />);
    expect(single).not.toContain("Lọc theo trạng thái");
  });

  it("renders archived promotions when showArchived is enabled", () => {
    const html = renderToString(
      <PromotionsBoard {...baseBoard} campaigns={[sampleCampaign]} showArchived />,
    );
    expect(html).toContain("KM cũ đã lưu trữ");
    expect(html).toContain("Đã lưu trữ");
  });
});

describe("ArchivePanel", () => {
  it("asks for confirmation with name and archive label", () => {
    const html = renderToString(
      <ArchivePanel
        title="Lưu trữ chương trình"
        name="Mừng khai trương"
        description="Chương trình sẽ ngừng áp dụng và ẩn khỏi danh sách mặc định."
        error={null}
        busy={false}
        onConfirm={() => {}}
        onClose={() => {}}
      />,
    );
    expect(html).toContain("Mừng khai trương");
    expect(html).toContain("Lưu trữ");
    expect(html).toContain("Hủy bỏ");
  });
});
