import type { ReactElement } from "react";
import { Chip, INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { cn } from "@/lib/utils";
import { RANGE_PRESETS, type RangePreset } from "../lib/range";

export interface RangePickerProps {
  preset: RangePreset;
  customFrom: string;
  customTo: string;
  error: string | null;
  onPreset: (p: RangePreset) => void;
  onCustom: (from: string, to: string) => void;
}

export function RangePicker({ preset, customFrom, customTo, error, onPreset, onCustom }: RangePickerProps): ReactElement {
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        {RANGE_PRESETS.map((p) => (
          <Chip key={p.key} active={preset === p.key} inverse onClick={() => onPreset(p.key)}>
            {p.label}
          </Chip>
        ))}
        {preset === "custom" && (
          <div className="flex flex-wrap items-center gap-2 text-sm font-semibold text-foreground">
            <input
              type="date"
              aria-label="Từ ngày"
              value={customFrom}
              onChange={(e) => onCustom(e.target.value, customTo)}
              className={cn(INPUT_CLASS, "w-auto")}
            />
            <span>đến</span>
            <input
              type="date"
              aria-label="Đến ngày"
              value={customTo}
              onChange={(e) => onCustom(customFrom, e.target.value)}
              className={cn(INPUT_CLASS, "w-auto")}
            />
          </div>
        )}
      </div>
      {error && (
        <p role="alert" className="text-xs font-semibold text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
