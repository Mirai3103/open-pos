import type { ReactElement } from "react";
import { Plus, Trash2 } from "lucide-react";
import { Chip, INPUT_CLASS } from "@/features/catalog/components/form-bits";
import type { WindowFormEntry } from "../lib/promotion-form";
import { ISO_WEEKDAYS, WEEKDAY_LABELS } from "../lib/promotion-summary";

export interface WindowEditorProps {
  windows: WindowFormEntry[];
  error?: string;
  disabled?: boolean;
  onChange: (windows: WindowFormEntry[]) => void;
}

export function WindowEditor({ windows, error, disabled, onChange }: WindowEditorProps): ReactElement {
  const addWindow = () => {
    onChange([...windows, { weekdays: [3], start: "11:00", end: "15:00" }]);
  };

  const updateWindow = (index: number, patch: Partial<WindowFormEntry>) => {
    onChange(windows.map((entry, i) => (i === index ? { ...entry, ...patch } : entry)));
  };

  const toggleWeekday = (index: number, day: number) => {
    const entry = windows[index];
    const next = entry.weekdays.includes(day)
      ? entry.weekdays.filter((d) => d !== day)
      : [...entry.weekdays, day].sort((a, b) => a - b);
    updateWindow(index, { weekdays: next });
  };

  const removeWindow = (index: number) => {
    onChange(windows.filter((_, i) => i !== index));
  };

  return (
    <div className="space-y-3 rounded-xl border border-border bg-muted/30 p-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="text-xs font-bold text-foreground">Khung giờ hằng tuần</div>
          <p className="text-2xs text-muted-foreground">Để trống là áp dụng cả ngày. Có thể nhập 24:00.</p>
        </div>
        <button
          type="button"
          disabled={disabled}
          onClick={addWindow}
          className="flex h-12 min-h-[48px] items-center gap-1.5 rounded-xl border border-border bg-card px-3.5 text-xs font-bold text-foreground transition hover:bg-muted disabled:opacity-50"
        >
          <Plus className="h-4 w-4" />
          Thêm khung giờ
        </button>
      </div>

      {windows.length > 0 && (
        <div className="space-y-3">
          {windows.map((entry, idx) => (
            <div key={idx} className="space-y-2.5 rounded-xl border border-border bg-card p-3">
              <div className="flex flex-wrap gap-1.5">
                {ISO_WEEKDAYS.map((day) => (
                  <Chip
                    key={day}
                    active={entry.weekdays.includes(day)}
                    disabled={disabled}
                    onClick={() => toggleWeekday(idx, day)}
                  >
                    {WEEKDAY_LABELS[day]}
                  </Chip>
                ))}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <input
                  type="text"
                  inputMode="numeric"
                  aria-label={`Giờ bắt đầu khung ${idx + 1}`}
                  placeholder="11:00"
                  value={entry.start}
                  disabled={disabled}
                  onChange={(e) => updateWindow(idx, { start: e.target.value })}
                  className={`${INPUT_CLASS} w-28 font-mono`}
                />
                <span className="text-xs font-semibold text-muted-foreground">đến</span>
                <input
                  type="text"
                  inputMode="numeric"
                  aria-label={`Giờ kết thúc khung ${idx + 1}`}
                  placeholder="15:00"
                  value={entry.end}
                  disabled={disabled}
                  onChange={(e) => updateWindow(idx, { end: e.target.value })}
                  className={`${INPUT_CLASS} w-28 font-mono`}
                />
                <button
                  type="button"
                  disabled={disabled}
                  aria-label={`Xóa khung giờ ${idx + 1}`}
                  onClick={() => removeWindow(idx)}
                  className="ml-auto flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft/60 text-destructive transition hover:bg-destructive-soft disabled:opacity-50"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {error && (
        <p role="alert" className="text-2xs font-semibold text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
