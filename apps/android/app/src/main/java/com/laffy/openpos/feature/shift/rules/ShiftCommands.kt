package com.laffy.openpos.feature.shift.rules

import com.laffy.openpos.core.command.CommandSlot
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import java.util.Locale

object ShiftCommandSlots {
    val openShift = CommandSlot<OpenShiftIntent>("shift.open", sessionScoped = false)
    val cashMovement = CommandSlot<CashMovementIntent>("shift.cash_movement", sessionScoped = false)
    val startReconciliation = CommandSlot<StartReconciliationIntent>("shift.start_reconciliation", sessionScoped = false)
    val cashCount = CommandSlot<CashCountIntent>("shift.cash_count", sessionScoped = false)
    val qrObservation = CommandSlot<QrObservationIntent>("shift.qr_observation", sessionScoped = false)
    val closeShift = CommandSlot<CloseShiftIntent>("shift.close", sessionScoped = false)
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
