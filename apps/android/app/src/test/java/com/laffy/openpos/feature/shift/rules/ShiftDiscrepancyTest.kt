package com.laffy.openpos.feature.shift.rules

import com.laffy.openpos.core.network.CashCountAttempt
import com.laffy.openpos.core.network.QrObservationAttempt
import com.laffy.openpos.core.network.ReconciliationDimension
import com.laffy.openpos.core.network.ReconciliationPreview
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import com.laffy.openpos.core.network.ShiftReconciliation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ShiftDiscrepancyTest {
    @Test
    fun allowedAndDefaultReasonsMatchDimensionCatalog() {
        assertEquals(
            listOf(
                DiscrepancyReason.CASH_COUNT_DIFFERENCE,
                DiscrepancyReason.UNEXPLAINED,
                DiscrepancyReason.OTHER,
            ),
            allowedReasonsForDimension(DiscrepancyDimension.CASH),
        )
        assertEquals(
            DiscrepancyReason.CASH_COUNT_DIFFERENCE,
            defaultReasonForDimension(DiscrepancyDimension.CASH),
        )

        listOf(
            DiscrepancyDimension.MANUAL_QR_RECEIVED,
            DiscrepancyDimension.MANUAL_QR_REFUNDED,
        ).forEach { qrDim ->
            assertEquals(
                listOf(
                    DiscrepancyReason.QR_OBSERVATION_DIFFERENCE,
                    DiscrepancyReason.UNEXPLAINED,
                    DiscrepancyReason.OTHER,
                ),
                allowedReasonsForDimension(qrDim),
            )
            assertEquals(
                DiscrepancyReason.QR_OBSERVATION_DIFFERENCE,
                defaultReasonForDimension(qrDim),
            )
        }
    }

    @Test
    fun evaluateCloseReadinessMissingQrObservationBlocksClose() {
        val recon = reconciliation(
            cashCounts = listOf(cashAttempt(1, 500_000L)),
            qrObservations = emptyList(),
            dimensions = listOf(
                dim("CASH", 500_000L, 500_000L, 0L),
                dim("MANUAL_QR_RECEIVED", 100_000L, null, null),
                dim("MANUAL_QR_REFUNDED", 0L, null, null),
            ),
        )

        val readiness = evaluateCloseReadiness(recon)

        assertFalse(readiness.missingCashCount)
        assertTrue(readiness.missingQrObservation)
        assertFalse(readiness.needsCashRecount)
        assertFalse(readiness.needsQrRecheck)
        assertFalse(readiness.canProceed)
        assertFalse(readiness.hasDiscrepancy)
    }

    @Test
    fun evaluateCloseReadinessMissingCashCountBlocksClose() {
        val recon = reconciliation(
            cashCounts = emptyList(),
            qrObservations = listOf(qrAttempt(1, 100_000L, 0L)),
            dimensions = listOf(
                dim("CASH", 500_000L, null, null),
                dim("MANUAL_QR_RECEIVED", 100_000L, 100_000L, 0L),
                dim("MANUAL_QR_REFUNDED", 0L, 0L, 0L),
            ),
        )

        val readiness = evaluateCloseReadiness(recon)

        assertTrue(readiness.missingCashCount)
        assertFalse(readiness.missingQrObservation)
        assertFalse(readiness.canProceed)
    }

    @Test
    fun evaluateCloseReadinessExactMatchAllowsProceedWithoutDiscrepancy() {
        val recon = reconciliation(
            cashCounts = listOf(cashAttempt(1, 500_000L)),
            qrObservations = listOf(qrAttempt(1, 100_000L, 0L)),
            dimensions = listOf(
                dim("CASH", 500_000L, 500_000L, 0L),
                dim("MANUAL_QR_RECEIVED", 100_000L, 100_000L, 0L),
                dim("MANUAL_QR_REFUNDED", 0L, 0L, 0L),
            ),
        )

        val readiness = evaluateCloseReadiness(recon)

        assertFalse(readiness.missingCashCount)
        assertFalse(readiness.missingQrObservation)
        assertFalse(readiness.needsCashRecount)
        assertFalse(readiness.needsQrRecheck)
        assertTrue(readiness.nonZeroDimensions.isEmpty())
        assertTrue(readiness.canProceed)
        assertFalse(readiness.hasDiscrepancy)
    }

    @Test
    fun evaluateCloseReadinessCashMismatchSequence1NeedsRecountAndSequence2Proceeds() {
        val cashSeq1 = reconciliation(
            cashCounts = listOf(cashAttempt(1, 490_000L)),
            qrObservations = listOf(qrAttempt(1, 100_000L, 0L)),
            dimensions = listOf(
                dim("CASH", 500_000L, 490_000L, -10_000L),
                dim("MANUAL_QR_RECEIVED", 100_000L, 100_000L, 0L),
                dim("MANUAL_QR_REFUNDED", 0L, 0L, 0L),
            ),
        )

        val seq1Readiness = evaluateCloseReadiness(cashSeq1)
        assertTrue(seq1Readiness.needsCashRecount)
        assertFalse(seq1Readiness.needsQrRecheck)
        assertFalse(seq1Readiness.canProceed)
        assertTrue(seq1Readiness.hasDiscrepancy)
        assertEquals(listOf("CASH"), seq1Readiness.nonZeroDimensions.map { it.dimension })

        val cashSeq2 = cashSeq1.copy(
            cashCounts = listOf(cashAttempt(1, 490_000L), cashAttempt(2, 490_000L)),
        )
        val seq2Readiness = evaluateCloseReadiness(cashSeq2)
        assertFalse(seq2Readiness.needsCashRecount)
        assertFalse(seq2Readiness.needsQrRecheck)
        assertTrue(seq2Readiness.canProceed)
        assertTrue(seq2Readiness.hasDiscrepancy)
    }

    @Test
    fun evaluateCloseReadinessQrMismatchSequence1NeedsRecheckAndSequence2Proceeds() {
        val qrSeq1 = reconciliation(
            cashCounts = listOf(cashAttempt(1, 500_000L)),
            qrObservations = listOf(qrAttempt(1, 90_000L, 0L)),
            dimensions = listOf(
                dim("CASH", 500_000L, 500_000L, 0L),
                dim("MANUAL_QR_RECEIVED", 100_000L, 90_000L, -10_000L),
                dim("MANUAL_QR_REFUNDED", 0L, 0L, 0L),
            ),
        )

        val seq1Readiness = evaluateCloseReadiness(qrSeq1)
        assertFalse(seq1Readiness.needsCashRecount)
        assertTrue(seq1Readiness.needsQrRecheck)
        assertFalse(seq1Readiness.canProceed)
        assertTrue(seq1Readiness.hasDiscrepancy)

        val qrSeq2 = qrSeq1.copy(
            qrObservations = listOf(qrAttempt(1, 90_000L, 0L), qrAttempt(2, 90_000L, 0L)),
        )
        val seq2Readiness = evaluateCloseReadiness(qrSeq2)
        assertFalse(seq2Readiness.needsQrRecheck)
        assertTrue(seq2Readiness.canProceed)
        assertTrue(seq2Readiness.hasDiscrepancy)
    }

    @Test
    fun evaluateCloseReadinessRespectsSequenceEvenWhenServerPreviewSetsRecheckRequiredTrue() {
        // Go server preview sets recheckRequired = (difference != 0) on every attempt, including sequence 2.
        val serverDims = listOf(
            dim("CASH", 500_000L, 490_000L, -10_000L, recheckRequired = true),
            dim("MANUAL_QR_RECEIVED", 100_000L, 100_000L, 0L, recheckRequired = false),
            dim("MANUAL_QR_REFUNDED", 0L, 10_000L, 10_000L, recheckRequired = true),
        )

        val firstAttempts = reconciliation(
            cashCounts = listOf(cashAttempt(1, 490_000L)),
            qrObservations = listOf(qrAttempt(1, 100_000L, 10_000L)),
            dimensions = serverDims,
        )
        val r1 = evaluateCloseReadiness(firstAttempts)
        assertTrue(r1.needsCashRecount)
        assertTrue(r1.needsQrRecheck)
        assertFalse(r1.canProceed)

        val secondAttempts = firstAttempts.copy(
            cashCounts = listOf(cashAttempt(1, 490_000L), cashAttempt(2, 490_000L)),
            qrObservations = listOf(qrAttempt(1, 100_000L, 10_000L), qrAttempt(2, 100_000L, 10_000L)),
        )
        val r2 = evaluateCloseReadiness(secondAttempts)
        assertFalse(r2.needsCashRecount)
        assertFalse(r2.needsQrRecheck)
        assertTrue(r2.canProceed)
        assertTrue(r2.hasDiscrepancy)
    }

    @Test
    fun buildDiscrepancyInputsForcesNullNoteForNonOtherAndValidatesOtherNote() {
        val nonZero = listOf(
            dim("CASH", 500_000L, 490_000L, -10_000L),
            dim("MANUAL_QR_RECEIVED", 100_000L, 80_000L, -20_000L),
        )

        // Non-OTHER reason clears any previously typed note
        val nonOther = buildDiscrepancyInputs(
            nonZero = nonZero,
            reasons = mapOf(
                "CASH" to DiscrepancyReason.CASH_COUNT_DIFFERENCE,
                "MANUAL_QR_RECEIVED" to DiscrepancyReason.UNEXPLAINED,
            ),
            notes = mapOf(
                "CASH" to "Stale typed note",
                "MANUAL_QR_RECEIVED" to "Should be cleared",
            ),
        )
        assertEquals(
            DiscrepancyBuildResult.Valid(
                listOf(
                    ShiftDiscrepancyInput("CASH", "CASH_COUNT_DIFFERENCE", note = null),
                    ShiftDiscrepancyInput("MANUAL_QR_RECEIVED", "UNEXPLAINED", note = null),
                ),
            ),
            nonOther,
        )

        // OTHER requires trimmed non-blank note
        val missingOtherNote = buildDiscrepancyInputs(
            nonZero = nonZero,
            reasons = mapOf("CASH" to DiscrepancyReason.OTHER),
            notes = mapOf("CASH" to "   "),
        )
        assertEquals(DiscrepancyBuildResult.NoteRequired("CASH"), missingOtherNote)

        // OTHER rejects > 500 Unicode code points (including surrogate-pair emoji)
        val tooLongOtherNote = buildDiscrepancyInputs(
            nonZero = nonZero,
            reasons = mapOf("CASH" to DiscrepancyReason.OTHER),
            notes = mapOf("CASH" to "\uD83D\uDCB5".repeat(MAX_SHIFT_NOTE_LENGTH + 1)),
        )
        assertEquals(DiscrepancyBuildResult.NoteTooLong("CASH"), tooLongOtherNote)

        // Valid OTHER note is trimmed
        val validMixed = buildDiscrepancyInputs(
            nonZero = nonZero,
            reasons = mapOf(
                "CASH" to DiscrepancyReason.OTHER,
                // MANUAL_QR_RECEIVED falls back to defaultReasonForDimension
            ),
            notes = mapOf(
                "CASH" to "  Trả nhầm tiền thối  ",
                "MANUAL_QR_RECEIVED" to "Ignored note",
            ),
        )
        assertEquals(
            DiscrepancyBuildResult.Valid(
                listOf(
                    ShiftDiscrepancyInput("CASH", "OTHER", note = "Trả nhầm tiền thối"),
                    ShiftDiscrepancyInput("MANUAL_QR_RECEIVED", "QR_OBSERVATION_DIFFERENCE", note = null),
                ),
            ),
            validMixed,
        )
    }

    private fun cashAttempt(seq: Int, amount: Long) =
        CashCountAttempt(id = "cc-$seq", sequence = seq, countedCashVnd = amount)

    private fun qrAttempt(seq: Int, received: Long, refunded: Long) =
        QrObservationAttempt(
            id = "qr-$seq",
            sequence = seq,
            observedReceivedVnd = received,
            observedRefundedVnd = refunded,
        )

    private fun dim(
        name: String,
        expected: Long,
        observed: Long?,
        difference: Long?,
        recheckRequired: Boolean = false,
    ) = ReconciliationDimension(
        dimension = name,
        expectedVnd = expected,
        observedVnd = observed,
        differenceVnd = difference,
        recheckRequired = recheckRequired,
    )

    private fun reconciliation(
        cashCounts: List<CashCountAttempt>,
        qrObservations: List<QrObservationAttempt>,
        dimensions: List<ReconciliationDimension>,
    ) = ShiftReconciliation(
        id = "rec-1",
        cashCounts = cashCounts,
        qrObservations = qrObservations,
        preview = ReconciliationPreview(dimensions = dimensions, canClose = false),
    )
}
