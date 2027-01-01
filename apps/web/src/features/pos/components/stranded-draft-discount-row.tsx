import type { SalesManualDiscountResponse } from "@/api/generated/models";
import { formatManualDiscountSummary } from "../lib/manual-discount";

interface StrandedDraftDiscountRowProps {
  discount: SalesManualDiscountResponse;
  disabled: boolean;
  onRemove?: () => void;
}

/** See `strandedDraftDiscount`: remove only, there is nothing to edit here. */
export function StrandedDraftDiscountRow({ discount, disabled, onRemove }: StrandedDraftDiscountRowProps) {
  return (
    <div className="flex items-center justify-between gap-2 text-xs">
      <span className="truncate text-muted-foreground">
        {`Chiết khấu đơn (món chưa gửi) ${formatManualDiscountSummary(discount)}`}
      </span>
      {onRemove && (
        <button
          type="button"
          disabled={disabled}
          onClick={() => onRemove()}
          className="inline-flex min-h-[44px] shrink-0 items-center px-1 font-semibold text-destructive hover:underline disabled:opacity-50 pointer-coarse:min-h-[48px]"
        >
          bỏ
        </button>
      )}
    </div>
  );
}
