import { Check, CheckCheck, ExternalLink, Printer, Receipt, RotateCcw, StickyNote, Tag } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { formatAge, minutesSince } from "@/features/pos/lib/pending-orders";
import {
  hasMultipleOpenChecks,
  isPostPaymentPhase,
  listLiveChecks,
  selectOpenCheck,
} from "@/features/pos/lib/phase";
import { PrintActionMenu } from "@/features/printing/components/print-action-menu";
import { listOrderStations } from "@/features/printing/use-operational-print";
import { formatTimeHHMM } from "@/lib/printing/builders/kitchen-ticket";
import { cn, formatVND } from "@/lib/utils";
import type {
  PendingOrderCardModel,
  PendingOrderLineItem,
  PendingOrderStatusBadge,
} from "../lib/line-items";

const STATUS_BADGE_META: Record<PendingOrderStatusBadge, { label: string; className: string }> = {
  READY_TO_CLOSE: {
    label: "Sẵn sàng hoàn tất",
    className: "border border-success/30 bg-success-soft text-success",
  },
  IN_PREPARATION: {
    label: "Đang pha chế",
    className: "border border-info/30 bg-info-soft text-info",
  },
  AWAITING_PAYMENT: {
    label: "Chờ thu tiền",
    className: "border border-warning/30 bg-warning-soft text-warning",
  },
  AWAITING_SUBMIT: {
    label: "Chờ gửi bếp",
    className: "border border-warning/30 bg-warning-soft text-warning",
  },
  DRAFTING: {
    label: "Đang soạn",
    className: "border border-border bg-muted text-muted-foreground",
  },
};

export interface PendingOrderCardProps {
  card: PendingOrderCardModel;
  kdsEnabled: boolean;
  nowMs: number;
  pendingUnitIds?: ReadonlySet<string>;
  isClosing?: boolean;
  onFulfillUnits: (unitIds: string[], sessionId: string) => void;
  onCloseSession: (sessionId: string) => void;
  onOpenPos: (sessionId: string) => void;
  canPrintKitchen?: boolean;
  canPrintLabels?: boolean;
  splitByStation?: boolean;
  stationOrder?: readonly string[];
  onReprintKitchen?: (
    session: SalesServiceSessionResponse,
    orderId: string,
    stationFilter: string | null,
  ) => void;
  onReprintLabels?: (session: SalesServiceSessionResponse, orderId: string) => void;
  onPrintPreCheck?: (session: SalesServiceSessionResponse) => void;
  onPrintReceipt?: (session: SalesServiceSessionResponse) => void;
}

function formatLineDetails(line: PendingOrderLineItem): string {
  return [line.sizeName, ...line.modifiers].filter(Boolean).join(" · ");
}

function formatChipLabel(count: number, total: number, label: string): string {
  return total > 1 && count !== total ? `${count} ${label}` : label;
}

function renderLineStatus({
  line,
  sessionId,
  kdsEnabled,
  pendingUnitIds,
  isClosing,
  onFulfillUnits,
}: {
  line: PendingOrderLineItem;
  sessionId: string;
  kdsEnabled: boolean;
  pendingUnitIds?: ReadonlySet<string>;
  isClosing: boolean;
  onFulfillUnits: (unitIds: string[], sessionId: string) => void;
}) {
  if (line.kind === "unsubmitted") {
    return (
      <span className="inline-flex shrink-0 items-center rounded-md border border-warning/30 bg-warning-soft px-2 py-1 text-2xs font-bold text-warning">
        Chờ gửi bếp
      </span>
    );
  }

  if (line.kind === "draft") {
    return (
      <span className="inline-flex shrink-0 items-center rounded-md border border-border bg-muted px-2 py-1 text-2xs font-semibold text-muted-foreground">
        Đang soạn
      </span>
    );
  }

  if (line.allCancelled) {
    return (
      <span className="inline-flex shrink-0 items-center rounded-md border border-border bg-muted px-2 py-1 text-2xs font-semibold text-muted-foreground">
        Đã hủy
      </span>
    );
  }

  if (line.allWasted) {
    return (
      <span className="inline-flex shrink-0 items-center rounded-md border border-border bg-muted px-2 py-1 text-2xs font-semibold text-muted-foreground">
        Hủy bỏ (hỏng)
      </span>
    );
  }

  if (line.activeUnitIds.length === 0 && line.fulfilledCount === 0) {
    return (
      <span className="inline-flex shrink-0 items-center rounded-md border border-border bg-muted px-2 py-1 text-2xs font-semibold text-muted-foreground">
        Đã hủy / Hỏng
      </span>
    );
  }

  if (!kdsEnabled) {
    if (line.allFulfilled) {
      return (
        <span className="inline-flex shrink-0 items-center gap-1 rounded-md border border-success/25 bg-success-soft px-2 py-1 text-2xs font-semibold text-success">
          <Check aria-hidden className="h-3.5 w-3.5" />
          <span>Đã giao</span>
        </span>
      );
    }

    const activeAndDone = line.fulfilledCount + line.activeUnitIds.length;
    const isLineBusy =
      isClosing || (pendingUnitIds ? line.activeUnitIds.some((id) => pendingUnitIds.has(id)) : false);

    return (
      <div className="flex shrink-0 flex-col items-end gap-1">
        <button
          type="button"
          disabled={isLineBusy}
          onClick={() => onFulfillUnits(line.activeUnitIds, sessionId)}
          className="inline-flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl border border-primary/30 bg-primary-soft px-3 text-xs font-bold text-primary transition hover:bg-primary hover:text-primary-foreground active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer"
        >
          <Check aria-hidden className="h-3.5 w-3.5 shrink-0" />
          <span>{isLineBusy ? "Đang giao..." : "Đã giao khách"}</span>
        </button>
        {line.fulfilledCount > 0 && (
          <span className="font-mono text-2xs tabular-nums text-muted-foreground">
            {`${line.fulfilledCount}/${activeAndDone} đã giao`}
          </span>
        )}
      </div>
    );
  }

  return (
    <div className="flex max-w-[160px] shrink-0 flex-wrap justify-end gap-1">
      {line.queuedCount > 0 && (
        <span className="inline-flex items-center rounded-md border border-border bg-muted px-2 py-0.5 text-2xs font-semibold text-muted-foreground">
          {formatChipLabel(line.queuedCount, line.totalUnitCount, "Chờ pha")}
        </span>
      )}
      {line.inPrepCount > 0 && (
        <span className="inline-flex items-center rounded-md border border-info/30 bg-info-soft px-2 py-0.5 text-2xs font-bold text-info">
          {formatChipLabel(line.inPrepCount, line.totalUnitCount, "Đang pha")}
        </span>
      )}
      {line.readyCount > 0 && (
        <span className="inline-flex items-center rounded-md border border-warning/30 bg-warning-soft px-2 py-0.5 text-2xs font-bold text-warning">
          {formatChipLabel(line.readyCount, line.totalUnitCount, "Đã xong")}
        </span>
      )}
      {line.fulfilledCount > 0 && (
        <span className="inline-flex items-center gap-0.5 rounded-md border border-success/25 bg-success-soft px-2 py-0.5 text-2xs font-semibold text-success">
          <Check aria-hidden className="h-3 w-3" />
          <span>{formatChipLabel(line.fulfilledCount, line.totalUnitCount, "Đã giao")}</span>
        </span>
      )}
      {line.cancelledCount > 0 && (
        <span className="inline-flex items-center rounded-md border border-border bg-muted px-2 py-0.5 text-2xs font-semibold text-muted-foreground">
          {formatChipLabel(line.cancelledCount, line.totalUnitCount, "Đã hủy")}
        </span>
      )}
      {line.wastedCount > 0 && (
        <span className="inline-flex items-center rounded-md border border-border bg-muted px-2 py-0.5 text-2xs font-semibold text-muted-foreground">
          {formatChipLabel(line.wastedCount, line.totalUnitCount, "Hỏng")}
        </span>
      )}
    </div>
  );
}

export function PendingOrderCard({
  card,
  kdsEnabled,
  nowMs,
  pendingUnitIds,
  isClosing = false,
  onFulfillUnits,
  onCloseSession,
  onOpenPos,
  canPrintKitchen = false,
  canPrintLabels = false,
  splitByStation = false,
  stationOrder,
  onReprintKitchen,
  onReprintLabels,
  onPrintPreCheck,
  onPrintReceipt,
}: PendingOrderCardProps) {
  const session = card.session;
  const submittedOrders = (session.orders ?? []).filter((o) => Boolean(o.id));
  const showOperationalReprint =
    submittedOrders.length > 0 &&
    ((canPrintKitchen && Boolean(onReprintKitchen)) || (canPrintLabels && Boolean(onReprintLabels)));
  const openCheck = selectOpenCheck(session);
  const hasDraftItems =
    session.draft?.state === "EDITABLE" && (session.draft.items?.length ?? 0) > 0;
  const hasSettledCheck = listLiveChecks(session).some(
    (check) =>
      check.state === "SETTLED" ||
      ((check.balance_vnd ?? 0) === 0 && (check.payments ?? []).some((p) => !p.void)),
  );
  const showPreCheck =
    Boolean(onPrintPreCheck) &&
    card.phase === "AWAITING_PAYMENT" &&
    Boolean(openCheck && (openCheck.balance_vnd ?? 0) > 0) &&
    !hasMultipleOpenChecks(session) &&
    !hasDraftItems;
  const showReceipt =
    Boolean(onPrintReceipt) && isPostPaymentPhase(card.phase) && hasSettledCheck;
  const showReprintBar = showOperationalReprint || showPreCheck || showReceipt;

  const progressPercent =
    card.progress.total > 0 ? Math.round((card.progress.done * 100) / card.progress.total) : 0;

  const isDeliverAllBusy =
    isClosing ||
    (pendingUnitIds ? card.allActiveUnitIds.some((id) => pendingUnitIds.has(id)) : false);

  const showSecondaryOpenPos =
    card.phase === "READY_TO_CLOSE" || (!kdsEnabled && card.allActiveUnitIds.length > 0);

  const isReadyToClose = card.phase === "READY_TO_CLOSE";

  return (
    <article
      className={cn(
        "flex flex-col rounded-2xl border bg-card shadow-xs transition",
        isReadyToClose ? "border-success/40" : "border-border",
      )}
    >
      {/* Card Header */}
      <header className="space-y-2 border-b border-border/70 p-4">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="font-mono text-base font-bold text-foreground tabular-nums">
                {card.tableLabel ? `${card.tableLabel} · #${card.serviceNumber}` : `#${card.serviceNumber}`}
              </h2>
              <span className="inline-flex items-center rounded-md border border-border bg-muted/60 px-2 py-0.5 text-2xs font-semibold text-muted-foreground">
                {card.serviceMode === "DINE_IN" ? "Tại chỗ" : "Mang về"}
              </span>
            </div>
            <p className="text-2xs text-muted-foreground">
              {formatAge(minutesSince(card.createdAt, nowMs))}
            </p>
          </div>
          <span className="shrink-0 font-mono text-base font-bold text-foreground tabular-nums">
            {formatVND(card.totalVnd)}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {card.badges.map((badge) => {
            const meta = STATUS_BADGE_META[badge];
            return (
              <span
                key={badge}
                className={cn("inline-flex items-center rounded-md px-2 py-0.5 text-2xs font-bold", meta.className)}
              >
                {meta.label}
              </span>
            );
          })}
        </div>

        {card.orderNote && (
          <div className="flex items-start gap-1.5 rounded-lg border border-warning/30 bg-warning-soft px-2.5 py-1.5 text-xs text-foreground">
            <StickyNote aria-hidden className="mt-0.5 h-3.5 w-3.5 shrink-0 text-warning" />
            <p className="min-w-0 break-words">
              <span className="font-bold text-warning">Ghi chú đơn: </span>
              <span>{card.orderNote}</span>
            </p>
          </div>
        )}
      </header>

      {/* Card Body: full line items */}
      <div className="flex-1 divide-y divide-border/50 px-4 py-1">
        {card.lineItems.length === 0 ? (
          <p className="py-6 text-center text-xs text-muted-foreground">Chưa có món nào</p>
        ) : (
          card.lineItems.map((line) => {
            const details = formatLineDetails(line);
            const isMuted =
              line.allCancelled ||
              line.allWasted ||
              (line.kind === "submitted" &&
                line.activeUnitIds.length === 0 &&
                line.fulfilledCount === 0) ||
              (!kdsEnabled && line.allFulfilled);

            return (
              <div key={line.id} className="flex items-start justify-between gap-3 py-3">
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    {card.roundCount > 1 && line.roundNumber !== undefined && (
                      <span className="inline-flex items-center rounded-md bg-muted px-1.5 py-0.5 font-mono text-2xs font-semibold text-muted-foreground">
                        {`Lượt ${line.roundNumber}`}
                      </span>
                    )}
                    <span
                      className={cn(
                        "text-sm font-bold text-foreground",
                        isMuted && "text-muted-foreground line-through",
                      )}
                    >
                      <span className="mr-1 font-mono tabular-nums">{`${line.quantity}×`}</span>
                      <span>{line.itemName || "Món"}</span>
                    </span>
                    {line.isRemake && (
                      <span className="inline-flex items-center gap-0.5 rounded-md border border-warning/30 bg-warning-soft px-1.5 py-0.5 text-2xs font-bold text-warning">
                        <RotateCcw aria-hidden className="h-3 w-3" />
                        <span>Làm lại</span>
                      </span>
                    )}
                  </div>

                  {details && (
                    <p className="text-xs text-muted-foreground">{details}</p>
                  )}

                  {line.preparationNote && (
                    <p className="text-xs italic text-muted-foreground">
                      {`Ghi chú: ${line.preparationNote}`}
                    </p>
                  )}

                  {line.kind === "submitted" && line.hasPartialRemoval && (
                    <p className="text-2xs text-muted-foreground">
                      {[
                        line.cancelledCount > 0 ? `Đã hủy ${line.cancelledCount}` : "",
                        line.wastedCount > 0 ? `Hỏng ${line.wastedCount}` : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </p>
                  )}
                </div>

                {renderLineStatus({
                  line,
                  sessionId: card.sessionId,
                  kdsEnabled,
                  pendingUnitIds,
                  isClosing,
                  onFulfillUnits,
                })}
              </div>
            );
          })
        )}
      </div>

      {/* Card Footer */}
      <footer className="space-y-3 border-t border-border/70 bg-muted/15 p-4 rounded-b-2xl">
        {card.progress.total > 0 && (
          <div className="flex items-center gap-2">
            <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
              <div
                className={cn(
                  "h-full rounded-full transition-all",
                  isReadyToClose ? "bg-success" : "bg-primary",
                )}
                style={{ width: `${progressPercent}%` }}
              />
            </div>
            <span className="shrink-0 font-mono text-2xs tabular-nums text-muted-foreground">
              {`${card.progress.done}/${card.progress.total} món xong`}
            </span>
          </div>
        )}

        {showReprintBar && (
          <div className="space-y-1.5">
            {showOperationalReprint &&
              submittedOrders.map((submittedOrder, index) => {
                const orderId = submittedOrder.id!;
                const stations = splitByStation
                  ? listOrderStations(session, orderId, stationOrder)
                  : [];
                return (
                  <div
                    key={orderId}
                    className="flex flex-wrap items-center justify-between gap-1.5"
                  >
                    {submittedOrders.length > 1 && (
                      <span className="text-2xs font-semibold text-muted-foreground">
                        {`Lượt ${index + 1}${submittedOrder.submitted_at ? ` · ${formatTimeHHMM(submittedOrder.submitted_at)}` : ""}`}
                      </span>
                    )}
                    <div className="ml-auto flex flex-wrap items-center gap-1.5">
                      {canPrintKitchen && onReprintKitchen && (
                        <PrintActionMenu
                          label="In lại phiếu bếp"
                          size="xs"
                          stations={stations}
                          splitByStation={splitByStation}
                          onPrint={(stationFilter) =>
                            onReprintKitchen(session, orderId, stationFilter)
                          }
                        />
                      )}
                      {canPrintLabels && onReprintLabels && (
                        <button
                          type="button"
                          onClick={() => onReprintLabels(session, orderId)}
                          className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground transition hover:bg-muted cursor-pointer"
                        >
                          <Tag aria-hidden className="h-3.5 w-3.5" />
                          <span>In lại tem</span>
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}

            {(showPreCheck || showReceipt) && (
              <div className="flex flex-wrap items-center justify-end gap-1.5">
                {showPreCheck && onPrintPreCheck && (
                  <button
                    type="button"
                    onClick={() => onPrintPreCheck(session)}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground transition hover:bg-muted cursor-pointer"
                  >
                    <Receipt aria-hidden className="h-3.5 w-3.5" />
                    <span>In tạm tính</span>
                  </button>
                )}
                {showReceipt && onPrintReceipt && (
                  <button
                    type="button"
                    onClick={() => onPrintReceipt(session)}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground transition hover:bg-muted cursor-pointer"
                  >
                    <Printer aria-hidden className="h-3.5 w-3.5" />
                    <span>In lại hóa đơn</span>
                  </button>
                )}
              </div>
            )}
          </div>
        )}

        <div className="flex items-center gap-2">
          {showSecondaryOpenPos && (
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenPos(card.sessionId)}
              className="min-h-[44px] flex-1 rounded-xl font-semibold gap-1.5 cursor-pointer"
            >
              <ExternalLink aria-hidden className="h-4 w-4 shrink-0" />
              <span>Mở POS</span>
            </Button>
          )}

          {card.phase === "READY_TO_CLOSE" ? (
            <Button
              type="button"
              disabled={isClosing}
              onClick={() => onCloseSession(card.sessionId)}
              className="min-h-[44px] flex-1 rounded-xl bg-success text-success-foreground hover:bg-success/90 font-bold gap-1.5 cursor-pointer"
            >
              <CheckCheck aria-hidden className="h-4 w-4 shrink-0" />
              <span>{isClosing ? "Đang hoàn tất..." : "Hoàn thành"}</span>
            </Button>
          ) : !kdsEnabled && card.allActiveUnitIds.length > 0 ? (
            <Button
              type="button"
              disabled={isDeliverAllBusy}
              onClick={() => onFulfillUnits(card.allActiveUnitIds, card.sessionId)}
              className="min-h-[44px] flex-1 rounded-xl font-bold gap-1.5 cursor-pointer"
            >
              <CheckCheck aria-hidden className="h-4 w-4 shrink-0" />
              <span>{isDeliverAllBusy ? "Đang giao..." : "Giao hết món"}</span>
            </Button>
          ) : card.phase === "AWAITING_PAYMENT" ? (
            <Button
              type="button"
              onClick={() => onOpenPos(card.sessionId)}
              className="min-h-[44px] flex-1 rounded-xl font-bold gap-1.5 cursor-pointer"
            >
              <span>Thu tiền</span>
            </Button>
          ) : (
            <Button
              type="button"
              onClick={() => onOpenPos(card.sessionId)}
              className="min-h-[44px] flex-1 rounded-xl font-bold gap-1.5 cursor-pointer"
            >
              <ExternalLink aria-hidden className="h-4 w-4 shrink-0" />
              <span>Mở trên POS</span>
            </Button>
          )}
        </div>
      </footer>
    </article>
  );
}
