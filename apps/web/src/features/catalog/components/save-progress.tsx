// apps/web/src/features/catalog/components/save-progress.tsx
import type { ReactElement } from "react";
import { Check, Circle, X } from "lucide-react";
import type { StepResult } from "../lib/run-plan";

export const SAVE_INCOMPLETE = "Lưu chưa hoàn tất. Sửa lỗi rồi bấm Lưu để tiếp tục phần còn lại.";

/** Shown after a save stopped part-way (spec §4.4). */
export function SaveProgress({ results }: { results: StepResult[] | null }): ReactElement | null {
  if (!results || results.every((r) => r.status === "done")) return null;
  return (
    <div role="alert" className="space-y-2 rounded-xl border border-destructive/30 bg-destructive-soft/60 p-3">
      <p className="text-xs font-bold text-destructive">{SAVE_INCOMPLETE}</p>
      <ul className="space-y-1 text-xs">
        {results.map((r, i) => (
          <li key={i} className="flex items-start gap-2">
            {r.status === "done" ? (
              <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-success" />
            ) : r.status === "failed" ? (
              <X className="mt-0.5 h-3.5 w-3.5 shrink-0 text-destructive" />
            ) : (
              <Circle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            )}
            <span className={r.status === "pending" ? "text-muted-foreground" : "text-foreground"}>
              {r.label}
              {r.error && <span className="font-semibold text-destructive"> — {r.error}</span>}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
