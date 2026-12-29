package com.laffy.openpos.feature.sales.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WithdrawRoundTest {
    @Test
    fun exposesAllFourWithdrawReasonsAndDefaults() {
        assertEquals(
            listOf(
                "SYSTEM_FAILURE" to "Lỗi gửi bếp",
                "CUSTOMER_REQUEST" to "Khách yêu cầu",
                "CUSTOMER_LEFT" to "Khách đã rời đi",
                "OTHER" to "Khác",
            ),
            WITHDRAW_REASONS.map { it.value to it.label },
        )
        assertEquals("SYSTEM_FAILURE", DEFAULT_WITHDRAW_REASON)
        assertEquals("OTHER", WITHDRAW_REASON_OTHER)
        assertEquals(500, WITHDRAW_NOTE_MAX_LENGTH)
    }

    @Test
    fun allowsNonOtherReasonsWithoutANote() {
        assertTrue(canConfirmWithdraw("SYSTEM_FAILURE", ""))
        assertTrue(canConfirmWithdraw("CUSTOMER_REQUEST", ""))
        assertTrue(canConfirmWithdraw("CUSTOMER_LEFT", ""))
    }

    @Test
    fun requiresOneToMaxCodePointsForOtherReason() {
        assertFalse(canConfirmWithdraw("OTHER", ""))
        assertFalse(canConfirmWithdraw("OTHER", "   \n\t  "))
        assertTrue(canConfirmWithdraw("OTHER", "Khách đổi ý"))

        assertTrue(canConfirmWithdraw("OTHER", "ạ".repeat(WITHDRAW_NOTE_MAX_LENGTH)))
        assertFalse(canConfirmWithdraw("OTHER", "ạ".repeat(WITHDRAW_NOTE_MAX_LENGTH + 1)))
        assertTrue(canConfirmWithdraw("OTHER", "  ${"a".repeat(WITHDRAW_NOTE_MAX_LENGTH)}  "))

        // Surrogate-pair emoji counts as 1 code point, not 2 UTF-16 chars
        val emoji = "\uD83D\uDE00"
        assertEquals(2, emoji.length)
        assertEquals(1, withdrawNoteLength("  $emoji  "))
        assertTrue(canConfirmWithdraw("OTHER", emoji.repeat(WITHDRAW_NOTE_MAX_LENGTH)))
        assertFalse(canConfirmWithdraw("OTHER", emoji.repeat(WITHDRAW_NOTE_MAX_LENGTH + 1)))
    }

    @Test
    fun rejectsUnknownWithdrawReason() {
        assertFalse(canConfirmWithdraw("UNKNOWN", "Lý do hợp lệ"))
    }
}
