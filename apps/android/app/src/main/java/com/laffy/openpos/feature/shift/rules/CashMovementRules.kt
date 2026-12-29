package com.laffy.openpos.feature.shift.rules

enum class CashMovementMethod {
    PAY_IN,
    PAY_OUT,
}

enum class CashMovementReason {
    ADD_CHANGE_FUND,
    REMOVE_EXCESS_FLOAT,
    SAFE_DROP,
    OTHER,
}

fun reasonsForCashMovementMethod(method: CashMovementMethod): List<CashMovementReason> = when (method) {
    CashMovementMethod.PAY_IN -> listOf(
        CashMovementReason.ADD_CHANGE_FUND,
        CashMovementReason.OTHER,
    )
    CashMovementMethod.PAY_OUT -> listOf(
        CashMovementReason.REMOVE_EXCESS_FLOAT,
        CashMovementReason.SAFE_DROP,
        CashMovementReason.OTHER,
    )
}

fun defaultReasonForCashMovementMethod(method: CashMovementMethod): CashMovementReason =
    reasonsForCashMovementMethod(method).first()

enum class CashMovementValidationError {
    AMOUNT_INVALID,
    NOTE_REQUIRED,
    NOTE_TOO_LONG,
}

fun normalizeShiftNote(raw: String?): String? =
    raw?.trim()?.ifEmpty { null }

fun codePointLength(value: String): Int =
    value.codePointCount(0, value.length)

fun validateCashMovementInput(
    amountVnd: Long,
    reason: CashMovementReason,
    rawNote: String?,
): CashMovementValidationError? {
    if (!isValidShiftAmount(amountVnd, allowZero = false)) {
        return CashMovementValidationError.AMOUNT_INVALID
    }
    val normalizedNote = normalizeShiftNote(rawNote)
    if (normalizedNote == null) {
        return if (reason == CashMovementReason.OTHER) {
            CashMovementValidationError.NOTE_REQUIRED
        } else {
            null
        }
    }
    if (codePointLength(normalizedNote) > MAX_SHIFT_NOTE_LENGTH) {
        return CashMovementValidationError.NOTE_TOO_LONG
    }
    return null
}
