import { Minus, Plus, Trash2, AlertCircle } from "lucide-react";
import type { SalesDraftEstimateItem, SalesDraftItemResponse } from "@/api/generated/models";
import { calculateItemUnitPrice, calculateLineTotal } from "../lib/pricing";
import { formatVND } from "@/lib/utils";
import { LinePrice } from "./line-price";
import { playTapChirp } from "@/lib/sound";

interface DraftItemRowProps {
  item: SalesDraftItemResponse;
  /** The server estimate's items; this row picks its own. */
  estimateItems?: readonly SalesDraftEstimateItem[];
  onEdit: (item: SalesDraftItemResponse) => void;
  onQuantityChange: (itemId: string, nextQty: number) => void;
  onRemove: (itemId: string) => void;
  disabled?: boolean;
}

export function DraftItemRow({
  item,
  estimateItems,
  onEdit,
  onQuantityChange,
  onRemove,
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
  const discountVnd =
    estimated && (estimated.net_vnd ?? 0) + (estimated.discount_vnd ?? 0) === lineTotal
      ? (estimated.discount_vnd ?? 0)
      : 0;
  const isAvailable = item.available ?? true;

  const optionSummary = [item.size_name, ...(item.selected_modifier_options ?? []).map((opt) => opt.name)]
    .filter(Boolean)
    .join(" · ");

  return (
    <div className="flex flex-col rounded-xl border border-border bg-card p-2.5 shadow-2xs gap-2 transition-all">
      {/* Top Row: name and options (tap to edit), line total */}
      <div className="flex items-start justify-between gap-2">
        <div
          role="button"
          tabIndex={0}
          onClick={() => {
            if (!disabled) {
              playTapChirp();
              onEdit(item);
            }
          }}
          onKeyDown={(e) => {
            if (!disabled && (e.key === "Enter" || e.key === " ")) {
              e.preventDefault();
              playTapChirp();
              onEdit(item);
            }
          }}
          className="min-w-0 flex-1 cursor-pointer select-none space-y-0.5 rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <div className="flex items-center gap-1.5 flex-wrap">
            <span className="text-sm font-bold text-foreground hover:text-primary transition-colors">
              {item.name}
            </span>
            {!isAvailable && (
              <span className="inline-flex items-center gap-1 rounded-xs bg-warning-soft text-warning border border-warning/30 px-1.5 py-0.5 text-2xs font-bold">
                <AlertCircle className="h-3 w-3" />
                Tạm hết hàng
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
        </div>

        <LinePrice menuVnd={lineTotal} discountVnd={discountVnd} className="text-sm font-bold text-foreground" />
      </div>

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
            className="h-11 w-11 min-h-[44px] min-w-[44px] rounded-xl text-muted-foreground hover:text-destructive hover:bg-destructive-soft flex items-center justify-center select-none active:scale-95 transition shrink-0 outline-none focus-visible:ring-2 focus-visible:ring-ring"
            aria-label="Xóa món"
          >
            <Trash2 className="h-4 w-4" />
          </button>

          {/* Stepper */}
          <div className="flex items-center rounded-xl border border-border bg-muted/40 p-0.5">
            <button
              type="button"
              disabled={disabled || quantity <= 1}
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
              disabled={disabled || quantity >= 9999}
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
