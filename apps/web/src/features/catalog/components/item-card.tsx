// apps/web/src/features/catalog/components/item-card.tsx
import type { ReactElement } from "react";
import { Coffee, Pencil } from "lucide-react";
import { cn } from "@/lib/utils";
import {
  BADGE_LABELS,
  displayCode,
  itemUnorderableBadgeLabel,
  priceLabel,
  type CatItem,
} from "../lib/catalog-model";

export interface ItemCardProps {
  item: CatItem;
  categoryName: string;
  groupCount: number;
  onOpen: () => void;
}

export function ItemCard({ item, categoryName, groupCount, onOpen }: ItemCardProps): ReactElement {
  const facts = [categoryName, item.sizes.length > 0 ? `${item.sizes.length} kích cỡ` : null, `${groupCount} nhóm topping`]
    .filter(Boolean)
    .join(" · ");
  const unorderableLabel = item.unorderable ? itemUnorderableBadgeLabel(item.unorderable) : null;
  const isItemUnavailable = item.unorderable?.reason === "ITEM_UNAVAILABLE";
  return (
    <button
      type="button"
      onClick={onOpen}
      className={cn(
        "group flex w-full gap-3.5 rounded-2xl border bg-card p-3.5 text-left shadow-2xs transition hover:shadow-sm active:scale-[0.99]",
        !unorderableLabel
          ? "border-border hover:border-primary/40"
          : isItemUnavailable
            ? "border-destructive/40 hover:border-destructive/60"
            : "border-warning/50 hover:border-warning",
      )}
    >
      <div className="flex h-20 w-20 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-muted">
        {item.imageUrl ? (
          <img src={item.imageUrl} alt="" loading="lazy" className="h-full w-full object-cover" />
        ) : (
          <Coffee className="h-7 w-7 text-muted-foreground" />
        )}
      </div>
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="rounded-md bg-muted px-1.5 py-0.5 font-mono text-3xs font-bold text-muted-foreground uppercase">
            {displayCode(item)}
          </span>
          {item.badge && (
            <span className="rounded-md bg-warning-soft px-1.5 py-0.5 text-3xs font-bold text-warning">
              {BADGE_LABELS[item.badge]}
            </span>
          )}
          {unorderableLabel && (
            <span
              className={cn(
                "rounded-md border px-1.5 py-0.5 text-3xs font-bold",
                isItemUnavailable
                  ? "border-destructive/30 bg-destructive-soft text-destructive"
                  : "border-warning/30 bg-warning-soft text-warning",
              )}
            >
              {unorderableLabel}
            </span>
          )}
        </div>
        <p className="truncate text-sm font-bold text-foreground">{item.name}</p>
        <p className="truncate text-2xs text-muted-foreground">{facts}</p>
        <p className="font-mono text-sm font-bold text-success">{priceLabel(item)}</p>
      </div>
      <Pencil className="h-4 w-4 shrink-0 text-muted-foreground/60 group-hover:text-primary" />
    </button>
  );
}
