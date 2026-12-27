import { ChevronDown, Utensils } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { sessionTableLabel } from "../lib/dine-in";

export interface TableButtonProps {
  session: SalesServiceSessionResponse | null;
  onClick: () => void;
}

/** Shows the Session's Tables, or a warning-colored "Chọn bàn" picker trigger when none are set. */
export function TableButton({ session, onClick }: TableButtonProps) {
  const hasTables = (session?.tables?.length ?? 0) > 0;
  const label = hasTables ? sessionTableLabel(session) : "Chọn bàn";

  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={hasTables ? `Đổi bàn (${label})` : "Chọn bàn"}
      title={hasTables ? "Đổi bàn" : "Chọn bàn"}
      className={
        hasTables
          ? "h-12 min-h-[48px] min-w-0 px-3 rounded-xl border border-border bg-card text-sm font-bold text-foreground flex items-center gap-1.5 hover:bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring"
          : "h-12 min-h-[48px] min-w-0 px-3 rounded-xl border border-warning/40 bg-warning-soft text-sm font-bold text-warning flex items-center gap-1.5 hover:bg-warning-soft/80 outline-none focus-visible:ring-2 focus-visible:ring-ring"
      }
    >
      <Utensils className={hasTables ? "h-4 w-4 shrink-0 text-primary" : "h-4 w-4 shrink-0"} />
      <span className="truncate">{label}</span>
      <ChevronDown className={hasTables ? "h-4 w-4 shrink-0 text-muted-foreground" : "h-4 w-4 shrink-0"} />
    </button>
  );
}
