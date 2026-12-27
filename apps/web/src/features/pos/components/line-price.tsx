import { formatVND } from "@/lib/utils";

interface LinePriceProps {
  /** The line at menu price. */
  menuVnd: number;
  /** The line's item discount, from the server. */
  discountVnd: number;
  className?: string;
}

/** A line's price: with an item discount, the menu price struck through, then what it costs. */
export function LinePrice({ menuVnd, discountVnd, className = "" }: LinePriceProps) {
  const price = `font-mono tabular-nums ${className}`;
  if (discountVnd <= 0) return <span className={`shrink-0 ${price}`}>{formatVND(menuVnd)}</span>;
  return (
    <span className="flex shrink-0 flex-wrap items-baseline justify-end gap-x-1.5">
      <s aria-label={`Giá gốc ${formatVND(menuVnd)}`} className="font-mono text-xs tabular-nums text-muted-foreground">
        {formatVND(menuVnd)}
      </s>
      <span className={price}>{formatVND(menuVnd - discountVnd)}</span>
    </span>
  );
}
