import { useCallback, useState, type ReactElement } from "react";
import { Percent } from "lucide-react";
import type { PromotionsCampaignResponse, PromotionsPromotionResponse } from "@/api/generated/models";
import { StockToast, type StockToastMessage } from "@/components/feedback/stock-toast";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { useCatalogModel } from "@/features/catalog/api/use-catalog-admin";
import { useRetryableRequestId } from "@/lib/command";
import type { ApiError } from "@/lib/unwrap";
import { useCampaigns, usePromotionCommands } from "../api/use-promotions";
import { promotionErrorMessage } from "../lib/errors";
import { buildToggleCampaignBody, buildTogglePromotionBody } from "../lib/promotion-form";
import { ArchiveDialog } from "./archive-dialog";
import { CampaignCard } from "./campaign-card";
import { CampaignFormModal } from "./campaign-form-modal";
import { PromotionFormModal } from "./promotion-form-modal";

export interface PromotionsBoardProps {
  campaigns: PromotionsCampaignResponse[];
  isPending: boolean;
  error: ApiError | null;
  showArchived: boolean;
  busyId: string | null;
  onToggleShowArchived: (next: boolean) => void;
  onRetry: () => void;
  onNewCampaign: () => void;
  onEditCampaign: (campaign: PromotionsCampaignResponse) => void;
  onToggleCampaign: (campaign: PromotionsCampaignResponse) => void;
  onArchiveCampaign: (campaign: PromotionsCampaignResponse) => void;
  onNewPromotion: (campaign: PromotionsCampaignResponse) => void;
  onEditPromotion: (campaign: PromotionsCampaignResponse, promotion: PromotionsPromotionResponse) => void;
  onTogglePromotion: (promotion: PromotionsPromotionResponse) => void;
  onArchivePromotion: (promotion: PromotionsPromotionResponse) => void;
}

export function PromotionsBoard({
  campaigns,
  isPending,
  error,
  showArchived,
  busyId,
  onToggleShowArchived,
  onRetry,
  onNewCampaign,
  onEditCampaign,
  onToggleCampaign,
  onArchiveCampaign,
  onNewPromotion,
  onEditPromotion,
  onTogglePromotion,
  onArchivePromotion,
}: PromotionsBoardProps): ReactElement {
  if (isPending) {
    return (
      <div className="space-y-4">
        <div className="h-16 animate-pulse rounded-2xl bg-muted" />
        <div className="h-44 animate-pulse rounded-2xl bg-muted" />
        <div className="h-44 animate-pulse rounded-2xl bg-muted" />
      </div>
    );
  }

  if (error) {
    return (
      <div className="flex flex-col items-center gap-3 rounded-2xl border border-border bg-card p-12 text-center">
        <p role="alert" className="text-sm font-semibold text-destructive">
          {promotionErrorMessage(error)}
        </p>
        <Button onClick={onRetry} className="h-12 min-h-[48px] rounded-xl px-6">
          Thử lại
        </Button>
      </div>
    );
  }

  return (
    <div className="mx-auto w-full max-w-5xl space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <label className="flex h-12 min-h-[48px] cursor-pointer items-center gap-2 rounded-xl border border-border bg-card px-3.5 text-xs font-semibold text-foreground">
          <Switch
            checked={showArchived}
            aria-label="Hiện đã lưu trữ"
            onCheckedChange={onToggleShowArchived}
          />
          <span>Hiện đã lưu trữ</span>
        </label>
        <button
          type="button"
          onClick={onNewCampaign}
          className="flex h-12 min-h-[48px] items-center rounded-xl bg-primary px-5 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover active:scale-[0.98] sm:text-sm"
        >
          + Tạo chương trình
        </button>
      </div>

      {campaigns.length === 0 ? (
        <div className="flex flex-col items-center gap-3 rounded-2xl border border-dashed border-border bg-card p-12 text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-primary/30 bg-primary-soft text-primary">
            <Percent className="h-6 w-6" />
          </div>
          <p className="text-sm font-bold text-foreground">Chưa có chương trình khuyến mãi</p>
          <p className="max-w-sm text-xs text-muted-foreground">
            Tạo chương trình để thiết lập khuyến mãi tự động áp dụng cho món hoặc toàn bill tại quầy.
          </p>
          <button
            type="button"
            onClick={onNewCampaign}
            className="mt-1 flex h-12 min-h-[48px] items-center rounded-xl bg-primary px-5 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover sm:text-sm"
          >
            + Tạo chương trình
          </button>
        </div>
      ) : (
        <div className="space-y-4">
          {campaigns.map((campaign) => (
            <CampaignCard
              key={campaign.id}
              campaign={campaign}
              showArchived={showArchived}
              busyId={busyId}
              onEditCampaign={onEditCampaign}
              onToggleCampaign={onToggleCampaign}
              onArchiveCampaign={onArchiveCampaign}
              onNewPromotion={onNewPromotion}
              onEditPromotion={onEditPromotion}
              onTogglePromotion={onTogglePromotion}
              onArchivePromotion={onArchivePromotion}
            />
          ))}
        </div>
      )}
    </div>
  );
}

type ArchiveTarget =
  | { kind: "campaign"; campaign: PromotionsCampaignResponse }
  | { kind: "promotion"; promotion: PromotionsPromotionResponse };

export function PromotionsView(): ReactElement {
  const [showArchived, setShowArchived] = useState(false);
  const { campaigns, isPending, error, refetch } = useCampaigns(showArchived);
  const { model: catalog } = useCatalogModel();
  const commands = usePromotionCommands();
  const toggleIds = useRetryableRequestId();
  const archiveIds = useRetryableRequestId();

  const [busyId, setBusyId] = useState<string | null>(null);
  const [toast, setToast] = useState<StockToastMessage | null>(null);
  const [campaignEditor, setCampaignEditor] = useState<PromotionsCampaignResponse | "new" | null>(null);
  const [promotionEditor, setPromotionEditor] = useState<{
    campaign: PromotionsCampaignResponse;
    promotion: PromotionsPromotionResponse | null;
  } | null>(null);
  const [archiveTarget, setArchiveTarget] = useState<ArchiveTarget | null>(null);

  const dismissToast = useCallback(() => setToast(null), []);

  const handleToggleCampaign = async (campaign: PromotionsCampaignResponse) => {
    if (!campaign.id || busyId) return;
    const body = buildToggleCampaignBody(campaign);
    setBusyId(campaign.id);
    const result = await commands.updateCampaign(campaign.id, body, toggleIds.idFor({ campaignId: campaign.id, body }));
    setBusyId(null);
    if (!result.ok) {
      setToast({ text: result.message, tone: "error" });
      return;
    }
    toggleIds.reset();
    setToast({
      text: body.enabled ? `Đã bật chương trình ${campaign.name ?? ""}` : `Đã tắt chương trình ${campaign.name ?? ""}`,
      tone: "success",
    });
  };

  const handleTogglePromotion = async (promotion: PromotionsPromotionResponse) => {
    if (!promotion.id || busyId) return;
    const body = buildTogglePromotionBody(promotion);
    setBusyId(promotion.id);
    const result = await commands.updatePromotion(
      promotion.id,
      body,
      toggleIds.idFor({ promotionId: promotion.id, body }),
    );
    setBusyId(null);
    if (!result.ok) {
      setToast({ text: result.message, tone: "error" });
      return;
    }
    toggleIds.reset();
    setToast({
      text: body.enabled ? `Đã bật khuyến mãi ${promotion.name ?? ""}` : `Đã tắt khuyến mãi ${promotion.name ?? ""}`,
      tone: "success",
    });
  };

  return (
    <>
      <PromotionsBoard
        campaigns={campaigns}
        isPending={isPending}
        error={error}
        showArchived={showArchived}
        busyId={busyId}
        onToggleShowArchived={setShowArchived}
        onRetry={refetch}
        onNewCampaign={() => setCampaignEditor("new")}
        onEditCampaign={(c) => setCampaignEditor(c)}
        onToggleCampaign={(c) => void handleToggleCampaign(c)}
        onArchiveCampaign={(c) => setArchiveTarget({ kind: "campaign", campaign: c })}
        onNewPromotion={(c) => setPromotionEditor({ campaign: c, promotion: null })}
        onEditPromotion={(c, p) => setPromotionEditor({ campaign: c, promotion: p })}
        onTogglePromotion={(p) => void handleTogglePromotion(p)}
        onArchivePromotion={(p) => setArchiveTarget({ kind: "promotion", promotion: p })}
      />

      {campaignEditor !== null && (
        <CampaignFormModal
          key={campaignEditor === "new" ? "new-campaign" : campaignEditor.id}
          campaign={campaignEditor === "new" ? null : campaignEditor}
          onClose={() => setCampaignEditor(null)}
          onSaved={(text) => setToast({ text, tone: "success" })}
        />
      )}

      {promotionEditor !== null && (
        <PromotionFormModal
          key={promotionEditor.promotion?.id ?? `new-promo-${promotionEditor.campaign.id}`}
          campaign={promotionEditor.campaign}
          promotion={promotionEditor.promotion}
          catalog={catalog}
          onClose={() => setPromotionEditor(null)}
          onSaved={(text) => setToast({ text, tone: "success" })}
        />
      )}

      <ArchiveDialog
        open={archiveTarget !== null}
        title={archiveTarget?.kind === "campaign" ? "Lưu trữ chương trình" : "Lưu trữ khuyến mãi"}
        name={
          archiveTarget?.kind === "campaign"
            ? (archiveTarget.campaign.name ?? "")
            : (archiveTarget?.promotion.name ?? "")
        }
        description={
          archiveTarget?.kind === "campaign"
            ? "Chương trình và toàn bộ khuyến mãi bên trong sẽ ngừng áp dụng và ẩn khỏi danh sách mặc định."
            : "Khuyến mãi sẽ ngừng áp dụng và ẩn khỏi danh sách mặc định. Lịch sử hóa đơn vẫn được giữ."
        }
        onClose={() => setArchiveTarget(null)}
        onConfirm={async () => {
          if (!archiveTarget) return null;
          if (archiveTarget.kind === "campaign") {
            const id = archiveTarget.campaign.id;
            if (!id) return null;
            const result = await commands.archiveCampaign(id, archiveIds.idFor({ kind: "campaign", id }));
            if (!result.ok) return result.message;
            archiveIds.reset();
            setArchiveTarget(null);
            setToast({ text: `Đã lưu trữ chương trình ${archiveTarget.campaign.name ?? ""}`, tone: "success" });
            return null;
          }
          const id = archiveTarget.promotion.id;
          if (!id) return null;
          const result = await commands.archivePromotion(id, archiveIds.idFor({ kind: "promotion", id }));
          if (!result.ok) return result.message;
          archiveIds.reset();
          setArchiveTarget(null);
          setToast({ text: `Đã lưu trữ khuyến mãi ${archiveTarget.promotion.name ?? ""}`, tone: "success" });
          return null;
        }}
      />

      <StockToast toast={toast} onDismiss={dismissToast} />
    </>
  );
}
