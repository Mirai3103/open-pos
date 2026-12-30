import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useNavigate } from "@tanstack/react-router";
import {
  AlertCircle,
  CheckCircle2,
  ClipboardList,
  Printer,
  RefreshCw,
  Search,
  X,
} from "lucide-react";
import type { SalesCompletedSaleResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { selectPosSession, useActiveSessions } from "@/features/pos";
import { useCustomerBillPrint } from "@/features/printing/use-customer-bill-print";
import { useOperationalPrint } from "@/features/printing/use-operational-print";
import { useKdsEnabled } from "@/features/store-features/api/use-store-features";
import { messageForError } from "@/lib/error-messages";
import { cn } from "@/lib/utils";
import { useFulfillUnits, type FulfillUnitsResult } from "../api/use-fulfill-units";
import { useQuickCloseSession } from "../api/use-quick-close-session";
import {
  buildPendingOrderCards,
  countByStatusFilter,
  filterPendingOrderCards,
  type PendingOrderModeFilter,
  type PendingOrderStatusFilter,
} from "../lib/line-items";
import { PendingOrderCard } from "./pending-order-card";

export interface PendingOrdersNotice {
  tone: "success" | "info" | "error";
  message: string;
  sale?: SalesCompletedSaleResponse;
}

/** Maps a fulfillUnits outcome to an optional user-facing toast notice. */
// oxlint-disable-next-line react/only-export-components
export function resolveFulfillNotice(result: FulfillUnitsResult): PendingOrdersNotice | null {
  if (!result.ok) {
    return {
      tone: result.kdsModeActive ? "info" : "error",
      message: result.message,
    };
  }
  if (result.alreadyHandled) {
    return null;
  }
  if (result.failedCount > 0 && result.fulfilledCount === 0) {
    return {
      tone: "error",
      message: "Không thể cập nhật trạng thái món. Vui lòng thử lại.",
    };
  }
  if (result.failedCount > 0) {
    return {
      tone: "info",
      message: `Đã giao ${result.fulfilledCount} món. ${result.failedCount} món đã đổi trạng thái trước đó.`,
    };
  }
  return null;
}

const MODE_OPTIONS: ReadonlyArray<{ value: PendingOrderModeFilter; label: string }> = [
  { value: "all", label: "Tất cả" },
  { value: "TAKEAWAY", label: "Mang về" },
  { value: "DINE_IN", label: "Tại chỗ" },
];

const STATUS_OPTIONS: ReadonlyArray<{ value: PendingOrderStatusFilter; label: string }> = [
  { value: "all", label: "Tất cả" },
  { value: "in_preparation", label: "Đang pha chế" },
  { value: "ready_to_close", label: "Sẵn sàng hoàn tất" },
  { value: "awaiting_payment", label: "Chờ thu tiền" },
  { value: "other", label: "Khác" },
];

export interface PendingOrdersViewProps {
  /** Optional header controls injected by the route (e.g. BatchProductionButton when KDS is OFF). */
  headerActions?: ReactNode;
  /** Optional initial filter values (defaults to unfiltered view). */
  defaultModeFilter?: PendingOrderModeFilter;
  defaultStatusFilter?: PendingOrderStatusFilter;
  defaultQuery?: string;
}

export function PendingOrdersView({
  headerActions,
  defaultModeFilter = "all",
  defaultStatusFilter = "all",
  defaultQuery = "",
}: PendingOrdersViewProps = {}) {
  const navigate = useNavigate();
  const kdsEnabled = useKdsEnabled();
  const activeSessions = useActiveSessions(true);
  const { fulfillUnits, pendingUnitIds } = useFulfillUnits();
  const { closeSession, closingSessionId } = useQuickCloseSession();

  const [modeFilter, setModeFilter] = useState<PendingOrderModeFilter>(defaultModeFilter);
  const [statusFilter, setStatusFilter] = useState<PendingOrderStatusFilter>(defaultStatusFilter);
  const [query, setQuery] = useState(defaultQuery);
  const [notice, setNotice] = useState<PendingOrdersNotice | null>(null);

  const handlePrintNotify = useCallback(
    (item: { tone: "info" | "error"; message: string }) => {
      setNotice({ tone: item.tone, message: item.message });
    },
    [],
  );
  const handleBillPrintNotify = useCallback((tone: "info" | "error", message: string) => {
    setNotice({ tone, message });
  }, []);

  const operationalPrint = useOperationalPrint({ onNotify: handlePrintNotify });
  const customerBillPrint = useCustomerBillPrint({ onNotify: handleBillPrintNotify });

  useEffect(() => {
    if (!notice) return;
    const ms = notice.sale ? 10_000 : 6_000;
    const timer = setTimeout(() => setNotice(null), ms);
    return () => clearTimeout(timer);
  }, [notice]);

  const cards = useMemo(
    () => buildPendingOrderCards(activeSessions.data),
    [activeSessions.data],
  );

  const modeScopedCards = useMemo(
    () =>
      modeFilter === "all"
        ? cards
        : cards.filter((card) => card.serviceMode === modeFilter),
    [cards, modeFilter],
  );

  const statusCounts = useMemo(
    () => countByStatusFilter(modeScopedCards),
    [modeScopedCards],
  );

  const visibleCards = useMemo(
    () => filterPendingOrderCards(cards, { mode: modeFilter, status: statusFilter, query }),
    [cards, modeFilter, statusFilter, query],
  );

  const readyCount = useMemo(
    () => cards.filter((card) => card.phase === "READY_TO_CLOSE").length,
    [cards],
  );

  const handleOpenPos = useCallback(
    (sessionId: string) => {
      selectPosSession(sessionId);
      void navigate({ to: "/" });
    },
    [navigate],
  );

  const handleFulfillUnits = useCallback(
    (unitIds: string[], sessionId: string) => {
      void fulfillUnits(unitIds, sessionId).then((result) => {
        const nextNotice = resolveFulfillNotice(result);
        if (nextNotice) {
          setNotice(nextNotice);
        }
      });
    },
    [fulfillUnits],
  );

  const handleCloseSession = useCallback(
    (sessionId: string) => {
      void closeSession(sessionId).then((result) => {
        if (!result.ok) {
          setNotice({ tone: "error", message: result.message });
          return;
        }
        setNotice({
          tone: "success",
          message: `Đã hoàn tất đơn #${result.value.service_number ?? ""}`.trim(),
          sale: result.value,
        });
      });
    },
    [closeSession],
  );

  const nowMs = activeSessions.dataUpdatedAt;

  const toastPortal = (() => {
    if (!notice) return null;
    const isError = notice.tone === "error";
    const isSuccess = notice.tone === "success";
    const el = (
      <div
        role={isError ? "alert" : "status"}
        className={cn(
          "pointer-events-auto fixed bottom-4 left-1/2 z-[60] flex max-w-[92vw] -translate-x-1/2 items-center gap-2 rounded-xl px-4 py-2.5 text-xs font-bold shadow-lg animate-in fade-in slide-in-from-bottom-2",
          isError && "bg-destructive text-destructive-foreground",
          isSuccess && "bg-success text-success-foreground",
          notice.tone === "info" && "border border-info/30 bg-info-soft text-info",
        )}
      >
        {isSuccess ? (
          <CheckCircle2 aria-hidden className="h-4 w-4 shrink-0" />
        ) : (
          <AlertCircle aria-hidden className="h-4 w-4 shrink-0" />
        )}
        <span className="truncate">{notice.message}</span>
        {notice.sale && (
          <button
            type="button"
            onClick={() => void customerBillPrint.printCompletedSaleReceipt(notice.sale!)}
            className="ml-1 inline-flex min-h-[36px] shrink-0 items-center gap-1 rounded-lg bg-card/20 px-2.5 text-xs font-bold hover:bg-card/30 cursor-pointer"
          >
            <Printer aria-hidden className="h-3.5 w-3.5" />
            <span>In hóa đơn</span>
          </button>
        )}
        <button
          type="button"
          onClick={() => setNotice(null)}
          aria-label="Đóng thông báo"
          className="ml-1 inline-flex min-h-[36px] shrink-0 items-center px-1.5 opacity-80 hover:opacity-100 underline cursor-pointer"
        >
          Đóng
        </button>
      </div>
    );
    if (typeof document !== "undefined" && document.body) {
      return createPortal(el, document.body);
    }
    return el;
  })();

  return (
    <div className="flex h-full flex-col overflow-hidden bg-background">
      {/* Top Toolbar */}
      <header className="shrink-0 space-y-3 border-b border-border bg-card px-4 py-3 sm:px-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2.5">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-primary-soft text-primary">
              <ClipboardList aria-hidden className="h-5 w-5" />
            </div>
            <h1 className="text-lg font-bold text-foreground">Đơn đang chờ</h1>
            <span className="inline-flex h-6 min-w-6 items-center justify-center rounded-full bg-muted px-2 font-mono text-xs font-bold text-foreground tabular-nums">
              {cards.length}
            </span>
            {readyCount > 0 && (
              <span className="inline-flex items-center gap-1 rounded-full border border-success/30 bg-success-soft px-2.5 py-0.5 text-xs font-bold text-success tabular-nums">
                {`${readyCount} sẵn sàng hoàn tất`}
              </span>
            )}
            {!kdsEnabled && (
              <span className="inline-flex items-center rounded-full border border-primary/30 bg-primary-soft px-2.5 py-0.5 text-xs font-semibold text-primary">
                Chế độ giao món trực tiếp
              </span>
            )}
          </div>

          <div className="flex items-center gap-2">
            {headerActions}
            <Button
              type="button"
              variant="outline"
              onClick={() => void activeSessions.refetch()}
              className="min-h-[44px] rounded-xl font-semibold gap-1.5 cursor-pointer"
            >
              <RefreshCw
                aria-hidden
                className={cn("h-4 w-4", activeSessions.isFetching && "animate-spin")}
              />
              <span className="hidden sm:inline">Làm mới</span>
            </Button>
          </div>
        </div>

        {/* Filters Row */}
        <div className="flex flex-col gap-2.5 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex flex-wrap items-center gap-2">
            {/* Service mode pills */}
            <div
              role="group"
              aria-label="Hình thức phục vụ"
              className="inline-flex items-center rounded-xl border border-border bg-muted/40 p-1"
            >
              {MODE_OPTIONS.map((option) => {
                const active = modeFilter === option.value;
                return (
                  <button
                    key={option.value}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setModeFilter(option.value)}
                    className={cn(
                      "min-h-[36px] rounded-lg px-3 text-xs font-semibold transition cursor-pointer",
                      active
                        ? "bg-card text-foreground shadow-xs"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {option.label}
                  </button>
                );
              })}
            </div>

            {/* Orthogonal status filter pills */}
            <div
              role="group"
              aria-label="Trạng thái đơn"
              className="flex flex-wrap items-center gap-1.5"
            >
              {STATUS_OPTIONS.map((option) => {
                const active = statusFilter === option.value;
                const count = statusCounts[option.value];
                return (
                  <button
                    key={option.value}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setStatusFilter(option.value)}
                    className={cn(
                      "min-h-[36px] rounded-xl border px-3 text-xs font-semibold transition tabular-nums cursor-pointer",
                      active
                        ? "border-primary bg-primary text-primary-foreground"
                        : "border-border bg-card text-foreground hover:bg-muted",
                    )}
                  >
                    {`${option.label} (${count})`}
                  </button>
                );
              })}
            </div>
          </div>

          {/* Search input */}
          <div className="relative w-full lg:w-72">
            <Search
              aria-hidden
              className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
            />
            <input
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="Tìm số đơn, bàn hoặc tên món..."
              aria-label="Tìm đơn đang chờ"
              className="h-11 w-full rounded-xl border border-border bg-background pl-9 pr-9 text-sm text-foreground placeholder:text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring"
            />
            {query && (
              <button
                type="button"
                aria-label="Xóa từ khóa tìm kiếm"
                onClick={() => setQuery("")}
                className="absolute right-2 top-1/2 -translate-y-1/2 rounded-lg p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer"
              >
                <X aria-hidden className="h-4 w-4" />
              </button>
            )}
          </div>
        </div>
      </header>

      {/* Main Content */}
      <main className="flex-1 overflow-y-auto p-4 sm:p-6">
        {activeSessions.isLoading ? (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
            {[0, 1, 2, 3].map((key) => (
              <div
                key={key}
                className="h-64 rounded-2xl border border-border bg-muted/60 animate-pulse"
              />
            ))}
          </div>
        ) : activeSessions.isError && !activeSessions.data?.length ? (
          <div className="mx-auto max-w-md space-y-3 py-16 text-center">
            <div
              role="alert"
              className="flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-left text-sm font-semibold text-destructive"
            >
              <AlertCircle aria-hidden className="mt-0.5 h-4 w-4 shrink-0" />
              <span>{messageForError(activeSessions.error)}</span>
            </div>
            <Button
              type="button"
              variant="outline"
              onClick={() => void activeSessions.refetch()}
              className="min-h-[44px] rounded-xl font-bold gap-2 cursor-pointer"
            >
              <RefreshCw aria-hidden className="h-4 w-4" />
              <span>Thử lại</span>
            </Button>
          </div>
        ) : visibleCards.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 py-20 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-border bg-muted text-muted-foreground">
              <ClipboardList aria-hidden className="h-6 w-6" />
            </div>
            <p className="text-sm font-semibold text-foreground">
              {cards.length === 0
                ? "Không có đơn nào đang chờ"
                : "Không tìm thấy đơn phù hợp bộ lọc"}
            </p>
            {cards.length > 0 && (
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  setModeFilter("all");
                  setStatusFilter("all");
                  setQuery("");
                }}
                className="min-h-[44px] rounded-xl font-semibold cursor-pointer"
              >
                Xóa bộ lọc
              </Button>
            )}
          </div>
        ) : (
          <div className="grid grid-cols-1 items-start gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
            {visibleCards.map((card) => (
              <PendingOrderCard
                key={card.sessionId}
                card={card}
                kdsEnabled={kdsEnabled}
                nowMs={nowMs}
                pendingUnitIds={pendingUnitIds}
                isClosing={closingSessionId === card.sessionId}
                onFulfillUnits={handleFulfillUnits}
                onCloseSession={handleCloseSession}
                onOpenPos={handleOpenPos}
                canPrintKitchen={operationalPrint.canPrintKitchen}
                canPrintLabels={operationalPrint.canPrintLabels}
                splitByStation={operationalPrint.splitByStation}
                stationOrder={operationalPrint.stationOrder}
                onReprintKitchen={(session, orderId, stationFilter) =>
                  void operationalPrint.printOrderKitchenTickets(session, orderId, {
                    isReprint: true,
                    stationFilter,
                  })
                }
                onReprintLabels={(session, orderId) =>
                  void operationalPrint.printOrderCupLabels(session, orderId)
                }
                onPrintPreCheck={(session) => void customerBillPrint.printPreCheck(session)}
                onPrintReceipt={(session) =>
                  void customerBillPrint.printSessionReceipt(session, { isReprint: true })
                }
              />
            ))}
          </div>
        )}
      </main>

      {toastPortal}
    </div>
  );
}
