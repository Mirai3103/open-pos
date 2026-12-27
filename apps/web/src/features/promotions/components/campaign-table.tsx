import type { ReactElement } from "react";
import { Archive, MoreHorizontal, Pencil } from "lucide-react";
import type {
  PromotionsCampaignResponse,
  PromotionsCampaignResponseStatus,
  PromotionsPromotionResponse,
} from "@/api/generated/models";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Switch } from "@/components/ui/switch";
import type { CatalogModel } from "@/features/catalog/lib/catalog-model";
import { cn } from "@/lib/utils";
import {
  campaignStatus,
  campaignStatusLabel,
  formatDateRange,
  formatPromotionValue,
  formatWindowHours,
  groupWindows,
  ISO_WEEKDAYS,
  promotionBillCondition,
  promotionCap,
  promotionTarget,
  WEEKDAY_LABELS,
  type GroupedWindow,
} from "../lib/promotion-summary";

const STATUS_BADGE_CLASSES: Record<PromotionsCampaignResponseStatus, string> = {
  RUNNING: "bg-success-soft text-success",
  UPCOMING: "bg-info-soft text-info",
  ENDED: "bg-muted text-muted-foreground",
  DISABLED: "bg-warning-soft text-warning",
  ARCHIVED: "bg-muted text-muted-foreground",
};

export interface CampaignTableProps {
  campaigns: PromotionsCampaignResponse[];
  catalog: CatalogModel;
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

/**
 * Every campaign as a table group, its promotions as rows. Below 56rem of
 * container width the cells stack, so nothing scrolls sideways on a tablet.
 */
export function CampaignTable({ campaigns, ...rest }: CampaignTableProps): ReactElement {
  return (
    <div className="@container">
      <div className="overflow-hidden rounded-2xl border border-border bg-card">
        <table className="block w-full text-left text-sm @4xl:table @4xl:table-fixed">
          <caption className="sr-only">Chương trình và khuyến mãi</caption>
          <colgroup className="hidden @4xl:table-column-group">
            <col className="w-32" />
            <col />
            <col />
            <col className="w-48" />
            <col className="w-56" />
            <col className="w-28" />
          </colgroup>
          <thead className="hidden bg-muted text-xs text-muted-foreground @4xl:table-header-group">
            <tr>
              <th scope="col" className="py-3 pl-5 pr-2">Mức giảm</th>
              <th scope="col" className="px-2 py-3">Khuyến mãi</th>
              <th scope="col" className="px-2 py-3">Áp dụng cho</th>
              <th scope="col" className="px-2 py-3">Điều kiện</th>
              <th scope="col" className="px-2 py-3">Thời gian</th>
              <th scope="col" className="px-2 py-3">
                <span className="sr-only">Thao tác</span>
              </th>
            </tr>
          </thead>
          {campaigns.map((campaign) => (
            <CampaignRows key={campaign.id} campaign={campaign} {...rest} />
          ))}
        </table>
      </div>
    </div>
  );
}

function CampaignRows({
  campaign,
  catalog,
  showArchived,
  busyId,
  onEditCampaign,
  onToggleCampaign,
  onArchiveCampaign,
  onNewPromotion,
  onEditPromotion,
  onTogglePromotion,
  onArchivePromotion,
}: Omit<CampaignTableProps, "campaigns"> & { campaign: PromotionsCampaignResponse }): ReactElement {
  const status = campaignStatus(campaign);
  const isArchived = status === "ARCHIVED";
  const dormant = isArchived || status === "ENDED" || status === "DISABLED";
  const promotions = (campaign.promotions ?? []).filter((p) => showArchived || !p.archived_at);
  const busy = busyId !== null && busyId === campaign.id;
  const name = campaign.name ?? "";

  return (
    <tbody className="block border-t border-border first-of-type:border-t-0 @4xl:table-row-group">
      <tr className="block bg-muted/40 @4xl:table-row">
        <th scope="rowgroup" colSpan={6} className="block py-2 pl-5 pr-2 font-normal @4xl:table-cell">
          <div className="flex min-h-touch flex-wrap items-center gap-x-3 gap-y-1">
            <h2 className="text-base font-bold break-words text-foreground">{name}</h2>
            <span className={cn("rounded-full px-2.5 py-0.5 text-xs font-semibold", STATUS_BADGE_CLASSES[status])}>
              {campaignStatusLabel(status)}
            </span>
            <span className="text-xs text-muted-foreground">{formatDateRange(campaign)}</span>
            {!isArchived && (
              <div className="ml-auto flex items-center">
                <button
                  type="button"
                  disabled={busy}
                  aria-label={`Thêm khuyến mãi vào ${name}`}
                  onClick={() => onNewPromotion(campaign)}
                  className="mr-2 min-h-touch rounded-xl px-4 text-sm font-semibold text-primary transition hover:bg-primary-soft focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
                >
                  + Thêm khuyến mãi
                </button>
                <RowControls
                  target={`chương trình ${name}`}
                  enabled={Boolean(campaign.enabled)}
                  busy={busy}
                  onToggle={() => onToggleCampaign(campaign)}
                  onEdit={() => onEditCampaign(campaign)}
                  onArchive={() => onArchiveCampaign(campaign)}
                />
              </div>
            )}
          </div>
        </th>
      </tr>

      {promotions.length === 0 && (
        <tr className="block border-t border-border @4xl:table-row">
          <td colSpan={6} className="block px-5 py-5 text-sm text-muted-foreground @4xl:table-cell">
            Chưa có khuyến mãi nào trong chương trình này.
          </td>
        </tr>
      )}
      {promotions.map((promo) => (
        <PromotionRow
          key={promo.id}
          promo={promo}
          catalog={catalog}
          dormant={dormant}
          editable={!isArchived && !promo.archived_at}
          busy={busyId !== null && busyId === promo.id}
          onEdit={() => onEditPromotion(campaign, promo)}
          onToggle={() => onTogglePromotion(promo)}
          onArchive={() => onArchivePromotion(promo)}
        />
      ))}
    </tbody>
  );
}

interface PromotionRowProps {
  promo: PromotionsPromotionResponse;
  catalog: CatalogModel;
  /** The campaign itself is not running, so the promotion cannot apply. */
  dormant: boolean;
  editable: boolean;
  busy: boolean;
  onEdit: () => void;
  onToggle: () => void;
  onArchive: () => void;
}

const DETAIL_CELL = "col-span-2 block px-0 py-0.5 break-words @4xl:table-cell @4xl:px-2 @4xl:py-3";

function PromotionRow({
  promo,
  catalog,
  dormant,
  editable,
  busy,
  onEdit,
  onToggle,
  onArchive,
}: PromotionRowProps): ReactElement {
  const name = promo.name ?? "";
  const muted = dormant || !promo.enabled || Boolean(promo.archived_at);
  const note = promo.archived_at ? "Đã lưu trữ" : promo.enabled ? null : "Đang tắt";
  const cap = promotionCap(promo);

  return (
    <tr
      className={cn(
        "relative grid grid-cols-[minmax(0,1fr)_auto] items-center border-t border-border py-3 pl-5 pr-2 @4xl:table-row @4xl:h-18 @4xl:p-0",
        editable && "transition-colors hover:bg-muted/40",
        muted ? "text-muted-foreground" : "text-foreground",
      )}
    >
      <td
        className={cn(
          "block font-mono text-lg font-bold whitespace-nowrap @4xl:table-cell @4xl:py-3 @4xl:pl-5 @4xl:pr-2",
          !muted && "text-primary",
        )}
      >
        {formatPromotionValue(promo)}
      </td>
      <td className={cn(DETAIL_CELL, "row-start-2 font-semibold")}>
        {editable ? (
          // The button's hit area covers the row; the controls sit above it.
          <button
            type="button"
            disabled={busy}
            aria-label={`Sửa khuyến mãi ${name}`}
            onClick={onEdit}
            className="max-w-full text-left break-words outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset"
          >
            {name}
          </button>
        ) : (
          name
        )}
        {note && <div className="text-xs font-semibold text-muted-foreground">{note}</div>}
      </td>
      <td className={DETAIL_CELL}>{promotionTarget(promo, catalog)}</td>
      <td className={DETAIL_CELL}>
        {promotionBillCondition(promo)}
        {cap && <div className="text-xs text-muted-foreground">{cap}</div>}
      </td>
      <td className={DETAIL_CELL}>
        <PromotionSchedule promo={promo} />
      </td>
      <td className="col-start-2 row-start-1 block @4xl:table-cell @4xl:pr-2">
        {editable && (
          <div className="relative z-10 flex justify-end">
            <RowControls
              target={`khuyến mãi ${name}`}
              enabled={Boolean(promo.enabled)}
              busy={busy}
              onToggle={onToggle}
              onEdit={onEdit}
              onArchive={onArchive}
            />
          </div>
        )}
      </td>
    </tr>
  );
}

function PromotionSchedule({ promo }: { promo: PromotionsPromotionResponse }): ReactElement {
  const dates = formatDateRange(promo);
  const windows = groupWindows(promo.windows);
  return (
    <div className="space-y-1.5">
      {dates && <div>{dates}</div>}
      {windows.length === 0
        ? !dates && <div>Cả ngày, mọi ngày</div>
        : windows.map((w) => <WindowStrip key={`${w.startMinute}-${w.endMinute}`} window={w} />)}
    </div>
  );
}

function WindowStrip({ window }: { window: GroupedWindow }): ReactElement {
  const hours = formatWindowHours(window);
  if (window.weekdays.length === ISO_WEEKDAYS.length) return <div>{`${hours}, mọi ngày`}</div>;
  return (
    <div>
      {hours}
      <span className="sr-only">{` ${window.weekdays.map((d) => WEEKDAY_LABELS[d]).join(", ")}`}</span>
      <div aria-hidden className="mt-0.5 flex gap-0.5">
        {ISO_WEEKDAYS.map((day) => (
          <span
            key={day}
            className={cn(
              "w-7 rounded-md text-center text-xs leading-5",
              window.weekdays.includes(day) ? "bg-primary-soft font-semibold text-primary" : "text-muted-foreground",
            )}
          >
            {WEEKDAY_LABELS[day]}
          </span>
        ))}
      </div>
    </div>
  );
}

interface RowControlsProps {
  /** Vietnamese noun phrase completing every control's name, e.g. "khuyến mãi Cà phê -20%". */
  target: string;
  enabled: boolean;
  busy: boolean;
  onToggle: () => void;
  onEdit: () => void;
  onArchive: () => void;
}

function RowControls({ target, enabled, busy, onToggle, onEdit, onArchive }: RowControlsProps): ReactElement {
  return (
    <>
      <label className="flex min-h-touch cursor-pointer items-center px-3">
        <Switch checked={enabled} disabled={busy} aria-label={`Bật ${target}`} onCheckedChange={onToggle} />
      </label>
      <DropdownMenu>
        <DropdownMenuTrigger
          disabled={busy}
          aria-label={`Thao tác khác với ${target}`}
          className="flex size-12 items-center justify-center rounded-xl text-muted-foreground transition outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
        >
          <MoreHorizontal aria-hidden className="size-5" />
        </DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuItem onClick={onEdit}>
            <Pencil aria-hidden />
            Sửa
          </DropdownMenuItem>
          <DropdownMenuItem variant="destructive" onClick={onArchive}>
            <Archive aria-hidden />
            Lưu trữ
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  );
}
