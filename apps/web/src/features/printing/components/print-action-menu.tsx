import { useState, type MouseEvent, type ReactElement } from "react";
import { ChevronDown, Printer } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { cn } from "@/lib/utils";
import type { StationOption } from "../pos-print";

export interface PrintActionMenuProps {
  label?: string;
  stations: readonly StationOption[];
  splitByStation: boolean;
  onPrint: (stationFilter: string | null) => void;
  disabled?: boolean;
  size?: "xs" | "sm" | "md";
  ariaLabel?: string;
  className?: string;
}

const SIZE_CLASSES = {
  xs: "h-12 min-h-[48px] px-2.5 text-2xs rounded-lg",
  sm: "h-12 min-h-[48px] px-3 text-xs rounded-xl",
  md: "h-12 min-h-[48px] px-3.5 text-xs sm:text-sm rounded-xl",
} as const;

const CHEVRON_SIZE_CLASSES = {
  xs: "h-12 min-h-[48px] w-9 rounded-r-lg",
  sm: "h-12 min-h-[48px] w-10 rounded-r-xl",
  md: "h-12 min-h-[48px] w-9 rounded-r-xl",
} as const;

/**
 * Compact print action button that upgrades to a split button with a per-station
 * popover menu when `splitByStation` is ON and an order spans multiple stations.
 */
export function PrintActionMenu({
  label = "In phiếu",
  stations,
  splitByStation,
  onPrint,
  disabled = false,
  size = "sm",
  ariaLabel,
  className,
}: PrintActionMenuProps): ReactElement {
  const [open, setOpen] = useState(false);
  const showStationMenu = splitByStation && stations.length > 1;

  const stop = (event: MouseEvent) => {
    event.stopPropagation();
  };

  if (!showStationMenu) {
    return (
      <Button
        type="button"
        variant="outline"
        disabled={disabled}
        aria-label={ariaLabel ?? label}
        onClick={(event) => {
          event.stopPropagation();
          onPrint(null);
        }}
        className={cn(
          "inline-flex items-center gap-1.5 font-semibold shrink-0 cursor-pointer",
          SIZE_CLASSES[size],
          className,
        )}
      >
        <Printer aria-hidden className="h-3.5 w-3.5 shrink-0" />
        <span>{label}</span>
      </Button>
    );
  }

  return (
    <div
      className={cn("inline-flex items-center shrink-0", className)}
      onClick={stop}
    >
      <Button
        type="button"
        variant="outline"
        disabled={disabled}
        aria-label={ariaLabel ?? label}
        onClick={(event) => {
          event.stopPropagation();
          onPrint(null);
        }}
        className={cn(
          "inline-flex items-center gap-1.5 font-semibold rounded-r-none border-r-0 cursor-pointer",
          SIZE_CLASSES[size],
        )}
      >
        <Printer aria-hidden className="h-3.5 w-3.5 shrink-0" />
        <span>{label}</span>
      </Button>

      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger
          type="button"
          disabled={disabled}
          aria-label={`Chọn quầy: ${label}`}
          onClick={stop}
          className={cn(
            "inline-flex items-center justify-center border border-border bg-card text-muted-foreground hover:bg-muted hover:text-foreground transition cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed outline-none focus-visible:ring-2 focus-visible:ring-ring",
            CHEVRON_SIZE_CLASSES[size],
          )}
        >
          <ChevronDown aria-hidden className="h-3.5 w-3.5" />
        </PopoverTrigger>
        <PopoverContent align="end" className="w-56 p-1.5 gap-0.5 rounded-xl">
          <button
            type="button"
            onClick={(event) => {
              event.stopPropagation();
              setOpen(false);
              onPrint(null);
            }}
            className="flex w-full min-h-[38px] items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs font-bold text-foreground hover:bg-muted transition cursor-pointer"
          >
            <span>In tất cả quầy</span>
            <span className="font-mono text-2xs text-muted-foreground">
              {stations.length} phiếu
            </span>
          </button>
          <div className="my-1 border-t border-border" />
          {stations.map((station) => (
            <button
              key={station.value}
              type="button"
              onClick={(event) => {
                event.stopPropagation();
                setOpen(false);
                onPrint(station.value);
              }}
              className="flex w-full min-h-[38px] items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs font-medium text-foreground hover:bg-muted transition cursor-pointer"
            >
              <span className="truncate">{station.label}</span>
              <span className="font-mono text-2xs text-muted-foreground shrink-0">
                {station.count} món
              </span>
            </button>
          ))}
        </PopoverContent>
      </Popover>
    </div>
  );
}
