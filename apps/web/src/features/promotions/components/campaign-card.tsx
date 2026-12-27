import type { ReactElement } from "react";
import { Archive, Pencil } from "lucide-react";
import type {
  PromotionsCampaignResponse,
  PromotionsCampaignResponseStatus,
  PromotionsPromotionResponse,
} from "@/api/generated/models";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import {
  campaignStatusLabel,
  formatCampaignDates,
  formatPromotionValue,
  promotionSummary,
} from "../lib/promotion-summary";

const STATUS_BADGE_CLASSES: Record<PromotionsCampaignResponseStatus, string> = {
  RUNNING: "border-success/30 bg-success-soft text-success",
  UPCOMING: "border-primary/30 bg-primary-soft text-primary",
  ENDED: "border-border bg-muted text-muted-foreground",
  DISABLED: "border-warning/30 bg-warning-soft text-warning",
  ARCHIVED: "border-border bg-muted text-muted-foreground",
};

export interface CampaignCardProps {
  campaign: PromotionsCampaignResponse;
  showArchived: boolean;
  busyId: string | null;
  onEditCampaign: (campaign: PromotionsCampaignResponse) => void;
  onToggleCampaign: (campaign: PromotionsCampaignResponse) => void;
  onArchiveCampaign: (campaign: PromotionsCampaignResponse) => void;
  onNewPromotion: (campaign: PromotionsCampaignResponse) => void;
  onEditPromotion: (campaign: PromotionsCampaignResponse, promotion: PromotionsPromotionResponse) => void;
  onTogglePromotion: (promotion: PromotionsPromotionResponse) => void;
  onArchivePromotion: (promotion: PromotionsPromotionResponse) => void;
}

export function CampaignCard({
  campaign,
  showArchived,
  busyId,
  onEditCampaign,
  onToggleCampaign,
  onArchiveCampaign,
  onNewPromotion,
  onEditPromotion,
  onTogglePromotion,
  onArchivePromotion,
}: CampaignCardProps): ReactElement {
  const isArchived = Boolean(campaign.archived_at) || campaign.status === "ARCHIVED";
  const status = campaign.status ?? (campaign.enabled ? "RUNNING" : "DISABLED");
  const promotions = (campaign.promotions ?? []).filter((p) => showArchived || !p.archived_at);
  const campaignBusy = busyId !== null && busyId === campaign.id;

  return (
    <section
      className={cn(
        "overflow-hidden rounded-2xl border border-border bg-card shadow-2xs",
        isArchived && "opacity-75",
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/30 px-4 py-3 sm:px-5">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="truncate text-base font-bold text-foreground">{campaign.name}</h2>
            <span
              className={cn(
                "inline-flex items-center rounded-full border px-2.5 py-0.5 text-2xs font-bold",
                STATUS_BADGE_CLASSES[status],
              )}
            >
              {campaignStatusLabel(status)}
            </span>
          </div>
          <p className="text-xs font-medium text-muted-foreground">{formatCampaignDates(campaign)}</p>
        </div>

        {!isArchived && (
          <div className="flex flex-wrap items-center gap-2">
            <label className="flex h-12 min-h-[48px] cursor-pointer items-center gap-2 rounded-xl border border-border bg-card px-3 text-xs font-bold text-foreground">
              <Switch
                checked={Boolean(campaign.enabled)}
                disabled={campaignBusy}
                aria-label={`Bật chương trình ${campaign.name ?? ""}`}
                onCheckedChange={() => onToggleCampaign(campaign)}
              />
              <span>Bật</span>
            </label>
            <button
              type="button"
              disabled={campaignBusy}
              onClick={() => onEditCampaign(campaign)}
              className="flex h-12 min-h-[48px] items-center gap-1.5 rounded-xl border border-border bg-card px-3.5 text-xs font-bold text-foreground transition hover:bg-muted disabled:opacity-50"
            >
              <Pencil className="h-3.5 w-3.5" />
              Sửa
            </button>
            <button
              type="button"
              disabled={campaignBusy}
              onClick={() => onArchiveCampaign(campaign)}
              aria-label={`Lưu trữ chương trình ${campaign.name ?? ""}`}
              className="flex h-12 min-h-[48px] items-center gap-1.5 rounded-xl border border-destructive/30 bg-destructive-soft/60 px-3.5 text-xs font-bold text-destructive transition hover:bg-destructive-soft disabled:opacity-50"
            >
              <Archive className="h-3.5 w-3.5" />
              Lưu trữ
            </button>
          </div>
        )}
      </div>

      <div className="divide-y divide-border">
        {promotions.length === 0 ? (
          <p className="px-4 py-4 text-xs text-muted-foreground sm:px-5">
            Chưa có khuyến mãi nào trong chương trình này.
          </p>
        ) : (
          promotions.map((promo) => {
            const promoArchived = Boolean(promo.archived_at);
            const promoBusy = busyId !== null && busyId === promo.id;
            return (
              <div
                key={promo.id}
                className={cn(
                  "flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-5",
                  promoArchived && "opacity-70",
                )}
              >
                <div className="min-w-0 flex-1 space-y-0.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-sm font-bold text-foreground">{promo.name}</span>
                    <span className="font-mono text-xs font-bold text-primary">
                      {formatPromotionValue(promo)}
                    </span>
                    {promoArchived && (
                      <span className="inline-flex items-center rounded-full border border-border bg-muted px-2 py-0.5 text-2xs font-bold text-muted-foreground">
                        Đã lưu trữ
                      </span>
                    )}
                    {!promoArchived && !promo.enabled && (
                      <span className="inline-flex items-center rounded-full border border-warning/30 bg-warning-soft px-2 py-0.5 text-2xs font-bold text-warning">
                        Đang tắt
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-muted-foreground">{promotionSummary(promo)}</p>
                </div>

                {!isArchived && !promoArchived && (
                  <div className="flex flex-wrap items-center gap-2">
                    <label className="flex h-12 min-h-[48px] cursor-pointer items-center gap-2 rounded-xl border border-border bg-card px-3 text-xs font-bold text-foreground">
                      <Switch
                        checked={Boolean(promo.enabled)}
                        disabled={promoBusy}
                        aria-label={`Bật khuyến mãi ${promo.name ?? ""}`}
                        onCheckedChange={() => onTogglePromotion(promo)}
                      />
                      <span>Bật</span>
                    </label>
                    <button
                      type="button"
                      disabled={promoBusy}
                      onClick={() => onEditPromotion(campaign, promo)}
                      className="flex h-12 min-h-[48px] items-center gap-1.5 rounded-xl border border-border bg-card px-3.5 text-xs font-bold text-foreground transition hover:bg-muted disabled:opacity-50"
                    >
                      <Pencil className="h-3.5 w-3.5" />
                      Sửa
                    </button>
                    <button
                      type="button"
                      disabled={promoBusy}
                      aria-label={`Lưu trữ khuyến mãi ${promo.name ?? ""}`}
                      onClick={() => onArchivePromotion(promo)}
                      className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft/60 text-destructive transition hover:bg-destructive-soft disabled:opacity-50"
                    >
                      <Archive className="h-4 w-4" />
                    </button>
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>

      {!isArchived && (
        <div className="border-t border-border bg-muted/20 px-4 py-2.5 sm:px-5">
          <button
            type="button"
            disabled={campaignBusy}
            onClick={() => onNewPromotion(campaign)}
            className="flex h-12 min-h-[48px] items-center gap-1.5 rounded-xl border border-dashed border-primary/50 bg-card px-4 text-xs font-bold text-primary transition hover:bg-primary-soft disabled:opacity-50"
          >
            + Thêm khuyến mãi
          </button>
        </div>
      )}
    </section>
  );
}
