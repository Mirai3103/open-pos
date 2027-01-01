import type { ReactElement } from "react";
import type { SalesManualDiscountResponse } from "@/api/generated/models";
import { formatManualDiscountSummary } from "../lib/manual-discount";

/** Inline text action sized to the 44 px touch floor (48 px on coarse pointers). */
const INLINE_ACTION =
  "inline-flex min-h-[44px] items-center px-1 font-semibold hover:underline disabled:opacity-50 pointer-coarse:min-h-[48px]";

export interface BillDiscountControlProps {
  discount: SalesManualDiscountResponse | null | undefined;
  disabled?: boolean;
  onEdit: () => void;
  onRemove?: () => void;
}

/** The bill-level manual discount row shared by all three bill panels. */
export function BillDiscountControl({
  discount,
  disabled = false,
  onEdit,
  onRemove,
}: BillDiscountControlProps): ReactElement {
  return (
    <div className="flex items-center justify-between gap-2 text-xs">
      <span className="truncate text-muted-foreground">
        {discount
          ? `Chiết khấu đơn ${formatManualDiscountSummary(discount)}`
          : "Chiết khấu đơn"}
      </span>
      <span className="flex shrink-0 items-center gap-2">
        {discount ? (
          <>
            <button
              type="button"
              disabled={disabled}
              onClick={() => onEdit()}
              className={`${INLINE_ACTION} text-primary`}
            >
              sửa
            </button>
            {onRemove && (
              <button
                type="button"
                disabled={disabled}
                onClick={() => onRemove()}
                className={`${INLINE_ACTION} text-destructive`}
              >
                bỏ
              </button>
            )}
          </>
        ) : (
          <button
            type="button"
            disabled={disabled}
            onClick={() => onEdit()}
            className={`${INLINE_ACTION} text-primary`}
          >
            + Giảm giá
          </button>
        )}
      </span>
    </div>
  );
}

export interface ItemDiscountControlProps {
  manualDiscount: SalesManualDiscountResponse | null | undefined;
  disabled?: boolean;
  onEdit: () => void;
  onRemove?: () => void;
}

/** The committed-line manual discount row shared by DineInPanel and CheckPanel. */
export function ItemDiscountControl({
  manualDiscount,
  disabled = false,
  onEdit,
  onRemove,
}: ItemDiscountControlProps): ReactElement {
  return (
    <div className="flex items-center gap-1.5 pl-2 pt-0.5 text-2xs">
      <span className="text-muted-foreground">
        {manualDiscount
          ? `Giảm tay ${formatManualDiscountSummary(manualDiscount)}`
          : "Giảm tay"}
      </span>
      {manualDiscount ? (
        <>
          <button
            type="button"
            disabled={disabled}
            onClick={() => onEdit()}
            className={`${INLINE_ACTION} text-primary`}
          >
            sửa
          </button>
          {onRemove && (
            <button
              type="button"
              disabled={disabled}
              onClick={() => onRemove()}
              className={`${INLINE_ACTION} text-destructive`}
            >
              bỏ
            </button>
          )}
        </>
      ) : (
        <button
          type="button"
          disabled={disabled}
          onClick={() => onEdit()}
          className={`${INLINE_ACTION} text-primary`}
        >
          + Giảm giá
        </button>
      )}
    </div>
  );
}
