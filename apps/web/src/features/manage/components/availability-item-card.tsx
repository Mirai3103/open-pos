import { useState, type ReactElement } from "react";
import { AlertTriangle } from "lucide-react";
import { cn, formatVND } from "@/lib/utils";
import { SizeChip, StockSwitch } from "./availability-toggle";
import { StockIconGlyph } from "./stock-icon";
import { availabilityWarning, formatGroupRef, type AvailabilityKind } from "../lib/availability";
import type { StockCard as StockCardData } from "../lib/availability-cards";

export type CatalogDeepLinkTarget =
  | { view: "items"; item: string }
  | { view: "groups"; group: string };

export interface StockCardProps {
  card: StockCardData;
  onToggle: (kind: AvailabilityKind, id: string, next: boolean, name: string) => void;
  canAdministerCatalog?: boolean;
  hasOffOptionForGroup?: boolean;
  onInspectGroupOptions?: (groupName: string) => void;
  onOpenCatalog?: (target: CatalogDeepLinkTarget) => void;
}

function Thumbnail({ card }: { card: StockCardData }): ReactElement {
  const [failed, setFailed] = useState(false);
  return (
    <div className="relative flex h-16 w-16 shrink-0 @min-[21rem]:h-20 @min-[21rem]:w-20 items-center justify-center overflow-hidden rounded-xl border border-border bg-muted text-muted-foreground">
      {card.imageUrl && !failed ? (
        <img src={card.imageUrl} alt={card.name} loading="lazy" className="h-full w-full object-cover" onError={() => setFailed(true)} />
      ) : (
        <StockIconGlyph icon={card.icon} className="h-8 w-8 stroke-[1.5]" />
      )}
    </div>
  );
}

const ACTION_BUTTON_CLASS =
  "inline-flex w-fit cursor-pointer items-center rounded-lg border border-warning/40 bg-card px-2.5 py-1 text-2xs font-bold text-warning transition hover:bg-warning/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

/** One card of the "Kho & Món Tạm Hết" grid (design: settings.html renderStockGrid). */
export function StockCard({
  card,
  onToggle,
  canAdministerCatalog = false,
  hasOffOptionForGroup = false,
  onInspectGroupOptions,
  onOpenCatalog,
}: StockCardProps): ReactElement {
  const unorderable = card.available ? card.unorderable : null;
  const warning = availabilityWarning(unorderable);
  const detail = card.detail ? `${card.groupName} (${card.detail})` : card.groupName;

  const renderNextStep = (): ReactElement | null => {
    if (!unorderable) return null;
    switch (unorderable.reason) {
      case "NO_SIZE_AVAILABLE":
        return null;
      case "PRICING_INVALID":
        return canAdministerCatalog && onOpenCatalog ? (
          <button
            type="button"
            className={ACTION_BUTTON_CLASS}
            onClick={() => onOpenCatalog({ view: "items", item: card.id })}
          >
            Mở trong Thực đơn
          </button>
        ) : (
          <span className="text-2xs font-medium text-warning/90">Liên hệ Quản lý để thêm kích cỡ</span>
        );
      case "GROUP_RETIRED":
        return canAdministerCatalog && onOpenCatalog ? (
          <button
            type="button"
            className={ACTION_BUTTON_CLASS}
            onClick={() => onOpenCatalog({ view: "items", item: card.id })}
          >
            Mở trong Thực đơn
          </button>
        ) : (
          <span className="text-2xs font-medium text-warning/90">Liên hệ Quản lý để gỡ nhóm đã ngừng bán</span>
        );
      case "GROUP_UNSATISFIABLE": {
        if (hasOffOptionForGroup && unorderable.groupName && onInspectGroupOptions) {
          const groupName = unorderable.groupName;
          return (
            <button
              type="button"
              className={ACTION_BUTTON_CLASS}
              onClick={() => onInspectGroupOptions(groupName)}
            >
              {`Xem tùy chọn ${formatGroupRef(groupName)}`}
            </button>
          );
        }
        return canAdministerCatalog && unorderable.groupId && onOpenCatalog ? (
          <button
            type="button"
            className={ACTION_BUTTON_CLASS}
            onClick={() => onOpenCatalog({ view: "groups", group: unorderable.groupId! })}
          >
            Chỉnh nhóm trong Thực đơn
          </button>
        ) : (
          <span className="text-2xs font-medium text-warning/90">Liên hệ Quản lý để chỉnh nhóm tùy chọn</span>
        );
      }
      case "ITEM_UNAVAILABLE":
      case "ITEM_RETIRED":
      case "CATEGORY_RETIRED":
        return null;
    }
  };

  const nextStep = renderNextStep();

  return (
    <div
      className={cn(
        "@container flex min-h-[138px] flex-col justify-center gap-3 rounded-2xl border p-4 shadow-card transition-all duration-200 select-none hover:shadow-card-hover",
        !card.available
          ? "border-destructive/40 bg-destructive-soft/40"
          : warning
            ? "border-warning/50 bg-card hover:border-warning"
            : "border-border bg-card hover:border-input",
      )}
    >
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <Thumbnail card={card} />
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-1.5">
              <h3 className="truncate text-sm font-bold leading-snug text-foreground">{card.name}</h3>
              <span className="rounded-xs bg-muted px-1.5 py-0.5 font-mono text-3xs font-semibold text-muted-foreground">
                {card.code}
              </span>
            </div>
            <div className="mt-1 flex items-center gap-2">
              <span className="font-mono text-xs font-bold text-foreground">
                {card.priceVnd === null ? "—" : formatVND(card.priceVnd)}
              </span>
              <span className="text-muted-foreground/60">·</span>
              <span className="truncate text-2xs text-muted-foreground">{detail}</span>
            </div>
            {card.sizes.length > 0 && (
              <div className="mt-2 flex flex-wrap gap-2">
                {card.sizes.map((size) => (
                  <SizeChip
                    key={size.id}
                    checked={size.available}
                    label={size.name}
                    onChange={(next) => onToggle("size", size.id, next, `${card.name} (${size.name})`)}
                  />
                ))}
              </div>
            )}
          </div>
        </div>
        <StockSwitch checked={card.available} label={card.name} onChange={(next) => onToggle(card.kind, card.id, next, card.name)} />
      </div>

      {warning && (
        <div className="flex flex-col gap-2 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs text-warning">
          <p className="flex items-start gap-1.5 font-semibold">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span>{warning}</span>
          </p>
          {nextStep}
        </div>
      )}
    </div>
  );
}
