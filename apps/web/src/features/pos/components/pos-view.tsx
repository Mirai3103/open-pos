import * as React from "react";
import { useNavigate } from "@tanstack/react-router";
import { useCurrentShift } from "@/features/shift";
import { ErrorToast } from "@/components/feedback/error-toast";
import {
  ResizablePanelGroup,
  ResizablePanel,
  ResizableHandle,
} from "@/components/ui/resizable";
import { messageForError } from "@/lib/error-messages";
import { useActiveSessions, useSellableMenu } from "../api/use-pos";
import { usePosSession } from "../api/use-pos-session";
import { useCheckoutFlow } from "../api/use-checkout";
import { useCloseFlow } from "../api/use-close-session";
import { useDineInFlow } from "../api/use-dine-in";
import { useSessionActions } from "../api/use-session-actions";
import { useChangeTables } from "../hooks/use-change-tables";
import { useMergeSessions } from "../hooks/use-merge-sessions";
import { useDraftEditor } from "../hooks/use-draft-editor";
import { usePendingDrawerStore, usePendingOrders } from "../hooks/use-pending-orders";
import { usePosHotkeys } from "../hooks/use-pos-hotkeys";
import { deriveDineInStatus, isDineIn as isDineInSession } from "../lib/dine-in";
import { confirmCopyFor } from "../lib/confirm-copy";
import { quantityByMenuItem } from "../lib/draft-quantities";
import { derivePosPhase } from "../lib/phase";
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
import { ChangeTablesDialog } from "./change-tables-dialog";
import { ConfirmActionDialog } from "./confirm-action-dialog";
import { CompletedSaleDialog } from "./completed-sale-dialog";
import { ItemPickerDialog } from "./item-picker-dialog";
import { PendingOrdersDrawer } from "./pending-orders-drawer";
import { PosMenuLoading, PosMenuError } from "./pos-menu-status";
import { PosOrderPanel } from "./pos-order-panel";
import { PosPaymentDialog } from "./pos-payment-dialog";
import { WithdrawRoundDialog } from "./withdraw-round-dialog";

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
    ensureSessionId,
    clearSession,
    switchSession,
    ensureDraft,
    followIfMerged,
    followNotice,
    dismissFollowNotice,
  } = usePosSession();

  const [errorMessage, setErrorMessage] = React.useState<string | null>(null);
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
  const dineIn = useDineInFlow({ activeSessionId, status: dineInStatus, onDraftError: setErrorMessage });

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

  const checkout = useCheckoutFlow({
    activeSessionId,
    session,
    phase,
    isShiftOpen,
    draftItemCount: session?.draft?.items?.length ?? 0,
    clearSession,
    onDraftError: setErrorMessage,
  });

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
        case "abandon-table":
          await sessionActions.abandon("CUSTOMER_REQUEST");
          leaveToFloor();
          break;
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

  const requestWithdraw = () => {
    if (activeSessionId && canWithdrawRound(session, dineIn.sendError)) {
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
    dineIn.clearSendError();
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
      checkout.isPaymentOpen ||
      dineIn.isPaymentOpen ||
      changeTables.isOpen ||
      mergeSessions.isOpen ||
      editor.isPickerOpen ||
      cancelRequest !== null ||
      withdrawRequest !== null ||
      closeFlow.completedSale !== null,
    isDrawerOpen: pendingOrders.isOpen,
    onCheckout: checkout.openPaymentDialog,
    onSubmit: checkout.submitOrder,
    onNextCustomer: checkout.nextCustomer,
    onClose: closeFlow.closeSession,
    onToggleDrawer: pendingOrders.toggle,
    dineIn: isDineIn
      ? { status: dineInStatus, onSend: dineIn.sendToBar, onCollect: dineIn.openPaymentDialog, onClose: closeFlow.closeSession }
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

  const orderPanel = (
    <PosOrderPanel
      session={session}
      phase={phase}
      isShiftOpen={isShiftOpen}
      isDineIn={isDineIn}
      dineInStatus={dineInStatus}
      dineIn={dineIn}
      checkout={checkout}
      closeFlow={closeFlow}
      editor={editor}
      onLeave={leaveToFloor}
      onChangeTables={changeTables.open}
      onMerge={mergeSessions.open}
      onRequestCancel={requestCancel}
      onRequestWithdraw={requestWithdraw}
    />
  );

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
      <PosPaymentDialog
        session={session}
        phase={phase}
        isDineIn={isDineIn}
        checkout={checkout}
        dineIn={dineIn}
      />

      <CompletedSaleDialog
        sale={closeFlow.completedSale}
        onDone={() => {
          const wasDineIn = isDineIn;
          closeFlow.dismissCompletedSale();
          if (wasDineIn) void navigate({ to: "/tables" });
        }}
      />

      <ChangeTablesDialog
        session={changeTables.isOpen && isDineIn ? session : null}
        onClose={changeTables.close}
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

      <ErrorToast message={errorMessage} onDismiss={() => setErrorMessage(null)} />
      {!errorMessage && <ErrorToast tone="info" message={followNotice} onDismiss={dismissFollowNotice} />}
    </div>
  );
}
