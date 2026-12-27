import { useState, type ReactElement } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  ArrowDownRight,
  ArrowUpRight,
  BarChart3,
  Clock,
  EyeOff,
  ListChecks,
  Lock,
  ReceiptText,
  RefreshCw,
  User,
  Wallet,
} from "lucide-react";
import type {
  ReportsShiftDetailResponse,
  ShiftCurrentShiftResponse,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { SaleDetailSheet } from "@/features/history/components/sale-detail-sheet";
import { selectPosSession } from "@/features/pos";
import { reportErrorMessage, useShiftDetail } from "@/features/reports/api/use-reports";
import { ShiftDetailModal } from "@/features/reports/components/shift-detail-modal";
import {
  ShiftCashMovementsList,
  ShiftOrdersList,
} from "@/features/reports/components/shift-detail-sections";
import { useStartReconciliation } from "@/features/shift/api/use-shift";
import { startReconciliationAmountCommand } from "@/features/shift/lib/commands";
import {
  type DenominationCounts,
  calculateDenominationTotal,
} from "@/features/shift/lib/denomination";
import { useBlindShiftCountEnabled } from "@/features/store-features/api/use-store-features";
import { useRetryableRequestId } from "@/lib/command";
import { playClick, playError, playSuccess } from "@/lib/sound";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import {
  CashCountEntrySection,
  parseWholeVnd,
  type CashCountMode,
} from "./cash-count-dialog";
import { CashMovementDialog } from "./cash-movement-dialog";

export type OpenShiftActivityTab = "orders" | "movements";

export interface OpenShiftViewData {
  id: string;
  opened_at?: string;
  opener?: {
    display_name?: string;
  };
}

interface OpenShiftDashboardProps {
  shift: ShiftCurrentShiftResponse;
}

export interface OpenShiftDashboardPanelProps {
  shift: OpenShiftViewData;
  blindCountOn: boolean;
  detail: ReportsShiftDetailResponse | null;
  detailPending: boolean;
  detailError: unknown;
  canViewReports: boolean;
  activeTab: OpenShiftActivityTab;
  onTabChange: (tab: OpenShiftActivityTab) => void;
  onOpenDetail: () => void;
  onOpenCashMovement: (method: "PAY_IN" | "PAY_OUT") => void;
  onOpenReconcile: () => void;
  onViewReports: () => void;
  onSelectSale: (completedSaleId: string) => void;
  onRetryDetail: () => void;
}

function formatOpenedAt(raw?: string): string {
  if (!raw) return "—";
  return new Date(raw).toLocaleTimeString("vi-VN", {
    hour: "2-digit",
    minute: "2-digit",
    day: "2-digit",
    month: "2-digit",
  });
}

/**
 * Pure presentational open-shift dashboard. Extracted so SSR tests can verify
 * blind ON, blind OFF 2-column live dashboard, tab states, and role gating.
 */
export function OpenShiftDashboardPanel({
  shift,
  blindCountOn,
  detail,
  detailPending,
  detailError,
  canViewReports,
  activeTab,
  onTabChange,
  onOpenDetail,
  onOpenCashMovement,
  onOpenReconcile,
  onViewReports,
  onSelectSale,
  onRetryDetail,
}: OpenShiftDashboardPanelProps): ReactElement {
  const formattedOpenedAt = formatOpenedAt(shift.opened_at);

  if (blindCountOn) {
    return (
      <div className="space-y-6 max-w-5xl mx-auto p-4 sm:p-6 animate-in fade-in duration-200">
        {/* Top Banner Card */}
        <div className="p-6 rounded-2xl border border-border bg-card shadow-xs flex flex-col md:flex-row md:items-center justify-between gap-6">
          <div className="space-y-3">
            <div className="flex items-center gap-2.5">
              <Badge
                variant="default"
                className="bg-success text-success-foreground font-bold px-3 py-1 text-xs"
              >
                Ca đang hoạt động
              </Badge>
              <span className="text-xs font-mono text-muted-foreground">
                ID: {shift.id ? shift.id.slice(0, 8) : "—"}
              </span>
            </div>

            <div className="flex flex-wrap items-center gap-4 text-xs sm:text-sm text-muted-foreground">
              <div className="flex items-center gap-1.5">
                <User className="w-4 h-4 text-primary" />
                <span>
                  Người mở ca:{" "}
                  <strong className="text-foreground font-semibold">
                    {shift.opener?.display_name ?? "—"}
                  </strong>
                </span>
              </div>
              <div className="flex items-center gap-1.5">
                <Clock className="w-4 h-4 text-primary" />
                <span>
                  Bắt đầu lúc:{" "}
                  <strong className="text-foreground font-semibold">
                    {formattedOpenedAt}
                  </strong>
                </span>
              </div>
            </div>
          </div>

          {/* Quick Action Buttons */}
          <div className="flex flex-wrap items-center gap-3">
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenCashMovement("PAY_IN")}
              className="min-h-12 h-12 rounded-xl text-xs font-bold border-success/30 bg-success-soft/60 hover:bg-success-soft text-success"
            >
              <ArrowDownRight className="w-4 h-4 mr-1 text-success" />
              Nộp quỹ
            </Button>

            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenCashMovement("PAY_OUT")}
              className="min-h-12 h-12 rounded-xl text-xs font-bold border-destructive/30 bg-destructive-soft/60 hover:bg-destructive-soft text-destructive"
            >
              <ArrowUpRight className="w-4 h-4 mr-1 text-destructive" />
              Rút quỹ
            </Button>

            <Button
              type="button"
              onClick={onOpenReconcile}
              className="min-h-12 h-12 rounded-xl text-xs font-bold shadow-sm"
            >
              <Lock className="w-4 h-4 mr-1.5" />
              Kiểm tiền & Kết ca
            </Button>
          </div>
        </div>

        {/* Blind Count Boundary Notification */}
        <div className="p-5 rounded-2xl border border-border bg-muted/40 flex items-start gap-4">
          <div className="w-10 h-10 rounded-xl bg-muted text-muted-foreground flex items-center justify-center shrink-0">
            <EyeOff className="w-5 h-5" />
          </div>
          <div className="space-y-1 text-xs sm:text-sm">
            <h4 className="font-bold text-foreground">Nguyên tắc kiểm đếm mù</h4>
            <p className="text-muted-foreground leading-relaxed">
              Trong suốt ca bán hàng, hệ thống không hiển thị số tiền mặt kỳ vọng hay doanh thu để đảm bảo tính minh bạch và trung thực. Khi bấm <strong>&quot;Kiểm tiền &amp; Kết ca&quot;</strong>, bạn sẽ nhập số tiền mặt thực tế đang có trong két trước khi hệ thống đối soát.
            </p>
          </div>
        </div>
      </div>
    );
  }

  const shortCode = shift.id ? `#${shift.id.slice(0, 8).toUpperCase()}` : "#—";
  const orders = detail?.orders ?? [];
  const movements = detail?.cash_movements ?? [];
  const expectedCash = detail?.drawer?.expected_cash_vnd;
  const netRevenue = detail?.sales_summary?.net_revenue_vnd;

  return (
    <div className="mx-auto max-w-7xl p-4 sm:p-6 animate-in fade-in duration-200">
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Left column: Shift Control Card */}
        <section className="lg:col-span-5">
          <div className="space-y-5 rounded-2xl border border-border bg-card p-5 sm:p-6 shadow-xs">
            <div className="space-y-3">
              <div className="flex flex-wrap items-center gap-2.5">
                <Badge
                  variant="default"
                  className="bg-success text-success-foreground font-bold px-3 py-1 text-xs"
                >
                  Ca đang hoạt động
                </Badge>
                <span className="font-mono text-xs font-semibold text-muted-foreground">
                  {shortCode}
                </span>
              </div>

              <dl className="grid grid-cols-1 gap-2 text-xs sm:text-sm">
                <div className="flex items-center justify-between gap-2">
                  <dt className="flex items-center gap-1.5 text-muted-foreground">
                    <User className="h-4 w-4 text-primary" />
                    Người mở ca
                  </dt>
                  <dd className="font-semibold text-foreground">
                    {shift.opener?.display_name ?? "—"}
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <dt className="flex items-center gap-1.5 text-muted-foreground">
                    <Clock className="h-4 w-4 text-primary" />
                    Bắt đầu lúc
                  </dt>
                  <dd className="font-semibold text-foreground">{formattedOpenedAt}</dd>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <dt className="text-muted-foreground">Trạng thái</dt>
                  <dd className="font-semibold text-success">Đang mở</dd>
                </div>
              </dl>
            </div>

            {/* Compact Live Highlight Strip */}
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="rounded-xl border border-primary/30 bg-primary-soft/50 p-3.5 space-y-1">
                <span className="text-xs font-semibold text-muted-foreground flex items-center gap-1.5">
                  <Wallet className="h-3.5 w-3.5 text-primary" />
                  Tiền trong két (dự kiến)
                </span>
                <p className="font-mono text-lg font-bold tabular-nums text-primary">
                  {expectedCash != null ? formatVND(expectedCash) : "—"}
                </p>
              </div>
              <div className="rounded-xl border border-border bg-muted/30 p-3.5 space-y-1">
                <span className="text-xs font-semibold text-muted-foreground">
                  Doanh thu thuần
                </span>
                <p className="font-mono text-lg font-bold tabular-nums text-foreground">
                  {netRevenue != null ? formatVND(netRevenue) : "—"}
                </p>
              </div>
            </div>

            <Button
              type="button"
              variant="outline"
              onClick={onOpenDetail}
              className="min-h-12 h-12 w-full rounded-xl border-primary/40 bg-primary-soft/40 text-sm font-bold text-primary hover:bg-primary-soft"
            >
              <BarChart3 className="mr-2 h-4 w-4" />
              Chi tiết ca
            </Button>

            <div className="grid grid-cols-2 gap-3">
              <Button
                type="button"
                variant="outline"
                onClick={() => onOpenCashMovement("PAY_IN")}
                className="min-h-12 h-12 rounded-xl text-xs font-bold border-success/30 bg-success-soft/60 hover:bg-success-soft text-success"
              >
                <ArrowDownRight className="w-4 h-4 mr-1 text-success" />
                Nộp quỹ
              </Button>

              <Button
                type="button"
                variant="outline"
                onClick={() => onOpenCashMovement("PAY_OUT")}
                className="min-h-12 h-12 rounded-xl text-xs font-bold border-destructive/30 bg-destructive-soft/60 hover:bg-destructive-soft text-destructive"
              >
                <ArrowUpRight className="w-4 h-4 mr-1 text-destructive" />
                Rút quỹ
              </Button>
            </div>

            <Button
              type="button"
              onClick={onOpenReconcile}
              className="min-h-12 h-12 w-full rounded-xl text-sm font-bold shadow-sm"
            >
              <Lock className="w-4 h-4 mr-1.5" />
              Kiểm tiền &amp; Đóng ca
            </Button>

            {canViewReports && (
              <Button
                type="button"
                variant="ghost"
                onClick={onViewReports}
                className="min-h-[44px] h-11 w-full rounded-xl text-xs font-bold text-muted-foreground hover:text-foreground"
              >
                <ListChecks className="mr-1.5 h-4 w-4" />
                Xem danh sách ca
              </Button>
            )}
          </div>
        </section>

        {/* Right column: Tabbed Activity Panel (2 tabs only) */}
        <section className="lg:col-span-7">
          <div className="flex flex-col gap-4 rounded-2xl border border-border bg-card p-5 sm:p-6 shadow-xs">
            <div
              role="tablist"
              aria-label="Hoạt động trong ca"
              className="grid grid-cols-2 gap-1 rounded-xl border border-border bg-muted/50 p-1"
            >
              <button
                type="button"
                role="tab"
                aria-selected={activeTab === "orders"}
                onClick={() => onTabChange("orders")}
                className={cn(
                  "inline-flex min-h-[44px] items-center justify-center gap-1.5 rounded-lg px-3 text-xs font-bold transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  activeTab === "orders"
                    ? "bg-card text-foreground shadow-xs"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                <ReceiptText className="h-4 w-4 shrink-0" />
                <span>{`Danh sách đơn hàng (${orders.length})`}</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={activeTab === "movements"}
                onClick={() => onTabChange("movements")}
                className={cn(
                  "inline-flex min-h-[44px] items-center justify-center gap-1.5 rounded-lg px-3 text-xs font-bold transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  activeTab === "movements"
                    ? "bg-card text-foreground shadow-xs"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                <Wallet className="h-4 w-4 shrink-0" />
                <span>{`Thu / Chi (${movements.length})`}</span>
              </button>
            </div>

            {detailPending ? (
              <p className="py-12 text-center text-sm text-muted-foreground">
                Đang tải hoạt động trong ca…
              </p>
            ) : detailError ? (
              <div
                role="alert"
                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-xs text-destructive"
              >
                <span>{reportErrorMessage(detailError)}</span>
                <Button
                  type="button"
                  variant="outline"
                  onClick={onRetryDetail}
                  className="min-h-[40px] h-10 rounded-xl border-destructive/30 bg-card text-xs font-bold text-destructive"
                >
                  <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
                  Thử lại
                </Button>
              </div>
            ) : activeTab === "orders" ? (
              <ShiftOrdersList orders={orders} onSelectSale={onSelectSale} />
            ) : (
              <div className="space-y-4">
                <div className="flex flex-wrap items-center justify-end gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => onOpenCashMovement("PAY_IN")}
                    className="min-h-[44px] h-11 rounded-xl text-xs font-bold border-success/30 bg-success-soft/60 hover:bg-success-soft text-success"
                  >
                    <ArrowDownRight className="w-4 h-4 mr-1 text-success" />
                    Nộp quỹ
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => onOpenCashMovement("PAY_OUT")}
                    className="min-h-[44px] h-11 rounded-xl text-xs font-bold border-destructive/30 bg-destructive-soft/60 hover:bg-destructive-soft text-destructive"
                  >
                    <ArrowUpRight className="w-4 h-4 mr-1 text-destructive" />
                    Rút quỹ
                  </Button>
                </div>
                <ShiftCashMovementsList movements={movements} />
              </div>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}

export interface StartReconciliationModalContentProps {
  blindCountOn: boolean;
  expectedCashVnd?: number | null;
  countMode: CashCountMode;
  quickTotalInput: string;
  counts: DenominationCounts;
  isPending: boolean;
  error: string | null;
  onClose: () => void;
  onModeChange: (mode: CashCountMode) => void;
  onQuickTotalInputChange: (value: string) => void;
  onCountsChange: (counts: DenominationCounts) => void;
  onQuickFill: () => void;
  onSubmit: () => void;
}

/** Pure presentational modal content for starting reconciliation (blind vs guided). */
export function StartReconciliationModalContent({
  blindCountOn,
  expectedCashVnd,
  countMode,
  quickTotalInput,
  counts,
  isPending,
  error,
  onClose,
  onModeChange,
  onQuickTotalInputChange,
  onCountsChange,
  onQuickFill,
  onSubmit,
}: StartReconciliationModalContentProps): ReactElement {
  const guided = !blindCountOn && expectedCashVnd != null;

  return (
    <Modal
      labelledBy="reconcile-prompt-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/60 backdrop-blur-xs animate-in fade-in duration-200"
      panelClassName="bg-card border border-border shadow-xl rounded-2xl w-full max-w-lg overflow-hidden flex flex-col p-6 gap-4"
    >
      <div>
        <h2 id="reconcile-prompt-title" className="text-base font-bold text-foreground">
          Bắt đầu kiểm tiền đối soát
        </h2>
        <p className="text-xs text-muted-foreground">
          Kiểm đếm toàn bộ số tiền mặt đang có trong ngăn kéo thu ngân
        </p>
      </div>

      <CashCountEntrySection
        guided={guided}
        expectedCashVnd={blindCountOn ? null : expectedCashVnd}
        countMode={guided ? countMode : "denomination"}
        quickTotalInput={quickTotalInput}
        counts={counts}
        totalLabel="Tổng tiền kiểm đếm:"
        quickInputId="reconcile-quick-total"
        onModeChange={onModeChange}
        onQuickTotalInputChange={onQuickTotalInputChange}
        onCountsChange={onCountsChange}
        onQuickFill={onQuickFill}
      />

      {error && (
        <p role="alert" className="text-xs text-destructive text-center font-medium">
          {error}
        </p>
      )}

      <div className="flex items-center gap-3 mt-2">
        <Button type="button" variant="outline" onClick={onClose} className="w-1/2 h-12 rounded-xl">
          Huỷ
        </Button>
        <Button
          type="button"
          onClick={onSubmit}
          disabled={isPending}
          className="w-1/2 h-12 rounded-xl font-bold shadow-sm"
        >
          {isPending ? "Đang xử lý..." : "Xác nhận & Bắt đầu đối soát"}
        </Button>
      </div>
    </Modal>
  );
}

export function OpenShiftDashboard({ shift: rawShift }: OpenShiftDashboardProps) {
  const shift = rawShift as unknown as OpenShiftViewData;
  const navigate = useNavigate();
  const blindCountOn = useBlindShiftCountEnabled();
  const canViewReports = useSessionStore((s) => s.capabilities.includes("reports.view"));
  const canInspectAudit = useSessionStore((s) => s.hasCapability("audit.inspect"));

  const detailQuery = useShiftDetail(shift.id, {
    enabled: !blindCountOn,
    live: true,
  });
  const detail = blindCountOn ? null : detailQuery.detail;
  const expectedCashVnd = blindCountOn ? null : (detail?.drawer?.expected_cash_vnd ?? null);

  const { startReconciliation, isPending } = useStartReconciliation(shift.id);

  const [activeTab, setActiveTab] = useState<OpenShiftActivityTab>("orders");
  const [cashMovementOpen, setCashMovementOpen] = useState(false);
  const [movementMethod, setMovementMethod] = useState<"PAY_IN" | "PAY_OUT">("PAY_IN");
  const [detailModalOpen, setDetailModalOpen] = useState(false);
  const [selectedSaleId, setSelectedSaleId] = useState<string | undefined>(undefined);
  const [showReconcileDialog, setShowReconcileDialog] = useState(false);

  const [countMode, setCountMode] = useState<CashCountMode>("denomination");
  const [quickTotalInput, setQuickTotalInput] = useState("");
  const [counts, setCounts] = useState<DenominationCounts>({});
  const [countsDirty, setCountsDirty] = useState(false);
  const [reconcileError, setReconcileError] = useState<string | null>(null);
  const [prevBlindCountOn, setPrevBlindCountOn] = useState(blindCountOn);
  const requestId = useRetryableRequestId();

  // Mid-shift toggle OFF -> ON must drop live modals, selected order, and any
  // guided cash input immediately so no stale financial figures stay on screen.
  if (blindCountOn !== prevBlindCountOn) {
    setPrevBlindCountOn(blindCountOn);
    if (blindCountOn) {
      setDetailModalOpen(false);
      setSelectedSaleId(undefined);
      setCountMode("denomination");
      setQuickTotalInput("");
      setCountsDirty(false);
      setReconcileError(null);
    }
  }

  const guided = !blindCountOn && expectedCashVnd != null;
  const effectiveMode: CashCountMode = guided ? countMode : "denomination";
  const countedCash =
    effectiveMode === "quick"
      ? parseWholeVnd(quickTotalInput)
      : calculateDenominationTotal(counts);

  const openReconcileDialog = () => {
    setCounts({});
    setCountsDirty(false);
    setQuickTotalInput("");
    setCountMode(!blindCountOn && expectedCashVnd != null ? "quick" : "denomination");
    setReconcileError(null);
    setShowReconcileDialog(true);
  };

  const handleModeChange = (nextMode: CashCountMode) => {
    if (nextMode === "quick" && effectiveMode === "denomination" && countsDirty) {
      setQuickTotalInput(String(calculateDenominationTotal(counts)));
      setCountsDirty(false);
    }
    setCountMode(nextMode);
  };

  const handleCountsChange = (nextCounts: DenominationCounts) => {
    setCounts(nextCounts);
    setCountsDirty(true);
  };

  const handleQuickFill = () => {
    if (blindCountOn || expectedCashVnd == null) return;
    playClick();
    setCountMode("quick");
    setQuickTotalInput(String(Math.trunc(expectedCashVnd)));
    setCountsDirty(false);
    setReconcileError(null);
  };

  const handleStartReconciliation = async () => {
    playClick();
    if (countedCash < 0) {
      playError();
      setReconcileError("Số tiền kiểm đếm không hợp lệ");
      return;
    }

    try {
      const command = startReconciliationAmountCommand(countedCash);
      await startReconciliation({ request_id: requestId.idFor(command), ...command });
      requestId.reset();
      playSuccess();
      setShowReconcileDialog(false);
    } catch (err: unknown) {
      playError();
      setReconcileError(err instanceof Error ? err.message : "Lỗi bắt đầu đối soát");
    }
  };

  const openCashMovement = (method: "PAY_IN" | "PAY_OUT") => {
    setMovementMethod(method);
    setCashMovementOpen(true);
  };

  const handleNavigateSession = (serviceSessionId: string) => {
    selectPosSession(serviceSessionId);
    void navigate({ to: "/" });
  };

  return (
    <>
      <OpenShiftDashboardPanel
        shift={shift}
        blindCountOn={blindCountOn}
        detail={detail}
        detailPending={!blindCountOn && detailQuery.isPending}
        detailError={blindCountOn ? null : detailQuery.error}
        canViewReports={canViewReports}
        activeTab={activeTab}
        onTabChange={setActiveTab}
        onOpenDetail={() => {
          if (!blindCountOn) setDetailModalOpen(true);
        }}
        onOpenCashMovement={openCashMovement}
        onOpenReconcile={openReconcileDialog}
        onViewReports={() => void navigate({ to: "/manage/reports/shifts" })}
        onSelectSale={(id) => {
          if (!blindCountOn) setSelectedSaleId(id);
        }}
        onRetryDetail={() => void detailQuery.refetch()}
      />

      {/* Cash Movement Dialog */}
      {cashMovementOpen && (
        <CashMovementDialog
          shiftId={shift.id}
          isOpen={cashMovementOpen}
          onClose={() => setCashMovementOpen(false)}
          defaultMethod={movementMethod}
        />
      )}

      {/* Reconcile Prompt Modal */}
      {showReconcileDialog && (
        <StartReconciliationModalContent
          blindCountOn={blindCountOn}
          expectedCashVnd={expectedCashVnd}
          countMode={effectiveMode}
          quickTotalInput={quickTotalInput}
          counts={counts}
          isPending={isPending}
          error={reconcileError}
          onClose={() => setShowReconcileDialog(false)}
          onModeChange={handleModeChange}
          onQuickTotalInputChange={setQuickTotalInput}
          onCountsChange={handleCountsChange}
          onQuickFill={handleQuickFill}
          onSubmit={handleStartReconciliation}
        />
      )}

      {/* Live Shift Detail Modal (unmounts immediately when blind count turns ON) */}
      {!blindCountOn && detailModalOpen && (
        <ShiftDetailModal
          shiftId={shift.id}
          live
          onClose={() => setDetailModalOpen(false)}
          onNavigateSession={handleNavigateSession}
        />
      )}

      {/* Order detail sheet for right-column order clicks */}
      {!blindCountOn && (
        <SaleDetailSheet
          saleId={selectedSaleId}
          onClose={() => setSelectedSaleId(undefined)}
          canInspectAudit={canInspectAudit}
        />
      )}
    </>
  );
}
