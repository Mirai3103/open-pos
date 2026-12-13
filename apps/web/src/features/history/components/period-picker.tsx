import type { ReactElement } from "react";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { cn } from "@/lib/utils";
import { MAX_PERIOD_DAYS, PERIOD_PRESETS, localDateValue, type PeriodPreset } from "../lib/period";

export interface PeriodPickerProps {
  preset: PeriodPreset;
  customRange?: { from: string; to: string };
  onChange: (preset: PeriodPreset, customRange?: { from: string; to: string }) => void;
}

/** The Manager's window picker: three presets plus an inclusive range of at most 31 local days. */
export function PeriodPicker({ preset, customRange, onChange }: PeriodPickerProps): ReactElement {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <select
        aria-label="Khoảng thời gian"
        value={preset}
        onChange={(event) => {
          const next = event.target.value as PeriodPreset;
          if (next === "custom" && (!customRange?.from || !customRange?.to)) {
            const today = localDateValue(new Date());
            onChange("custom", { from: today, to: today });
            return;
          }
          onChange(next, next === "custom" ? customRange : undefined);
        }}
        className={cn(INPUT_CLASS, "w-auto")}
      >
        {PERIOD_PRESETS.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
      {preset === "custom" && (
        <div className="flex flex-wrap items-center gap-2">
          <input
            type="date"
            aria-label="Từ ngày"
            value={customRange?.from ?? ""}
            onChange={(event) => {
              if (!customRange) return;
              onChange("custom", { ...customRange, from: event.target.value });
            }}
            className={cn(INPUT_CLASS, "w-auto")}
          />
          <span aria-hidden="true" className="text-sm text-muted-foreground">
            →
          </span>
          <input
            type="date"
            aria-label="Đến ngày"
            value={customRange?.to ?? ""}
            onChange={(event) => {
              if (!customRange) return;
              onChange("custom", { ...customRange, to: event.target.value });
            }}
            className={cn(INPUT_CLASS, "w-auto")}
          />
          <span className="text-xs text-muted-foreground">Tối đa {MAX_PERIOD_DAYS} ngày</span>
        </div>
      )}
    </div>
  );
}
