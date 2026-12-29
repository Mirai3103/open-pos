package com.laffy.openpos.feature.sales.rules

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.ServiceSession

private const val DRAFT_EDITABLE = "EDITABLE"
private const val CHECK_OPEN = "OPEN"
private const val CHECK_TARGET_CURRENT_UNPAID = "CURRENT_UNPAID"

enum class ManualDiscountKind(val wireValue: String) {
    PERCENT("PERCENT"),
    FIXED("FIXED"),
}

enum class ManualDiscountScope {
    ITEM,
    BILL,
}

const val MAX_MANUAL_DISCOUNT_REASON_LENGTH = 200
const val MAX_ORDER_NOTE_LENGTH = 200

val QUICK_PERCENT_PRESETS: List<Long> = listOf(10L, 20L, 50L, 100L)

sealed interface ManualDiscountValidation {
    data class Valid(val value: Long, val reason: String) : ManualDiscountValidation
    data class Invalid(@StringRes val errorRes: Int) : ManualDiscountValidation
}

/**
 * Validates only the numeric discount value for [kind], returning the matching
 * error string resource or `null` when valid. Useful for immediate per-field
 * feedback even while the reason field is still empty.
 */
@StringRes
fun validateManualDiscountValue(
    kind: ManualDiscountKind,
    rawValue: String,
): Int? {
    val trimmedValue = rawValue.trim()
    if (trimmedValue.isEmpty()) {
        return R.string.manual_discount_error_value_required
    }
    if (!trimmedValue.all { it in '0'..'9' }) {
        return when (kind) {
            ManualDiscountKind.PERCENT -> R.string.manual_discount_error_percent_format
            ManualDiscountKind.FIXED -> R.string.manual_discount_error_fixed_format
        }
    }

    val parsed = trimmedValue.toLongOrNull()
    if (parsed == null || parsed <= 0L) {
        return when (kind) {
            ManualDiscountKind.PERCENT -> R.string.manual_discount_error_percent_range
            ManualDiscountKind.FIXED -> R.string.manual_discount_error_fixed_positive
        }
    }

    if (kind == ManualDiscountKind.PERCENT && parsed > 100L) {
        return R.string.manual_discount_error_percent_range
    }

    return null
}

fun validateManualDiscount(
    kind: ManualDiscountKind,
    rawValue: String,
    reason: String,
): ManualDiscountValidation {
    val trimmedReason = reason.trim()
    if (trimmedReason.isEmpty()) {
        return ManualDiscountValidation.Invalid(R.string.manual_discount_error_reason_required)
    }
    if (trimmedReason.codePointCount(0, trimmedReason.length) > MAX_MANUAL_DISCOUNT_REASON_LENGTH) {
        return ManualDiscountValidation.Invalid(R.string.manual_discount_error_reason_too_long)
    }

    val valueError = validateManualDiscountValue(kind, rawValue)
    if (valueError != null) {
        return ManualDiscountValidation.Invalid(valueError)
    }

    return ManualDiscountValidation.Valid(value = rawValue.trim().toLong(), reason = trimmedReason)
}

sealed interface OrderNoteValidation {
    data class Valid(val note: String) : OrderNoteValidation
    data class Invalid(@StringRes val errorRes: Int) : OrderNoteValidation
}

fun validateOrderNote(raw: String): OrderNoteValidation {
    val trimmed = raw.trim()
    if (trimmed.codePointCount(0, trimmed.length) > MAX_ORDER_NOTE_LENGTH) {
        return OrderNoteValidation.Invalid(R.string.order_note_error_too_long)
    }
    return OrderNoteValidation.Valid(trimmed)
}

fun formatManualDiscountSummary(discount: ManualDiscount?): String {
    if (discount == null || discount.value <= 0L) return ""
    return if (discount.kind == ManualDiscountKind.PERCENT.wireValue) {
        "${discount.value}%"
    } else {
        formatVnd(discount.value)
    }
}

fun isCheckDiscountsLocked(check: Check?): Boolean {
    return check == null ||
        check.state != CHECK_OPEN ||
        check.discountsLocked ||
        check.effectiveReceivedVnd > 0L ||
        check.payments.isNotEmpty()
}

fun latestOpenCheck(session: ServiceSession?): Check? {
    val open = listLiveChecks(session).filter { it.state == CHECK_OPEN }
    if (open.isEmpty()) return null

    return open.reduce { latest, candidate ->
        val latestAt = parseInstant(latest.createdAt)
        val candidateAt = parseInstant(candidate.createdAt)
        when {
            candidateAt != null && latestAt != null ->
                if (!candidateAt.isBefore(latestAt)) candidate else latest
            latestAt == null -> candidate
            else -> latest
        }
    }
}

sealed interface BillDiscountTarget {
    data class CheckTarget(val checkId: String, val current: ManualDiscount?) : BillDiscountTarget
    data class DraftTarget(val sessionId: String, val current: ManualDiscount?) : BillDiscountTarget
    data object Locked : BillDiscountTarget
    data object None : BillDiscountTarget
}

fun resolveBillDiscountTarget(session: ServiceSession?): BillDiscountTarget {
    if (session == null) return BillDiscountTarget.None

    val draft = session.draft
    val hasEditableDraft = draft?.state == DRAFT_EDITABLE
    val targetsExistingCheck = !hasEditableDraft ||
        (draft.checkTarget ?: CHECK_TARGET_CURRENT_UNPAID) == CHECK_TARGET_CURRENT_UNPAID

    if (targetsExistingCheck) {
        val target = latestOpenCheck(session)
        if (target != null) {
            return if (isCheckDiscountsLocked(target)) {
                BillDiscountTarget.Locked
            } else {
                BillDiscountTarget.CheckTarget(checkId = target.id, current = target.manualDiscount)
            }
        }
    }

    return if (hasEditableDraft) {
        BillDiscountTarget.DraftTarget(sessionId = session.id, current = draft.manualDiscount)
    } else {
        BillDiscountTarget.None
    }
}

fun strandedDraftDiscount(session: ServiceSession?): ManualDiscount? {
    val draft = session?.draft ?: return null
    if (draft.state != DRAFT_EDITABLE) return null
    return when (resolveBillDiscountTarget(session)) {
        is BillDiscountTarget.CheckTarget, BillDiscountTarget.Locked -> draft.manualDiscount
        is BillDiscountTarget.DraftTarget, BillDiscountTarget.None -> null
    }
}

fun zeroConfirmCheckForItem(session: ServiceSession?, committedItemId: String): Check? {
    val holdingChecks = listLiveChecks(session).filter { check ->
        check.allocations.any { allocation -> allocation.committedItemId == committedItemId }
    }
    if (holdingChecks.isEmpty()) return null

    return holdingChecks.firstOrNull { check ->
        check.allocations.all { allocation ->
            allocation.withdrawn || allocation.committedItemId == committedItemId
        }
    } ?: holdingChecks.first()
}

fun zeroConfirmDiscountAmountVnd(session: ServiceSession?, targetCheck: Check? = null): Long {
    if (targetCheck != null) {
        return maxOf(0L, targetCheck.chargeVnd + targetCheck.discountVnd)
    }
    val estimate = session?.draft?.estimate ?: return 0L
    return maxOf(0L, estimate.draftSubtotalVnd - estimate.addedChargeVnd)
}
