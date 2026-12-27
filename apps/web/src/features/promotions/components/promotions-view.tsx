import { useCallback, useState, type ReactElement } from "react";
import { Percent } from "lucide-react";
import type {
  PromotionsCampaignResponse,
  PromotionsCampaignResponseStatus,
  PromotionsPromotionResponse,
} from "@/api/generated/models";
import { StockToast, type StockToastMessage } from "@/components/feedback/stock-toast";
import { Button } from "@/components/ui/button";
import { useCatalogModel } from "@/features/catalog/api/use-catalog-admin";
import type { CatalogModel } from "@/features/catalog/lib/catalog-model";
import { useRetryableRequestId } from "@/lib/command";
import type { ApiError } from "@/lib/unwrap";
import { cn } from "@/lib/utils";
import { useCampaigns, usePromotionCommands } from "../api/use-promotions";
import { promotionErrorMessage } from "../lib/errors";
import { campaignStatus, campaignStatusLabel } from "../lib/promotion-summary";
import { ArchiveDialog } from "./archive-dialog";
import { CampaignFormModal } from "./campaign-form-modal";
import { CampaignTable } from "./campaign-table";
import { PromotionFormModal } from "./promotion-form-modal";

const STATUS_ORDER: readonly PromotionsCampaignResponseStatus[] = [
  "RUNNING",
  "UPCOMING",
  "DISABLED",
  "ENDED",
  "ARCHIVED",
];

export interface PromotionsBoardProps {
  campaigns: PromotionsCampaignResponse[];
  catalog: CatalogModel;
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
  catalog,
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
  const [statusFilter, setStatusFilter] = useState<PromotionsCampaignResponseStatus | null>(null);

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

  const statuses = STATUS_ORDER.map((status) => ({
    status,
    count: campaigns.filter((c) => campaignStatus(c) === status).length,
  })).filter((s) => s.count > 0);
  // A filter whose last campaign changed status falls back to showing everything.
  const activeFilter = statuses.length > 1 && statuses.some((s) => s.status === statusFilter) ? statusFilter : null;
  const visible = activeFilter ? campaigns.filter((c) => campaignStatus(c) === activeFilter) : campaigns;

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={onNewCampaign}
          className="min-h-touch rounded-xl bg-primary px-5 text-sm font-bold text-primary-foreground transition hover:bg-primary-hover active:scale-[0.98]"
        >
          + Tạo chương trình
        </button>
        {statuses.length > 1 && (
          <div role="group" aria-label="Lọc theo trạng thái" className="flex flex-wrap gap-1">
            <FilterButton active={activeFilter === null} onClick={() => setStatusFilter(null)}>
              {`Tất cả ${campaigns.length}`}
            </FilterButton>
            {statuses.map(({ status, count }) => (
              <FilterButton key={status} active={activeFilter === status} onClick={() => setStatusFilter(status)}>
                {`${campaignStatusLabel(status)} ${count}`}
              </FilterButton>
            ))}
          </div>
        )}
        <label className="ml-auto flex min-h-touch cursor-pointer items-center gap-2 text-sm font-semibold text-foreground">
          <input
            type="checkbox"
            checked={showArchived}
            onChange={(e) => onToggleShowArchived(e.target.checked)}
            className="h-5 w-5 accent-primary"
          />
          Hiện đã lưu trữ
        </label>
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
        <CampaignTable
          campaigns={visible}
          catalog={catalog}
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
      )}
    </div>
  );
}

function FilterButton({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: string;
}): ReactElement {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        "min-h-touch rounded-xl px-3.5 text-sm font-semibold transition",
        active ? "bg-primary-soft text-primary" : "text-muted-foreground hover:bg-muted hover:text-foreground",
      )}
    >
      {children}
    </button>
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
    const enabled = !campaign.enabled;
    setBusyId(campaign.id);
    const result = await commands.setCampaignEnabled(
      campaign.id,
      enabled,
      toggleIds.idFor({ campaignId: campaign.id, enabled }),
    );
    setBusyId(null);
    if (!result.ok) {
      setToast({ text: result.message, tone: "error" });
      return;
    }
    toggleIds.reset();
    setToast({
      text: enabled ? `Đã bật chương trình ${campaign.name ?? ""}` : `Đã tắt chương trình ${campaign.name ?? ""}`,
      tone: "success",
    });
  };

  const handleTogglePromotion = async (promotion: PromotionsPromotionResponse) => {
    if (!promotion.id || busyId) return;
    const enabled = !promotion.enabled;
    setBusyId(promotion.id);
    const result = await commands.setPromotionEnabled(
      promotion.id,
      enabled,
      toggleIds.idFor({ promotionId: promotion.id, enabled }),
    );
    setBusyId(null);
    if (!result.ok) {
      setToast({ text: result.message, tone: "error" });
      return;
    }
    toggleIds.reset();
    setToast({
      text: enabled ? `Đã bật khuyến mãi ${promotion.name ?? ""}` : `Đã tắt khuyến mãi ${promotion.name ?? ""}`,
      tone: "success",
    });
  };

  return (
    <>
      <PromotionsBoard
        campaigns={campaigns}
        catalog={catalog}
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
