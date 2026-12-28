import type { ShiftCloseDiscrepancyInput } from "@/api/generated/models";
import { calculateDenominationTotal, type DenominationCounts } from "./denomination";

/**
 * The business payload of each shift command, without request_id and without
 * credentials. A dialog feeds it to `useRetryableRequestId().idFor(...)`, so a
 * retry of the same intent reuses the request_id and the server replays it, while
 * any changed input is a new intent with a new id. The Manager PIN never belongs
 * here: it must not decide the id, and the server leaves it out of its own
 * fingerprint for the same reason.
 */

export function openShiftCommand(openingFloatVnd: number): { opening_float_vnd: number } {
  return { opening_float_vnd: openingFloatVnd };
}

export function cashCountAmountCommand(countedCashVnd: number): { counted_cash_vnd: number } {
  return { counted_cash_vnd: countedCashVnd };
}

export function cashCountCommand(counts: DenominationCounts): { counted_cash_vnd: number } {
  return cashCountAmountCommand(calculateDenominationTotal(counts));
}

export function startReconciliationAmountCommand(countedCashVnd: number): { counted_cash_vnd: number } {
  return { counted_cash_vnd: countedCashVnd };
}

export function startReconciliationCommand(counts: DenominationCounts): { counted_cash_vnd: number } {
  return startReconciliationAmountCommand(calculateDenominationTotal(counts));
}

export function qrObservationCommand(
  receivedVnd: number,
  refundedVnd: number,
): { observed_received_vnd: number; observed_refunded_vnd: number } {
  return { observed_received_vnd: receivedVnd, observed_refunded_vnd: refundedVnd };
}

export interface CashMovementInput {
  method: "PAY_IN" | "PAY_OUT";
  amountVnd: number;
  reason: string;
  note: string;
  /** Part of the server's fingerprint, so a different approver is a different command. */
  approverLoginCode: string;
}

export function cashMovementCommand(input: CashMovementInput): {
  method: "PAY_IN" | "PAY_OUT";
  amount_vnd: number;
  reason: string;
  note: string | undefined;
  approver_login_code: string;
} {
  const note = input.note.trim();
  return {
    method: input.method,
    amount_vnd: input.amountVnd,
    reason: input.reason,
    note: note ? note : undefined,
    approver_login_code: input.approverLoginCode,
  };
}

export interface CloseShiftInput {
  finalCashCountId: string | undefined;
  finalQrObservationId: string | undefined;
  discrepancies: ShiftCloseDiscrepancyInput[];
}

/** The approver and PIN are verification input, not business input: the server's fingerprint leaves them out, and so does the id key. */
export function closeShiftCommand(input: CloseShiftInput): {
  final_cash_count_id: string | undefined;
  final_qr_observation_id: string | undefined;
  discrepancies: ShiftCloseDiscrepancyInput[];
} {
  return {
    final_cash_count_id: input.finalCashCountId,
    final_qr_observation_id: input.finalQrObservationId,
    discrepancies: input.discrepancies,
  };
}
