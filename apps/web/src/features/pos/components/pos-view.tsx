import * as React from "react";
import { useNavigate } from "@tanstack/react-router";
import { Printer, Tag } from "lucide-react";
import type {
  SalesDraftItemResponse,
  SalesManualDiscountResponse,
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { PrintActionMenu } from "@/features/printing/components/print-action-menu";
import { useCustomerBillPrint } from "@/features/printing/use-customer-bill-print";
import {
  ALL_STATIONS_PRINTED_KEY,
  countOrderCupLabels,
  isKitchenPrintReprint,
  listOrderStations,
  recordKitchenPrintKey,
  resolveOrderTicketContext,
  useOperationalPrint,
  type CancellationPrintInput,
} from "@/features/printing/use-operational-print";
import { useCurrentShift } from "@/features/shift";
import { ErrorToast } from "@/components/feedback/error-toast";
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle,
} from "@/components/ui/resizable";
import { messageForError } from "@/lib/error-messages";
import { useActiveSessions, useSellableMenu, useSetOrderNote } from "../api/use-pos";
import { usePosSession } from "../api/use-pos-session";
import { useCloseFlow } from "../api/use-close-session";
import { useOrderSettlement } from "../api/use-order-settlement";
import type { SettlementOutcome } from "../api/order-settlement";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { STORE_CAPABILITY } from "@/features/store/lib/store-form";
import { useSessionStore } from "@/stores/use-session-store";
import {
  executeManualDiscountSubmit,
  useManualDiscountMutations,
} from "../api/use-manual-discount";
import { useSessionActions } from "../api/use-session-actions";
import { CANCEL_UNIT_REASON_LABELS } from "../api/session-corrections";
import { useChangeTables } from "../hooks/use-change-tables";
import { useMergeSessions } from "../hooks/use-merge-sessions";
import { useDraftEditor } from "../hooks/use-draft-editor";
import { usePendingDrawerStore, usePendingOrders } from "../hooks/use-pending-orders";
import { usePosHotkeys } from "../hooks/use-pos-hotkeys";
import {
  canSwitchMode,
  deriveDineInStatus,
  isDineIn as isDineInSession,
  paymentTableLabel,
  type ServiceMode,
} from "../lib/dine-in";
import { confirmCopyFor } from "../lib/confirm-copy";
import { quantityByMenuItem } from "../lib/draft-quantities";
import {
  resolveBillDiscountTarget,
  type ManualDiscountKind,
  type ManualDiscountScope,
} from "../lib/manual-discount";
import { usePaymentMethodStore } from "../lib/payment-method";
import { buildPaymentQr, withSnapshotAmount } from "../lib/payment-qr";
import { derivePosPhase, selectOpenCheck } from "../lib/phase";
import {
  canWithdrawRound,
  cancelActionFor,
  mergeCandidates,
  withdrawRoundIsPaid,
  type CancelAction,
  type CancelSurface,
} from "../lib/session-actions";
import { MenuGrid } from "./menu-grid";
import { MergeSessionDialog } from "./merge-session-dialog";
import { CancelUnitDialog } from "./cancel-unit-dialog";
import { ChangeTablesDialog } from "./change-tables-dialog";
import { ConfirmActionDialog } from "./confirm-action-dialog";
import { CompletedSaleDialog } from "./completed-sale-dialog";
import { ItemPickerDialog } from "./item-picker-dialog";
import { PendingOrdersDrawer } from "./pending-orders-drawer";
import { PosMenuLoading, PosMenuError } from "./pos-menu-status";
import { PosOrderPanel } from "./pos-order-panel";
import { PaymentDialog } from "./payment-dialog";
import { ManualDiscountDialog } from "./manual-discount-dialog";
import { WithdrawRoundDialog } from "./withdraw-round-dialog";
import { ZeroDiscountConfirmDialog } from "./zero-discount-confirm-dialog";

/** True only when a post-submit banner belongs to the currently active Session. */
// oxlint-disable-next-line react/only-export-components
export function isBannerForSession(
  banner: { session: SalesServiceSessionResponse; orderId: string } | null,
  activeSessionId: string | null,
): boolean {
  return Boolean(banner && activeSessionId && banner.session.id === activeSessionId);
}

/** Keeps the POS split view above a real tablet width; narrower screens stack. */
function useMinWidth(query: string): boolean {
  const [matches, setMatches] = React.useState(() =>
    typeof window === "undefined" ? true : window.matchMedia(query).matches,
  );
  React.useEffect(() => {
    if (typeof window === "undefined") return;
    const mql = window.matchMedia(query);
    const onChange = () => setMatches(mql.matches);
    onChange();
    mql.addEventListener("change", onChange);
    return () => mql.removeEventListener("change", onChange);
  }, [query]);
  return matches;
}

export function PosView() {
  const isWideLayout = useMinWidth("(min-width: 960px)");
  const { data: shift, isLoading: isShiftLoading } = useCurrentShift();
  const {
    data: menu,
    isLoading: isMenuLoading,
    isError: isMenuError,
    error: menuError,
    refetch: refetchMenu,
  } = useSellableMenu();

  const isShiftOpen = shift?.state === "OPEN";

  const {
    activeSessionId,
    session,
    mode,
    switchMode,
    isSwitchingMode,
    ensureSessionId,
    clearSession,
    switchSession,
    ensureDraft,
    followIfMerged,
    followNotice,
    dismissFollowNotice,
  } = usePosSession();

  const [errorMessage, setErrorMessage] = React.useState<string | null>(null);
  const [printNotice, setPrintNotice] = React.useState<{
    tone: "info" | "error";
    message: string;
  } | null>(null);
  const [postSubmitBanner, setPostSubmitBanner] = React.useState<{
    session: SalesServiceSessionResponse;
    orderId: string;
    printedKitchenKeys: ReadonlySet<string>;
  } | null>(null);
  const [paidReceiptBanner, setPaidReceiptBanner] = React.useState<{
    session: SalesServiceSessionResponse;
    checkId: string;
    printed: boolean;
  } | null>(null);
  const [postCancelBanner, setPostCancelBanner] = React.useState<{
    itemName: string;
    input: CancellationPrintInput;
  } | null>(null);

  if (paidReceiptBanner && paidReceiptBanner.session.id !== activeSessionId) {
    setPaidReceiptBanner(null);
  }

  const handlePrintNotify = React.useCallback(
    (notice: { tone: "info" | "error"; message: string }) => {
      setPrintNotice(notice);
    },
    [],
  );
  const handleBillPrintNotify = React.useCallback(
    (kind: "info" | "error", message: string) => {
      setPrintNotice({ tone: kind, message });
    },
    [],
  );
  const operationalPrint = useOperationalPrint({ onNotify: handlePrintNotify });
  const customerBillPrint = useCustomerBillPrint({ onNotify: handleBillPrintNotify });

  const markPaidReceiptPrinted = React.useCallback(
    (sessionId: string | undefined, checkId: string) => {
      setPaidReceiptBanner((prev) =>
        prev && prev.session.id === sessionId && prev.checkId === checkId
          ? { ...prev, printed: true }
          : prev,
      );
    },
    [],
  );

  const handleOrderSubmitted = React.useCallback(
    (submittedSession: SalesServiceSessionResponse, submittedOrderId: string) => {
      if (operationalPrint.canPrintKitchen || operationalPrint.canPrintLabels) {
        setPostSubmitBanner({
          session: submittedSession,
          orderId: submittedOrderId,
          printedKitchenKeys: new Set<string>(),
        });
        setPostCancelBanner(null);
      }
      void operationalPrint
        .autoPrintAfterSubmit(submittedSession, submittedOrderId)
        .then((res) => {
          if (res.printed && res.kind === "kitchen") {
            setPostSubmitBanner((prev) =>
              prev && prev.orderId === submittedOrderId
                ? {
                    ...prev,
                    printedKitchenKeys: recordKitchenPrintKey(
                      prev.printedKitchenKeys,
                      ALL_STATIONS_PRINTED_KEY,
                    ),
                  }
                : prev,
            );
          }
        });
    },
    [operationalPrint],
  );

  const handleSettled = React.useCallback(
    (outcome: SettlementOutcome) => {
      setPaidReceiptBanner({
        session: outcome.session,
        checkId: outcome.checkId,
        printed: false,
      });
      if (outcome.serviceMode === "DINE_IN") {
        void customerBillPrint
          .autoPrintAfterPayment({
            session: outcome.session,
            serviceMode: "DINE_IN",
            checkId: outcome.checkId,
          })
          .then((res) => {
            if (res.printedReceipt) {
              markPaidReceiptPrinted(outcome.session.id, outcome.checkId);
            }
          });
        return;
      }
      if (
        outcome.submitSucceeded &&
        outcome.submittedOrderId &&
        (operationalPrint.canPrintKitchen || operationalPrint.canPrintLabels)
      ) {
        setPostSubmitBanner({
          session: outcome.session,
          orderId: outcome.submittedOrderId,
          printedKitchenKeys: new Set<string>(),
        });
        setPostCancelBanner(null);
      }
      void customerBillPrint
        .autoPrintAfterPayment({
          session: outcome.session,
          serviceMode: "TAKEAWAY",
          checkId: outcome.checkId,
          submittedOrderId: outcome.submittedOrderId,
          submitSucceeded: outcome.submitSucceeded,
        })
        .then((res) => {
          if (res.printedReceipt) {
            markPaidReceiptPrinted(outcome.session.id, outcome.checkId);
          }
          if (res.printedKitchen && outcome.submittedOrderId) {
            const orderId = outcome.submittedOrderId;
            setPostSubmitBanner((prev) =>
              prev && prev.orderId === orderId
                ? {
                    ...prev,
                    printedKitchenKeys: recordKitchenPrintKey(
                      prev.printedKitchenKeys,
                      ALL_STATIONS_PRINTED_KEY,
                    ),
                  }
                : prev,
            );
          }
        });
    },
    [
      customerBillPrint,
      markPaidReceiptPrinted,
      operationalPrint.canPrintKitchen,
      operationalPrint.canPrintLabels,
    ],
  );

  React.useEffect(() => {
    if (!postCancelBanner) return;
    const timer = setTimeout(() => setPostCancelBanner(null), 12_000);
    return () => clearTimeout(timer);
  }, [postCancelBanner]);

  const pendingOrders = usePendingOrders();
  // The open flag is global; leaving the sales screen must not leave it set.
  React.useEffect(() => () => usePendingDrawerStore.getState().setOpen(false), []);
  const changeTables = useChangeTables(activeSessionId);
  const mergeSessions = useMergeSessions(activeSessionId);

  // Where the sale stands is the server projection, never local state.
  const phase = derivePosPhase(session);
  const navigate = useNavigate();
  const isDineIn = isDineInSession(session);
  const dineInStatus = deriveDineInStatus(session);
  const { profile } = useStoreProfile();
  const canConfigure = useSessionStore((s) => s.capabilities.includes(STORE_CAPABILITY));
  const initialMethod = usePaymentMethodStore((s) => s.method);

  const editor = useDraftEditor({
    activeSessionId,
    session,
    categories: menu?.categories,
    isShiftOpen,
    ensureSessionId,
    ensureDraft,
    followIfMerged,
    setErrorMessage,
  });

  const settlement = useOrderSettlement({
    activeSessionId,
    session,
    isShiftOpen,
    clearSession,
    onDraftError: setErrorMessage,
    onSubmitted: handleOrderSubmitted,
    onSettled: handleSettled,
  });
  const openCheck = selectOpenCheck(session);
  const isPaymentCommitted = isDineIn || phase === "AWAITING_PAYMENT";

  // Keep post-submit print buttons visible while the payment result dialog is
  // open; only start the 12s auto-dismiss countdown for the floating banner.
  const isPaymentDialogOpen = settlement.isPaymentOpen;
  const prevIsPaymentDialogOpenRef = React.useRef(isPaymentDialogOpen);
  React.useEffect(() => {
    if (isPaymentDialogOpen && !prevIsPaymentDialogOpenRef.current) {
      // oxlint-disable-next-line react/set-state-in-effect
      setPaidReceiptBanner(null);
    }
    prevIsPaymentDialogOpenRef.current = isPaymentDialogOpen;
  }, [isPaymentDialogOpen]);
  React.useEffect(() => {
    if (!postSubmitBanner || isPaymentDialogOpen) return;
    const timer = setTimeout(() => setPostSubmitBanner(null), 12_000);
    return () => clearTimeout(timer);
  }, [postSubmitBanner, isPaymentDialogOpen]);

  const closeFlow = useCloseFlow({
    activeSessionId,
    session,
    clearSession,
    onError: setErrorMessage,
    isReady: isDineIn ? dineInStatus.canClose : undefined,
  });

  const leaveToFloor = () => {
    clearSession();
    void navigate({ to: "/tables" });
  };

  // The one confirm shared by Hủy đơn, Xóa món and Hủy bàn: which button asked
  // (the surface decides the abandon reason) and the command it will run.
  const sessionActions = useSessionActions(activeSessionId ?? "");
  const manualDiscount = useManualDiscountMutations(activeSessionId ?? "");
  const orderNoteMutation = useSetOrderNote(activeSessionId ?? "");
  const [orderNoteErrorState, setOrderNoteErrorState] = React.useState<{
    sessionId: string;
    message: string;
  } | null>(null);
  if (orderNoteErrorState && orderNoteErrorState.sessionId !== activeSessionId) {
    setOrderNoteErrorState(null);
  }

  const handleSaveOrderNote = async (note: string) => {
    if (!activeSessionId || !isShiftOpen) return;
    setOrderNoteErrorState(null);
    try {
      await orderNoteMutation.setOrderNote(note);
    } catch (err) {
      setOrderNoteErrorState({
        sessionId: activeSessionId,
        message: messageForError(err),
      });
      throw err;
    }
  };

  type ManualDiscountTarget = {
    sessionId: string;
    scope: ManualDiscountScope;
    kind: "DRAFT_ITEM" | "DRAFT_BILL" | "CHECK" | "COMMITTED_ITEM";
    targetId: string;
    current: SalesManualDiscountResponse | null;
    error: string | null;
  };
  const [manualDiscountTarget, setManualDiscountTarget] = React.useState<ManualDiscountTarget | null>(null);
  if (manualDiscountTarget && manualDiscountTarget.sessionId !== activeSessionId) {
    setManualDiscountTarget(null);
  }

  const [zeroDiscountConfirm, setZeroDiscountConfirm] = React.useState<{
    sessionId: string;
    discountAmountVnd: number;
    retry: () => Promise<void>;
  } | null>(null);
  if (zeroDiscountConfirm && zeroDiscountConfirm.sessionId !== activeSessionId) {
    setZeroDiscountConfirm(null);
  }

  const openDraftItemDiscount = (item: SalesDraftItemResponse) => {
    if (!activeSessionId || !item.id) return;
    setManualDiscountTarget({
      sessionId: activeSessionId,
      scope: "ITEM",
      kind: "DRAFT_ITEM",
      targetId: item.id,
      current: item.manual_discount ?? null,
      error: null,
    });
  };

  const openCommittedItemDiscount = (
    committedItemId: string,
    current: SalesManualDiscountResponse | null,
  ) => {
    if (!activeSessionId || !committedItemId) return;
    setManualDiscountTarget({
      sessionId: activeSessionId,
      scope: "ITEM",
      kind: "COMMITTED_ITEM",
      targetId: committedItemId,
      current,
      error: null,
    });
  };

  const openBillDiscount = (explicitCheckId?: string, explicitCurrent?: SalesManualDiscountResponse | null) => {
    if (!activeSessionId) return;
    if (typeof explicitCheckId === "string" && explicitCheckId.length > 0) {
      setManualDiscountTarget({
        sessionId: activeSessionId,
        scope: "BILL",
        kind: "CHECK",
        targetId: explicitCheckId,
        current: explicitCurrent ?? null,
        error: null,
      });
      return;
    }
    const target = resolveBillDiscountTarget(session);
    if (target.kind === "CHECK") {
      setManualDiscountTarget({
        sessionId: activeSessionId,
        scope: "BILL",
        kind: "CHECK",
        targetId: target.checkId,
        current: target.current,
        error: null,
      });
    } else if (target.kind === "DRAFT") {
      setManualDiscountTarget({
        sessionId: activeSessionId,
        scope: "BILL",
        kind: "DRAFT_BILL",
        targetId: activeSessionId,
        current: target.current,
        error: null,
      });
    }
  };

  const runManualDiscountError = (err: unknown, keepDialog: boolean) => {
    const message = messageForError(err);
    if (keepDialog) {
      setManualDiscountTarget((prev) => (prev ? { ...prev, error: message } : null));
    } else {
      setErrorMessage(message);
    }
  };

  const submitManualDiscount = async (
    target: ManualDiscountTarget,
    input: { kind: ManualDiscountKind; value: number; reason: string },
  ) =>
    executeManualDiscountSubmit(
      {
        session,
        setDraftItemDiscount: manualDiscount.setDraftItemDiscount,
        setDraftBillDiscount: manualDiscount.setDraftBillDiscount,
        setCheckDiscount: manualDiscount.setCheckDiscount,
        setCommittedItemDiscount: manualDiscount.setCommittedItemDiscount,
        onSuccess: () => setManualDiscountTarget(null),
        onZeroConfirm: ({ discountAmountVnd, retry }) => {
          setManualDiscountTarget(null);
          setZeroDiscountConfirm({
            sessionId: target.sessionId,
            discountAmountVnd,
            retry,
          });
        },
        onError: (err, confirmZero) => runManualDiscountError(err, !confirmZero),
      },
      target,
      input,
    );

  const removeManualDiscount = async (target: ManualDiscountTarget) => {
    try {
      switch (target.kind) {
        case "DRAFT_ITEM":
          await manualDiscount.removeDraftItemDiscount(target.targetId);
          break;
        case "DRAFT_BILL":
          await manualDiscount.removeDraftBillDiscount();
          break;
        case "CHECK":
          await manualDiscount.removeCheckDiscount(target.targetId);
          break;
        case "COMMITTED_ITEM":
          await manualDiscount.removeCommittedItemDiscount(target.targetId);
          break;
      }
      setManualDiscountTarget(null);
    } catch (err) {
      runManualDiscountError(err, true);
    }
  };

  const removeDraftItemDiscountDirect = async (itemId: string) => {
    try {
      await manualDiscount.removeDraftItemDiscount(itemId);
    } catch (err) {
      runManualDiscountError(err, false);
    }
  };

  const removeCommittedItemDiscountDirect = async (committedItemId: string) => {
    try {
      await manualDiscount.removeCommittedItemDiscount(committedItemId);
    } catch (err) {
      runManualDiscountError(err, false);
    }
  };

  const removeBillDiscountDirect = async (explicitCheckId?: string) => {
    try {
      if (typeof explicitCheckId === "string" && explicitCheckId.length > 0) {
        await manualDiscount.removeCheckDiscount(explicitCheckId);
        return;
      }
      const target = resolveBillDiscountTarget(session);
      if (target.kind === "CHECK") {
        await manualDiscount.removeCheckDiscount(target.checkId);
      } else if (target.kind === "DRAFT") {
        await manualDiscount.removeDraftBillDiscount();
      }
    } catch (err) {
      runManualDiscountError(err, false);
    }
  };
  const removeDraftBillDiscountDirect = async () => {
    try {
      await manualDiscount.removeDraftBillDiscount();
    } catch (err) {
      runManualDiscountError(err, false);
    }
  };
  const [cancelRequest, setCancelRequest] = React.useState<{
    sessionId: string;
    surface: CancelSurface;
    action: NonNullable<CancelAction>;
  } | null>(null);

  // A confirm belongs to the Session it was opened on: if the pointer moves
  // (another terminal merged it, or the cashier switched), drop it rather
  // than let Xác nhận act on a different Session.
  if (cancelRequest && cancelRequest.sessionId !== activeSessionId) setCancelRequest(null);

  const requestCancel = (surface: CancelSurface) => {
    const action = cancelActionFor(session, surface);
    if (action && activeSessionId) setCancelRequest({ sessionId: activeSessionId, surface, action });
  };

  const confirmCancel = async () => {
    if (!cancelRequest || cancelRequest.sessionId !== activeSessionId) return;
    try {
      switch (cancelRequest.action) {
        case "abandon-takeaway":
          await sessionActions.abandon(cancelRequest.surface === "check" ? "CUSTOMER_LEFT" : "CUSTOMER_REQUEST");
          clearSession();
          break;
        case "clear-draft":
          await sessionActions.clearDraft();
          break;
        case "abandon-table": {
          const hadTables = (session?.tables?.length ?? 0) > 0;
          await sessionActions.abandon("CUSTOMER_REQUEST");
          if (hadTables) {
            leaveToFloor();
          } else {
            clearSession();
          }
          break;
        }
      }
    } catch (err) {
      setErrorMessage(messageForError(err));
    }
    setCancelRequest(null);
  };

  // Bỏ đợt chưa gửi bếp asks for a reason first. Like the confirm above it is
  // bound to the Session it was opened on.
  const [withdrawRequest, setWithdrawRequest] = React.useState<{ sessionId: string } | null>(null);
  if (withdrawRequest && withdrawRequest.sessionId !== activeSessionId) setWithdrawRequest(null);

  const [cancelUnitRequest, setCancelUnitRequest] = React.useState<{
    sessionId: string;
    unit: SalesPreparationUnitResponse;
  } | null>(null);
  if (cancelUnitRequest && cancelUnitRequest.sessionId !== activeSessionId) {
    setCancelUnitRequest(null);
  }

  const requestCancelUnit = (unit: SalesPreparationUnitResponse) => {
    if (activeSessionId && unit.id) {
      setCancelUnitRequest({ sessionId: activeSessionId, unit });
    }
  };

  const confirmCancelUnit = async (reason: string, note?: string) => {
    if (!cancelUnitRequest || cancelUnitRequest.sessionId !== activeSessionId) return;
    const { unit } = cancelUnitRequest;
    if (!unit.id) return;
    try {
      await sessionActions.cancelUnit(unit.id, reason, note);
    } catch (err) {
      setErrorMessage(messageForError(err));
      return;
    }

    const cancelInput: CancellationPrintInput = {
      serviceNumber: session?.service_number ?? unit.service_number ?? "",
      serviceMode: isDineIn ? "DINE_IN" : "TAKEAWAY",
      tableNames: (session?.tables ?? [])
        .map((t) => t.name?.trim() ?? "")
        .filter((name) => name.length > 0),
      reasonLabel: note?.trim() || CANCEL_UNIT_REASON_LABELS[reason] || reason,
      orderNote: session?.order_note ?? null,
      occurredAt: new Date(),
      units: [
        {
          id: unit.id,
          itemName: unit.item_name ?? "",
          sizeName: unit.size_name ?? null,
          modifiers: (unit.modifiers ?? [])
            .map((m) => m.option_name?.trim() ?? "")
            .filter(Boolean),
          preparationNote: unit.preparation_note ?? null,
          stationName: unit.station_name?.trim() || null,
          skipKitchenTicket: unit.skip_kitchen_ticket ?? false,
          printLabel: unit.print_label ?? false,
          priority: unit.priority,
          state: "CANCELLED",
          unitPriceVnd: null,
        },
      ],
    };

    void operationalPrint.autoPrintCancellationTicket(cancelInput);
    if (operationalPrint.canPrintKitchen) {
      setPostCancelBanner({ itemName: unit.item_name ?? "món", input: cancelInput });
      setPostSubmitBanner(null);
    }
    setCancelUnitRequest(null);
  };

  const requestWithdraw = () => {
    if (activeSessionId && canWithdrawRound(session, settlement.sendError)) {
      setWithdrawRequest({ sessionId: activeSessionId });
    }
  };

  // Failure keeps the dialog open so the reason is not lost; the toast says why.
  const confirmWithdraw = async (reason: string, note?: string) => {
    if (!withdrawRequest || withdrawRequest.sessionId !== activeSessionId) return;
    try {
      await sessionActions.withdrawRound(reason, note);
    } catch (err) {
      setErrorMessage(messageForError(err));
      return;
    }
    // The round is gone, so the alert that offered to withdraw it is stale.
    settlement.clearSendError();
    setWithdrawRequest(null);
  };

  // Gộp bàn lists the other served tables, polled fast while it is open. The
  // dialog is bound to the Session it was opened on (useMergeSessions).
  const activeSessions = useActiveSessions(mergeSessions.isOpen);
  const candidates = session && isDineIn ? mergeCandidates(session, activeSessions.data ?? []) : [];

  // Failure keeps the dialog open so the choice is not lost; the toast says
  // why. On success the POS moves to the survivor: the merge hook has already
  // written its projection, and a tab on the absorbed Session follows too.
  const confirmMerge = async (intoSessionId: string) => {
    if (!mergeSessions.isOpen) return;
    try {
      await sessionActions.merge(intoSessionId);
    } catch (err) {
      setErrorMessage(messageForError(err));
      return;
    }
    mergeSessions.close();
    switchSession(intoSessionId);
  };

  // The follow notice is one-shot: shown for a moment, then cleared. The
  // command that tipped this tab off (a 409 against the merged Session) left
  // an error behind; it describes the Session the tab just left, and it would
  // hide the notice, so the notice replaces it.
  React.useEffect(() => {
    if (!followNotice) return;
    // oxlint-disable-next-line react/set-state-in-effect
    setErrorMessage(null);
    const timer = setTimeout(dismissFollowNotice, 5000);
    return () => clearTimeout(timer);
  }, [followNotice, dismissFollowNotice]);

  const handleSelectPendingOrder = (sessionId: string) => {
    pendingOrders.close();
    setErrorMessage(null);
    switchSession(sessionId);
  };

  usePosHotkeys({
    phase,
    blocked:
      settlement.isPaymentOpen ||
      changeTables.isOpen ||
      mergeSessions.isOpen ||
      editor.isPickerOpen ||
      cancelRequest !== null ||
      withdrawRequest !== null ||
      cancelUnitRequest !== null ||
      manualDiscountTarget !== null ||
      zeroDiscountConfirm !== null ||
      Boolean(settlement.zeroConfirm) ||
      closeFlow.completedSale !== null,
    isDrawerOpen: pendingOrders.isOpen,
    onCheckout: settlement.openPaymentDialog,
    onSubmit: settlement.submitOrder,
    onNextCustomer: settlement.nextCustomer,
    onClose: closeFlow.closeSession,
    onToggleDrawer: pendingOrders.toggle,
    dineIn: isDineIn
      ? { status: dineInStatus, onSend: settlement.sendToBar, onCollect: settlement.openPaymentDialog, onClose: closeFlow.closeSession }
      : undefined,
  });

  // Also rendered while the menu is loading or failed: the header's Đơn chờ
  // button is there in those states too and must not be dead.
  const pendingDrawer = (
    <PendingOrdersDrawer
      isOpen={pendingOrders.isOpen}
      orders={pendingOrders.orders}
      isLoading={pendingOrders.isLoading}
      errorMessage={pendingOrders.errorMessage}
      activeSessionId={activeSessionId}
      nowMs={pendingOrders.nowMs}
      onSelect={handleSelectPendingOrder}
      onClose={pendingOrders.close}
      onRetry={pendingOrders.retry}
      canPrintKitchen={operationalPrint.canPrintKitchen}
      canPrintLabels={operationalPrint.canPrintLabels}
      splitByStation={operationalPrint.splitByStation}
      stationOrder={operationalPrint.stationOrder}
      onReprintKitchen={(targetSession, orderId, stationFilter) =>
        void operationalPrint.printOrderKitchenTickets(targetSession, orderId, {
          isReprint: true,
          stationFilter,
        })
      }
      onReprintLabels={(targetSession, orderId) =>
        void operationalPrint.printOrderCupLabels(targetSession, orderId)
      }
      onPrintPreCheck={(targetSession) => void customerBillPrint.printPreCheck(targetSession)}
      onPrintReceipt={(targetSession) =>
        void customerBillPrint.printSessionReceipt(targetSession, { isReprint: true })
      }
    />
  );

  if (isShiftLoading || isMenuLoading) {
    return (
      <>
        <PosMenuLoading />
        {pendingDrawer}
      </>
    );
  }

  // A failed 30s poll must not blank the whole POS (menu, draft, open
  // payment dialog): react-query keeps the last successful data alongside
  // isError, so the full-screen failure is reserved for a genuine first-load
  // error (e.g. the inactivity lock or a network blip mid-shift).
  if (isMenuError && !menu) {
    return (
      <>
        <PosMenuError message={messageForError(menuError)} onRetry={() => refetchMenu()} />
        {pendingDrawer}
      </>
    );
  }

  // Only the round still being drafted counts; a committed one is on the Check.
  const drafting = isDineIn ? dineInStatus.hasEditableDraft : phase === "NO_SESSION" || phase === "DRAFTING";
  const orderedQuantities = quantityByMenuItem(drafting ? (session?.draft?.items ?? []) : []);

  const menuPanel = (
    <MenuGrid
      orderedQuantities={orderedQuantities}
      categories={menu?.categories}
      onSelectItem={editor.selectItem}
      disabled={
        !isShiftOpen ||
        (isDineIn ? !dineInStatus.canOrder : phase !== "NO_SESSION" && phase !== "DRAFTING")
      }
    />
  );

  const activePaidReceiptBanner =
    paidReceiptBanner && activeSessionId && paidReceiptBanner.session.id === activeSessionId
      ? paidReceiptBanner
      : null;

  const printBannerReceipt = (banner: {
    session: SalesServiceSessionResponse;
    checkId: string;
    printed: boolean;
  }) => {
    void customerBillPrint
      .printSessionReceipt(banner.session, {
        checkId: banner.checkId,
        isReprint: banner.printed,
      })
      .then((res) => {
        if (res.printed) {
          markPaidReceiptPrinted(banner.session.id, banner.checkId);
        }
      });
  };

  const modeLocked = !canSwitchMode(session);
  const modeDisabled = isSwitchingMode || editor.isEditing || !isShiftOpen;
  const handleModeChange = (nextMode: ServiceMode) => {
    setErrorMessage(null);
    void switchMode(nextMode).catch((err) => setErrorMessage(messageForError(err)));
  };

  const orderPanel = (
    <PosOrderPanel
      session={session}
      phase={phase}
      isShiftOpen={isShiftOpen}
      isDineIn={isDineIn}
      mode={mode}
      onModeChange={handleModeChange}
      modeLocked={modeLocked}
      modeDisabled={modeDisabled}
      dineInStatus={dineInStatus}
      settlement={settlement}
      closeFlow={closeFlow}
      editor={editor}
      onLeave={leaveToFloor}
      onChangeTables={changeTables.open}
      onSelectTables={changeTables.open}
      onMerge={mergeSessions.open}
      onRequestCancel={requestCancel}
      onRequestWithdraw={requestWithdraw}
      canPrintKitchen={operationalPrint.canPrintKitchen}
      canPrintLabels={operationalPrint.canPrintLabels}
      splitByStation={operationalPrint.splitByStation}
      stationOrder={operationalPrint.stationOrder}
      onReprintKitchen={
        session
          ? (orderId, stationFilter) =>
              void operationalPrint.printOrderKitchenTickets(session, orderId, {
                isReprint: true,
                stationFilter,
              })
          : undefined
      }
      onReprintLabels={
        session
          ? (orderId) => void operationalPrint.printOrderCupLabels(session, orderId)
          : undefined
      }
      onRequestCancelUnit={requestCancelUnit}
      onEditItemDiscount={isShiftOpen ? openDraftItemDiscount : undefined}
      onRemoveItemDiscount={isShiftOpen ? (itemId) => void removeDraftItemDiscountDirect(itemId) : undefined}
      onEditCommittedItemDiscount={isShiftOpen ? openCommittedItemDiscount : undefined}
      onRemoveCommittedItemDiscount={isShiftOpen ? (id) => void removeCommittedItemDiscountDirect(id) : undefined}
      onEditBillDiscount={isShiftOpen ? (checkId, current) => openBillDiscount(checkId, current) : undefined}
      onRemoveBillDiscount={isShiftOpen ? (checkId) => void removeBillDiscountDirect(checkId) : undefined}
      onRemoveDraftBillDiscount={isShiftOpen ? () => void removeDraftBillDiscountDirect() : undefined}
      onSaveOrderNote={session?.id ? handleSaveOrderNote : undefined}
      isOrderNotePending={orderNoteMutation.isPending}
      orderNoteError={orderNoteErrorState?.sessionId === activeSessionId ? orderNoteErrorState.message : null}
      onPrintPreCheck={session ? () => void customerBillPrint.printPreCheck(session) : undefined}
      onPrintReceipt={
        session
          ? () => {
              if (isDineIn && activePaidReceiptBanner) {
                printBannerReceipt(activePaidReceiptBanner);
                return;
              }
              void customerBillPrint.printSessionReceipt(session, { isReprint: true });
            }
          : undefined
      }
      receiptPrinted={Boolean(activePaidReceiptBanner?.printed)}
    />
  );

  const postPaymentQuickActions = activePaidReceiptBanner ? (
    <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => printBannerReceipt(activePaidReceiptBanner)}
        className="h-10 min-h-[40px] rounded-xl gap-1.5 font-semibold cursor-pointer"
      >
        <Printer aria-hidden className="h-3.5 w-3.5" />
        <span>
          {activePaidReceiptBanner.printed
            ? "In lại phiếu thanh toán"
            : "In phiếu thanh toán"}
        </span>
      </Button>
    </div>
  ) : null;

  const postSubmitLabelCount = postSubmitBanner
    ? countOrderCupLabels(postSubmitBanner.session, postSubmitBanner.orderId)
    : 0;
  const postSubmitStations =
    postSubmitBanner && operationalPrint.splitByStation
      ? listOrderStations(
          postSubmitBanner.session,
          postSubmitBanner.orderId,
          operationalPrint.stationOrder,
        )
      : [];

  const postSubmitKitchenAlreadyPrinted = postSubmitBanner
    ? isKitchenPrintReprint(postSubmitBanner.printedKitchenKeys, null)
    : false;

  const postSubmitQuickActions =
    postSubmitBanner && (operationalPrint.canPrintKitchen || operationalPrint.canPrintLabels) ? (
      <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
        {operationalPrint.canPrintKitchen && (
          <PrintActionMenu
            label={postSubmitKitchenAlreadyPrinted ? "In lại phiếu bếp" : "In phiếu bếp"}
            size="sm"
            stations={postSubmitStations}
            splitByStation={operationalPrint.splitByStation}
            onPrint={(stationFilter) => {
              const targetOrderId = postSubmitBanner.orderId;
              const isReprint = isKitchenPrintReprint(
                postSubmitBanner.printedKitchenKeys,
                stationFilter,
              );
              void operationalPrint
                .printOrderKitchenTickets(postSubmitBanner.session, targetOrderId, {
                  isReprint,
                  stationFilter,
                })
                .then((res) => {
                  if (res.printed) {
                    setPostSubmitBanner((prev) =>
                      prev && prev.orderId === targetOrderId
                        ? {
                            ...prev,
                            printedKitchenKeys: recordKitchenPrintKey(
                              prev.printedKitchenKeys,
                              stationFilter,
                            ),
                          }
                        : prev,
                    );
                  }
                });
            }}
          />
        )}
        {operationalPrint.canPrintLabels && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() =>
              void operationalPrint.printOrderCupLabels(
                postSubmitBanner.session,
                postSubmitBanner.orderId,
              )
            }
            className="h-10 min-h-[40px] rounded-xl gap-1.5 font-semibold cursor-pointer"
          >
            <Tag aria-hidden className="h-3.5 w-3.5" />
            <span>
              {postSubmitLabelCount > 0 ? `In tem (${postSubmitLabelCount})` : "In tem"}
            </span>
          </Button>
        )}
      </div>
    ) : null;

  const bannerBottomClass =
    errorMessage || followNotice || printNotice?.message ? "bottom-24" : "bottom-4";

  return (
    <div className="flex h-full w-full flex-col overflow-hidden">
      <h1 className="sr-only">Quầy bán hàng</h1>
      {isWideLayout ? (
        <ResizablePanelGroup
          orientation="horizontal"
          className="flex-1 overflow-hidden"
        >
          {/* Zone 1: Menu Grid */}
          <ResizablePanel
            defaultSize="70%"
            minSize="40%"
            className="flex flex-col min-w-[320px] overflow-hidden"
          >
            {menuPanel}
          </ResizablePanel>

          <ResizableHandle withHandle />

          {/* Zone 2: Order Bill Aside */}
          <ResizablePanel
            defaultSize="30%"
            minSize="320px"
            maxSize="55%"
            className="flex flex-col overflow-hidden"
          >
            {orderPanel}
          </ResizablePanel>
        </ResizablePanelGroup>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col">
          <section aria-label="Thực đơn" className="flex min-h-0 flex-[1.1] flex-col overflow-hidden">
            {menuPanel}
          </section>
          <section
            aria-label="Đơn hiện tại"
            className="flex min-h-0 flex-[0.9] flex-col overflow-hidden border-t border-border"
          >
            {orderPanel}
          </section>
        </div>
      )}

      {/* Item Configuration Modal */}
      <ItemPickerDialog {...editor.pickerProps} />

      {/* Cash Payment Modal */}
      <PaymentDialog
        isOpen={settlement.isPaymentOpen}
        hotkeysDisabled={Boolean(settlement.zeroConfirm)}
        serviceNumber={session?.service_number}
        modeLabel={isDineIn ? "Tại chỗ" : "Đơn mang về"}
        totalVnd={settlement.paymentTotalVnd}
        isCommitted={isPaymentCommitted}
        isZeroBill={!isDineIn && phase === "DRAFTING" && settlement.paymentTotalVnd === 0}
        isSubmitting={settlement.isPaying}
        errorMessage={settlement.paymentError}
        changeDueVnd={settlement.changeDueVnd}
        initialMethod={initialMethod}
        qr={buildPaymentQr({
          beneficiary: profile?.vietqr,
          check: isDineIn ? withSnapshotAmount(openCheck, settlement.paymentTotalVnd) : openCheck,
          isCommitted: isPaymentCommitted,
          canConfigure,
        })}
        paidMethod={settlement.paidMethod}
        paidAmountVnd={settlement.paidAmountVnd}
        tableLabel={isDineIn ? paymentTableLabel(session) : undefined}
        submitStatus={settlement.submitStatus}
        submitError={settlement.submitError}
        postPaymentActions={postPaymentQuickActions}
        postSubmitActions={
          isBannerForSession(postSubmitBanner, activeSessionId) ? postSubmitQuickActions : null
        }
        onPrintPreCheck={session ? () => void customerBillPrint.printPreCheck(session) : undefined}
        onClose={settlement.closePaymentDialog}
        onConfirm={settlement.confirmPayment}
        onPrepareQr={() => void settlement.prepareQr()}
        onConfirmQr={() => void settlement.confirmQrPayment()}
        onDone={settlement.finishPayment}
      />

      <CompletedSaleDialog
        sale={closeFlow.completedSale}
        onPrintReceipt={
          closeFlow.completedSale
            ? () => void customerBillPrint.printCompletedSaleReceipt(closeFlow.completedSale!)
            : undefined
        }
        onDone={() => {
          const hadTables =
            (closeFlow.completedSale?.table_names?.length ?? 0) > 0 ||
            (session?.tables?.length ?? 0) > 0;
          closeFlow.dismissCompletedSale();
          if (hadTables) void navigate({ to: "/tables" });
        }}
      />

      <ChangeTablesDialog
        isOpen={changeTables.isOpen && (isDineIn || !session)}
        session={session}
        onClose={changeTables.close}
        onOpened={(sessionId) => {
          switchSession(sessionId);
          changeTables.close();
        }}
      />

      <MergeSessionDialog
        session={mergeSessions.isOpen && isDineIn ? session : null}
        candidates={candidates}
        isPending={sessionActions.isPending}
        onMerge={(intoId) => void confirmMerge(intoId)}
        onClose={mergeSessions.close}
      />

      {pendingDrawer}

      <ConfirmActionDialog
        open={cancelRequest !== null}
        {...(cancelRequest ? confirmCopyFor(cancelRequest.action, session) : { title: "", confirmLabel: "" })}
        isPending={sessionActions.isPending}
        onConfirm={() => void confirmCancel()}
        onClose={() => setCancelRequest(null)}
      />

      <WithdrawRoundDialog
        open={withdrawRequest !== null}
        isPaid={withdrawRoundIsPaid(session)}
        isPending={sessionActions.isPending}
        onConfirm={(reason, note) => void confirmWithdraw(reason, note)}
        onClose={() => setWithdrawRequest(null)}
      />

      <CancelUnitDialog
        unit={cancelUnitRequest?.unit ?? null}
        isPending={sessionActions.isPending}
        onConfirm={(reason, note) => void confirmCancelUnit(reason, note)}
        onClose={() => setCancelUnitRequest(null)}
      />

      <ManualDiscountDialog
        open={manualDiscountTarget !== null}
        scope={manualDiscountTarget?.scope ?? "ITEM"}
        current={manualDiscountTarget?.current ?? null}
        isPending={manualDiscount.isPending}
        error={manualDiscountTarget?.error ?? null}
        onSubmit={(input) => {
          if (manualDiscountTarget) void submitManualDiscount(manualDiscountTarget, input);
        }}
        onRemove={() => {
          if (manualDiscountTarget) void removeManualDiscount(manualDiscountTarget);
        }}
        onClose={() => setManualDiscountTarget(null)}
      />

      <ZeroDiscountConfirmDialog
        open={zeroDiscountConfirm !== null}
        discountAmountVnd={zeroDiscountConfirm?.discountAmountVnd ?? 0}
        isPending={manualDiscount.isPending}
        onConfirm={() => {
          const pending = zeroDiscountConfirm;
          if (!pending) return;
          // Stays open, and busy, until the retry settles.
          void pending
            .retry()
            .finally(() => setZeroDiscountConfirm((current) => (current === pending ? null : current)));
        }}
        onClose={() => setZeroDiscountConfirm(null)}
      />

      <ZeroDiscountConfirmDialog
        open={Boolean(settlement.zeroConfirm)}
        discountAmountVnd={settlement.zeroConfirm?.discountAmountVnd ?? 0}
        isPending={settlement.isPaying || settlement.isSending}
        onConfirm={() => void settlement.confirmZero()}
        onClose={settlement.dismissZero}
      />

      {postSubmitBanner &&
        !settlement.isPaymentOpen &&
        (operationalPrint.canPrintKitchen || operationalPrint.canPrintLabels) && (
          <div
            role="status"
            className={`fixed ${bannerBottomClass} left-1/2 -translate-x-1/2 z-40 flex flex-wrap items-center gap-2 rounded-2xl border border-border bg-card px-4 py-2.5 text-xs shadow-xl transition-[bottom] duration-150`}
          >
            <span className="font-bold text-foreground">
              {resolveOrderTicketContext(postSubmitBanner.session, postSubmitBanner.orderId) ===
              "ADD_ON"
                ? `Đã gửi thêm món đơn #${postSubmitBanner.session.service_number ?? ""}`
                : `Đã gửi bếp đơn #${postSubmitBanner.session.service_number ?? ""}`}
            </span>
            {postSubmitQuickActions}
            <button
              type="button"
              onClick={() => setPostSubmitBanner(null)}
              className="ml-1 px-2 py-1 text-muted-foreground hover:text-foreground underline cursor-pointer"
            >
              Đóng
            </button>
          </div>
        )}

      {postCancelBanner && operationalPrint.canPrintKitchen && (
        <div
          role="status"
          className={`fixed ${bannerBottomClass} left-1/2 -translate-x-1/2 z-40 flex flex-wrap items-center gap-2 rounded-2xl border border-border bg-card px-4 py-2.5 text-xs shadow-xl transition-[bottom] duration-150`}
        >
          <span className="font-bold text-foreground">
            {`Đã hủy ${postCancelBanner.itemName}`}
          </span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void operationalPrint.printCancellationTicket(postCancelBanner.input)}
            className="h-9 rounded-xl gap-1.5 font-semibold cursor-pointer"
          >
            <Printer aria-hidden className="h-3.5 w-3.5" />
            <span>In phiếu hủy bếp</span>
          </Button>
          <button
            type="button"
            onClick={() => setPostCancelBanner(null)}
            className="ml-1 px-2 py-1 text-muted-foreground hover:text-foreground underline cursor-pointer"
          >
            Đóng
          </button>
        </div>
      )}

      <ErrorToast message={errorMessage} onDismiss={() => setErrorMessage(null)} />
      {!errorMessage && (
        <ErrorToast
          tone={followNotice ? "info" : (printNotice?.tone ?? "info")}
          message={followNotice ?? printNotice?.message ?? null}
          onDismiss={() => {
            if (followNotice) dismissFollowNotice();
            else setPrintNotice(null);
          }}
        />
      )}
    </div>
  );
}
