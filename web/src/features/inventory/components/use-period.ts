import { useState } from "react";
import { currentDate, dateKey, rangeForDates, rangeForPreset, type RangePreset, type ReportRange } from "../lib/report-range";
import type { RangePickerProps } from "./gross-profit-report";

/** A preset or custom period for the stock card and the lists, fed to RangePicker. range is null while a custom period is invalid. */
export function usePeriod(initial: RangePreset = "7d"): { range: ReportRange | null; picker: RangePickerProps } {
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
