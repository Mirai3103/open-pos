import type {
  SalesDraftItemResponse,
  SalesManualDiscountResponse,
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import type { CheckoutFlow } from "../api/use-checkout";
import type { CloseFlow } from "../api/use-close-session";
import type { DineInFlow } from "../api/use-dine-in";
import type { DraftEditor } from "../hooks/use-draft-editor";
import type { DineInStatus, ServiceMode } from "../lib/dine-in";
import { canWithdrawRound, cancelActionFor, type CancelSurface } from "../lib/session-actions";
import { isPostPaymentPhase, type PosPhase } from "../lib/phase";
import { CheckPanel } from "./check-panel";
import { DineInPanel } from "./dine-in-panel";
import { DraftPanel } from "./draft-panel";

export interface PosOrderPanelProps {
  session: SalesServiceSessionResponse | null;
  phase: PosPhase;
  isShiftOpen: boolean;
  isDineIn: boolean;
  mode: ServiceMode;
  onModeChange: (mode: ServiceMode) => void;
  modeLocked: boolean;
  modeDisabled: boolean;
  dineInStatus: DineInStatus;
  dineIn: DineInFlow;
  checkout: CheckoutFlow;
  closeFlow: CloseFlow;
  editor: DraftEditor;
  onLeave: () => void;
  onChangeTables: () => void;
  onSelectTables: () => void;
  /** Opens Gộp bàn; pos-view owns the dialog and runs the merge. */
  onMerge: () => void;
  /** Asks to cancel from a surface; pos-view confirms and runs the command. */
  onRequestCancel: (surface: CancelSurface) => void;
  /** Asks to withdraw the stuck round; pos-view asks why and runs the command. */
  onRequestWithdraw: () => void;
  canPrintKitchen?: boolean;
  canPrintLabels?: boolean;
  splitByStation?: boolean;
  stationOrder?: readonly string[];
  onReprintKitchen?: (orderId: string, stationFilter: string | null) => void;
  onReprintLabels?: (orderId: string) => void;
  onRequestCancelUnit?: (unit: SalesPreparationUnitResponse) => void;
  onPrintPreCheck?: () => void;
  onPrintReceipt?: () => void;
  receiptPrinted?: boolean;
  onEditItemDiscount?: (item: SalesDraftItemResponse) => void;
  onRemoveItemDiscount?: (itemId: string) => void;
  onEditCommittedItemDiscount?: (committedItemId: string, current: SalesManualDiscountResponse | null) => void;
  onRemoveCommittedItemDiscount?: (committedItemId: string) => void;
  onEditBillDiscount?: (checkId?: string, current?: SalesManualDiscountResponse | null) => void;
  onRemoveBillDiscount?: (checkId?: string) => void;
  onRemoveDraftBillDiscount?: () => void;
  onSaveOrderNote?: (note: string) => void | Promise<void>;
  isOrderNotePending?: boolean;
  orderNoteError?: string | null;
}

/**
 * The Order Bill aside: a seated party's bill, the committed Check, or the
 * editable draft, depending on the Session and where the sale stands.
 */
export function PosOrderPanel({
  session,
  phase,
  isShiftOpen,
  isDineIn,
  mode,
  onModeChange,
  modeLocked,
  modeDisabled,
  dineInStatus,
  dineIn,
  checkout,
  closeFlow,
  editor,
  onLeave,
  onChangeTables,
  onSelectTables,
  onMerge,
  onRequestCancel,
  onRequestWithdraw,
  canPrintKitchen = false,
  canPrintLabels = false,
  splitByStation = false,
  stationOrder,
  onReprintKitchen,
  onReprintLabels,
  onRequestCancelUnit,
  onPrintPreCheck,
  onPrintReceipt,
  receiptPrinted = false,
  onEditItemDiscount,
  onRemoveItemDiscount,
  onEditCommittedItemDiscount,
  onRemoveCommittedItemDiscount,
  onEditBillDiscount,
  onRemoveBillDiscount,
  onRemoveDraftBillDiscount,
  onSaveOrderNote,
  isOrderNotePending = false,
  orderNoteError = null,
}: PosOrderPanelProps) {
  if (isDineIn && session) {
    return (
      <DineInPanel
        session={session}
        status={dineInStatus}
        isShiftOpen={isShiftOpen}
        sendError={dineIn.sendError}
        isSending={dineIn.isSending}
        isClosing={closeFlow.isClosing}
        menu={editor.menu}
        isEstimatePending={editor.isEditing}
        onEditItem={editor.editDraftItem}
        onQuantityChange={editor.changeQuantity}
        onRemoveItem={editor.removeItem}
        onEditItemDiscount={onEditItemDiscount}
        onRemoveItemDiscount={onRemoveItemDiscount}
        onEditCommittedItemDiscount={onEditCommittedItemDiscount}
        onRemoveCommittedItemDiscount={onRemoveCommittedItemDiscount}
        onEditBillDiscount={onEditBillDiscount ? () => onEditBillDiscount() : undefined}
        onRemoveBillDiscount={onRemoveBillDiscount ? () => onRemoveBillDiscount() : undefined}
        onRemoveDraftBillDiscount={onRemoveDraftBillDiscount}
        onSaveOrderNote={onSaveOrderNote}
        isOrderNotePending={isOrderNotePending}
        orderNoteError={orderNoteError}
        onSend={() => void dineIn.sendToBar()}
        onCollect={dineIn.openPaymentDialog}
        onClose={() => void closeFlow.closeSession()}
        onLeave={onLeave}
        onChangeTables={onChangeTables}
        onMerge={onMerge}
        mode={mode}
        onModeChange={onModeChange}
        modeLocked={modeLocked}
        modeDisabled={modeDisabled}
        onNewOrder={checkout.nextCustomer}
        onRequestCancel={onRequestCancel}
        canWithdraw={canWithdrawRound(session, dineIn.sendError)}
        onWithdrawRound={onRequestWithdraw}
        canPrintKitchen={canPrintKitchen}
        canPrintLabels={canPrintLabels}
        splitByStation={splitByStation}
        stationOrder={stationOrder}
        onReprintKitchen={onReprintKitchen}
        onReprintLabels={onReprintLabels}
        onRequestCancelUnit={onRequestCancelUnit}
        onPrintPreCheck={onPrintPreCheck}
        onPrintReceipt={onPrintReceipt}
        receiptPrinted={receiptPrinted}
        className="w-full h-full flex-1"
      />
    );
  }

  if (phase === "AWAITING_PAYMENT" || isPostPaymentPhase(phase)) {
    return (
      <CheckPanel
        session={session}
        phase={phase}
        onCollect={checkout.openPaymentDialog}
        onSubmit={() => void checkout.submitOrder()}
        onClose={() => void closeFlow.closeSession()}
        onNextCustomer={checkout.nextCustomer}
        isSubmitting={checkout.submitStatus === "submitting"}
        isClosing={closeFlow.isClosing}
        submitError={checkout.submitError}
        cancelAction={cancelActionFor(session, "check")}
        onCancelAction={() => onRequestCancel("check")}
        isShiftOpen={isShiftOpen}
        canPrintKitchen={canPrintKitchen}
        canPrintLabels={canPrintLabels}
        splitByStation={splitByStation}
        stationOrder={stationOrder}
        onReprintKitchen={onReprintKitchen}
        onReprintLabels={onReprintLabels}
        onRequestCancelUnit={onRequestCancelUnit}
        onPrintPreCheck={onPrintPreCheck}
        onPrintReceipt={onPrintReceipt}
        onEditCommittedItemDiscount={onEditCommittedItemDiscount}
        onRemoveCommittedItemDiscount={onRemoveCommittedItemDiscount}
        onEditBillDiscount={onEditBillDiscount}
        onRemoveBillDiscount={onRemoveBillDiscount}
        onSaveOrderNote={onSaveOrderNote}
        isOrderNotePending={isOrderNotePending}
        orderNoteError={orderNoteError}
        className="w-full h-full flex-1"
      />
    );
  }

  return (
    <DraftPanel
      session={session}
      isShiftOpen={isShiftOpen}
      menu={editor.menu}
      isEstimatePending={editor.isEditing}
      onEditItem={editor.editDraftItem}
      onQuantityChange={editor.changeQuantity}
      onRemoveItem={editor.removeItem}
      onEditItemDiscount={onEditItemDiscount}
      onRemoveItemDiscount={onRemoveItemDiscount}
      onEditBillDiscount={onEditBillDiscount ? () => onEditBillDiscount() : undefined}
      onRemoveBillDiscount={onRemoveBillDiscount ? () => onRemoveBillDiscount() : undefined}
      onRemoveDraftBillDiscount={onRemoveDraftBillDiscount}
      onSaveOrderNote={onSaveOrderNote}
      isOrderNotePending={isOrderNotePending}
      orderNoteError={orderNoteError}
      onCheckout={checkout.openPaymentDialog}
      canCheckout={isShiftOpen && (session?.draft?.items ?? []).length > 0}
      cancelAction={cancelActionFor(session, "draft")}
      onCancelAction={() => onRequestCancel("draft")}
      onHold={checkout.nextCustomer}
      mode={mode}
      onModeChange={onModeChange}
      modeLocked={modeLocked}
      modeDisabled={modeDisabled}
      onSelectTables={onSelectTables}
      className="w-full h-full flex-1"
    />
  );
}
