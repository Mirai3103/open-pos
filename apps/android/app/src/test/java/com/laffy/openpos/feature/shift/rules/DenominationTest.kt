package com.laffy.openpos.feature.shift.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DenominationTest {
    @Test
    fun vndDenominationsContainsNineBillsDescending() {
        assertEquals(
            listOf(
                500_000L,
                200_000L,
                100_000L,
                50_000L,
                20_000L,
                10_000L,
                5_000L,
                2_000L,
                1_000L,
            ),
            VND_DENOMINATIONS,
        )
    }

    @Test
    fun calculateDenominationTotalSumsValidEntriesAndIgnoresNonPositive() {
        val counts = mapOf(
            500_000L to 2,
            100_000L to 3,
            5_000L to 0,
            2_000L to -4,
            -1_000L to 5,
        )

        assertEquals(1_300_000L, calculateDenominationTotal(counts))
        assertEquals(0L, calculateDenominationTotal(emptyMap()))
    }

    @Test
    fun adjustDenominationCountClampsAtZeroAndRemovesZeroEntries() {
        val start = mapOf(50_000L to 1)

        val incremented = adjustDenominationCount(start, 50_000L, 2)
        assertEquals(mapOf(50_000L to 3), incremented)

        val decremented = adjustDenominationCount(start, 50_000L, -1)
        assertTrue(decremented.isEmpty())

        val clampedFromZero = adjustDenominationCount(emptyMap(), 50_000L, -3)
        assertTrue(clampedFromZero.isEmpty())
    }

    @Test
    fun adjustDenominationCountIgnoresUnknownDenominationAndGuardsMaxAmount() {
        val unknown = adjustDenominationCount(emptyMap(), 3_000L, 1)
        assertTrue(unknown.isEmpty())

        // 4,294 * 500,000 = 2,147,000,000 <= 2,147,483,647
        val nearMax = mapOf(500_000L to 4_294)
        val withinMax = adjustDenominationCount(nearMax, 200_000L, 2)
        assertEquals(2_147_400_000L, calculateDenominationTotal(withinMax))

        // Adding another 100,000 would reach 2,147,500,000 > MAX_SHIFT_AMOUNT_VND
        val refused = adjustDenominationCount(withinMax, 100_000L, 1)
        assertEquals(withinMax, refused)
    }

    @Test
    fun isValidShiftAmountChecksZeroAndUpperBound() {
        assertTrue(isValidShiftAmount(0L, allowZero = true))
        assertTrue(isValidShiftAmount(MAX_SHIFT_AMOUNT_VND, allowZero = true))
        assertFalse(isValidShiftAmount(-1L, allowZero = true))
        assertFalse(isValidShiftAmount(MAX_SHIFT_AMOUNT_VND + 1L, allowZero = true))

        assertFalse(isValidShiftAmount(0L, allowZero = false))
        assertTrue(isValidShiftAmount(1L, allowZero = false))
        assertTrue(isValidShiftAmount(MAX_SHIFT_AMOUNT_VND, allowZero = false))
        assertFalse(isValidShiftAmount(-1L, allowZero = false))
        assertFalse(isValidShiftAmount(MAX_SHIFT_AMOUNT_VND + 1L, allowZero = false))
    }

    @Test
    fun appendShiftAmountDigitAndTripleZeroClampAtMaxShiftAmount() {
        assertEquals(5L, appendShiftAmountDigit(0L, 5))
        assertEquals(50L, appendShiftAmountDigit(5L, 0))
        assertEquals(50_000L, appendTripleZero(50L))
        assertEquals(0L, appendTripleZero(0L))

        // Ignored invalid digit
        assertEquals(50L, appendShiftAmountDigit(50L, -1))
        assertEquals(50L, appendShiftAmountDigit(50L, 10))

        // Exceeding MAX_SHIFT_AMOUNT_VND preserves current value
        val nearMaxDigit = 214_748_364L
        assertEquals(2_147_483_647L, appendShiftAmountDigit(nearMaxDigit, 7))
        assertEquals(nearMaxDigit, appendShiftAmountDigit(nearMaxDigit, 8))

        val overTripleZero = 2_147_484L
        assertEquals(overTripleZero, appendTripleZero(overTripleZero))
    }
}
