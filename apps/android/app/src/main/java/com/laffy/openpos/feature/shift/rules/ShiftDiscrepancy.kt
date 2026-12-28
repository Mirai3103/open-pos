package com.laffy.openpos.feature.shift.rules

import com.laffy.openpos.core.network.ReconciliationDimension
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import com.laffy.openpos.core.network.ShiftReconciliation

enum class DiscrepancyDimension {
    CASH,
    MANUAL_QR_RECEIVED,
    MANUAL_QR_REFUNDED,
}

enum class DiscrepancyReason {
    CASH_COUNT_DIFFERENCE,
    QR_OBSERVATION_DIFFERENCE,
    UNEXPLAINED,
    OTHER,
}

fun allowedReasonsForDimension(dimension: DiscrepancyDimension): List<DiscrepancyReason> =
    when (dimension) {
        DiscrepancyDimension.CASH -> listOf(
            DiscrepancyReason.CASH_COUNT_DIFFERENCE,
            DiscrepancyReason.UNEXPLAINED,
            DiscrepancyReason.OTHER,
        )
        DiscrepancyDimension.MANUAL_QR_RECEIVED,
        DiscrepancyDimension.MANUAL_QR_REFUNDED,
        -> listOf(
            DiscrepancyReason.QR_OBSERVATION_DIFFERENCE,
            DiscrepancyReason.UNEXPLAINED,
            DiscrepancyReason.OTHER,
        )
    }

fun defaultReasonForDimension(dimension: DiscrepancyDimension): DiscrepancyReason =
    when (dimension) {
        DiscrepancyDimension.CASH -> DiscrepancyReason.CASH_COUNT_DIFFERENCE
        DiscrepancyDimension.MANUAL_QR_RECEIVED,
        DiscrepancyDimension.MANUAL_QR_REFUNDED,
        -> DiscrepancyReason.QR_OBSERVATION_DIFFERENCE
    }

fun nonZeroDimensions(dimensions: List<ReconciliationDimension>): List<ReconciliationDimension> =
    dimensions.filter { (it.differenceVnd ?: 0L) != 0L }

data class CloseReadiness(
    val missingCashCount: Boolean,
    val missingQrObservation: Boolean,
    val needsCashRecount: Boolean,
    val needsQrRecheck: Boolean,
    val nonZeroDimensions: List<ReconciliationDimension>,
) {
    val canProceed: Boolean
        get() = !missingCashCount && !missingQrObservation && !needsCashRecount && !needsQrRecheck

    val hasDiscrepancy: Boolean
        get() = nonZeroDimensions.isNotEmpty()
}

fun evaluateCloseReadiness(reconciliation: ShiftReconciliation): CloseReadiness {
    val missingCashCount = reconciliation.cashCounts.isEmpty()
    val missingQrObservation = reconciliation.qrObservations.isEmpty()
    val nonZero = nonZeroDimensions(reconciliation.preview.dimensions)

    val hasCashDiscrepancy = nonZero.any { it.dimension == DiscrepancyDimension.CASH.name }
    val hasQrDiscrepancy = nonZero.any {
        it.dimension == DiscrepancyDimension.MANUAL_QR_RECEIVED.name ||
            it.dimension == DiscrepancyDimension.MANUAL_QR_REFUNDED.name
    }

    val latestCashSeq = reconciliation.cashCounts.lastOrNull()?.sequence ?: 0
    val latestQrSeq = reconciliation.qrObservations.lastOrNull()?.sequence ?: 0

    // Go server preview sets recheckRequired = (difference != 0) on every attempt, so recount/recheck
    // readiness is gated strictly by having at least two attempts with latest sequence >= 2.
    val needsCashRecount = !missingCashCount &&
        hasCashDiscrepancy &&
        (reconciliation.cashCounts.size < 2 || latestCashSeq < 2)
    val needsQrRecheck = !missingQrObservation &&
        hasQrDiscrepancy &&
        (reconciliation.qrObservations.size < 2 || latestQrSeq < 2)

    return CloseReadiness(
        missingCashCount = missingCashCount,
        missingQrObservation = missingQrObservation,
        needsCashRecount = needsCashRecount,
        needsQrRecheck = needsQrRecheck,
        nonZeroDimensions = nonZero,
    )
}

sealed interface DiscrepancyBuildResult {
    data class Valid(val inputs: List<ShiftDiscrepancyInput>) : DiscrepancyBuildResult
    data class NoteRequired(val dimension: String) : DiscrepancyBuildResult
    data class NoteTooLong(val dimension: String) : DiscrepancyBuildResult
}

fun buildDiscrepancyInputs(
    nonZero: List<ReconciliationDimension>,
    reasons: Map<String, DiscrepancyReason>,
    notes: Map<String, String>,
): DiscrepancyBuildResult {
    val inputs = ArrayList<ShiftDiscrepancyInput>(nonZero.size)
    for (dim in nonZero) {
        val parsedDimension = DiscrepancyDimension.entries.firstOrNull { it.name == dim.dimension }
        val fallbackReason = parsedDimension?.let(::defaultReasonForDimension) ?: DiscrepancyReason.UNEXPLAINED
        val reason = reasons[dim.dimension] ?: fallbackReason

        val note = if (reason == DiscrepancyReason.OTHER) {
            val normalized = normalizeShiftNote(notes[dim.dimension])
                ?: return DiscrepancyBuildResult.NoteRequired(dim.dimension)
            if (codePointLength(normalized) > MAX_SHIFT_NOTE_LENGTH) {
                return DiscrepancyBuildResult.NoteTooLong(dim.dimension)
            }
            normalized
        } else {
            null
        }

        inputs += ShiftDiscrepancyInput(
            dimension = dim.dimension,
            reason = reason.name,
            note = note,
        )
    }
    return DiscrepancyBuildResult.Valid(inputs)
}
