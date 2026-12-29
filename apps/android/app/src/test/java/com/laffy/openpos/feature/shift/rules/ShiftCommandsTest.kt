package com.laffy.openpos.feature.shift.rules

import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.util.Locale

class ShiftCommandsTest {
    @Test
    fun retryableIntentIdReusesUuidForIdenticalIntentAndMintsOnChangeOrReset() {
        var counter = 0
        val ids = RetryableIntentId<Any> { "uuid-${++counter}" }

        // OpenShiftIntent
        val open1 = ids.idFor(OpenShiftIntent(1_000_000L))
        assertEquals(open1, ids.idFor(OpenShiftIntent(1_000_000L)))
        val open2 = ids.idFor(OpenShiftIntent(1_500_000L))
        assertNotEquals(open1, open2)

        // CashMovementIntent
        val moveBase = CashMovementIntent(
            shiftId = "sh-1",
            method = CashMovementMethod.PAY_IN,
            amountVnd = 200_000L,
            reason = CashMovementReason.OTHER,
            note = "  Đổi tiền  ",
            approverLoginCode = "  ql01 ",
        )
        val moveId = ids.idFor(moveBase)
        assertEquals(
            moveId,
            ids.idFor(
                CashMovementIntent(
                    shiftId = "sh-1",
                    method = CashMovementMethod.PAY_IN,
                    amountVnd = 200_000L,
                    reason = CashMovementReason.OTHER,
                    note = "Đổi tiền",
                    approverLoginCode = "QL01",
                ),
            ),
        )
        val moveDiffAmount = ids.idFor(
            CashMovementIntent(
                shiftId = "sh-1",
                method = CashMovementMethod.PAY_IN,
                amountVnd = 300_000L,
                reason = CashMovementReason.OTHER,
                note = "Đổi tiền",
                approverLoginCode = "QL01",
            ),
        )
        assertNotEquals(moveId, moveDiffAmount)

        val moveDiffApprover = ids.idFor(
            CashMovementIntent(
                shiftId = "sh-1",
                method = CashMovementMethod.PAY_IN,
                amountVnd = 300_000L,
                reason = CashMovementReason.OTHER,
                note = "Đổi tiền",
                approverLoginCode = "QL02",
            ),
        )
        assertNotEquals(moveDiffAmount, moveDiffApprover)

        val moveDiffNote = ids.idFor(
            CashMovementIntent(
                shiftId = "sh-1",
                method = CashMovementMethod.PAY_IN,
                amountVnd = 300_000L,
                reason = CashMovementReason.OTHER,
                note = "Ghi chú khác",
                approverLoginCode = "QL02",
            ),
        )
        assertNotEquals(moveDiffApprover, moveDiffNote)

        // CloseShiftIntent
        val closeIntent = CloseShiftIntent(
            shiftId = "sh-1",
            finalCashCountId = "cc-2",
            finalQrObservationId = "qr-1",
            discrepancies = listOf(ShiftDiscrepancyInput("CASH", "CASH_COUNT_DIFFERENCE", null)),
        )
        val closeId1 = ids.idFor(closeIntent)
        assertEquals(
            closeId1,
            ids.idFor(
                CloseShiftIntent(
                    shiftId = "sh-1",
                    finalCashCountId = "cc-2",
                    finalQrObservationId = "qr-1",
                    discrepancies = listOf(ShiftDiscrepancyInput("CASH", "CASH_COUNT_DIFFERENCE", null)),
                ),
            ),
        )

        // reset() forces a fresh UUID even for the identical intent
        ids.reset()
        val closeIdAfterReset = ids.idFor(closeIntent)
        assertNotEquals(closeId1, closeIdAfterReset)
    }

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
