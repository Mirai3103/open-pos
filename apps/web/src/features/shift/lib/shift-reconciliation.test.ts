import { describe, expect, it } from "bun:test";
import { createRetryableRequestId } from "@/lib/command";
import {
  DIMENSION_LABELS,
  REASON_LABELS,
  applyCashCountModeChange,
  applyCashCountQuickFill,
  applyGuidedChange,
  buildCloseShiftPayload,
  calculateDenominationTotal,
  canPrintShiftHandover,
  cashCountAmountCommand,
  cashCountCommand,
  cashMovementCommand,
  clampQuickFillVnd,
  closeShiftCommand,
  computeCountedCash,
  createCashCountFormState,
  evaluateCloseReadiness,
  formatDenomination,
  getDefaultReasonForDimension,
  getReasonsForDimension,
  initialDiscrepancyReasons,
  narrowShift,
  openShiftCommand,
  parseWholeVnd,
  qrObservationCommand,
  qrObservationPrefill,
  reconciliationGuidance,
  startReconciliationAmountCommand,
  startReconciliationCommand,
  type ShiftReconciliation,
  type ShiftReconciliationPreviewEntry,
} from "./shift-reconciliation";

function cashCount(id: string, sequence: number, counted = 500_000) {
  return { id, sequence, counted_cash_vnd: counted };
}

function qrAttempt(id: string, sequence: number, received: number, refunded = 0) {
  return { id, sequence, observed_received_vnd: received, observed_refunded_vnd: refunded };
}

function dimension(
  dim: ShiftReconciliationPreviewEntry["dimension"],
  expected: number,
  observed: number | null,
  difference: number | null,
  recheckRequired = false,
): ShiftReconciliationPreviewEntry {
  return {
    dimension: dim,
    expected_vnd: expected,
    observed_vnd: observed,
    difference_vnd: difference,
    recheck_required: recheckRequired,
  };
}

function reconciliation(overrides: Partial<ShiftReconciliation> = {}): ShiftReconciliation {
  return {
    expected_cash_vnd: 500_000,
    expected_manual_qr_received_vnd: 100_000,
    manual_qr_refund_vnd: 0,
    opening_float_vnd: 200_000,
    pay_in_vnd: 50_000,
    pay_out_vnd: 10_000,
    started_at: "2026-12-30T02:00:00Z",
    starter: { id: "staff-1", display_name: "Lan", login_code: "LAN" },
    cash_counts: [cashCount("cc-1", 1, 500_000)],
    qr_observations: [qrAttempt("qr-1", 1, 100_000, 0)],
    preview: {
      can_close: true,
      dimensions: [
        dimension("CASH", 500_000, 500_000, 0),
        dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
        dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
      ],
    },
    ...overrides,
  };
}

function cashMismatch(sequence: number, attemptCount = sequence): ShiftReconciliation {
  const counts = Array.from({ length: attemptCount }, (_, index) =>
    cashCount(`cc-${index + 1}`, index + 1, 490_000),
  );
  return reconciliation({
    cash_counts: counts,
    preview: {
      can_close: false,
      dimensions: [
        dimension("CASH", 500_000, 490_000, -10_000, true),
        dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
        dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
      ],
    },
  });
}

function qrMismatch(refundedDifference = 0): ShiftReconciliation {
  return reconciliation({
    qr_observations: [qrAttempt("qr-1", 1, 90_000, 10_000)],
    preview: {
      can_close: false,
      dimensions: [
        dimension("CASH", 500_000, 500_000, 0),
        dimension("MANUAL_QR_RECEIVED", 100_000, 90_000, -10_000, true),
        dimension(
          "MANUAL_QR_REFUNDED",
          0,
          refundedDifference === 0 ? 0 : 10_000,
          refundedDifference,
          refundedDifference !== 0,
        ),
      ],
    },
  });
}

describe("narrowShift", () => {
  it("returns null for null, undefined, and non-object payloads", () => {
    expect(narrowShift(null)).toBeNull();
    expect(narrowShift(undefined)).toBeNull();
    expect(narrowShift("OPEN")).toBeNull();
    expect(narrowShift(42)).toBeNull();
    expect(narrowShift([])).toBeNull();
  });

  it("returns null for unknown state, missing id, or missing closing reconciliation", () => {
    expect(narrowShift({ id: "shift-1", state: "CLOSED" })).toBeNull();
    expect(narrowShift({ id: "", state: "OPEN" })).toBeNull();
    expect(narrowShift({ state: "OPEN" })).toBeNull();
    expect(narrowShift({ id: "shift-1", state: "CLOSING" })).toBeNull();
    expect(narrowShift({ id: "shift-1", state: "CLOSING", reconciliation: "nope" })).toBeNull();
  });

  it("narrows OPEN metadata and ignores extra fields", () => {
    const result = narrowShift({
      id: "shift-1",
      state: "OPEN",
      opened_at: "2026-12-30T01:00:00Z",
      opener: { id: "staff-1", display_name: "Lan", login_code: "LAN", secret: "hidden" },
      expected_cash_vnd: 999_000,
    });

    expect(result).toEqual({
      id: "shift-1",
      state: "OPEN",
      opened_at: "2026-12-30T01:00:00Z",
      opener: { id: "staff-1", display_name: "Lan", login_code: "LAN" },
    });
  });

  it("narrows CLOSING reconciliation and drops malformed nested entries", () => {
    const result = narrowShift({
      id: "shift-2",
      state: "CLOSING",
      opened_at: "2026-12-30T01:00:00Z",
      opener: { id: "staff-1", display_name: "Lan", login_code: "LAN" },
      reconciliation: {
        started_at: "2026-12-30T02:00:00Z",
        starter: { id: "staff-2", display_name: "Minh", login_code: "MINH" },
        opening_float_vnd: 200_000,
        pay_in_vnd: 50_000,
        pay_out_vnd: 10_000,
        expected_cash_vnd: 500_000,
        expected_manual_qr_received_vnd: 100_000,
        manual_qr_refund_vnd: 0,
        cash_counts: [
          { id: "cc-1", sequence: 1, counted_cash_vnd: 490_000 },
          { sequence: 2 },
          "junk",
        ],
        qr_observations: [
          { id: "qr-1", sequence: 1, observed_received_vnd: 100_000, observed_refunded_vnd: 0 },
          { id: "" },
        ],
        preview: {
          can_close: false,
          dimensions: [
            {
              dimension: "CASH",
              expected_vnd: 500_000,
              observed_vnd: 490_000,
              difference_vnd: -10_000,
              recheck_required: true,
            },
            { dimension: "BOGUS", expected_vnd: 1, observed_vnd: 1, difference_vnd: 0 },
            "junk",
          ],
        },
      },
    });

    expect(result).not.toBeNull();
    if (!result || result.state !== "CLOSING") throw new Error("expected a closing shift");
    expect(result.id).toBe("shift-2");
    expect(result.opener).toEqual({ id: "staff-1", display_name: "Lan", login_code: "LAN" });
    expect(result.reconciliation.expected_cash_vnd).toBe(500_000);
    expect(result.reconciliation.cash_counts).toHaveLength(1);
    expect(result.reconciliation.cash_counts?.[0]).toMatchObject({
      id: "cc-1",
      sequence: 1,
      counted_cash_vnd: 490_000,
    });
    expect(result.reconciliation.qr_observations).toHaveLength(1);
    expect(result.reconciliation.qr_observations?.[0]).toMatchObject({
      id: "qr-1",
      sequence: 1,
      observed_received_vnd: 100_000,
    });
    expect(result.reconciliation.preview?.dimensions).toHaveLength(1);
    expect(result.reconciliation.preview?.dimensions?.[0]).toEqual({
      dimension: "CASH",
      expected_vnd: 500_000,
      observed_vnd: 490_000,
      difference_vnd: -10_000,
      recheck_required: true,
    });
  });
});

describe("safe whole-VND parsing", () => {
  it("parses exact whole VND integers including non-1,000 multiples", () => {
    expect(parseWholeVnd("1330500")).toBe(1_330_500);
    expect(parseWholeVnd("1.330.500")).toBe(1_330_500);
    expect(parseWholeVnd("")).toBe(0);
    expect(parseWholeVnd("abc")).toBe(0);
  });

  it("rejects unsafe integers instead of approximating them", () => {
    expect(parseWholeVnd("9007199254740993")).toBe(0);
    expect(parseWholeVnd("999999999999999999999999")).toBe(0);
  });

  it("clamps quick-fill values to non-negative finite whole-VND strings", () => {
    expect(clampQuickFillVnd(-50_000)).toBe("0");
    expect(clampQuickFillVnd(-0)).toBe("0");
    expect(clampQuickFillVnd(Number.NaN)).toBe("0");
    expect(clampQuickFillVnd(Number.POSITIVE_INFINITY)).toBe("0");
    expect(clampQuickFillVnd(Number.NEGATIVE_INFINITY)).toBe("0");
    expect(clampQuickFillVnd(null)).toBe("0");
    expect(clampQuickFillVnd(undefined)).toBe("0");
    expect(clampQuickFillVnd(250_000.9)).toBe("250000");
    expect(clampQuickFillVnd(400_000)).toBe("400000");
  });
});

describe("denomination utilities", () => {
  it("calculates total from count mapping correctly", () => {
    expect(
      calculateDenominationTotal({
        500_000: 2,
        100_000: 3,
        50_000: 1,
        1_000: 5,
      }),
    ).toBe(1_355_000);
  });

  it("ignores negative counts", () => {
    expect(calculateDenominationTotal({ 500_000: -1, 200_000: 1 })).toBe(200_000);
  });

  it("formats denominations cleanly", () => {
    expect(formatDenomination(500_000)).toBe("500.000 đ");
    expect(formatDenomination(20_000)).toBe("20.000 đ");
  });
});

describe("cash count entry state transitions", () => {
  it("initializes in quick mode when guided and denomination mode when blind", () => {
    expect(createCashCountFormState(true).countMode).toBe("quick");
    expect(createCashCountFormState(false).countMode).toBe("denomination");
  });

  it("preserves in-progress denomination counts when blind_shift_count toggles OFF (false -> true)", () => {
    const midCount = {
      ...createCashCountFormState(false),
      counts: { 500_000: 2, 100_000: 1 },
      countsDirty: true,
    };

    const afterFlip = applyGuidedChange(midCount, true);
    expect(afterFlip).toBe(midCount);
    expect(afterFlip.countMode).toBe("denomination");
    expect(afterFlip.counts).toEqual({ 500_000: 2, 100_000: 1 });
    expect(computeCountedCash(afterFlip, true)).toEqual({
      effectiveMode: "denomination",
      countedCash: 1_100_000,
    });
  });

  it("clears only guided fields and preserves denomination counts when blind_shift_count toggles ON (true -> false)", () => {
    const guidedState = {
      countMode: "quick" as const,
      quickTotalInput: "1330500",
      counts: { 200_000: 3 },
      countsDirty: true,
      error: "Lỗi cũ",
    };

    const afterFlip = applyGuidedChange(guidedState, false);
    expect(afterFlip).toEqual({
      countMode: "denomination",
      quickTotalInput: "",
      counts: { 200_000: 3 },
      countsDirty: false,
      error: null,
    });
    expect(computeCountedCash(afterFlip, false)).toEqual({
      effectiveMode: "denomination",
      countedCash: 600_000,
    });
  });

  it("preserves quick-total value when toggling to denomination without editing counts, and syncs when edited", () => {
    const filled = applyCashCountQuickFill(createCashCountFormState(true), 1_330_500);
    expect(filled.quickTotalInput).toBe("1330500");

    const toDenom = applyCashCountModeChange(filled, "quick", "denomination");
    const backUnchanged = applyCashCountModeChange(toDenom, "denomination", "quick");
    expect(backUnchanged.quickTotalInput).toBe("1330500");

    const editedDenom = { ...toDenom, counts: { 500_000: 2 }, countsDirty: true };
    const backSynced = applyCashCountModeChange(editedDenom, "denomination", "quick");
    expect(backSynced.quickTotalInput).toBe("1000000");
    expect(backSynced.countsDirty).toBe(false);
  });

  it("clamps negative, non-finite, and fractional quick-fill expected cash values without sign-flipping", () => {
    const base = createCashCountFormState(true);

    const negFilled = applyCashCountQuickFill(base, -50_000);
    expect(negFilled.quickTotalInput).toBe("0");
    expect(computeCountedCash(negFilled, true).countedCash).toBe(0);

    expect(applyCashCountQuickFill(base, Number.NaN).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, Number.POSITIVE_INFINITY).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, Number.NEGATIVE_INFINITY).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, -0).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, 123_456.9).quickTotalInput).toBe("123456");
  });
});

describe("discrepancy catalogue", () => {
  it("translates dimensions and reasons to Vietnamese", () => {
    expect(DIMENSION_LABELS).toEqual({
      CASH: "Tiền mặt",
      MANUAL_QR_RECEIVED: "VietQR Đã Nhận",
      MANUAL_QR_REFUNDED: "VietQR Hoàn Tiền",
    });
    expect(REASON_LABELS).toEqual({
      CASH_COUNT_DIFFERENCE: "Chênh lệch tiền mặt kiểm đếm",
      QR_OBSERVATION_DIFFERENCE: "Chênh lệch đối soát VietQR",
      UNEXPLAINED: "Chưa rõ nguyên nhân",
      OTHER: "Lý do khác (cần ghi chú)",
    });
  });

  it("returns allowed reasons for dimensions according to domain rules", () => {
    expect(getReasonsForDimension("CASH")).toEqual([
      "CASH_COUNT_DIFFERENCE",
      "UNEXPLAINED",
      "OTHER",
    ]);
    expect(getReasonsForDimension("MANUAL_QR_RECEIVED")).toEqual([
      "QR_OBSERVATION_DIFFERENCE",
      "UNEXPLAINED",
      "OTHER",
    ]);
    expect(getReasonsForDimension("MANUAL_QR_REFUNDED")).toEqual([
      "QR_OBSERVATION_DIFFERENCE",
      "UNEXPLAINED",
      "OTHER",
    ]);
  });

  it("returns appropriate default reasons per dimension", () => {
    expect(getDefaultReasonForDimension("CASH")).toBe("CASH_COUNT_DIFFERENCE");
    expect(getDefaultReasonForDimension("MANUAL_QR_RECEIVED")).toBe("QR_OBSERVATION_DIFFERENCE");
    expect(getDefaultReasonForDimension("MANUAL_QR_REFUNDED")).toBe("QR_OBSERVATION_DIFFERENCE");
  });

  it("builds initial reasons from nonzero dimensions", () => {
    const readiness = evaluateCloseReadiness(
      reconciliation({
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 490_000, -10_000),
            dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
            dimension("MANUAL_QR_REFUNDED", 0, 5_000, 5_000),
          ],
        },
      }),
    );
    expect(initialDiscrepancyReasons(readiness.nonZeroDimensions)).toEqual({
      CASH: "CASH_COUNT_DIFFERENCE",
      MANUAL_QR_REFUNDED: "QR_OBSERVATION_DIFFERENCE",
    });
  });
});

describe("evaluateCloseReadiness", () => {
  it("blocks close when the cash count is missing", () => {
    const readiness = evaluateCloseReadiness(
      reconciliation({
        cash_counts: [],
        qr_observations: [qrAttempt("qr-1", 1, 100_000)],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, null, null),
            dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
            dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
          ],
        },
      }),
    );

    expect(readiness.missingCashCount).toBe(true);
    expect(readiness.missingQrObservation).toBe(false);
    expect(readiness.needsCashRecount).toBe(false);
    expect(readiness.needsQrRecheck).toBe(false);
    expect(readiness.canProceed).toBe(false);
    expect(readiness.hasDiscrepancy).toBe(false);
    expect(readiness.nonZeroDimensions).toEqual([]);
  });

  it("blocks close when the QR observation is missing", () => {
    const readiness = evaluateCloseReadiness(
      reconciliation({
        cash_counts: [cashCount("cc-1", 1, 500_000)],
        qr_observations: [],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 500_000, 0),
            dimension("MANUAL_QR_RECEIVED", 100_000, null, null),
            dimension("MANUAL_QR_REFUNDED", 0, null, null),
          ],
        },
      }),
    );

    expect(readiness.missingCashCount).toBe(false);
    expect(readiness.missingQrObservation).toBe(true);
    expect(readiness.needsCashRecount).toBe(false);
    expect(readiness.needsQrRecheck).toBe(false);
    expect(readiness.canProceed).toBe(false);
  });

  it("allows proceed on an exact match without discrepancy", () => {
    const readiness = evaluateCloseReadiness(reconciliation());

    expect(readiness.missingCashCount).toBe(false);
    expect(readiness.missingQrObservation).toBe(false);
    expect(readiness.needsCashRecount).toBe(false);
    expect(readiness.needsQrRecheck).toBe(false);
    expect(readiness.canProceed).toBe(true);
    expect(readiness.hasDiscrepancy).toBe(false);
    expect(readiness.nonZeroDimensions).toEqual([]);
    expect(readiness.latestCashCount?.id).toBe("cc-1");
    expect(readiness.latestQrObservation?.id).toBe("qr-1");
  });

  it("requires a cash recount at sequence 1 and allows sequence 2", () => {
    const first = evaluateCloseReadiness(cashMismatch(1));
    expect(first.needsCashRecount).toBe(true);
    expect(first.needsQrRecheck).toBe(false);
    expect(first.canProceed).toBe(false);
    expect(first.hasDiscrepancy).toBe(true);
    expect(first.hasCashDiscrepancy).toBe(true);
    expect(first.hasQrDiscrepancy).toBe(false);
    expect(first.nonZeroDimensions.map((d) => d.dimension)).toEqual(["CASH"]);

    const second = evaluateCloseReadiness(cashMismatch(2, 2));
    expect(second.needsCashRecount).toBe(false);
    expect(second.needsQrRecheck).toBe(false);
    expect(second.canProceed).toBe(true);
    expect(second.hasDiscrepancy).toBe(true);
    expect(second.latestCashCount?.id).toBe("cc-2");
  });

  it("requires a QR recheck at sequence 1 and allows sequence 2", () => {
    const first = evaluateCloseReadiness(qrMismatch());
    expect(first.needsCashRecount).toBe(false);
    expect(first.needsQrRecheck).toBe(true);
    expect(first.canProceed).toBe(false);
    expect(first.hasDiscrepancy).toBe(true);
    expect(first.hasQrDiscrepancy).toBe(true);

    const second = evaluateCloseReadiness({
      ...qrMismatch(),
      qr_observations: [qrAttempt("qr-1", 1, 90_000, 0), qrAttempt("qr-2", 2, 90_000, 0)],
    });
    expect(second.needsQrRecheck).toBe(false);
    expect(second.canProceed).toBe(true);
    expect(second.latestQrObservation?.id).toBe("qr-2");
  });

  it("treats a refunded-only QR mismatch as a QR recheck", () => {
    const readiness = evaluateCloseReadiness(qrMismatch(10_000));
    expect(readiness.hasCashDiscrepancy).toBe(false);
    expect(readiness.hasQrDiscrepancy).toBe(true);
    expect(readiness.needsQrRecheck).toBe(true);
    expect(readiness.canProceed).toBe(false);
  });

  it("uses latest sequence, not recheck_required or array length alone", () => {
    const staleSequence = evaluateCloseReadiness({
      ...cashMismatch(1),
      cash_counts: [cashCount("cc-1", 1, 490_000), cashCount("cc-2", 1, 490_000)],
    });
    expect(staleSequence.needsCashRecount).toBe(true);
    expect(staleSequence.canProceed).toBe(false);
  });

  it("derives only dimensions with a nonzero difference", () => {
    const readiness = evaluateCloseReadiness(
      reconciliation({
        cash_counts: [cashCount("cc-1", 1, 500_000), cashCount("cc-2", 2, 490_000)],
        qr_observations: [qrAttempt("qr-1", 1, 100_000), qrAttempt("qr-2", 2, 80_000)],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 490_000, -10_000, true),
            dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
            dimension("MANUAL_QR_REFUNDED", 0, null, null),
          ],
        },
      }),
    );
    expect(readiness.nonZeroDimensions.map((d) => d.dimension)).toEqual(["CASH"]);
    expect(readiness.canProceed).toBe(true);
  });
});

describe("buildCloseShiftPayload", () => {
  it("blocks in the existing validation order", () => {
    expect(buildCloseShiftPayload(reconciliation({ cash_counts: [] }))).toEqual({
      ok: false,
      error: { kind: "missingCashCount" },
    });

    expect(buildCloseShiftPayload(reconciliation({ qr_observations: [] }))).toEqual({
      ok: false,
      error: { kind: "missingQrObservation" },
    });

    expect(buildCloseShiftPayload(cashMismatch(1))).toEqual({
      ok: false,
      error: { kind: "cashRecountRequired" },
    });

    expect(buildCloseShiftPayload(qrMismatch())).toEqual({
      ok: false,
      error: { kind: "qrRecheckRequired" },
    });
  });

  it("returns the payload with latest attempt ids and default reasons", () => {
    const result = buildCloseShiftPayload(
      reconciliation({
        cash_counts: [cashCount("cc-1", 1, 490_000), cashCount("cc-2", 2, 490_000)],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 490_000, -10_000, true),
            dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
            dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
          ],
        },
      }),
      {},
      { CASH: "stale note" },
    );

    expect(result).toEqual({
      ok: true,
      payload: {
        final_cash_count_id: "cc-2",
        final_qr_observation_id: "qr-1",
        discrepancies: [
          {
            dimension: "CASH",
            reason: "CASH_COUNT_DIFFERENCE",
            note: undefined,
          },
        ],
      },
    });
    if (!result.ok) throw new Error("expected a valid payload");
    expect(Object.keys(result.payload).sort()).toEqual([
      "discrepancies",
      "final_cash_count_id",
      "final_qr_observation_id",
    ]);
  });

  it("requires a trimmed non-blank OTHER note and reports its dimension", () => {
    const base = cashMismatch(2, 2);

    expect(
      buildCloseShiftPayload(base, { CASH: "OTHER" }, { CASH: "   " }),
    ).toEqual({ ok: false, error: { kind: "noteRequired", dimension: "CASH" } });

    expect(buildCloseShiftPayload(base, { CASH: "OTHER" }, {})).toEqual({
      ok: false,
      error: { kind: "noteRequired", dimension: "CASH" },
    });

    const valid = buildCloseShiftPayload(base, { CASH: "OTHER" }, { CASH: "  Trả nhầm tiền thối  " });
    expect(valid).toEqual({
      ok: true,
      payload: {
        final_cash_count_id: "cc-2",
        final_qr_observation_id: "qr-1",
        discrepancies: [{ dimension: "CASH", reason: "OTHER", note: "Trả nhầm tiền thối" }],
      },
    });
  });

  it("strips notes for every non-OTHER reason", () => {
    const result = buildCloseShiftPayload(
      reconciliation({
        cash_counts: [cashCount("cc-1", 1, 490_000), cashCount("cc-2", 2, 490_000)],
        qr_observations: [qrAttempt("qr-1", 1, 90_000), qrAttempt("qr-2", 2, 90_000)],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 490_000, -10_000, true),
            dimension("MANUAL_QR_RECEIVED", 100_000, 90_000, -10_000, true),
            dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
          ],
        },
      }),
      { CASH: "UNEXPLAINED", MANUAL_QR_RECEIVED: "QR_OBSERVATION_DIFFERENCE" },
      { CASH: "do not send", MANUAL_QR_RECEIVED: "also not sent" },
    );

    if (!result.ok) throw new Error("expected a valid payload");
    expect(result.payload.discrepancies).toEqual([
      { dimension: "CASH", reason: "UNEXPLAINED", note: undefined },
      { dimension: "MANUAL_QR_RECEIVED", reason: "QR_OBSERVATION_DIFFERENCE", note: undefined },
    ]);
  });
});

describe("reconciliation guidance and QR prefill", () => {
  it("fails closed to guided=false with no expected figures when blind count is on", () => {
    expect(reconciliationGuidance(true, reconciliation())).toEqual({
      guided: false,
      expectedCashVnd: null,
      expectedQrReceivedVnd: null,
      expectedQrRefundedVnd: null,
    });
  });

  it("returns guided expected figures when blind count is off", () => {
    expect(reconciliationGuidance(false, reconciliation())).toEqual({
      guided: true,
      expectedCashVnd: 500_000,
      expectedQrReceivedVnd: 100_000,
      expectedQrRefundedVnd: 0,
    });

    expect(
      reconciliationGuidance(
        false,
        reconciliation({
          expected_cash_vnd: undefined,
          expected_manual_qr_received_vnd: undefined,
          manual_qr_refund_vnd: undefined,
        }),
      ),
    ).toEqual({
      guided: true,
      expectedCashVnd: null,
      expectedQrReceivedVnd: null,
      expectedQrRefundedVnd: null,
    });
  });

  it("prefers dimension observed values for QR prefill, then latest observation, then zero", () => {
    expect(
      qrObservationPrefill(
        reconciliation({
          qr_observations: [qrAttempt("qr-1", 1, 80_000, 3_000)],
          preview: {
            can_close: true,
            dimensions: [
              dimension("CASH", 500_000, 500_000, 0),
              dimension("MANUAL_QR_RECEIVED", 100_000, 90_000, -10_000),
              dimension("MANUAL_QR_REFUNDED", 0, 5_000, 5_000),
            ],
          },
        }),
      ),
    ).toEqual({ received: 90_000, refunded: 5_000 });

    expect(
      qrObservationPrefill(
        reconciliation({
          qr_observations: [qrAttempt("qr-1", 1, 80_000, 3_000)],
          preview: {
            can_close: true,
            dimensions: [
              dimension("CASH", 500_000, 500_000, 0),
              dimension("MANUAL_QR_RECEIVED", 100_000, null, null),
              { dimension: "MANUAL_QR_REFUNDED", expected_vnd: 0, difference_vnd: null },
            ],
          },
        }),
      ),
    ).toEqual({ received: 80_000, refunded: 3_000 });

    expect(
      qrObservationPrefill(
        reconciliation({
          qr_observations: [],
          preview: { can_close: false, dimensions: [] },
        }),
      ),
    ).toEqual({ received: 0, refunded: 0 });
  });

  it("keeps a dimension's zero observed value instead of falling back", () => {
    expect(
      qrObservationPrefill(
        reconciliation({
          qr_observations: [qrAttempt("qr-1", 1, 80_000, 3_000)],
          preview: {
            can_close: true,
            dimensions: [
              dimension("CASH", 500_000, 500_000, 0),
              dimension("MANUAL_QR_RECEIVED", 0, 0, 0),
              dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
            ],
          },
        }),
      ),
    ).toEqual({ received: 0, refunded: 0 });
  });
});

describe("canPrintShiftHandover", () => {
  const base = {
    shiftId: "shift-1",
    capabilities: [] as string[],
    staffId: null as string | null,
  };

  it("allows a Manager with reports.view regardless of ownership", () => {
    expect(
      canPrintShiftHandover({
        ...base,
        capabilities: ["reports.view"],
        staffId: "manager-1",
        openerId: "staff-1",
        starterId: "staff-2",
      }),
    ).toBe(true);
  });

  it("allows a Cashier who opened, started, or closed the shift", () => {
    const cashier = { ...base, capabilities: ["sales_shift.operate"], staffId: "staff-1" };
    expect(canPrintShiftHandover({ ...cashier, openerId: "staff-1" })).toBe(true);
    expect(canPrintShiftHandover({ ...cashier, starterId: "staff-1" })).toBe(true);
    expect(canPrintShiftHandover({ ...cashier, closerId: "staff-1" })).toBe(true);
  });

  it("denies another Cashier or missing capability/identity/shift id", () => {
    expect(
      canPrintShiftHandover({
        ...base,
        capabilities: ["sales_shift.operate"],
        staffId: "staff-2",
        openerId: "staff-1",
        starterId: "staff-3",
        closerId: "staff-4",
      }),
    ).toBe(false);

    expect(
      canPrintShiftHandover({ ...base, capabilities: [], staffId: "staff-1", openerId: "staff-1" }),
    ).toBe(false);

    expect(
      canPrintShiftHandover({
        ...base,
        capabilities: ["sales_shift.operate"],
        staffId: null,
        openerId: undefined,
      }),
    ).toBe(false);

    expect(
      canPrintShiftHandover({
        ...base,
        shiftId: "",
        capabilities: ["reports.view"],
      }),
    ).toBe(false);
  });
});

function counterIds() {
  let n = 0;
  return createRetryableRequestId(() => `id-${++n}`);
}

describe("shift retry reuses the request id", () => {
  it("cash count: same counts keep the id, a changed denomination gets a new one", () => {
    const ids = counterIds();
    const first = ids.idFor(cashCountCommand({ 500_000: 2, 100_000: 1 }));
    expect(ids.idFor(cashCountCommand({ 500_000: 2, 100_000: 1 }))).toBe(first);
    expect(ids.idFor(cashCountCommand({ 500_000: 2, 100_000: 2 }))).not.toBe(first);
  });

  it("cash count: the payload is the denomination total", () => {
    expect(cashCountCommand({ 500_000: 2, 100_000: 1 })).toEqual({ counted_cash_vnd: 1_100_000 });
  });

  it("cash count amount: preserves exact integer VND including non-1,000 multiples", () => {
    expect(cashCountAmountCommand(1_330_500)).toEqual({ counted_cash_vnd: 1_330_500 });
    const ids = counterIds();
    const first = ids.idFor(cashCountAmountCommand(1_330_500));
    expect(ids.idFor(cashCountAmountCommand(1_330_500))).toBe(first);
    expect(ids.idFor(cashCountAmountCommand(1_330_000))).not.toBe(first);
  });

  it("cash count: a new id after reset, even for an identical count", () => {
    const ids = counterIds();
    const first = ids.idFor(cashCountCommand({ 50_000: 1 }));
    ids.reset();
    expect(ids.idFor(cashCountCommand({ 50_000: 1 }))).not.toBe(first);
  });

  it("cash movement: same payload keeps the id; amount, method, reason, note or approver change it", () => {
    const base = {
      method: "PAY_IN" as const,
      amountVnd: 100_000,
      reason: "SAFE_DROP" as const,
      note: "",
      approverLoginCode: "MGR1",
    };
    const ids = counterIds();
    const first = ids.idFor(cashMovementCommand(base));
    expect(ids.idFor(cashMovementCommand({ ...base }))).toBe(first);
    expect(ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000 }))).not.toBe(first);
    const second = ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000 }));
    expect(
      ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000, method: "PAY_OUT" })),
    ).not.toBe(second);
    const third = ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000, method: "PAY_OUT" }));
    expect(
      ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000, method: "PAY_OUT", reason: "OTHER" })),
    ).not.toBe(third);
    const fourth = ids.idFor(cashMovementCommand({ ...base, reason: "OTHER", note: "x" }));
    expect(ids.idFor(cashMovementCommand({ ...base, reason: "OTHER", note: "y" }))).not.toBe(fourth);
    const fifth = ids.idFor(cashMovementCommand(base));
    expect(ids.idFor(cashMovementCommand({ ...base, approverLoginCode: "MGR2" }))).not.toBe(fifth);
  });

  it("cash movement: the payload never carries the Manager PIN, and a blank note is dropped", () => {
    const command = cashMovementCommand({
      method: "PAY_OUT",
      amountVnd: 50_000,
      reason: "SAFE_DROP",
      note: "   ",
      approverLoginCode: "MGR1",
    });
    expect(command).toEqual({
      method: "PAY_OUT",
      amount_vnd: 50_000,
      reason: "SAFE_DROP",
      note: undefined,
      approver_login_code: "MGR1",
    });
    expect(Object.keys(command)).not.toContain("manager_pin");
  });

  it("cash movement: a note differing only by surrounding spaces is the same payload", () => {
    const base = {
      method: "PAY_IN" as const,
      amountVnd: 1,
      reason: "OTHER" as const,
      approverLoginCode: "M",
    };
    const ids = counterIds();
    const first = ids.idFor(cashMovementCommand({ ...base, note: "lý do" }));
    expect(ids.idFor(cashMovementCommand({ ...base, note: "  lý do " }))).toBe(first);
  });

  it("open shift: same float keeps the id, a different float changes it", () => {
    const ids = counterIds();
    const first = ids.idFor(openShiftCommand(1_000_000));
    expect(ids.idFor(openShiftCommand(1_000_000))).toBe(first);
    expect(ids.idFor(openShiftCommand(2_000_000))).not.toBe(first);
  });

  it("qr observation: either amount changing gives a new id", () => {
    const ids = counterIds();
    const first = ids.idFor(qrObservationCommand(10_000, 0));
    expect(ids.idFor(qrObservationCommand(10_000, 0))).toBe(first);
    expect(ids.idFor(qrObservationCommand(10_000, 5_000))).not.toBe(first);
    const second = ids.idFor(qrObservationCommand(10_000, 5_000));
    expect(ids.idFor(qrObservationCommand(12_000, 5_000))).not.toBe(second);
  });

  it("start reconciliation: same counts keep the id, a changed denomination gets a new one", () => {
    const ids = counterIds();
    const first = ids.idFor(startReconciliationCommand({ 200_000: 3 }));
    expect(ids.idFor(startReconciliationCommand({ 200_000: 3 }))).toBe(first);
    expect(ids.idFor(startReconciliationCommand({ 200_000: 4 }))).not.toBe(first);
  });

  it("start reconciliation amount: preserves exact integer VND including non-1,000 multiples", () => {
    expect(startReconciliationAmountCommand(1_330_500)).toEqual({ counted_cash_vnd: 1_330_500 });
    const ids = counterIds();
    const first = ids.idFor(startReconciliationAmountCommand(1_330_500));
    expect(ids.idFor(startReconciliationAmountCommand(1_330_500))).toBe(first);
    expect(ids.idFor(startReconciliationAmountCommand(1_331_000))).not.toBe(first);
  });

  it("close shift: same evidence and discrepancies keep the id; evidence or a reason change it", () => {
    const base = {
      finalCashCountId: "cc-2",
      finalQrObservationId: "qr-2",
      discrepancies: [
        {
          dimension: "CASH" as const,
          reason: "CASH_COUNT_DIFFERENCE" as const,
          note: undefined,
        },
      ],
    };
    const ids = counterIds();
    const first = ids.idFor(closeShiftCommand(base));
    expect(ids.idFor(closeShiftCommand({ ...base, discrepancies: [...base.discrepancies] }))).toBe(first);
    expect(ids.idFor(closeShiftCommand({ ...base, finalCashCountId: "cc-3" }))).not.toBe(first);
    const second = ids.idFor(closeShiftCommand({ ...base, finalCashCountId: "cc-3" }));
    expect(
      ids.idFor(
        closeShiftCommand({
          ...base,
          finalCashCountId: "cc-3",
          discrepancies: [{ dimension: "CASH", reason: "OTHER", note: "n" }],
        }),
      ),
    ).not.toBe(second);
  });

  it("close shift: the approver is not part of the payload", () => {
    const command = closeShiftCommand({
      finalCashCountId: "a",
      finalQrObservationId: "b",
      discrepancies: [],
    });
    expect(Object.keys(command).sort()).toEqual([
      "discrepancies",
      "final_cash_count_id",
      "final_qr_observation_id",
    ]);
  });
});
