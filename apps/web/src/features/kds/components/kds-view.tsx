import { useCallback, useEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import { Coffee, Printer, Tag, WifiOff } from "lucide-react";
import type { PreparationQueueCorrectionResponse, PreparationUnitResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { useActiveStations } from "@/features/catalog/api/use-stations";
import {
  useOperationalPrint,
  type RemakePrintMeta,
} from "@/features/printing/use-operational-print";
import { messageForError } from "@/lib/error-messages";
import { playNewOrderChime } from "@/lib/sound";
import { usePreparationQueue } from "../api/use-preparation-queue";
import { usePreparationActions } from "../api/use-preparation-actions";
import {
  buildBoard,
  countActiveUnitsByStation,
  distinctCategories,
  distinctStations,
  hasNewUnits,
  resolveKdsStationFilter,
  summarizeBulkOutcomes,
  COLUMN_KEYS,
  type BoardUnit,
  type ColumnKey,
  type KdsStationSelection,
} from "../lib/board";
import { QueueColumn } from "./queue-column";
import { AlertsPanel } from "./alerts-panel";
import { CorrectionsLog } from "./corrections-log";
import { CategoryFilterBar } from "./category-filter-bar";
import { StationFilterBar } from "./station-filter-bar";
import { WasteDialog } from "./waste-dialog";
import { CorrectStateDialog } from "./correct-state-dialog";
import { ErrorToast } from "@/components/feedback/error-toast";

const REMAKE_REASON_LABELS: Record<string, string> = {
  PREPARATION_ERROR: "Lỗi pha chế",
  QUALITY_FAILURE: "Không đạt chất lượng",
  CUSTOMER_REQUEST: "Khách yêu cầu",
  OTHER: "Khác",
};

/** Reasons Remake accepts (internal/preparation/domain.go's remakeReasons) — narrower than Waste's. */
const REMAKE_REASONS = new Set(["PREPARATION_ERROR", "QUALITY_FAILURE", "OTHER"]);

// oxlint-disable-next-line react/only-export-components
export function remakeRequestFor(entry: { reason?: string; note?: string }): { reason: string; note?: string } {
  const reason = entry.reason && REMAKE_REASONS.has(entry.reason) ? entry.reason : "OTHER";
  if (reason !== "OTHER") return { reason, note: entry.note };

  const fallbackNote = entry.reason === "CUSTOMER_REQUEST" ? "Khách yêu cầu pha lại" : "Pha lại từ món đã huỷ";
  return { reason, note: entry.note?.trim() ? entry.note : fallbackNote };
}

export interface KdsViewProps {
  /** Extra header buttons supplied by the route (e.g. the inventory extension's Nấu mẻ). */
  headerActions?: ReactNode;
}

export function KdsView({ headerActions }: KdsViewProps = {}): ReactElement {
  const { data, isLoading, isError, refetch } = usePreparationQueue();
  const actions = usePreparationActions();

  const [categoryFilter, setCategoryFilter] = useState<string | null>(null);
  const [stationSelection, setStationSelection] = useState<KdsStationSelection | null>(null);
  const [wasteTarget, setWasteTarget] = useState<BoardUnit | null>(null);
  const [correctTarget, setCorrectTarget] = useState<{ unit: BoardUnit; column: ColumnKey } | null>(null);
  const [failedUnitIds, setFailedUnitIds] = useState<ReadonlySet<string>>(new Set());
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [printNotice, setPrintNotice] = useState<{ tone: "info" | "error"; message: string } | null>(null);
  const [remakeBanner, setRemakeBanner] = useState<{
    unit: PreparationUnitResponse;
    meta: RemakePrintMeta;
    kitchenPrinted: boolean;
  } | null>(null);
  const [nowMs, setNowMs] = useState(() => Date.now());

  const handlePrintNotify = useCallback((notice: { tone: "info" | "error"; message: string }) => {
    setPrintNotice(notice);
  }, []);
  const print = useOperationalPrint({ onNotify: handlePrintNotify });
  const { stations: activeStations, isPending: stationsLoading } = useActiveStations({
    enabled: print.splitByStation,
  });

  const handleSelectStation = useCallback(
    (key: string | null, stationId: string | null = null) => {
      setStationSelection(key ? { key, stationId } : null);
    },
    [],
  );

  // Elapsed-time badges only need to refresh coarsely; the queue's own 5s
  // poll already redraws the board on every real change.
  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  // Ring once per poll that brings a new Queued unit; the first load is silent.
  const knownUnitIds = useRef<ReadonlySet<string> | null>(null);
  useEffect(() => {
    if (!data) return;
    if (hasNewUnits(knownUnitIds.current, data.units)) playNewOrderChime();
    knownUnitIds.current = new Set((data.units ?? []).flatMap((unit) => (unit.id ? [unit.id] : [])));
  }, [data]);

  const handleAdvance = async (unitIds: string[], targetState: string) => {
    setFailedUnitIds(new Set());
    try {
      if (unitIds.length === 1) {
        await actions.advanceUnit(unitIds[0], targetState);
        return;
      }
      const outcomes = await actions.advanceMany(unitIds, targetState);
      const { failed } = summarizeBulkOutcomes(outcomes);
      setFailedUnitIds(
        new Set(
          outcomes.flatMap((outcome) =>
            outcome.status === "FAILED" && outcome.preparation_unit_id ? [outcome.preparation_unit_id] : [],
          ),
        ),
      );
      if (failed > 0) {
        setErrorMessage(`${failed} món không thể chuyển trạng thái do đã thay đổi. Danh sách đã được cập nhật.`);
      }
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
  };

  const handleAcknowledge = async (alertId: string) => {
    try {
      await actions.acknowledgeAlert(alertId);
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
  };

  // Carries the original Waste's own reason and note forward, rather than
  // asking the barista to re-describe an event that already happened.
  const handleRemake = async (entry: PreparationQueueCorrectionResponse) => {
    if (!entry.id) return;
    const { reason, note } = remakeRequestFor(entry);
    try {
      const remake = await actions.remakeWaste(entry.id, reason, note);
      if (remake.unit) {
        const remakeUnit = remake.unit;
        const tableNames = remake.table_names ?? [];
        const serviceMode =
          remake.service_mode || (tableNames.length > 0 ? "DINE_IN" : "TAKEAWAY");
        const meta: RemakePrintMeta = {
          serviceNumber: remakeUnit.service_number ?? entry.service_number ?? "",
          serviceMode,
          tableNames,
          reasonLabel: note?.trim() || REMAKE_REASON_LABELS[reason] || reason,
          occurredAt: remake.created_at ?? new Date(),
          // Best effort: a correction carries no note, its queue neighbours do.
          orderNote: data?.units?.find((u) => u.service_number === remakeUnit.service_number)?.order_note ?? null,
        };
        if (print.canPrintKitchen || print.canPrintLabels) {
          setRemakeBanner({ unit: remakeUnit, meta, kitchenPrinted: false });
        }
        void print.autoPrintAfterRemake(remakeUnit, meta).then((res) => {
          if (res.printed) {
            setRemakeBanner((prev) =>
              prev && prev.unit.id === remakeUnit.id
                ? { ...prev, kitchenPrinted: true }
                : prev,
            );
          }
        });
      }
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
  };

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-full text-sm text-muted-foreground p-8">
        Đang tải hàng chờ pha chế...
      </div>
    );
  }

  // A failed 5s poll must not blank the always-on bar screen: react-query
  // keeps the last successful data alongside isError, so the full-screen
  // failure is reserved for a genuine first-load error.
  if (isError && !data) {
    return (
      <div className="flex items-center justify-center h-full text-sm text-destructive p-8">
        Không tải được hàng chờ pha chế. Vui lòng tải lại trang.
      </div>
    );
  }

  const units = data?.units ?? [];
  const categories = distinctCategories(units);
  const queueStations = distinctStations(units);
  const stationCounts = countActiveUnitsByStation(units);
  const effectiveStationFilter = print.splitByStation
    ? resolveKdsStationFilter(
        stationSelection,
        activeStations,
        queueStations,
        !stationsLoading,
      )
    : null;
  const board = buildBoard(units, categoryFilter, effectiveStationFilter);

  return (
    <div className="flex flex-col gap-3 sm:gap-4 p-3 sm:p-4 md:p-6 h-full min-h-0 bg-background text-foreground overflow-hidden select-none">
      {/* Top Header Bar */}
      <div className="flex items-center justify-between gap-3 pb-2 border-b border-border shrink-0">
        <div className="flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-primary-soft text-primary flex items-center justify-center border border-primary/30 font-bold shadow-2xs shrink-0">
            <Coffee className="w-5 h-5" />
          </div>
          <div className="flex flex-col text-left">
            <h1 className="text-sm sm:text-base font-bold text-foreground leading-tight">Màn hình Điều phối Pha chế (KDS)</h1>
            <span className="text-2xs font-medium text-success leading-tight flex items-center gap-1.5 mt-0.5">
              <span className="w-2 h-2 rounded-full bg-success animate-pulse"></span>
              Pha chế & Bếp · Tự động làm mới 5s
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {headerActions}
          <div className="hidden sm:flex items-center gap-2 px-3.5 h-10 rounded-xl bg-card border border-border text-xs text-muted-foreground shadow-2xs">
            <span className="w-2 h-2 rounded-full bg-muted-foreground"></span>
            <span>Đang chờ chế biến: <strong className="font-mono text-foreground font-bold">{units.length}</strong> món</span>
          </div>
        </div>
      </div>

      <AlertsPanel alerts={data?.alerts ?? []} busy={actions.isPending} onAcknowledge={handleAcknowledge} />

      {print.splitByStation && (
        <StationFilterBar
          stations={activeStations}
          queueStations={queueStations}
          totalActiveCount={stationCounts.total}
          countsByStation={stationCounts.byStation}
          active={effectiveStationFilter}
          onSelect={handleSelectStation}
        />
      )}

      <CategoryFilterBar categories={categories} active={categoryFilter} onSelect={setCategoryFilter} />

      {isError && (
        <div
          role="status"
          className="flex items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-2 text-xs font-medium text-destructive"
        >
          <span className="flex items-center gap-2">
            <WifiOff className="h-4 w-4 shrink-0" />
            Mất kết nối tới máy chủ. Đang hiển thị dữ liệu mới nhất.
          </span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void refetch()}
            className="rounded-lg"
          >
            Thử lại
          </Button>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-3 gap-3 sm:gap-4 md:gap-6 flex-1 min-h-0">
        {COLUMN_KEYS.map((column) => (
          <QueueColumn
            key={column}
            column={column}
            tickets={board[column]}
            nowMs={nowMs}
            filterActive={categoryFilter !== null || effectiveStationFilter !== null}
            busy={actions.isPending}
            failedUnitIds={failedUnitIds}
            onAdvance={handleAdvance}
            onRequestWaste={setWasteTarget}
            onRequestCorrectState={(unit) => setCorrectTarget({ unit, column })}
            canPrintKitchen={print.canPrintKitchen}
            canPrintLabels={print.canPrintLabels}
            splitByStation={print.splitByStation}
            stationOrder={print.stationOrder}
            activeStationFilter={effectiveStationFilter}
            onPrintTicket={(ticket, station) =>
              void print.printKdsTicket(ticket, { isReprint: true, stationFilter: station })
            }
            onPrintLabels={(ticket) => void print.printKdsLabels(ticket)}
            onPrintUnitLabel={(ticket, unit) => void print.printSingleKdsLabel(ticket, unit)}
          />
        ))}
      </div>

      <CorrectionsLog corrections={data?.corrections ?? []} busy={actions.isPending} onRemake={handleRemake} />

      <WasteDialog unit={wasteTarget} onClose={() => setWasteTarget(null)} />
      <CorrectStateDialog
        unit={correctTarget?.unit ?? null}
        column={correctTarget?.column ?? null}
        onClose={() => setCorrectTarget(null)}
      />

      {remakeBanner && (print.canPrintKitchen || print.canPrintLabels) && (
        <div
          role="status"
          className={`fixed ${errorMessage || printNotice?.message ? "bottom-24" : "bottom-4"} left-1/2 -translate-x-1/2 z-40 flex flex-wrap items-center gap-2 rounded-2xl border border-border bg-card px-4 py-2.5 text-xs shadow-xl transition-[bottom] duration-150`}
        >
          <span className="font-bold text-foreground">
            {`Đã tạo món làm lại: ${remakeBanner.unit.item_name ?? ""} (#${remakeBanner.meta.serviceNumber})`}
          </span>
          {print.canPrintKitchen && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => {
                const targetUnitId = remakeBanner.unit.id;
                void print
                  .printRemakeDocuments(remakeBanner.unit, remakeBanner.meta, {
                    kind: "kitchen",
                    isReprint: remakeBanner.kitchenPrinted,
                  })
                  .then((res) => {
                    if (res.printed) {
                      setRemakeBanner((prev) =>
                        prev && prev.unit.id === targetUnitId
                          ? { ...prev, kitchenPrinted: true }
                          : prev,
                      );
                    }
                  });
              }}
              className="rounded-xl gap-1.5"
            >
              <Printer aria-hidden className="h-3.5 w-3.5" />
              {remakeBanner.kitchenPrinted ? "In lại phiếu làm lại" : "In phiếu làm lại"}
            </Button>
          )}
          {print.canPrintLabels && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() =>
                void print.printRemakeDocuments(remakeBanner.unit, remakeBanner.meta, {
                  kind: "label",
                })
              }
              className="rounded-xl gap-1.5"
            >
              <Tag aria-hidden className="h-3.5 w-3.5" />
              In tem làm lại
            </Button>
          )}
          <button
            type="button"
            onClick={() => setRemakeBanner(null)}
            className="ml-1 px-2 py-1 text-muted-foreground hover:text-foreground underline cursor-pointer"
          >
            Đóng
          </button>
        </div>
      )}

      <ErrorToast
        message={errorMessage}
        onDismiss={() => {
          setErrorMessage(null);
          setFailedUnitIds(new Set());
        }}
      />
      {!errorMessage && printNotice && (
        <ErrorToast
          tone={printNotice.tone}
          message={printNotice.message}
          onDismiss={() => setPrintNotice(null)}
        />
      )}
    </div>
  );
}
