package com.laffy.openpos.feature.sales.rules

/** A selectable reason code paired with its Vietnamese UI label. */
data class ReasonOption(
    val value: String,
    val label: String,
)

/** Server cap on recovery/cancellation notes, measured in Unicode code points (trimmed). */
const val WITHDRAW_NOTE_MAX_LENGTH = 500

const val WITHDRAW_REASON_OTHER = "OTHER"

val WITHDRAW_REASONS: List<ReasonOption> = listOf(
    ReasonOption(value = "SYSTEM_FAILURE", label = "Lỗi gửi bếp"),
    ReasonOption(value = "CUSTOMER_REQUEST", label = "Khách yêu cầu"),
    ReasonOption(value = "CUSTOMER_LEFT", label = "Khách đã rời đi"),
    ReasonOption(value = WITHDRAW_REASON_OTHER, label = "Khác"),
)

val DEFAULT_WITHDRAW_REASON: String = WITHDRAW_REASONS.first().value

const val CANCEL_UNIT_NOTE_MAX_LENGTH = 500

const val CANCEL_UNIT_REASON_OTHER = "OTHER"

val CANCEL_UNIT_REASONS: List<ReasonOption> = listOf(
    ReasonOption(value = "CUSTOMER_REQUEST", label = "Khách yêu cầu"),
    ReasonOption(value = "ORDER_ENTRY_ERROR", label = "Lỗi nhập đơn"),
    ReasonOption(value = "ITEM_UNAVAILABLE", label = "Món không có sẵn"),
    ReasonOption(value = CANCEL_UNIT_REASON_OTHER, label = "Lý do khác"),
)

val DEFAULT_CANCEL_UNIT_REASON: String = CANCEL_UNIT_REASONS.first().value

/** Counts Unicode code points of [note] after trimming, matching the server's rune count. */
fun withdrawNoteLength(note: String): Int {
    val trimmed = note.trim()
    return trimmed.codePointCount(0, trimmed.length)
}

internal fun canConfirmWithReason(
    reason: String,
    note: String,
    reasons: List<ReasonOption>,
    otherValue: String,
    maxLength: Int,
): Boolean {
    if (reasons.none { it.value == reason }) return false
    if (reason != otherValue) return true
    return withdrawNoteLength(note) in 1..maxLength
}

/** Whether withdrawing an unsubmitted round can be confirmed with [reason] and [note]. */
fun canConfirmWithdraw(reason: String, note: String): Boolean {
    return canConfirmWithReason(
        reason = reason,
        note = note,
        reasons = WITHDRAW_REASONS,
        otherValue = WITHDRAW_REASON_OTHER,
        maxLength = WITHDRAW_NOTE_MAX_LENGTH,
    )
}

/** Whether cancelling a queued preparation unit can be confirmed with [reason] and [note]. */
fun canConfirmCancelUnit(reason: String, note: String): Boolean {
    return canConfirmWithReason(
        reason = reason,
        note = note,
        reasons = CANCEL_UNIT_REASONS,
        otherValue = CANCEL_UNIT_REASON_OTHER,
        maxLength = CANCEL_UNIT_NOTE_MAX_LENGTH,
    )
}
