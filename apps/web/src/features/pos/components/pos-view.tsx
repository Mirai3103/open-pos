import * as React from "react";
import { useNavigate } from "@tanstack/react-router";
import { Printer, Tag } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { PrintActionMenu } from "@/features/printing/components/print-action-menu";
import { useCustomerBillPrint } from "@/features/printing/use-customer-bill-print";
import {
  countOrderCupLabels,
  isKitchenPrintReprint,
  listOrderStations,
  resolveOrderTicketContext,
  useOperationalPrint,
} from "@/features/printing/use-operational-print";
import { useCurrentShift } from "@/features/shift";
import { ErrorToast } from "@/components/feedback/error-toast";
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle,
} from "@/components/ui/resizable";
import { messageForError } from "@/lib/error-messages";
import { useSellableMenu, useSetOrderNote } from "../api/use-pos";
import { usePosSession } from "../api/use-pos-session";
import { useCloseFlow } from "../api/use-close-session";
import { useOrderSettlement } from "../api/use-order-settlement";
import { useManualDiscountWorkflow } from "../api/use-manual-discount-workflow";
import { usePrintFeedback, type PrintFeedbackFlow } from "../api/use-print-feedback";
import { useSessionCorrections } from "../api/use-session-corrections";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { STORE_CAPABILITY } from "@/features/store/lib/store-form";
import { useSessionStore } from "@/stores/use-session-store";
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
import { usePaymentMethodStore } from "../lib/payment-method";
import { buildPaymentQr, withSnapshotAmount } from "../lib/payment-qr";
import {
  derivePosPhase,
  isPostPaymentPhase,
  selectOpenCheck,
} from "../lib/phase";
import {
  canWithdrawRound,
  cancelActionFor,
  withdrawRoundIsPaid,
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
import { PaymentDialog } from "./payment-dialog";
import { ManualDiscountDialog } from "./manual-discount-dialog";
import { WithdrawRoundDialog } from "./withdraw-round-dialog";
import { ZeroDiscountConfirmDialog } from "./zero-discount-confirm-dialog";
import { DineInPanel } from "./dine-in-panel";
import { CheckPanel } from "./check-panel";
import { DraftPanel } from "./draft-panel";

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

  const pendingOrders = usePendingOrders();
  // The open flag is global; leaving the sales screen must not leave it set.
  React.useEffect(() => () => usePendingDrawerStore.getState().setOpen(false), []);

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

  const printFeedbackRef = React.useRef<PrintFeedbackFlow | null>(null);
  const settlement = useOrderSettlement({
    activeSessionId,
    session,
    isShiftOpen,
    clearSession,
    onDraftError: setErrorMessage,
    onSubmitted: (submittedSession, submittedOrderId) =>
      printFeedbackRef.current?.onOrderSubmitted(submittedSession, submittedOrderId),
    onSettled: (outcome) => printFeedbackRef.current?.onSettled(outcome),
  });
  const printFeedback = usePrintFeedback({
    activeSessionId,
    isPaymentDialogOpen: settlement.isPaymentOpen,
    print: {
      canPrintKitchen: operationalPrint.canPrintKitchen,
      canPrintLabels: operationalPrint.canPrintLabels,
      autoPrintAfterSubmit: (targetSession, submittedOrderId) =>
        operationalPrint.autoPrintAfterSubmit(targetSession, submittedOrderId),
      autoPrintAfterPayment: (input) => customerBillPrint.autoPrintAfterPayment(input),
      printOrderKitchenTickets: (targetSession, orderId, opts) =>
        operationalPrint.printOrderKitchenTickets(targetSession, orderId, opts),
      printOrderCupLabels: (targetSession, orderId) =>
        operationalPrint.printOrderCupLabels(targetSession, orderId),
      printSessionReceipt: (targetSession, opts) =>
        customerBillPrint.printSessionReceipt(targetSession, opts),
      printCancellationTicket: (input) => operationalPrint.printCancellationTicket(input),
    },
  });

  React.useEffect(() => {
    printFeedbackRef.current = printFeedback;
  }, [printFeedback]);

  const openCheck = selectOpenCheck(session);
  const isPaymentCommitted = isDineIn || phase === "AWAITING_PAYMENT";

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

  const manualDiscount = useManualDiscountWorkflow({
    activeSessionId,
    session,
    onError: setErrorMessage,
  });

  const sessionCorrections = useSessionCorrections({
    activeSessionId,
    session,
    sendError: settlement.sendError,
    clearSession,
    leaveToFloor,
    switchSession,
    clearSendError: settlement.clearSendError,
    onError: setErrorMessage,
    print: {
      canPrintKitchen: operationalPrint.canPrintKitchen,
      autoPrintCancellationTicket: (input) => {
        void operationalPrint.autoPrintCancellationTicket(input);
      },
      showPostCancelBanner: (itemName, input) => printFeedback.showPostCancel(itemName, input),
    },
  });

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
      sessionCorrections.isModalOpen ||
      manualDiscount.isModalOpen ||
      editor.isPickerOpen ||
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

  const modeLocked = !canSwitchMode(session);
  const modeDisabled = isSwitchingMode || editor.isEditing || !isShiftOpen;
  const handleModeChange = (nextMode: ServiceMode) => {
    setErrorMessage(null);
    void switchMode(nextMode).catch((err) => setErrorMessage(messageForError(err)));
  };

  const printReceiptFor = (targetSession: SalesServiceSessionResponse) => () => {
    if (isDineIn && printFeedback.paidReceipt) {
      printFeedback.printPaidReceipt();
      return;
    }
    void customerBillPrint.printSessionReceipt(targetSession, { isReprint: true });
  };

  const orderNoteProps = {
    onSaveOrderNote: session?.id ? handleSaveOrderNote : undefined,
    isOrderNotePending: orderNoteMutation.isPending,
    orderNoteError:
      orderNoteErrorState?.sessionId === activeSessionId ? orderNoteErrorState.message : null,
  };

  const reprintProps = {
    canPrintKitchen: operationalPrint.canPrintKitchen,
    canPrintLabels: operationalPrint.canPrintLabels,
    splitByStation: operationalPrint.splitByStation,
    stationOrder: operationalPrint.stationOrder,
    onReprintKitchen: session
      ? (orderId: string, stationFilter: string | null) =>
          void operationalPrint.printOrderKitchenTickets(session, orderId, {
            isReprint: true,
            stationFilter,
          })
      : undefined,
    onReprintLabels: session
      ? (orderId: string) => void operationalPrint.printOrderCupLabels(session, orderId)
      : undefined,
    onPrintPreCheck: session
      ? () => void customerBillPrint.printPreCheck(session)
      : undefined,
    onPrintReceipt: session ? printReceiptFor(session) : undefined,
  };

  const draftDiscountProps = {
    onEditItemDiscount: isShiftOpen
      ? (item: Parameters<typeof manualDiscount.editDraftItem>[0]) =>
          manualDiscount.editDraftItem(item)
      : undefined,
    onRemoveItemDiscount: isShiftOpen
      ? (itemId: string) => void manualDiscount.removeDraftItemDiscount(itemId)
      : undefined,
    onEditBillDiscount: isShiftOpen ? () => manualDiscount.editBill() : undefined,
    onRemoveBillDiscount: isShiftOpen
      ? () => void manualDiscount.removeBillDiscount()
      : undefined,
    onRemoveDraftBillDiscount: isShiftOpen
      ? () => void manualDiscount.removeDraftBillDiscount()
      : undefined,
  };

  const checkDiscountProps = {
    onEditCommittedItemDiscount: isShiftOpen
      ? (
          committedItemId: string,
          current: Parameters<typeof manualDiscount.editCommittedItem>[1],
        ) => manualDiscount.editCommittedItem(committedItemId, current)
      : undefined,
    onRemoveCommittedItemDiscount: isShiftOpen
      ? (committedItemId: string) =>
          void manualDiscount.removeCommittedItemDiscount(committedItemId)
      : undefined,
    onEditBillDiscount: isShiftOpen
      ? (checkId?: string, current?: Parameters<typeof manualDiscount.editBill>[1]) =>
          manualDiscount.editBill(checkId, current)
      : undefined,
    onRemoveBillDiscount: isShiftOpen
      ? (checkId?: string) => void manualDiscount.removeBillDiscount(checkId)
      : undefined,
  };

  const orderPanel =
    isDineIn && session ? (
      <DineInPanel
        session={session}
        status={dineInStatus}
        isShiftOpen={isShiftOpen}
        sendError={settlement.sendError}
        isSending={settlement.isSending}
        isClosing={closeFlow.isClosing}
        menu={editor.menu}
        isEstimatePending={editor.isEditing}
        onEditItem={editor.editDraftItem}
        onQuantityChange={editor.changeQuantity}
        onRemoveItem={editor.removeItem}
        onEditItemDiscount={draftDiscountProps.onEditItemDiscount}
        onRemoveItemDiscount={draftDiscountProps.onRemoveItemDiscount}
        onEditCommittedItemDiscount={checkDiscountProps.onEditCommittedItemDiscount}
        onRemoveCommittedItemDiscount={checkDiscountProps.onRemoveCommittedItemDiscount}
        onEditBillDiscount={draftDiscountProps.onEditBillDiscount}
        onRemoveBillDiscount={draftDiscountProps.onRemoveBillDiscount}
        onRemoveDraftBillDiscount={draftDiscountProps.onRemoveDraftBillDiscount}
        {...orderNoteProps}
        onSend={() => void settlement.sendToBar()}
        onCollect={settlement.openPaymentDialog}
        onClose={() => void closeFlow.closeSession()}
        onLeave={leaveToFloor}
        onChangeTables={sessionCorrections.openChangeTables}
        onMerge={sessionCorrections.openMerge}
        mode={mode}
        onModeChange={handleModeChange}
        modeLocked={modeLocked}
        modeDisabled={modeDisabled}
        onNewOrder={settlement.nextCustomer}
        onRequestCancel={sessionCorrections.requestCancel}
        canWithdraw={canWithdrawRound(session, settlement.sendError)}
        onWithdrawRound={sessionCorrections.requestWithdraw}
        {...reprintProps}
        receiptPrinted={Boolean(printFeedback.paidReceipt?.printed)}
        onRequestCancelUnit={sessionCorrections.requestCancelUnit}
        className="w-full h-full flex-1"
      />
    ) : phase === "AWAITING_PAYMENT" || isPostPaymentPhase(phase) ? (
      <CheckPanel
        session={session}
        phase={phase}
        onCollect={settlement.openPaymentDialog}
        onSubmit={() => void settlement.submitOrder()}
        onClose={() => void closeFlow.closeSession()}
        onNextCustomer={settlement.nextCustomer}
        isSubmitting={settlement.submitStatus === "submitting"}
        isClosing={closeFlow.isClosing}
        submitError={settlement.submitError}
        cancelAction={cancelActionFor(session, "check")}
        onCancelAction={() => sessionCorrections.requestCancel("check")}
        isShiftOpen={isShiftOpen}
        {...reprintProps}
        onRequestCancelUnit={sessionCorrections.requestCancelUnit}
        {...checkDiscountProps}
        {...orderNoteProps}
        className="w-full h-full flex-1"
      />
    ) : (
      <DraftPanel
        session={session}
        isShiftOpen={isShiftOpen}
        menu={editor.menu}
        isEstimatePending={editor.isEditing}
        onEditItem={editor.editDraftItem}
        onQuantityChange={editor.changeQuantity}
        onRemoveItem={editor.removeItem}
        onEditItemDiscount={draftDiscountProps.onEditItemDiscount}
        onRemoveItemDiscount={draftDiscountProps.onRemoveItemDiscount}
        onEditBillDiscount={draftDiscountProps.onEditBillDiscount}
        onRemoveBillDiscount={draftDiscountProps.onRemoveBillDiscount}
        onRemoveDraftBillDiscount={draftDiscountProps.onRemoveDraftBillDiscount}
        {...orderNoteProps}
        onCheckout={settlement.openPaymentDialog}
        canCheckout={isShiftOpen && (session?.draft?.items ?? []).length > 0}
        cancelAction={cancelActionFor(session, "draft")}
        onCancelAction={() => sessionCorrections.requestCancel("draft")}
        onHold={settlement.nextCustomer}
        mode={mode}
        onModeChange={handleModeChange}
        modeLocked={modeLocked}
        modeDisabled={modeDisabled}
        onSelectTables={sessionCorrections.openChangeTables}
        className="w-full h-full flex-1"
      />
    );

  const paidReceipt = printFeedback.paidReceipt;
  const postPaymentQuickActions = paidReceipt ? (
    <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => printFeedback.printPaidReceipt()}
        className="h-10 min-h-[40px] rounded-xl gap-1.5 font-semibold cursor-pointer"
      >
        <Printer aria-hidden className="h-3.5 w-3.5" />
        <span>
          {paidReceipt.printed
            ? "In lại phiếu thanh toán"
            : "In phiếu thanh toán"}
        </span>
      </Button>
    </div>
  ) : null;

  const postSubmitBanner = printFeedback.postSubmit;
  const postCancelBanner = printFeedback.postCancel;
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
            onPrint={(stationFilter) => printFeedback.printPostSubmitKitchen(stationFilter)}
          />
        )}
        {operationalPrint.canPrintLabels && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => printFeedback.printPostSubmitLabels()}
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
        postSubmitActions={postSubmitBanner ? postSubmitQuickActions : null}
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
        isOpen={sessionCorrections.changeTablesOpen && (isDineIn || !session)}
        session={session}
        onClose={sessionCorrections.closeChangeTables}
        onOpened={(sessionId) => sessionCorrections.changeTablesOpened(sessionId)}
      />

      <MergeSessionDialog
        session={sessionCorrections.mergeOpen && isDineIn ? session : null}
        candidates={sessionCorrections.mergeCandidates}
        isPending={sessionCorrections.isPending}
        onMerge={(intoId) => void sessionCorrections.confirmMerge(intoId)}
        onClose={sessionCorrections.closeMerge}
      />

      {pendingDrawer}

      <ConfirmActionDialog
        open={sessionCorrections.cancelRequest !== null}
        {...(sessionCorrections.cancelRequest
          ? confirmCopyFor(sessionCorrections.cancelRequest.action, session)
          : { title: "", confirmLabel: "" })}
        isPending={sessionCorrections.isPending}
        onConfirm={() => void sessionCorrections.confirmCancel()}
        onClose={sessionCorrections.dismissCancel}
      />

      <WithdrawRoundDialog
        open={sessionCorrections.withdrawOpen}
        isPaid={withdrawRoundIsPaid(session)}
        isPending={sessionCorrections.isPending}
        onConfirm={(reason, note) => void sessionCorrections.confirmWithdraw(reason, note)}
        onClose={sessionCorrections.dismissWithdraw}
      />

      <CancelUnitDialog
        unit={sessionCorrections.cancelUnit}
        isPending={sessionCorrections.isPending}
        onConfirm={(reason, note) => void sessionCorrections.confirmCancelUnit(reason, note)}
        onClose={sessionCorrections.dismissCancelUnit}
      />

      <ManualDiscountDialog
        open={manualDiscount.target !== null}
        scope={manualDiscount.target?.scope ?? "ITEM"}
        current={manualDiscount.target?.current ?? null}
        isPending={manualDiscount.isPending}
        error={manualDiscount.target?.error ?? null}
        onSubmit={(input) => void manualDiscount.submit(input)}
        onRemove={() => void manualDiscount.removeTarget()}
        onClose={() => manualDiscount.closeDialog()}
      />

      <ZeroDiscountConfirmDialog
        open={manualDiscount.zeroConfirm !== null}
        discountAmountVnd={manualDiscount.zeroConfirm?.discountAmountVnd ?? 0}
        isPending={manualDiscount.isPending}
        onConfirm={() => void manualDiscount.confirmZero()}
        onClose={() => manualDiscount.dismissZero()}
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
              onClick={() => printFeedback.dismissPostSubmit()}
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
            onClick={() => printFeedback.printPostCancelTicket()}
            className="h-9 rounded-xl gap-1.5 font-semibold cursor-pointer"
          >
            <Printer aria-hidden className="h-3.5 w-3.5" />
            <span>In phiếu hủy bếp</span>
          </Button>
          <button
            type="button"
            onClick={() => printFeedback.dismissPostCancel()}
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
