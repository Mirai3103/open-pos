package com.laffy.openpos.feature.shift.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class CashMovementRulesTest {
    @Test
    fun normalizeShiftNoteTrimsAndMapsBlankToNull() {
        assertNull(normalizeShiftNote(null))
        assertNull(normalizeShiftNote(""))
        assertNull(normalizeShiftNote("   \t\n  "))
        assertEquals("Đổi tiền lẻ", normalizeShiftNote("  Đổi tiền lẻ \n"))
    }

    @Test
    fun rejectsZeroNegativeAndAboveMaxAmount() {
        assertEquals(
            CashMovementValidationError.AMOUNT_INVALID,
            validateCashMovementInput(0L, CashMovementReason.ADD_CHANGE_FUND, null),
        )
        assertEquals(
            CashMovementValidationError.AMOUNT_INVALID,
            validateCashMovementInput(-50_000L, CashMovementReason.SAFE_DROP, "test"),
        )
        assertEquals(
            CashMovementValidationError.AMOUNT_INVALID,
            validateCashMovementInput(MAX_SHIFT_AMOUNT_VND + 1L, CashMovementReason.ADD_CHANGE_FUND, null),
        )
        assertNull(
            validateCashMovementInput(1L, CashMovementReason.ADD_CHANGE_FUND, null),
        )
        assertNull(
            validateCashMovementInput(MAX_SHIFT_AMOUNT_VND, CashMovementReason.SAFE_DROP, null),
        )
    }

    @Test
    fun acceptsOptionalBlankOrNonBlankNoteForNonOtherReasons() {
        assertNull(
            validateCashMovementInput(100_000L, CashMovementReason.ADD_CHANGE_FUND, null),
        )
        assertNull(
            validateCashMovementInput(100_000L, CashMovementReason.ADD_CHANGE_FUND, "   "),
        )
        assertNull(
            validateCashMovementInput(100_000L, CashMovementReason.ADD_CHANGE_FUND, "Bổ sung tiền lẻ"),
        )
        assertNull(
            validateCashMovementInput(200_000L, CashMovementReason.REMOVE_EXCESS_FLOAT, null),
        )
        assertNull(
            validateCashMovementInput(500_000L, CashMovementReason.SAFE_DROP, ""),
        )
    }

    @Test
    fun requiresNonBlankNoteForOtherReason() {
        assertEquals(
            CashMovementValidationError.NOTE_REQUIRED,
            validateCashMovementInput(50_000L, CashMovementReason.OTHER, null),
        )
        assertEquals(
            CashMovementValidationError.NOTE_REQUIRED,
            validateCashMovementInput(50_000L, CashMovementReason.OTHER, "   \t "),
        )
        assertNull(
            validateCashMovementInput(50_000L, CashMovementReason.OTHER, "  Mua đá viên  "),
        )
    }

    @Test
    fun enforces500UnicodeCodePointsIncludingDiacriticsAndSurrogateEmoji() {
        val exactVietnamese = "ă".repeat(MAX_SHIFT_NOTE_LENGTH)
        assertEquals(500, codePointLength(exactVietnamese))
        assertNull(
            validateCashMovementInput(10_000L, CashMovementReason.OTHER, "  $exactVietnamese  "),
        )

        val tooLongVietnamese = "ă".repeat(MAX_SHIFT_NOTE_LENGTH + 1)
        assertEquals(
            CashMovementValidationError.NOTE_TOO_LONG,
            validateCashMovementInput(10_000L, CashMovementReason.OTHER, tooLongVietnamese),
        )
        assertEquals(
            CashMovementValidationError.NOTE_TOO_LONG,
            validateCashMovementInput(10_000L, CashMovementReason.ADD_CHANGE_FUND, tooLongVietnamese),
        )

        // Each surrogate-pair emoji has String.length == 2, but codePointCount == 1
        val exactEmoji = "\uD83D\uDCB5".repeat(MAX_SHIFT_NOTE_LENGTH) // 💵 x 500
        assertEquals(1000, exactEmoji.length)
        assertEquals(500, codePointLength(exactEmoji))
        assertNull(
            validateCashMovementInput(10_000L, CashMovementReason.OTHER, exactEmoji),
        )

        val tooLongEmoji = "\uD83D\uDCB5".repeat(MAX_SHIFT_NOTE_LENGTH + 1)
        assertEquals(
            CashMovementValidationError.NOTE_TOO_LONG,
            validateCashMovementInput(10_000L, CashMovementReason.OTHER, tooLongEmoji),
        )
    }

    @Test
    fun filtersReasonsAndDefaultsByCashMovementMethod() {
        assertEquals(
            listOf(CashMovementReason.ADD_CHANGE_FUND, CashMovementReason.OTHER),
            reasonsForCashMovementMethod(CashMovementMethod.PAY_IN),
        )
        assertEquals(
            listOf(
                CashMovementReason.REMOVE_EXCESS_FLOAT,
                CashMovementReason.SAFE_DROP,
                CashMovementReason.OTHER,
            ),
            reasonsForCashMovementMethod(CashMovementMethod.PAY_OUT),
        )
        assertEquals(
            CashMovementReason.ADD_CHANGE_FUND,
            defaultReasonForCashMovementMethod(CashMovementMethod.PAY_IN),
        )
        assertEquals(
            CashMovementReason.REMOVE_EXCESS_FLOAT,
            defaultReasonForCashMovementMethod(CashMovementMethod.PAY_OUT),
        )
    }
}
