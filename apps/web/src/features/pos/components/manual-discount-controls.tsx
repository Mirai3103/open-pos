import type { ReactElement } from "react";
import type { SalesManualDiscountResponse } from "@/api/generated/models";
import { formatManualDiscountSummary } from "../lib/manual-discount";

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
              className="font-semibold text-primary hover:underline disabled:opacity-50"
            >
              sửa
            </button>
            {onRemove && (
              <button
                type="button"
                disabled={disabled}
                onClick={() => onRemove()}
                className="font-semibold text-destructive hover:underline disabled:opacity-50"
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
            className="font-semibold text-primary hover:underline disabled:opacity-50"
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
            className="font-semibold text-primary hover:underline disabled:opacity-50"
          >
            sửa
          </button>
          {onRemove && (
            <button
              type="button"
              disabled={disabled}
              onClick={() => onRemove()}
              className="font-semibold text-destructive hover:underline disabled:opacity-50"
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
          className="font-semibold text-primary hover:underline disabled:opacity-50"
        >
          + Giảm giá
        </button>
      )}
    </div>
  );
}
