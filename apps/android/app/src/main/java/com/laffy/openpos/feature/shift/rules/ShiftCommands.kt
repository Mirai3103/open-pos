package com.laffy.openpos.feature.shift.rules

import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import java.util.Locale

class RetryableIntentId<K>(
    private val newId: () -> String,
) {
    private var lastKey: K? = null
    private var lastId: String? = null

    fun idFor(intent: K): String {
        val existingId = lastId
        if (lastKey == intent && existingId != null) {
            return existingId
        }
        val minted = newId()
        lastKey = intent
        lastId = minted
        return minted
    }

    fun reset() {
        lastKey = null
        lastId = null
    }
}

data class OpenShiftIntent(
    val openingFloatVnd: Long,
)

@ConsistentCopyVisibility
data class CashMovementIntent private constructor(
    val shiftId: String,
    val method: CashMovementMethod,
    val amountVnd: Long,
    val reason: CashMovementReason,
    val note: String?,
    val approverLoginCode: String,
) {
    companion object {
        operator fun invoke(
            shiftId: String,
            method: CashMovementMethod,
            amountVnd: Long,
            reason: CashMovementReason,
            note: String?,
            approverLoginCode: String,
        ): CashMovementIntent = CashMovementIntent(
            shiftId = shiftId,
            method = method,
            amountVnd = amountVnd,
            reason = reason,
            note = normalizeShiftNote(note),
            approverLoginCode = approverLoginCode.trim().uppercase(Locale.ROOT),
        )
    }
}

data class StartReconciliationIntent(
    val shiftId: String,
    val countedCashVnd: Long,
)

data class CashCountIntent(
    val shiftId: String,
    val countedCashVnd: Long,
)

data class QrObservationIntent(
    val shiftId: String,
    val observedReceivedVnd: Long,
    val observedRefundedVnd: Long,
)

@ConsistentCopyVisibility
data class CloseShiftIntent private constructor(
    val shiftId: String,
    val finalCashCountId: String,
    val finalQrObservationId: String,
    val discrepancies: List<ShiftDiscrepancyInput>,
) {
    companion object {
        operator fun invoke(
            shiftId: String,
            finalCashCountId: String,
            finalQrObservationId: String,
            discrepancies: List<ShiftDiscrepancyInput>,
        ): CloseShiftIntent = CloseShiftIntent(
            shiftId = shiftId,
            finalCashCountId = finalCashCountId,
            finalQrObservationId = finalQrObservationId,
            discrepancies = discrepancies.map {
                it.copy(note = normalizeShiftNote(it.note))
            },
        )
    }
}
