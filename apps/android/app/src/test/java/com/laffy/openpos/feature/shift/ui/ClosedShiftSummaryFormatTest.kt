package com.laffy.openpos.feature.shift.ui

import com.laffy.openpos.R
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.time.ZoneOffset

class ClosedShiftSummaryFormatTest {
    @Test
    fun formatSignedVnd_formatsPositiveZeroAndNegative() {
        assertEquals("+50.000 đ", formatSignedVnd(50_000L))
        assertEquals("0 đ", formatSignedVnd(0L))
        assertEquals("-10.000 đ", formatSignedVnd(-10_000L))
    }

    @Test
    fun formatShiftTimestamp_handlesIsoBlankAndMalformed() {
        val utcPlus7 = ZoneOffset.ofHours(7)
        assertEquals(
            "15:30 28/12/2026",
            formatShiftTimestamp("2026-12-28T08:30:00Z", zoneId = utcPlus7),
        )
        assertEquals("—", formatShiftTimestamp(null, zoneId = utcPlus7))
        assertEquals("—", formatShiftTimestamp("   ", zoneId = utcPlus7))
        assertEquals("not-a-timestamp", formatShiftTimestamp("not-a-timestamp", zoneId = utcPlus7))
    }

    @Test
    fun labelResourceMappings_coverAllKnownDimensionsAndReasons() {
        assertEquals(R.string.shift_dimension_cash, shiftDimensionLabelRes("CASH"))
        assertEquals(
            R.string.shift_dimension_manual_qr_received,
            shiftDimensionLabelRes("MANUAL_QR_RECEIVED"),
        )
        assertEquals(
            R.string.shift_dimension_manual_qr_refunded,
            shiftDimensionLabelRes("MANUAL_QR_REFUNDED"),
        )
        assertNull(shiftDimensionLabelRes("UNKNOWN"))

        assertEquals(
            R.string.shift_discrepancy_reason_cash_count_difference,
            shiftDiscrepancyReasonLabelRes("CASH_COUNT_DIFFERENCE"),
        )
        assertEquals(
            R.string.shift_discrepancy_reason_qr_observation_difference,
            shiftDiscrepancyReasonLabelRes("QR_OBSERVATION_DIFFERENCE"),
        )
        assertEquals(
            R.string.shift_discrepancy_reason_unexplained,
            shiftDiscrepancyReasonLabelRes("UNEXPLAINED"),
        )
        assertEquals(
            R.string.shift_discrepancy_reason_other,
            shiftDiscrepancyReasonLabelRes("OTHER"),
        )
        assertNull(shiftDiscrepancyReasonLabelRes("UNKNOWN"))
    }
}
