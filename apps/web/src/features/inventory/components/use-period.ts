import { useState } from "react";
import { currentDate, dateKey, useMidnightRollover, type DateRange } from "@/lib/date-range";
import { rangeForDates, rangeForPreset, type RangePreset } from "../lib/range";
import type { RangePickerProps } from "./range-picker";

/** A preset or custom period for the stock card and the lists, fed to RangePicker. range is null while a custom period is invalid. */
export function usePeriod(initial: RangePreset = "7d"): { range: DateRange | null; picker: RangePickerProps } {
  useMidnightRollover();
  const [preset, setPreset] = useState<RangePreset>(initial);
  const [custom, setCustom] = useState(() => {
    const today = dateKey(currentDate());
    return { from: today, to: today };
  });
  const customRange = rangeForDates(custom.from, custom.to);
  const range = preset === "custom" ? (customRange.ok ? customRange.range : null) : rangeForPreset(preset, currentDate());
  return {
    range,
    picker: {
      preset,
      customFrom: custom.from,
      customTo: custom.to,
      error: preset === "custom" && !customRange.ok ? customRange.error : null,
      onPreset: setPreset,
      onCustom: (from, to) => setCustom({ from, to }),
    },
  };
}
