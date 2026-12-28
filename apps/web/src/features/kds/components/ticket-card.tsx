import { useEffect, useState, type ReactElement } from "react";
import {
  AlertCircle,
  AlertTriangle,
  Check,
  CheckCheck,
  Clock,
  Info,
  Play,
  ShoppingBag,
  StickyNote,
  Table2,
  Tag,
  Trash2,
  Undo2,
  Utensils,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { PrintActionMenu } from "@/features/printing/components/print-action-menu";
import { listTicketStations } from "@/features/printing/use-operational-print";
import { compactTableLabel } from "@/lib/table-label";
import { cn } from "@/lib/utils";
import {
  CORRECT_TARGET,
  NEXT_STATE,
  PRIMARY_ACTION_LABEL,
  formatElapsed,
  minutesSince,
  type BoardTicket,
  type BoardUnit,
  type ColumnKey,
} from "../lib/board";

export interface TicketCardProps {
  ticket: BoardTicket;
  column: ColumnKey;
  nowMs: number;
  busy: boolean;
  failedUnitIds: ReadonlySet<string>;
  onAdvance: (unitIds: string[], targetState: string) => void;
  onRequestWaste: (unit: BoardUnit) => void;
  onRequestCorrectState: (unit: BoardUnit) => void;
  canPrintKitchen?: boolean;
  canPrintLabels?: boolean;
  splitByStation?: boolean;
  stationOrder?: readonly string[];
  activeStationFilter?: string | null;
  onPrintTicket?: (ticket: BoardTicket, stationFilter?: string | null) => void;
  onPrintLabels?: (ticket: BoardTicket) => void;
  onPrintUnitLabel?: (ticket: BoardTicket, unit: BoardUnit) => void;
}

// oxlint-disable-next-line react/only-export-components
export function resolveUnitSelection(selected: ReadonlySet<string>, units: BoardUnit[]) {
  const currentUnitIds = new Set(units.map((unit) => unit.id));
  const selectedUnitIds = [...selected].filter((id) => currentUnitIds.has(id));
  return {
    selectedUnitIds,
    targetUnitIds: selectedUnitIds.length > 0 ? selectedUnitIds : units.map((unit) => unit.id),
  };
}

export function TicketCard({
  ticket,
  column,
  nowMs,
  busy,
  failedUnitIds,
  onAdvance,
  onRequestWaste,
  onRequestCorrectState,
  canPrintKitchen = false,
  canPrintLabels = false,
  splitByStation = false,
  stationOrder,
  activeStationFilter = null,
  onPrintTicket,
  onPrintLabels,
  onPrintUnitLabel,
}: TicketCardProps): ReactElement {
  const [selected, setSelected] = useState<Set<string>>(new Set());

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect
    setSelected((previous) => {
      const next = new Set(resolveUnitSelection(previous, ticket.units).selectedUnitIds);
      return next.size === previous.size ? previous : next;
    });
  }, [ticket]);

  const correctTarget = CORRECT_TARGET[column];
  const ageField = column === "QUEUED" ? "queuedAt" : "inPreparationAt";
  const oldestMinutes = ticket.units.reduce(
    (oldest, unit) => Math.max(oldest, minutesSince(unit[ageField], nowMs)),
    0,
  );

  const hasRemake = ticket.units.some((u) => u.isRemake);

  const timerClass =
    oldestMinutes < 3
      ? "text-success bg-success-soft border-success/30"
      : oldestMinutes <= 5
        ? "text-warning bg-warning-soft border-warning/30"
        : "text-destructive bg-destructive-soft border-destructive/30 animate-pulse font-bold";

  const earliestQueuedAt = ticket.units.reduce<string | null>((earliest, u) => {
    if (!u.queuedAt) return earliest;
    if (!earliest) return u.queuedAt;
    return new Date(u.queuedAt) < new Date(earliest) ? u.queuedAt : earliest;
  }, null);
  const formattedTime = earliestQueuedAt
    ? new Date(earliestQueuedAt).toLocaleTimeString("vi-VN", { hour: "2-digit", minute: "2-digit" })
    : "";

  function toggle(unitId: string) {
    setSelected((previous) => {
      const next = new Set(previous);
      if (next.has(unitId)) next.delete(unitId);
      else next.add(unitId);
      return next;
    });
  }

  const { selectedUnitIds, targetUnitIds } = resolveUnitSelection(selected, ticket.units);
  const primaryLabel =
    selectedUnitIds.length > 0
      ? `${PRIMARY_ACTION_LABEL[column]} (${selectedUnitIds.length})`
      : PRIMARY_ACTION_LABEL[column];
  const ticketStations = splitByStation ? listTicketStations(ticket.units, stationOrder) : [];

  return (
    <div
      className={cn(
        "bg-card rounded-2xl border p-4 space-y-3 transition duration-200 shadow-card hover:shadow-card-hover",
        hasRemake ? "border-destructive/30 ring-2 ring-destructive/20" : "border-border",
      )}
    >
      {/* Card Header Row */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 flex-wrap">
          <span className="font-mono text-base font-bold text-foreground tracking-tight">
            Đơn #{ticket.serviceNumber}
          </span>
          {ticket.serviceMode === "DINE_IN" ? (
            ticket.tableNames.length > 0 ? (
              <span className="bg-muted text-foreground border border-border px-2.5 py-1 rounded-lg text-xs font-semibold flex items-center gap-1.5">
                <Table2 className="w-3.5 h-3.5" />
                {compactTableLabel(ticket.tableNames)}
              </span>
            ) : (
              <span className="text-warning bg-warning-soft border border-warning/30 px-2.5 py-1 rounded-lg text-xs font-semibold flex items-center gap-1.5">
                <Utensils className="w-3.5 h-3.5" />
                <span>Tại chỗ · Chưa có bàn</span>
              </span>
            )
          ) : (
            <span className="text-info bg-info-soft border border-info/30 px-2.5 py-1 rounded-lg text-xs font-semibold flex items-center gap-1.5">
              <ShoppingBag className="w-3.5 h-3.5" />
              Mang về
            </span>
          )}
          {hasRemake && (
            <span className="bg-destructive-soft text-destructive border border-destructive/30 px-2 py-0.5 rounded-xs text-2xs font-bold uppercase tracking-wide inline-flex items-center gap-1">
              <AlertCircle className="w-3.5 h-3.5" />
              PHA LẠI
            </span>
          )}
        </div>
        <div className={cn("font-mono text-xs font-bold px-2.5 py-1 rounded-lg flex items-center gap-1.5 shadow-2xs border", timerClass)}>
          <Clock className="w-3.5 h-3.5" />
          <span>{formatElapsed(oldestMinutes)}</span>
        </div>
      </div>

      {/* Subtitle Info Row */}
      {formattedTime && (
        <div className="flex items-center justify-between text-2xs font-medium text-muted-foreground">
          <span>Nhận lúc <span className="font-mono font-semibold">{formattedTime}</span></span>
        </div>
      )}

      {ticket.orderNote?.trim() && (
        <div className="flex items-start gap-1.5 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs text-foreground">
          <StickyNote aria-hidden className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warning" />
          <p className="min-w-0 break-words">
            <span className="font-bold text-warning">Ghi chú đơn: </span>
            <span className="font-semibold">{ticket.orderNote.trim()}</span>
          </p>
        </div>
      )}

      {/* Checklist of items */}
      <div className="border-t border-b border-border py-2 space-y-2">
        {ticket.units.map((unit) => {
          const failed = failedUnitIds.has(unit.id);
          const isSelected = selected.has(unit.id);
          return (
            <div key={unit.id} className="py-1.5 flex items-start gap-2.5">
              <Checkbox
                checked={isSelected}
                onCheckedChange={() => toggle(unit.id)}
                className="mt-0.5"
                aria-label={`Chọn ${unit.itemName} #${unit.unitNumber}`}
              />
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <span className="font-mono font-bold text-xs bg-muted text-foreground px-1.5 py-0.5 rounded-xs border border-border">
                    #{unit.unitNumber}
                  </span>
                  <span className={cn("font-semibold text-sm leading-snug", isSelected ? "text-foreground font-bold" : "text-foreground")}>
                    {unit.itemName}
                  </span>
                  {unit.sizeName && <span className="text-xs font-normal text-muted-foreground">({unit.sizeName})</span>}
                  {splitByStation && !activeStationFilter && unit.stationName && (
                    <span className="bg-muted text-muted-foreground border border-border px-1.5 py-0.5 rounded-xs text-3xs font-semibold">
                      {unit.stationName}
                    </span>
                  )}
                  {unit.isRemake && (
                    <span className="bg-destructive-soft text-destructive border border-destructive/30 px-1.5 py-0.5 rounded-xs text-3xs font-bold">
                      PHA LẠI
                    </span>
                  )}
                </div>
                {unit.modifierSummary && (
                  <div className="flex flex-wrap gap-1 mt-1">
                    <span className="text-2xs font-medium text-muted-foreground bg-muted px-1.5 py-0.5 rounded-xs border border-border/60">
                      {unit.modifierSummary}
                    </span>
                  </div>
                )}
                {unit.preparationNote && (
                  <div className="mt-1">
                    <span className="text-2xs font-semibold text-warning bg-warning-soft border border-warning/30 px-2 py-0.5 rounded-md inline-flex items-center gap-1">
                      <Info className="h-3 w-3 text-warning shrink-0" />
                      {unit.preparationNote}
                    </span>
                  </div>
                )}
                {failed && <p className="text-2xs font-semibold text-destructive mt-0.5">Không thể chuyển trạng thái</p>}
              </div>
              {canPrintLabels && unit.printLabel && onPrintUnitLabel && (
                <button
                  type="button"
                  onClick={() => onPrintUnitLabel(ticket, unit)}
                  disabled={busy}
                  title="In 1 tem"
                  aria-label={`In 1 tem ${unit.itemName} #${unit.unitNumber}`}
                  className="h-10 w-10 min-h-[40px] min-w-[40px] rounded-xl border border-border bg-muted hover:bg-primary-soft hover:border-primary/30 hover:text-primary text-muted-foreground flex items-center justify-center transition disabled:opacity-50 shrink-0 cursor-pointer"
                >
                  <Tag className="h-4 w-4" />
                </button>
              )}
              {column !== "QUEUED" && (
                <button
                  type="button"
                  onClick={() => onRequestWaste(unit)}
                  disabled={busy}
                  title="Huỷ món (lỗi pha chế, không đạt, khách yêu cầu...)"
                  aria-label="Huỷ món"
                  className="h-10 w-10 min-h-[40px] min-w-[40px] rounded-xl border border-border bg-muted hover:bg-destructive-soft hover:border-destructive/30 hover:text-destructive text-muted-foreground flex items-center justify-center transition disabled:opacity-50 shrink-0 cursor-pointer"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              )}
              {correctTarget && (
                <button
                  type="button"
                  onClick={() => onRequestCorrectState(unit)}
                  disabled={busy}
                  title="Hoàn tác thao tác gần nhất (cần Quản lý duyệt)"
                  aria-label="Hoàn tác thao tác"
                  className="h-10 w-10 min-h-[40px] min-w-[40px] rounded-xl border border-border bg-muted hover:bg-border hover:text-foreground text-muted-foreground flex items-center justify-center transition disabled:opacity-50 shrink-0 cursor-pointer"
                >
                  <Undo2 className="h-4 w-4" />
                </button>
              )}
            </div>
          );
        })}
      </div>

      {/* Action Buttons Row */}
      <div className="pt-2 flex flex-wrap items-center gap-2">
        <Button
          type="button"
          disabled={busy}
          onClick={() => onAdvance(targetUnitIds, NEXT_STATE[column])}
          className={cn(
            "min-h-[48px] h-12 flex-1 rounded-xl font-bold text-xs sm:text-sm shadow-xs flex items-center justify-center gap-2 transition cursor-pointer",
            column === "READY"
              ? "bg-success text-success-foreground hover:bg-success/90 active:scale-[0.98]"
              : "bg-primary text-primary-foreground hover:bg-primary-hover active:scale-[0.98]",
          )}
        >
          {column === "QUEUED" && <Play className="w-4 h-4" />}
          {column === "IN_PREPARATION" && <Check className="w-4 h-4" />}
          {column === "READY" && <CheckCheck className="w-4 h-4" />}
          <span>{primaryLabel}</span>
        </Button>
        {canPrintKitchen && onPrintTicket && (
          <PrintActionMenu
            label="In phiếu"
            size="md"
            stations={activeStationFilter ? [] : ticketStations}
            splitByStation={splitByStation && !activeStationFilter}
            disabled={busy}
            onPrint={(stationFilter) => onPrintTicket(ticket, stationFilter ?? activeStationFilter)}
          />
        )}
        {canPrintLabels && onPrintLabels && (
          <Button
            type="button"
            variant="outline"
            disabled={busy}
            aria-label="In tem"
            onClick={() => onPrintLabels(ticket)}
            className="min-h-[48px] h-12 px-3 rounded-xl font-semibold text-xs flex items-center justify-center gap-1.5 shrink-0 cursor-pointer"
          >
            <Tag aria-hidden className="w-4 h-4" />
            <span>In tem</span>
          </Button>
        )}
        <button
          type="button"
          disabled
          title="Chưa hỗ trợ"
          aria-label="Báo thiếu nguyên liệu"
          className="min-h-[48px] min-w-[48px] h-12 px-3 rounded-xl border border-border bg-muted text-muted-foreground opacity-50 cursor-not-allowed flex items-center justify-center gap-1.5 shrink-0"
        >
          <AlertTriangle className="w-4 h-4 text-warning" />
          <span className="hidden sm:inline text-xs font-semibold text-muted-foreground">Báo thiếu</span>
        </button>
      </div>
    </div>
  );
}
