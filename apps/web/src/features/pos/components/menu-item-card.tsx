import * as React from "react";
import { Coffee, Layers } from "lucide-react";
import type { CatalogSellableItemResponse } from "@/api/generated/models";
import { getStartingPrice } from "../lib/pricing";
import { getAcronym } from "../lib/search";
import { formatVND } from "@/lib/utils";
import { playTapChirp } from "@/lib/sound";

export interface MenuItemCardProps {
  item: CatalogSellableItemResponse;
  categoryName?: string;
  onSelect: (item: CatalogSellableItemResponse) => void;
  disabled?: boolean;
  /** How many of this item the drafted round already holds. */
  orderedQuantity?: number;
}

export function MenuItemCard({
  item,
  categoryName,
  onSelect,
  disabled = false,
  orderedQuantity = 0,
}: MenuItemCardProps) {
  const [imageError, setImageError] = React.useState(false);
  const startingPrice = getStartingPrice(item);
  const hasSizes = Boolean(item.sizes && item.sizes.length > 0);
  const hasImage = Boolean(item.image_url) && !imageError;
  // The same acronym the search box matches on, so what is printed can be typed.
  const code = getAcronym(item.name ?? "").toUpperCase();

  const handleClick = () => {
    if (disabled) return;
    playTapChirp();
    onSelect(item);
  };

  return (
    <div
      role="button"
      tabIndex={disabled ? -1 : 0}
      onClick={handleClick}
      onKeyDown={(e) => {
        if (!disabled && (e.key === "Enter" || e.key === " ")) {
          e.preventDefault();
          handleClick();
        }
      }}
      className={`group flex flex-col justify-between rounded-2xl border border-border bg-card p-2.5 select-none transition-all shadow-card outline-none focus-visible:ring-2 focus-visible:ring-ring ${
        hasImage ? "min-h-[196px]" : ""
      } ${
        disabled
          ? "opacity-50 cursor-not-allowed"
          : "cursor-pointer hover:border-primary hover:shadow-card-hover active:scale-[0.98]"
      }`}
    >
      {/* Media Well: shorter when there is no picture to show */}
      <div
        className={`relative w-full overflow-hidden rounded-xl bg-muted flex items-center justify-center text-muted-foreground ${
          hasImage ? "aspect-[16/10] min-h-[104px]" : "h-16"
        }`}
      >
        {hasImage ? (
          <img
            src={item.image_url ?? undefined}
            alt={item.name ?? "Món"}
            loading="lazy"
            className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
            onError={() => setImageError(true)}
          />
        ) : (
          <div className="flex h-full w-full items-center justify-center bg-muted/60 text-muted-foreground">
            <Coffee className="h-8 w-8" />
          </div>
        )}

        {orderedQuantity > 0 && (
          <span
            role="img"
            aria-label={`Đang có ${orderedQuantity} trong đơn`}
            className="absolute top-2 left-2 flex h-6 min-w-6 items-center justify-center rounded-md bg-selected px-1.5 font-mono text-xs font-bold text-selected-foreground tabular-nums shadow-2xs"
          >
            {orderedQuantity}
          </span>
        )}

        {/* Multi-size indicator badge */}
        {hasSizes && (
          <div className="absolute top-2 right-2 flex items-center gap-1 rounded-md bg-background/90 backdrop-blur-xs px-2 py-0.5 text-2xs font-semibold text-foreground border border-border shadow-2xs">
            <Layers className="h-3 w-3 text-primary" />
            <span>{item.sizes?.length} cỡ</span>
          </div>
        )}
      </div>

      {/* Item Body */}
      <div className="mt-2.5 flex flex-col">
        {categoryName && (
          <span className="text-2xs font-semibold uppercase tracking-wider text-muted-foreground truncate">
            {categoryName}
          </span>
        )}
        <h3 className="text-sm font-semibold text-foreground line-clamp-2 leading-tight mt-0.5">
          {item.name}
        </h3>
      </div>

      {/* Price Readout */}
      <div className="mt-2 flex items-baseline justify-between gap-2 pt-1 border-t border-border/50">
        <span className="font-mono text-sm sm:text-base font-bold text-success">
          {hasSizes ? `Từ ${formatVND(startingPrice)}` : formatVND(startingPrice)}
        </span>
        {code && (
          <span data-slot="item-code" className="truncate font-mono text-2xs text-muted-foreground">
            {code}
          </span>
        )}
      </div>
    </div>
  );
}
