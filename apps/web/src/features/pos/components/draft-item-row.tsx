import { Minus, Plus, Trash2, AlertCircle } from "lucide-react";
import type {
  CatalogSellableCategoryResponse,
  SalesDraftEstimateItem,
  SalesDraftItemResponse,
} from "@/api/generated/models";
import { getDraftItemWarning } from "../lib/draft-item-status";
import { formatManualDiscountSummary } from "../lib/manual-discount";
import { calculateItemUnitPrice, calculateLineTotal } from "../lib/pricing";
import { findCatalogItem } from "../lib/selection";
import { cn, formatVND } from "@/lib/utils";
import { LinePrice } from "./line-price";
import { playTapChirp } from "@/lib/sound";

const WARNING_TONES = {
  destructive: { badge: "bg-destructive-soft text-destructive border-destructive/30", hint: "text-destructive" },
  warning: { badge: "bg-warning-soft text-warning border-warning/30", hint: "text-warning" },
} as const;

interface DraftItemRowProps {
  item: SalesDraftItemResponse;
  /** The server estimate's items; this row picks its own. */
  estimateItems?: readonly SalesDraftEstimateItem[];
  /** The sellable menu; undefined until it has loaded. The picker only opens items on it. */
  menu?: CatalogSellableCategoryResponse[];
  onEdit: (item: SalesDraftItemResponse) => void;
  onQuantityChange: (itemId: string, nextQty: number) => void;
  onRemove: (itemId: string) => void;
  onEditDiscount?: (item: SalesDraftItemResponse) => void;
  onRemoveDiscount?: (itemId: string) => void;
  disabled?: boolean;
}

export function DraftItemRow({
  item,
  estimateItems,
  menu,
  onEdit,
  onQuantityChange,
  onRemove,
  onEditDiscount,
  onRemoveDiscount,
  disabled = false,
}: DraftItemRowProps) {
  const basePrice = item.price_vnd ?? 0;
  const surcharges = (item.selected_modifier_options ?? []).map(
    (opt) => opt.surcharge_vnd ?? 0,
  );
  const unitPrice = calculateItemUnitPrice(basePrice, surcharges);
  const quantity = item.quantity ?? 1;
  const lineTotal = calculateLineTotal(unitPrice, quantity);
  // Ignored unless it was priced for this same line total, as while an edit is in flight.
  const estimated = estimateItems?.find((entry) => entry.draft_item_id === item.id);
  const estimateFresh =
    estimated != null &&
    (estimated.net_vnd ?? 0) +
      (estimated.discount_vnd ?? 0) +
      (estimated.manual_discount_vnd ?? 0) ===
      lineTotal;
  const promoDiscountVnd = estimateFresh ? (estimated.discount_vnd ?? 0) : 0;
  const manualDiscountVnd = estimateFresh ? (estimated.manual_discount_vnd ?? 0) : 0;
  const discountVnd = promoDiscountVnd + manualDiscountVnd;
  const canEdit = !menu || findCatalogItem(menu, item.menu_item_id) !== null;
  const warning = getDraftItemWarning(item, canEdit);
  // Editing cannot fix the line, so it is neither tappable nor countable.
  const mustRemove = warning?.mustRemove ?? false;
  const edit = () => {
    if (disabled) return;
    playTapChirp();
    onEdit(item);
  };

  const optionSummary = [item.size_name, ...(item.selected_modifier_options ?? []).map((opt) => opt.name)]
    .filter(Boolean)
    .join(" · ");

  return (
    <div className="flex flex-col rounded-xl border border-border bg-card p-2.5 shadow-2xs gap-2 transition-all">
      {/* Top Row: name and options (tap to edit unless only removal is left), line total */}
      <div className="flex items-start justify-between gap-2">
        <div
          {...(!mustRemove && {
            role: "button",
            tabIndex: 0,
            onClick: edit,
            onKeyDown: (e: React.KeyboardEvent) => {
              if (!disabled && (e.key === "Enter" || e.key === " ")) {
                e.preventDefault();
                edit();
              }
            },
          })}
          className={cn(
            "min-w-0 flex-1 select-none space-y-0.5 rounded-lg outline-none",
            !mustRemove && "cursor-pointer focus-visible:ring-2 focus-visible:ring-ring",
          )}
        >
          <div className="flex items-center gap-1.5 flex-wrap">
            <span
              className={cn("text-sm font-bold text-foreground transition-colors", !mustRemove && "hover:text-primary")}
            >
              {item.name}
            </span>
            {warning && (
              <span
                className={cn(
                  "inline-flex items-center gap-1 rounded-xs border px-1.5 py-0.5 text-2xs font-bold",
                  WARNING_TONES[warning.tone].badge,
                )}
              >
                <AlertCircle className="h-3 w-3" />
                {warning.badge}
              </span>
            )}
          </div>

          {/* Size and Modifiers */}
          {optionSummary && (
            <p data-slot="item-options" className="text-2xs text-muted-foreground leading-tight">
              {optionSummary}
            </p>
          )}

          {/* Preparation Note */}
          {item.preparation_note && (
            <div className="pt-0.5">
              <span className="inline-flex items-center gap-1 rounded-md border border-warning/30 bg-warning-soft px-2 py-0.5 text-2xs font-semibold text-warning">
                <AlertCircle className="h-3 w-3 text-warning shrink-0" />
                {item.preparation_note}
              </span>
            </div>
          )}

          {/* Why the line cannot be ordered, and what to do about it */}
          {warning?.hint && (
            <p role="status" className={cn("text-2xs font-medium leading-tight", WARNING_TONES[warning.tone].hint)}>
              {warning.hint}
            </p>
          )}
        </div>

        <LinePrice menuVnd={lineTotal} discountVnd={discountVnd} className="text-sm font-bold text-foreground" />
      </div>

      {/* Automatic promotion and manual discount lines (server-calculated) */}
      {(promoDiscountVnd > 0 || item.manual_discount || (onEditDiscount && !mustRemove)) && (
        <div className="space-y-0.5 pl-1 text-2xs">
          {promoDiscountVnd > 0 && (
            <div className="flex items-baseline justify-between gap-2 text-success">
              <span className="truncate">Giảm giá món</span>
              <span className="font-mono tabular-nums shrink-0">{`-${formatVND(promoDiscountVnd)}`}</span>
            </div>
          )}
          {item.manual_discount && (
            <div className="flex items-center justify-between gap-2 text-success">
              <span className="flex min-w-0 items-center gap-1.5">
                <span className="truncate">{`Giảm tay ${formatManualDiscountSummary(item.manual_discount)}`}</span>
                {onEditDiscount && (
                  <button
                    type="button"
                    disabled={disabled}
                    onClick={() => onEditDiscount(item)}
                    className="inline-flex min-h-[44px] shrink-0 items-center px-1 font-semibold text-primary hover:underline disabled:opacity-50 pointer-coarse:min-h-[48px]"
                  >
                    sửa
                  </button>
                )}
                {onRemoveDiscount && item.id && (
                  <button
                    type="button"
                    disabled={disabled}
                    onClick={() => onRemoveDiscount(item.id!)}
                    className="inline-flex min-h-[44px] shrink-0 items-center px-1 font-semibold text-destructive hover:underline disabled:opacity-50 pointer-coarse:min-h-[48px]"
                  >
                    bỏ
                  </button>
                )}
              </span>
              {manualDiscountVnd > 0 && (
                <span className="font-mono tabular-nums shrink-0">{`-${formatVND(manualDiscountVnd)}`}</span>
              )}
            </div>
          )}
          {onEditDiscount && !item.manual_discount && !mustRemove && (
            <div className="flex items-center gap-1.5 text-muted-foreground">
              <span>Giảm tay</span>
              <button
                type="button"
                disabled={disabled}
                onClick={() => onEditDiscount(item)}
                className="inline-flex min-h-[44px] items-center px-1 font-semibold text-primary hover:underline disabled:opacity-50 pointer-coarse:min-h-[48px]"
              >
                + Giảm giá
              </button>
            </div>
          )}
        </div>
      )}

      {/* Bottom Row: unit price, delete, stepper. Wraps rather than clips on a narrow panel. */}
      <div className="flex flex-wrap items-center justify-between gap-1 pt-1.5 border-t border-border/50">
        <span className="font-mono text-xs text-muted-foreground">{`${formatVND(unitPrice)}/món`}</span>

        <div className="ml-auto flex items-center gap-1">
          {/* Delete Row Button */}
          <button
            type="button"
            disabled={disabled}
            onClick={() => {
              playTapChirp();
              if (item.id) onRemove(item.id);
            }}
            className={cn(
              "h-11 min-h-[44px] rounded-xl flex items-center justify-center select-none active:scale-95 transition shrink-0 outline-none focus-visible:ring-2 focus-visible:ring-ring",
              mustRemove
                ? "gap-1.5 px-3 text-xs font-bold bg-destructive-soft text-destructive border border-destructive/30 hover:bg-destructive/20 disabled:opacity-50"
                : "w-11 min-w-[44px] text-muted-foreground hover:text-destructive hover:bg-destructive-soft",
            )}
            aria-label="Xóa món"
          >
            <Trash2 className="h-4 w-4" />
            {mustRemove && "Xóa món"}
          </button>

          {/* Stepper */}
          <div className="flex items-center rounded-xl border border-border bg-muted/40 p-0.5">
            <button
              type="button"
              disabled={disabled || mustRemove || quantity <= 1}
              onClick={() => {
                playTapChirp();
                if (item.id) onQuantityChange(item.id, Math.max(1, quantity - 1));
              }}
              className="h-11 w-11 min-h-[44px] min-w-[44px] rounded-lg text-foreground hover:bg-card disabled:opacity-30 flex items-center justify-center select-none active:scale-90 transition outline-none focus-visible:ring-2 focus-visible:ring-ring"
              aria-label="Giảm số lượng"
            >
              <Minus className="h-4 w-4" />
            </button>
            <span className="w-7 text-center font-mono text-sm font-bold text-foreground tabular-nums">
              {quantity}
            </span>
            <button
              type="button"
              disabled={disabled || mustRemove || quantity >= 9999}
              onClick={() => {
                playTapChirp();
                if (item.id) onQuantityChange(item.id, Math.min(9999, quantity + 1));
              }}
              className="h-11 w-11 min-h-[44px] min-w-[44px] rounded-lg text-foreground hover:bg-card disabled:opacity-30 flex items-center justify-center select-none active:scale-90 transition outline-none focus-visible:ring-2 focus-visible:ring-ring"
              aria-label="Tăng số lượng"
            >
              <Plus className="h-4 w-4" />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
