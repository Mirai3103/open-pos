package com.laffy.openpos.feature.shift.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GuidedReconciliationTest {
    @Test
    fun initialModeIsDirectWhenGuidedAndDenominationWhenBlind() {
        val guided = initialGuidedCashCountState(showGuided = true)
        assertEquals(GuidedCashMode.DIRECT, guided.mode)
        assertEquals(0L, effectiveCashCountTotal(guided))

        val blind = initialGuidedCashCountState(showGuided = false)
        assertEquals(GuidedCashMode.DENOMINATION, blind.mode)
        assertEquals(0L, effectiveCashCountTotal(blind))
    }

    @Test
    fun switchingDenominationToDirectCarriesOverTotalOnlyWhenCountsDirty() {
        var state = initialGuidedCashCountState(showGuided = true)
        state = updateGuidedDirectAmount(state, 350_000L)
        state = switchGuidedCashMode(state, GuidedCashMode.DENOMINATION)
        // Counts were never modified, so switching back preserves existing directAmountVnd.
        val backWithoutEdit = switchGuidedCashMode(state, GuidedCashMode.DIRECT)
        assertEquals(350_000L, backWithoutEdit.directAmountVnd)

        // Modifying denomination counts marks countsDirty and carries the computed total into DIRECT.
        val counted = updateGuidedDenominationCounts(state, mapOf(500_000L to 2, 50_000L to 1))
        assertTrue(counted.countsDirty)
        assertEquals(1_050_000L, effectiveCashCountTotal(counted))

        val carried = switchGuidedCashMode(counted, GuidedCashMode.DIRECT)
        assertEquals(GuidedCashMode.DIRECT, carried.mode)
        assertEquals(1_050_000L, carried.directAmountVnd)
        assertFalse(carried.countsDirty)
    }

    @Test
    fun quickFillSetsExactOddWholeVndAmountAndClampsBounds() {
        val initial = initialGuidedCashCountState(showGuided = false)
        val odd = quickFillExpectedCash(initial, 1_234_567L)
        assertEquals(GuidedCashMode.DIRECT, odd.mode)
        assertEquals(1_234_567L, odd.directAmountVnd)
        assertEquals(1_234_567L, effectiveCashCountTotal(odd))

        assertEquals(0L, quickFillExpectedCash(initial, -50_000L).directAmountVnd)
        assertEquals(MAX_SHIFT_AMOUNT_VND, clampGuidedAmount(MAX_SHIFT_AMOUNT_VND + 100L))
        assertEquals(0L, clampGuidedAmount(null))
        assertEquals(0L, clampGuidedAmount(-1L))
    }

    @Test
    fun blindTurnedOnMidDialogFailsClosedClearingDirectWhilePreservingCounts() {
        var state = initialGuidedCashCountState(showGuided = true)
        state = updateGuidedDenominationCounts(state, mapOf(100_000L to 3))
        state = quickFillExpectedCash(state, 1_500_000L)

        val locked = applyCashGuidedChange(state, nextShowGuided = false)
        assertEquals(GuidedCashMode.DENOMINATION, locked.mode)
        assertEquals(0L, locked.directAmountVnd)
        assertEquals(mapOf(100_000L to 3), locked.counts)
        assertFalse(locked.countsDirty)

        // Turning guided back ON never overwrites what the cashier already entered.
        val reopened = applyCashGuidedChange(locked, nextShowGuided = true)
        assertEquals(locked, reopened)
    }

    @Test
    fun computeExpectedCashDiffClassifiesMatchOverAndShort() {
        val match = computeExpectedCashDiff(countedVnd = 500_000L, expectedCashVnd = 500_000L)
        assertEquals(0L, match.differenceVnd)
        assertEquals(ExpectedCashDiffTone.MATCH, match.tone)

        val over = computeExpectedCashDiff(countedVnd = 520_000L, expectedCashVnd = 500_000L)
        assertEquals(20_000L, over.differenceVnd)
        assertEquals(ExpectedCashDiffTone.OVER, over.tone)

        val short = computeExpectedCashDiff(countedVnd = 485_000L, expectedCashVnd = 500_000L)
        assertEquals(-15_000L, short.differenceVnd)
        assertEquals(ExpectedCashDiffTone.SHORT, short.tone)
    }
}
