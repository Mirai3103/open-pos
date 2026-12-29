package com.laffy.openpos.feature.shift.ui

import com.laffy.openpos.core.network.CashCountAttempt
import com.laffy.openpos.core.network.QrObservationAttempt
import com.laffy.openpos.core.network.ReconciliationDimension
import com.laffy.openpos.core.network.ReconciliationPreview
import com.laffy.openpos.core.network.ShiftReconciliation
import com.laffy.openpos.feature.shift.rules.evaluateCloseReadiness
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneOffset

class ShiftUiHelpersTest {
    @Test
    fun formatShiftShortTimestamp_formatsLocalShortDateAndFallbacks() {
        val utcPlus7 = ZoneOffset.ofHours(7)
        assertEquals(
            "15:30 28/12",
            formatShiftShortTimestamp("2026-12-28T08:30:00Z", zoneId = utcPlus7),
        )
        assertEquals("—", formatShiftShortTimestamp(null, zoneId = utcPlus7))
        assertEquals("—", formatShiftShortTimestamp("  ", zoneId = utcPlus7))
        assertEquals("invalid", formatShiftShortTimestamp("invalid", zoneId = utcPlus7))
    }

    @Test
    fun shouldShowRecheckHint_clearsAfterSecondAttemptEvenWhenServerSetsRecheckRequiredTrue() {
        val cashDim = ReconciliationDimension(
            dimension = "CASH",
            expectedVnd = 500_000L,
            observedVnd = 490_000L,
            differenceVnd = -10_000L,
            recheckRequired = true,
        )
        val qrReceivedDim = ReconciliationDimension(
            dimension = "MANUAL_QR_RECEIVED",
            expectedVnd = 200_000L,
            observedVnd = 180_000L,
            differenceVnd = -20_000L,
            recheckRequired = true,
        )
        val qrRefundedDim = ReconciliationDimension(
            dimension = "MANUAL_QR_REFUNDED",
            expectedVnd = 0L,
            observedVnd = 0L,
            differenceVnd = 0L,
            recheckRequired = false,
        )

        val firstAttempts = ShiftReconciliation(
            id = "rec-1",
            cashCounts = listOf(CashCountAttempt("cc-1", 1, 490_000L)),
            qrObservations = listOf(QrObservationAttempt("qr-1", 1, 180_000L, 0L)),
            preview = ReconciliationPreview(
                dimensions = listOf(cashDim, qrReceivedDim, qrRefundedDim),
                canClose = false,
            ),
        )
        val firstReadiness = evaluateCloseReadiness(firstAttempts)
        assertTrue(shouldShowRecheckHint(cashDim, firstReadiness))
        assertTrue(shouldShowRecheckHint(qrReceivedDim, firstReadiness))
        assertFalse(shouldShowRecheckHint(qrRefundedDim, firstReadiness))

        val secondAttempts = firstAttempts.copy(
            cashCounts = listOf(
                CashCountAttempt("cc-1", 1, 490_000L),
                CashCountAttempt("cc-2", 2, 490_000L),
            ),
            qrObservations = listOf(
                QrObservationAttempt("qr-1", 1, 180_000L, 0L),
                QrObservationAttempt("qr-2", 2, 180_000L, 0L),
            ),
        )
        val secondReadiness = evaluateCloseReadiness(secondAttempts)
        assertFalse(shouldShowRecheckHint(cashDim, secondReadiness))
        assertFalse(shouldShowRecheckHint(qrReceivedDim, secondReadiness))
        assertFalse(shouldShowRecheckHint(qrRefundedDim, secondReadiness))
    }
}
