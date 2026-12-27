import { Merge, Plus } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import type { ServiceMode } from "../lib/dine-in";
import { ServiceModeSwitch } from "./service-mode-switch";
import { TableButton } from "./table-button";

export interface DineInHeaderProps {
  session: SalesServiceSessionResponse;
  mode: ServiceMode;
  onModeChange: (mode: ServiceMode) => void;
  modeLocked: boolean;
  modeDisabled?: boolean;
  onChangeTables: () => void;
  onMerge: () => void;
  /** Đơn mới: leave this order in Đơn chờ and start an empty one. */
  onNewOrder: () => void;
}

export function DineInHeader({
  session,
  mode,
  onModeChange,
  modeLocked,
  modeDisabled = false,
  onChangeTables,
  onMerge,
  onNewOrder,
}: DineInHeaderProps) {
  return (
    <div className="border-b border-border px-3 py-2.5 space-y-2 bg-muted/20 shrink-0">
      <ServiceModeSwitch mode={mode} onChange={onModeChange} locked={modeLocked} disabled={modeDisabled}>
        <button
          type="button"
          onClick={onNewOrder}
          className="h-12 min-h-[48px] shrink-0 rounded-xl border border-border bg-card px-3 text-xs font-semibold text-foreground hover:bg-muted flex items-center justify-center gap-1.5 outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Plus className="h-4 w-4" />
          <span>Đơn mới</span>
        </button>
      </ServiceModeSwitch>
      <div className="flex items-center gap-2">
        <TableButton session={session} onClick={onChangeTables} />
        <p className="min-w-24 flex-1 text-2xs leading-tight text-muted-foreground">{`#${session.service_number ?? ""} · Khách dùng tại chỗ`}</p>
        <button
          type="button"
          onClick={onMerge}
          className="h-12 min-h-[48px] px-3 rounded-xl border border-border bg-card text-xs font-semibold flex items-center gap-1.5 hover:bg-muted shrink-0 outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Merge className="h-4 w-4" /> Gộp bàn
        </button>
      </div>
    </div>
  );
}
