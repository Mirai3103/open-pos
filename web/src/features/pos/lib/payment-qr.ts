import type { SalesCheckResponse, StoreVietQRBeneficiary } from "@/api/generated/models";
import { buildVietQrPayload } from "@/lib/vietqr";

export type PaymentQr =
  | { status: "unconfigured"; canConfigure: boolean }
  | { status: "needs-commit" }
  | {
      status: "ready";
      payload: string;
      bankShortName: string;
      accountNumber: string;
      accountName: string;
      reference: string;
      amountVnd: number;
    };

/**
 * What the VietQR tab shows. A QR is drawn only from a committed Check: its
 * balance is the server's figure and its Transfer Reference exists only
 * after Commit (spec §7.3).
 */
export function buildPaymentQr({
  beneficiary,
  check,
  isCommitted,
  canConfigure,
}: {
  beneficiary: StoreVietQRBeneficiary | null | undefined;
  check: SalesCheckResponse | null | undefined;
  isCommitted: boolean;
  canConfigure: boolean;
}): PaymentQr {
  if (!beneficiary?.bank_bin || !beneficiary.account_number) {
    return { status: "unconfigured", canConfigure };
  }
  const amountVnd = check?.balance_vnd ?? 0;
  const reference = check?.transfer_reference ?? "";
  if (!isCommitted || !check?.id || amountVnd <= 0 || !reference) {
    return { status: "needs-commit" };
  }
  return {
    status: "ready",
    payload: buildVietQrPayload({
      bin: beneficiary.bank_bin,
      accountNumber: beneficiary.account_number,
      amountVnd,
      reference,
    }),
    bankShortName: beneficiary.bank_short_name ?? "",
    accountNumber: beneficiary.account_number,
    accountName: beneficiary.account_name ?? "",
    reference,
    amountVnd,
  };
}

/**
 * The Check as the open dialog shows it: the live Check with the balance the
 * dialog's "Tổng cộng" captured. The dine-in dialog keeps that snapshot until
 * the cashier confirms a refusal, so drawing the QR from it keeps the code and
 * the total changing together instead of redrawing under a customer mid-scan.
 */
export function withSnapshotAmount(
  check: SalesCheckResponse | null | undefined,
  snapshotVnd: number,
): SalesCheckResponse | null {
  return check ? { ...check, balance_vnd: snapshotVnd } : null;
}
