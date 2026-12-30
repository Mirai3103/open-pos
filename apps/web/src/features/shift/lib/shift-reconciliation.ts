import type { ShiftCloseDiscrepancyInput } from "@/api/generated/models";

/**
 * Pure, in-process Shift Reconciliation rules. No React, hooks, React Query,
 * stores, network, or DOM access belongs here: every rule runs in-process and
 * is verified directly by unit tests. Server state remains in React Query
 * (ADR-053); this module only narrows reads and builds command payloads.
 */

export type ShiftCloseDiscrepancyInputDimension =
  | "CASH"
  | "MANUAL_QR_RECEIVED"
  | "MANUAL_QR_REFUNDED";

export type ShiftCloseDiscrepancyInputReason =
  | "CASH_COUNT_DIFFERENCE"
  | "QR_OBSERVATION_DIFFERENCE"
  | "UNEXPLAINED"
  | "OTHER";

export interface ShiftStaffSummary {
  id?: string;
  display_name?: string;
  login_code?: string;
}

export interface ShiftMetadata {
  id: string;
  opened_at?: string;
  opener?: ShiftStaffSummary;
}

export interface ShiftCashCount {
  id: string;
  sequence?: number;
  counted_cash_vnd?: number;
  counted_at?: string;
  counted_by?: ShiftStaffSummary;
}

export interface ShiftQRObservation {
  id: string;
  sequence?: number;
  observed_received_vnd?: number;
  observed_refunded_vnd?: number;
  observed_at?: string;
  observed_by?: ShiftStaffSummary;
}

export interface ShiftReconciliationPreviewEntry {
  dimension: ShiftCloseDiscrepancyInputDimension;
  expected_vnd?: number;
  observed_vnd?: number | null;
  difference_vnd?: number | null;
  recheck_required?: boolean;
}

export interface ShiftReconciliationPreview {
  can_close?: boolean;
  dimensions?: ShiftReconciliationPreviewEntry[];
}

export interface ShiftReconciliation {
  starter?: ShiftStaffSummary;
  started_at?: string;
  opening_float_vnd?: number;
  pay_in_vnd?: number;
  pay_out_vnd?: number;
  expected_cash_vnd?: number;
  expected_manual_qr_received_vnd?: number;
  manual_qr_refund_vnd?: number;
  cash_counts?: ShiftCashCount[];
  qr_observations?: ShiftQRObservation[];
  preview?: ShiftReconciliationPreview;
}

export interface OpenShift extends ShiftMetadata {
  state: "OPEN";
}

export interface ClosingShift extends ShiftMetadata {
  state: "CLOSING";
  reconciliation: ShiftReconciliation;
}

export type NarrowedShift = OpenShift | ClosingShift | null;

function fieldOf(value: unknown, key: string): unknown {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined;
  const field: unknown = Reflect.get(value, key);
  return field;
}

function readString(value: unknown, key: string): string | undefined {
  const field = fieldOf(value, key);
  return typeof field === "string" ? field : undefined;
}

function readNumber(value: unknown, key: string): number | undefined {
  const field = fieldOf(value, key);
  return typeof field === "number" && Number.isFinite(field) ? field : undefined;
}

function readNullableNumber(value: unknown, key: string): number | null | undefined {
  const field = fieldOf(value, key);
  if (field === null) return null;
  return typeof field === "number" && Number.isFinite(field) ? field : undefined;
}

function readBoolean(value: unknown, key: string): boolean | undefined {
  const field = fieldOf(value, key);
  return typeof field === "boolean" ? field : undefined;
}

function readArray<T>(
  value: unknown,
  narrow: (value: unknown) => T | null,
): T[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const narrowed: T[] = [];
  for (const item of value) {
    const entry = narrow(item);
    if (entry !== null) narrowed.push(entry);
  }
  return narrowed;
}

function narrowStaff(value: unknown): ShiftStaffSummary | undefined {
  const id = readString(value, "id");
  const display_name = readString(value, "display_name");
  const login_code = readString(value, "login_code");
  if (id === undefined && display_name === undefined && login_code === undefined) {
    return undefined;
  }
  return { id, display_name, login_code };
}

function narrowCashCount(value: unknown): ShiftCashCount | null {
  const id = readString(value, "id");
  if (!id) return null;
  return {
    id,
    sequence: readNumber(value, "sequence"),
    counted_cash_vnd: readNumber(value, "counted_cash_vnd"),
    counted_at: readString(value, "counted_at"),
    counted_by: narrowStaff(fieldOf(value, "counted_by")),
  };
}

function narrowQrObservation(value: unknown): ShiftQRObservation | null {
  const id = readString(value, "id");
  if (!id) return null;
  return {
    id,
    sequence: readNumber(value, "sequence"),
    observed_received_vnd: readNumber(value, "observed_received_vnd"),
    observed_refunded_vnd: readNumber(value, "observed_refunded_vnd"),
    observed_at: readString(value, "observed_at"),
    observed_by: narrowStaff(fieldOf(value, "observed_by")),
  };
}

function isDiscrepancyDimension(value: unknown): value is ShiftCloseDiscrepancyInputDimension {
  return value === "CASH" || value === "MANUAL_QR_RECEIVED" || value === "MANUAL_QR_REFUNDED";
}

function narrowPreviewEntry(value: unknown): ShiftReconciliationPreviewEntry | null {
  const dimension = fieldOf(value, "dimension");
  if (!isDiscrepancyDimension(dimension)) return null;
  return {
    dimension,
    expected_vnd: readNumber(value, "expected_vnd"),
    observed_vnd: readNullableNumber(value, "observed_vnd"),
    difference_vnd: readNullableNumber(value, "difference_vnd"),
    recheck_required: readBoolean(value, "recheck_required"),
  };
}

function narrowPreview(value: unknown): ShiftReconciliationPreview | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined;
  return {
    can_close: readBoolean(value, "can_close"),
    dimensions: readArray(fieldOf(value, "dimensions"), narrowPreviewEntry),
  };
}

function narrowReconciliation(value: unknown): ShiftReconciliation | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined;
  return {
    starter: narrowStaff(fieldOf(value, "starter")),
    started_at: readString(value, "started_at"),
    opening_float_vnd: readNumber(value, "opening_float_vnd"),
    pay_in_vnd: readNumber(value, "pay_in_vnd"),
    pay_out_vnd: readNumber(value, "pay_out_vnd"),
    expected_cash_vnd: readNumber(value, "expected_cash_vnd"),
    expected_manual_qr_received_vnd: readNumber(value, "expected_manual_qr_received_vnd"),
    manual_qr_refund_vnd: readNumber(value, "manual_qr_refund_vnd"),
    cash_counts: readArray(fieldOf(value, "cash_counts"), narrowCashCount),
    qr_observations: readArray(fieldOf(value, "qr_observations"), narrowQrObservation),
    preview: narrowPreview(fieldOf(value, "preview")),
  };
}

/**
 * Narrows the untyped GET /shifts/current response into a typed snapshot.
 * Returns null for absent, malformed, or unknown-state payloads, which ShiftView
 * renders as the no-active-shift path. Never asserts the untyped shape.
 */
export function narrowShift(raw: unknown): NarrowedShift {
  if (typeof raw !== "object" || raw === null || Array.isArray(raw)) return null;
  const id = readString(raw, "id");
  const state = fieldOf(raw, "state");
  if (!id || (state !== "OPEN" && state !== "CLOSING")) return null;

  const metadata: ShiftMetadata = {
    id,
    opened_at: readString(raw, "opened_at"),
    opener: narrowStaff(fieldOf(raw, "opener")),
  };

  if (state === "OPEN") {
    return { ...metadata, state: "OPEN" };
  }

  const reconciliation = narrowReconciliation(fieldOf(raw, "reconciliation"));
  if (!reconciliation) return null;
  return { ...metadata, state: "CLOSING", reconciliation };
}

export type DenominationCounts = Record<number, number>;

export function calculateDenominationTotal(counts: DenominationCounts): number {
  return Object.entries(counts).reduce((sum, [denom, count]) => {
    const validCount = Math.max(0, count || 0);
    return sum + Number(denom) * validCount;
  }, 0);
}

export function formatDenomination(denom: number): string {
  return `${denom.toLocaleString("vi-VN")} đ`;
}

/** Parses a numeric VND text field into an exact non-negative safe integer. */
export function parseWholeVnd(raw: string): number {
  const digits = raw.replace(/\D/g, "");
  if (!digits) return 0;
  const parsed = Number.parseInt(digits, 10);
  return Number.isSafeInteger(parsed) && parsed >= 0 ? parsed : 0;
}

/** Formats an expected VND amount as a non-negative finite whole-VND input string. */
export function clampQuickFillVnd(value?: number | null): string {
  const raw = value ?? 0;
  return String(Math.max(0, Math.trunc(Number.isFinite(raw) ? raw : 0)));
}

export type CashCountMode = "quick" | "denomination";

export interface CashCountFormState {
  countMode: CashCountMode;
  quickTotalInput: string;
  counts: DenominationCounts;
  countsDirty: boolean;
  error: string | null;
}

export function createCashCountFormState(showGuided: boolean): CashCountFormState {
  return {
    countMode: showGuided ? "quick" : "denomination",
    quickTotalInput: "",
    counts: {},
    countsDirty: false,
    error: null,
  };
}

export function computeCountedCash(
  state: Pick<CashCountFormState, "countMode" | "quickTotalInput" | "counts">,
  showGuided: boolean,
): { effectiveMode: CashCountMode; countedCash: number } {
  const effectiveMode: CashCountMode = showGuided ? state.countMode : "denomination";
  const countedCash =
    effectiveMode === "quick"
      ? parseWholeVnd(state.quickTotalInput)
      : calculateDenominationTotal(state.counts);
  return { effectiveMode, countedCash };
}

/**
 * Handles a live `showGuided` change without wiping in-progress denomination counts:
 * - Turning guided OFF (`true -> false`): fail closed by clearing guided fields only.
 * - Turning guided ON (`false -> true`): preserve whatever the cashier already entered.
 */
export function applyGuidedChange(
  state: CashCountFormState,
  nextShowGuided: boolean,
): CashCountFormState {
  if (nextShowGuided) return state;
  return {
    ...state,
    countMode: "denomination",
    quickTotalInput: "",
    countsDirty: false,
    error: null,
  };
}

export function applyCashCountModeChange(
  state: CashCountFormState,
  effectiveMode: CashCountMode,
  nextMode: CashCountMode,
): CashCountFormState {
  if (nextMode === "quick" && effectiveMode === "denomination" && state.countsDirty) {
    return {
      ...state,
      countMode: nextMode,
      quickTotalInput: String(calculateDenominationTotal(state.counts)),
      countsDirty: false,
    };
  }
  return { ...state, countMode: nextMode };
}

export function applyCashCountQuickFill(
  state: CashCountFormState,
  expectedCashVnd: number,
): CashCountFormState {
  return {
    ...state,
    countMode: "quick",
    quickTotalInput: clampQuickFillVnd(expectedCashVnd),
    countsDirty: false,
    error: null,
  };
}

export const DIMENSION_LABELS: Record<ShiftCloseDiscrepancyInputDimension, string> = {
  CASH: "Tiền mặt",
  MANUAL_QR_RECEIVED: "VietQR Đã Nhận",
  MANUAL_QR_REFUNDED: "VietQR Hoàn Tiền",
};

export const REASON_LABELS: Record<ShiftCloseDiscrepancyInputReason, string> = {
  CASH_COUNT_DIFFERENCE: "Chênh lệch tiền mặt kiểm đếm",
  QR_OBSERVATION_DIFFERENCE: "Chênh lệch đối soát VietQR",
  UNEXPLAINED: "Chưa rõ nguyên nhân",
  OTHER: "Lý do khác (cần ghi chú)",
};

export function getReasonsForDimension(
  dimension: ShiftCloseDiscrepancyInputDimension,
): ShiftCloseDiscrepancyInputReason[] {
  if (dimension === "CASH") {
    return ["CASH_COUNT_DIFFERENCE", "UNEXPLAINED", "OTHER"];
  }
  return ["QR_OBSERVATION_DIFFERENCE", "UNEXPLAINED", "OTHER"];
}

export function getDefaultReasonForDimension(
  dimension: ShiftCloseDiscrepancyInputDimension,
): ShiftCloseDiscrepancyInputReason {
  if (dimension === "CASH") {
    return "CASH_COUNT_DIFFERENCE";
  }
  return "QR_OBSERVATION_DIFFERENCE";
}

function nonZeroDimensions(
  dimensions: readonly ShiftReconciliationPreviewEntry[],
): ShiftReconciliationPreviewEntry[] {
  return dimensions.filter(
    (d) => d.difference_vnd !== undefined && d.difference_vnd !== null && d.difference_vnd !== 0,
  );
}

export interface CloseReadiness {
  missingCashCount: boolean;
  missingQrObservation: boolean;
  latestCashCount?: ShiftCashCount;
  latestQrObservation?: ShiftQRObservation;
  nonZeroDimensions: ShiftReconciliationPreviewEntry[];
  hasDiscrepancy: boolean;
  hasCashDiscrepancy: boolean;
  hasQrDiscrepancy: boolean;
  needsCashRecount: boolean;
  needsQrRecheck: boolean;
  canProceed: boolean;
}

/**
 * Evaluates closure blockers from the frozen reconciliation. Retry attempts are
 * gated strictly by attempt count and latest sequence >= 2: the server preview
 * carries recheck_required on every nonzero attempt, including sequence 2.
 */
export function evaluateCloseReadiness(reconciliation: ShiftReconciliation): CloseReadiness {
  const cashCounts = reconciliation.cash_counts ?? [];
  const qrObservations = reconciliation.qr_observations ?? [];
  const dimensions = reconciliation.preview?.dimensions ?? [];
  const nonZero = nonZeroDimensions(dimensions);

  const latestCashCount = cashCounts[cashCounts.length - 1];
  const latestQrObservation = qrObservations[qrObservations.length - 1];
  const hasCashDiscrepancy = nonZero.some((d) => d.dimension === "CASH");
  const hasQrDiscrepancy = nonZero.some(
    (d) => d.dimension === "MANUAL_QR_RECEIVED" || d.dimension === "MANUAL_QR_REFUNDED",
  );
  const missingCashCount = cashCounts.length === 0;
  const missingQrObservation = qrObservations.length === 0;
  const latestCashSequence = latestCashCount?.sequence ?? 0;
  const latestQrSequence = latestQrObservation?.sequence ?? 0;
  const needsCashRecount =
    !missingCashCount &&
    hasCashDiscrepancy &&
    (cashCounts.length < 2 || latestCashSequence < 2);
  const needsQrRecheck =
    !missingQrObservation &&
    hasQrDiscrepancy &&
    (qrObservations.length < 2 || latestQrSequence < 2);

  return {
    missingCashCount,
    missingQrObservation,
    latestCashCount,
    latestQrObservation,
    nonZeroDimensions: nonZero,
    hasDiscrepancy: nonZero.length > 0,
    hasCashDiscrepancy,
    hasQrDiscrepancy,
    needsCashRecount,
    needsQrRecheck,
    canProceed:
      !missingCashCount && !missingQrObservation && !needsCashRecount && !needsQrRecheck,
  };
}

export function initialDiscrepancyReasons(
  dimensions: readonly ShiftReconciliationPreviewEntry[],
): Record<string, ShiftCloseDiscrepancyInputReason> {
  const initial: Record<string, ShiftCloseDiscrepancyInputReason> = {};
  for (const dimension of dimensions) {
    initial[dimension.dimension] = getDefaultReasonForDimension(dimension.dimension);
  }
  return initial;
}

export interface CloseShiftPayload {
  final_cash_count_id: string | undefined;
  final_qr_observation_id: string | undefined;
  discrepancies: ShiftCloseDiscrepancyInput[];
}

export type CloseShiftPayloadError =
  | { kind: "missingCashCount" }
  | { kind: "missingQrObservation" }
  | { kind: "cashRecountRequired" }
  | { kind: "qrRecheckRequired" }
  | { kind: "noteRequired"; dimension: ShiftCloseDiscrepancyInputDimension };

export type CloseShiftPayloadResult =
  | { ok: true; payload: CloseShiftPayload }
  | { ok: false; error: CloseShiftPayloadError };

/**
 * Validates closure blockers and reason/note rules, then builds the business
 * payload. The Manager approver and PIN are deliberately not part of it.
 */
export function buildCloseShiftPayload(
  reconciliation: ShiftReconciliation,
  reasons: Readonly<Record<string, ShiftCloseDiscrepancyInputReason>> = {},
  notes: Readonly<Record<string, string>> = {},
): CloseShiftPayloadResult {
  const readiness = evaluateCloseReadiness(reconciliation);
  if (readiness.missingCashCount) {
    return { ok: false, error: { kind: "missingCashCount" } };
  }
  if (readiness.missingQrObservation) {
    return { ok: false, error: { kind: "missingQrObservation" } };
  }
  if (readiness.needsCashRecount) {
    return { ok: false, error: { kind: "cashRecountRequired" } };
  }
  if (readiness.needsQrRecheck) {
    return { ok: false, error: { kind: "qrRecheckRequired" } };
  }

  const discrepancies: ShiftCloseDiscrepancyInput[] = [];
  for (const entry of readiness.nonZeroDimensions) {
    const dimension = entry.dimension;
    const reason = reasons[dimension] ?? getDefaultReasonForDimension(dimension);
    if (reason === "OTHER") {
      const note = notes[dimension]?.trim();
      if (!note) {
        return { ok: false, error: { kind: "noteRequired", dimension } };
      }
      discrepancies.push({ dimension, reason, note });
    } else {
      // Backend rule: note is strictly forbidden unless reason is OTHER.
      discrepancies.push({ dimension, reason, note: undefined });
    }
  }

  return {
    ok: true,
    payload: closeShiftCommand({
      finalCashCountId: readiness.latestCashCount?.id,
      finalQrObservationId: readiness.latestQrObservation?.id,
      discrepancies,
    }),
  };
}

export interface ReconciliationGuidance {
  guided: boolean;
  expectedCashVnd: number | null;
  expectedQrReceivedVnd: number | null;
  expectedQrRefundedVnd: number | null;
}

/** Guided totals fail closed while blind count is on. */
export function reconciliationGuidance(
  blindCountOn: boolean,
  reconciliation: ShiftReconciliation,
): ReconciliationGuidance {
  if (blindCountOn) {
    return {
      guided: false,
      expectedCashVnd: null,
      expectedQrReceivedVnd: null,
      expectedQrRefundedVnd: null,
    };
  }
  return {
    guided: true,
    expectedCashVnd: reconciliation.expected_cash_vnd ?? null,
    expectedQrReceivedVnd: reconciliation.expected_manual_qr_received_vnd ?? null,
    expectedQrRefundedVnd: reconciliation.manual_qr_refund_vnd ?? null,
  };
}

export interface QrObservationPrefill {
  received: number;
  refunded: number;
}

/** Prefills VietQR inputs from the current observed dimensions, then the latest observation. */
export function qrObservationPrefill(reconciliation: ShiftReconciliation): QrObservationPrefill {
  const dimensions = reconciliation.preview?.dimensions ?? [];
  const qrReceivedDimension = dimensions.find((d) => d.dimension === "MANUAL_QR_RECEIVED");
  const qrRefundedDimension = dimensions.find((d) => d.dimension === "MANUAL_QR_REFUNDED");
  const observations = reconciliation.qr_observations ?? [];
  const latestObservation = observations[observations.length - 1];
  return {
    received:
      qrReceivedDimension?.observed_vnd ?? latestObservation?.observed_received_vnd ?? 0,
    refunded:
      qrRefundedDimension?.observed_vnd ?? latestObservation?.observed_refunded_vnd ?? 0,
  };
}

export interface ShiftHandoverEligibility {
  shiftId?: string | null;
  capabilities: readonly string[];
  staffId: string | null | undefined;
  openerId?: string | null;
  starterId?: string | null;
  closerId?: string | null;
}

/**
 * ADR-086 dual-path handover authorization: Managers (reports.view) may print
 * any CLOSING/CLOSED shift; Cashiers (sales_shift.operate) only a shift they
 * opened, started reconciling, or closed.
 */
export function canPrintShiftHandover({
  shiftId,
  capabilities,
  staffId,
  openerId,
  starterId,
  closerId,
}: ShiftHandoverEligibility): boolean {
  if (!shiftId) return false;
  if (capabilities.includes("reports.view")) return true;
  if (!capabilities.includes("sales_shift.operate") || !staffId) return false;
  return openerId === staffId || starterId === staffId || closerId === staffId;
}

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

export function startReconciliationAmountCommand(countedCashVnd: number): {
  counted_cash_vnd: number;
} {
  return { counted_cash_vnd: countedCashVnd };
}

export function startReconciliationCommand(counts: DenominationCounts): {
  counted_cash_vnd: number;
} {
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
export function closeShiftCommand(input: CloseShiftInput): CloseShiftPayload {
  return {
    final_cash_count_id: input.finalCashCountId,
    final_qr_observation_id: input.finalQrObservationId,
    discrepancies: input.discrepancies,
  };
}
