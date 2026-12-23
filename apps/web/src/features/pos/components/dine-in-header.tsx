import { ChevronDown, Merge, Utensils } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { sessionTableLabel } from "../lib/dine-in";
import { ServiceModeSwitch } from "./service-mode-switch";

export interface DineInHeaderProps {
  session: SalesServiceSessionResponse;
  onChangeTables: () => void;
  onMerge: () => void;
  /** Mang đi: leave this table open and start on a takeaway. */
  onTakeaway: () => void;
}

export function DineInHeader({ session, onChangeTables, onMerge, onTakeaway }: DineInHeaderProps) {
  const tableLabel = sessionTableLabel(session);
  return (
    <div className="border-b border-border px-3 py-3 space-y-2 bg-muted/20 shrink-0">
      <ServiceModeSwitch mode="DINE_IN" onTakeaway={onTakeaway} />
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={onChangeTables}
          aria-label={`Đổi bàn (${tableLabel})`}
          title="Đổi bàn"
          className="h-12 min-h-[48px] min-w-0 px-3 rounded-xl border border-border bg-card text-sm font-bold flex items-center gap-1.5 hover:bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Utensils className="h-4 w-4 shrink-0 text-primary" />
          <span className="truncate">{tableLabel}</span>
          <ChevronDown className="h-4 w-4 shrink-0 text-muted-foreground" />
        </button>
        <button
          type="button"
          onClick={onMerge}
          className="ml-auto h-12 min-h-[48px] px-3 rounded-xl border border-border bg-card text-xs font-semibold flex items-center gap-1.5 hover:bg-muted shrink-0 outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Merge className="h-4 w-4" /> Gộp bàn
        </button>
      </div>
      <p className="px-1 text-xs text-muted-foreground">{`#${session.service_number ?? ""} · Khách dùng tại bàn`}</p>
    </div>
  );
}
