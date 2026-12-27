import { formatVND } from "@/lib/utils";
import type { DiscountLineItem } from "../lib/discounts";

export interface DiscountLinesProps {
  lines: readonly DiscountLineItem[];
  className?: string;
}

/**
 * Shared deduction lines (`-20.000 ₫`): Promotions green, Charge Adjustments
 * neutral. Renders nothing when empty so undiscounted bills look identical to
 * before promotions existed.
 */
export function DiscountLines({ lines, className }: DiscountLinesProps) {
  if (lines.length === 0) return null;

  return (
    <div className={className ?? "space-y-0.5"}>
      {lines.map((line, index) => (
        <div
          key={`${line.name}-${index}`}
          className={`flex items-baseline justify-between gap-2 text-xs ${
            line.isAdjustment ? "text-muted-foreground" : "text-success"
          }`}
        >
          <span className="truncate">{line.name}</span>
          <span className="font-mono tabular-nums shrink-0">{`-${formatVND(line.amountVnd)}`}</span>
        </div>
      ))}
    </div>
  );
}
