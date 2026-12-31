package com.laffy.openpos.feature.shift.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test
import java.util.Locale

class ShiftCommandsTest {
    @Test
    fun cashMovementIntentNormalizesApproverAndNoteWithLocaleRootAndHasNoPinField() {
        val originalDefault = Locale.getDefault()
        try {
            // Turkish locale uppercases 'i' to 'İ' unless Locale.ROOT is used
            Locale.setDefault(Locale.forLanguageTag("tr-TR"))
            val intent = CashMovementIntent(
                shiftId = "sh-1",
                method = CashMovementMethod.PAY_OUT,
                amountVnd = 50_000L,
                reason = CashMovementReason.SAFE_DROP,
                note = "   ",
                approverLoginCode = "  mgr_i01  ",
            )
            assertEquals("MGR_I01", intent.approverLoginCode)
            assertNull(intent.note)
        } finally {
            Locale.setDefault(originalDefault)
        }

        val fieldNames = CashMovementIntent::class.java.declaredFields.map { it.name.lowercase(Locale.ROOT) }
        assertFalse(fieldNames.any { it.contains("pin") })
    }

    @Test
    fun closeShiftIntentHasNoApproverOrPinFields() {
        val fieldNames = CloseShiftIntent::class.java.declaredFields.map { it.name.lowercase(Locale.ROOT) }
        assertFalse(fieldNames.any { it.contains("approver") || it.contains("pin") })
    }
}
