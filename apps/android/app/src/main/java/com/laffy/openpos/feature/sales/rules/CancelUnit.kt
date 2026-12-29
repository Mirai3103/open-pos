package com.laffy.openpos.feature.sales.rules

const val CANCEL_UNIT_NOTE_MAX_LENGTH = 500

const val CANCEL_UNIT_REASON_OTHER = "OTHER"

val CANCEL_UNIT_REASONS: List<ReasonOption> = listOf(
    ReasonOption(value = "CUSTOMER_REQUEST", label = "Khách yêu cầu"),
    ReasonOption(value = "ORDER_ENTRY_ERROR", label = "Lỗi nhập đơn"),
    ReasonOption(value = "ITEM_UNAVAILABLE", label = "Món không có sẵn"),
    ReasonOption(value = CANCEL_UNIT_REASON_OTHER, label = "Lý do khác"),
)

val DEFAULT_CANCEL_UNIT_REASON: String = CANCEL_UNIT_REASONS.first().value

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
