package com.laffy.openpos.feature.sales.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TenderTest {
    // --- changeDue (from payment.test.ts) ---

    @Test
    fun changeDueReturnsDifferenceWhenCustomerOverpays() {
        assertEquals(3_000L, changeDue(50_000L, 47_000L))
    }

    @Test
    fun changeDueReturnsZeroOnExactTender() {
        assertEquals(0L, changeDue(47_000L, 47_000L))
    }

    @Test
    fun changeDueClampsToZeroWhenTenderIsShort() {
        assertEquals(0L, changeDue(40_000L, 47_000L))
    }

    // --- isTenderSufficient (from payment.test.ts) ---

    @Test
    fun isTenderSufficientChecksCoverage() {
        assertTrue(isTenderSufficient(50_000L, 47_000L))
        assertTrue(isTenderSufficient(47_000L, 47_000L))
        assertFalse(isTenderSufficient(46_999L, 47_000L))
        assertFalse(isTenderSufficient(0L, 0L))
    }

    // --- suggestTenders (from payment.test.ts) ---

    @Test
    fun suggestTendersOffersExactTotalThenNextNotesUp() {
        assertEquals(listOf(47_000L, 50_000L, 100_000L, 200_000L), suggestTenders(47_000L))
    }

    @Test
    fun suggestTendersDoesNotRepeatTotalWhenItLandsOnANote() {
        assertEquals(listOf(200_000L, 500_000L), suggestTenders(200_000L))
    }

    @Test
    fun suggestTendersOffersOnlyTotalAboveLargestNote() {
        assertEquals(listOf(600_000L), suggestTenders(600_000L))
    }

    @Test
    fun suggestTendersReturnsNothingForNonPositiveTotal() {
        assertEquals(emptyList<Long>(), suggestTenders(0L))
    }

    // --- appendTenderKey ---

    @Test
    fun tenderKeys() {
        assertEquals(16_000L, appendTenderKey(16L, "000"))
        assertEquals(1_600L, appendTenderKey(16_000L, "back"))
        assertEquals(0L, appendTenderKey(0L, "000"))
        assertEquals(0L, appendTenderKey(0L, "0"))
        assertEquals(0L, appendTenderKey(0L, "back"))
        assertEquals(5L, appendTenderKey(0L, "5"))
        assertEquals(59L, appendTenderKey(5L, "9"))

        // Cap holds at 999_999_999
        assertEquals(999_999_999L, appendTenderKey(999_999_999L, "1"))
        assertEquals(999_999_999L, appendTenderKey(999_999_999L, "000"))
        assertEquals(100_000_000L, appendTenderKey(100_000_000L, "5"))
        assertEquals(1_000_000L, appendTenderKey(1_000_000L, "000"))
        assertEquals(999_999_000L, appendTenderKey(999_999L, "000"))
    }
}
