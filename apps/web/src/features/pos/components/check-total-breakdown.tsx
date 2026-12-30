import type { ReactElement } from "react";
import type { DiscountLineItem } from "@/lib/discounts";
import { cn, formatVND } from "@/lib/utils";
import { DiscountLines } from "./discount-lines";

export type CheckTotalTone = "foreground" | "success" | "warning";
export type CheckTotalRowVariant = "total" | "totalCompact" | "secondary";

export interface CheckTotalRow {
  label: string;
  valueVnd: number;
  variant?: CheckTotalRowVariant;
  tone?: CheckTotalTone;
  weight?: "semibold" | "bold";
  divider?: boolean;
  dimmed?: boolean;
}

export interface CheckTotalBreakdownProps {
  /** The "Tạm tính" row rendered above the deduction lines when present. */
  subtotal?: { label?: string; valueVnd: number };
  discountLines?: readonly DiscountLineItem[];
  rows: readonly CheckTotalRow[];
}

const TONE_CLASS: Record<CheckTotalTone, string> = {
  foreground: "text-foreground",
  success: "text-success",
  warning: "text-warning",
};

/**
 * One checkout-style money summary shared by DineInPanel, CheckPanel, and
 * DraftPanel: optional subtotal, deduction lines, then semantic total rows.
 */
export function CheckTotalBreakdown({
  subtotal,
  discountLines = [],
  rows,
}: CheckTotalBreakdownProps): ReactElement {
  return (
    <>
      {subtotal && (
        <div className="flex items-baseline justify-between text-xs text-muted-foreground">
          <span>{subtotal.label ?? "Tạm tính"}</span>
          <span className="font-mono font-semibold text-foreground tabular-nums">
            {formatVND(subtotal.valueVnd)}
          </span>
        </div>
      )}
      <DiscountLines lines={discountLines} />
      {rows.map((row, index) => {
        const tone = row.tone ?? "foreground";
        const variant = row.variant ?? "secondary";
        if (variant === "total") {
          return (
            <div
              key={index}
              className={cn(
                "flex items-baseline justify-between",
                row.divider && "pt-1 border-t border-border/50",
                row.dimmed && "opacity-50 transition-opacity",
              )}
            >
              <span className="text-sm font-bold text-foreground">{row.label}</span>
              <span
                className={cn(
                  "font-mono text-2xl font-bold tabular-nums",
                  TONE_CLASS[tone],
                )}
              >
                {formatVND(row.valueVnd)}
              </span>
            </div>
          );
        }
        if (variant === "totalCompact") {
          return (
            <div
              key={index}
              className={cn(
                "flex items-baseline justify-between text-sm font-bold text-foreground",
                row.divider && "pt-1 border-t border-border/50",
                row.dimmed && "opacity-50 transition-opacity",
              )}
            >
              <span>{row.label}</span>
              <span className={cn("font-mono tabular-nums", TONE_CLASS[tone])}>
                {formatVND(row.valueVnd)}
              </span>
            </div>
          );
        }
        return (
          <div
            key={index}
            className={cn(
              "flex items-baseline justify-between text-xs text-muted-foreground",
              row.divider && "pt-1 border-t border-border/50",
              row.dimmed && "opacity-50 transition-opacity",
            )}
          >
            <span>{row.label}</span>
            <span
              className={cn(
                "font-mono tabular-nums",
                row.weight === "bold" ? "font-bold" : "font-semibold",
                TONE_CLASS[tone],
              )}
            >
              {formatVND(row.valueVnd)}
            </span>
          </div>
        );
      })}
    </>
  );
}
