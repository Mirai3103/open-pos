import type { ReactNode } from "react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { STORE_CAPABILITY } from "@/features/store/lib/store-form";
import { useSessionStore } from "@/stores/use-session-store";
import type { CheckoutFlow } from "../api/use-checkout";
import type { DineInFlow } from "../api/use-dine-in";
import { paymentTableLabel } from "../lib/dine-in";
import { selectOpenCheck, type PosPhase } from "../lib/phase";
import { usePaymentMethodStore } from "../lib/payment-method";
import { buildPaymentQr, withSnapshotAmount } from "../lib/payment-qr";
import { draftExpectedChargeVnd } from "../lib/discounts";
import { PaymentDialog } from "./payment-dialog";

export interface PosPaymentDialogProps {
  session: SalesServiceSessionResponse | null;
  phase: PosPhase;
  isDineIn: boolean;
  checkout: CheckoutFlow;
  dineIn: DineInFlow;
  postPaymentActions?: ReactNode;
  postSubmitActions?: ReactNode;
  onPrintPreCheck?: () => void;
}

/**
 * The cash payment dialog, wired to whichever flow owns the current Session:
 * a seated party's bill (dine-in) or the takeaway checkout.
 */
export function PosPaymentDialog({
  session,
  phase,
  isDineIn,
  checkout,
  dineIn,
  postPaymentActions,
  postSubmitActions,
  onPrintPreCheck,
}: PosPaymentDialogProps) {
  const { profile } = useStoreProfile();
  const canConfigure = useSessionStore((s) => s.capabilities.includes(STORE_CAPABILITY));
  const initialMethod = usePaymentMethodStore((s) => s.method);
  const openCheck = selectOpenCheck(session);

  if (isDineIn) {
    return (
      <PaymentDialog
        isOpen={dineIn.isPaymentOpen}
        hotkeysDisabled={Boolean(dineIn.zeroConfirm)}
        serviceNumber={session?.service_number}
        modeLabel="Tại chỗ"
        totalVnd={dineIn.paymentTotalVnd}
        isCommitted
        isSubmitting={dineIn.isPaying}
        errorMessage={dineIn.paymentError}
        changeDueVnd={dineIn.changeDueVnd}
        initialMethod={initialMethod}
        qr={buildPaymentQr({
          beneficiary: profile?.vietqr,
          // The snapshot amount, like "Tổng cộng": the QR must not redraw under
          // a customer mid-scan when the live Check moves; confirm refuses and
          // re-captures first (refuseIfStale).
          check: withSnapshotAmount(openCheck, dineIn.paymentTotalVnd),
          isCommitted: true,
          canConfigure,
        })}
        paidMethod={dineIn.paidMethod}
        tableLabel={paymentTableLabel(session)}
        submitStatus="idle"
        submitError={null}
        postPaymentActions={postPaymentActions}
        onPrintPreCheck={onPrintPreCheck}
        onClose={dineIn.closePaymentDialog}
        onConfirm={dineIn.confirmPayment}
        onPrepareQr={() => {}}
        onConfirmQr={() => void dineIn.confirmQrPayment()}
        onDone={dineIn.finishPayment}
      />
    );
  }

  const isCommitted = phase === "AWAITING_PAYMENT";
  const totalVnd = isCommitted
    ? (selectOpenCheck(session)?.balance_vnd ?? 0)
    : draftExpectedChargeVnd(session?.draft);

  return (
    <PaymentDialog
      isOpen={checkout.isPaymentOpen}
      hotkeysDisabled={Boolean(checkout.zeroConfirm)}
      serviceNumber={session?.service_number}
      modeLabel="Đơn mang về"
      totalVnd={totalVnd}
      isCommitted={isCommitted}
      isZeroBill={phase === "DRAFTING" && totalVnd === 0}
      isSubmitting={checkout.isPaying}
      errorMessage={checkout.paymentError}
      changeDueVnd={checkout.changeDueVnd}
      initialMethod={initialMethod}
      qr={buildPaymentQr({ beneficiary: profile?.vietqr, check: openCheck, isCommitted, canConfigure })}
      paidMethod={checkout.paidMethod}
      paidAmountVnd={checkout.paidAmountVnd}
      submitStatus={checkout.submitStatus}
      submitError={checkout.submitError}
      postPaymentActions={postPaymentActions}
      postSubmitActions={postSubmitActions}
      onPrintPreCheck={onPrintPreCheck}
      onClose={checkout.closePaymentDialog}
      onConfirm={checkout.confirmPayment}
      onPrepareQr={() => void checkout.prepareQr()}
      onConfirmQr={() => void checkout.confirmQrPayment()}
      onDone={checkout.finishPayment}
    />
  );
}
