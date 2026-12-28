package com.laffy.openpos.feature.sales.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class CancelUnitTest {
    @Test
    fun exposesAllFourCancelUnitReasonsAndDefaults() {
        assertEquals(
            listOf(
                "CUSTOMER_REQUEST" to "Khách yêu cầu",
                "ORDER_ENTRY_ERROR" to "Lỗi nhập đơn",
                "ITEM_UNAVAILABLE" to "Món không có sẵn",
                "OTHER" to "Lý do khác",
            ),
            CANCEL_UNIT_REASONS.map { it.value to it.label },
        )
        assertEquals("CUSTOMER_REQUEST", DEFAULT_CANCEL_UNIT_REASON)
        assertEquals("OTHER", CANCEL_UNIT_REASON_OTHER)
        assertEquals(500, CANCEL_UNIT_NOTE_MAX_LENGTH)
    }

    @Test
    fun allowsNonOtherReasonsWithoutANote() {
        assertTrue(canConfirmCancelUnit("CUSTOMER_REQUEST", ""))
        assertTrue(canConfirmCancelUnit("ORDER_ENTRY_ERROR", ""))
        assertTrue(canConfirmCancelUnit("ITEM_UNAVAILABLE", ""))
    }

    @Test
    fun requiresOneToMaxCodePointsForOtherReason() {
        assertFalse(canConfirmCancelUnit("OTHER", ""))
        assertFalse(canConfirmCancelUnit("OTHER", "   \n  "))
        assertTrue(canConfirmCancelUnit("OTHER", "Khách muốn đổi món"))

        assertTrue(canConfirmCancelUnit("OTHER", "ạ".repeat(CANCEL_UNIT_NOTE_MAX_LENGTH)))
        assertFalse(canConfirmCancelUnit("OTHER", "ạ".repeat(CANCEL_UNIT_NOTE_MAX_LENGTH + 1)))
        assertTrue(canConfirmCancelUnit("OTHER", "  ${"a".repeat(CANCEL_UNIT_NOTE_MAX_LENGTH)}  "))

        val emoji = "\uD83D\uDE00"
        assertTrue(canConfirmCancelUnit("OTHER", emoji.repeat(CANCEL_UNIT_NOTE_MAX_LENGTH)))
        assertFalse(canConfirmCancelUnit("OTHER", emoji.repeat(CANCEL_UNIT_NOTE_MAX_LENGTH + 1)))
    }

    @Test
    fun rejectsUnknownCancelUnitReason() {
        assertFalse(canConfirmCancelUnit("UNKNOWN", "Lý do"))
    }
}
