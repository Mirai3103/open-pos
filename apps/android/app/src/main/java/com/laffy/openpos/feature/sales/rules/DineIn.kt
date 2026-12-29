package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.ServiceSession

enum class ServiceMode { TAKEAWAY, DINE_IN }

enum class PaymentMethod { CASH, MANUAL_QR }

/** Independent facts derived from the server projection for a dine-in session. */
data class DineInStatus(
    val draftItemCount: Int,
    val hasEditableDraft: Boolean,
    val hasUnsubmittedWork: Boolean,
    val openCheck: Check?,
    val hasMultipleOpenChecks: Boolean,
    val progress: Progress,
    val canClose: Boolean,
    val canOrder: Boolean,
)

data class SendPlan(
    val commit: Boolean,
    val submit: Boolean,
)

private const val SESSION_ACTIVE = "ACTIVE"
private const val SERVICE_MODE_DINE_IN = "DINE_IN"
private const val DRAFT_EDITABLE = "EDITABLE"
private const val CHECK_OPEN = "OPEN"
private const val CHECK_SETTLED = "SETTLED"
private const val UNASSIGNED_TABLE_LABEL = "Chưa có bàn"

fun isDineIn(session: ServiceSession?): Boolean =
    session?.serviceMode == SERVICE_MODE_DINE_IN

fun hasMultipleOpenChecks(session: ServiceSession?): Boolean =
    listLiveChecks(session).count { it.state == CHECK_OPEN } > 1

fun canSwitchMode(session: ServiceSession?): Boolean {
    if (session == null) return true
    return session.state == SESSION_ACTIVE &&
        session.checks.isEmpty() &&
        session.orders.isEmpty()
}

fun deriveDineInStatus(session: ServiceSession?): DineInStatus {
    val draft = session?.draft
    val hasEditableDraft = draft?.state == DRAFT_EDITABLE
    val draftItemCount = if (hasEditableDraft) draft.items.size else 0
    val unsubmitted = hasUnsubmittedWork(session)
    val checks = listLiveChecks(session)
    val progress = preparationProgress(session)

    val allSettled = checks.isNotEmpty() && checks.all { it.state == CHECK_SETTLED }
    val noPendingRefund = session?.checks.orEmpty().all { it.pendingRefundVnd == 0L }
    val hasOrder = session?.orders.orEmpty().isNotEmpty()

    return DineInStatus(
        draftItemCount = draftItemCount,
        hasEditableDraft = hasEditableDraft,
        hasUnsubmittedWork = unsubmitted,
        openCheck = selectOpenCheck(session),
        hasMultipleOpenChecks = hasMultipleOpenChecks(session),
        progress = progress,
        canClose = allSettled && noPendingRefund && hasOrder && !unsubmitted && progress.done == progress.total,
        canOrder = !unsubmitted,
    )
}

/** Single summary phase for list rows, reusing takeaway phase labels and tones. */
fun dineInPhase(status: DineInStatus): PosPhase = when {
    status.canClose -> PosPhase.READY_TO_CLOSE
    status.hasUnsubmittedWork || status.draftItemCount > 0 -> PosPhase.AWAITING_SUBMIT
    status.openCheck != null -> PosPhase.AWAITING_PAYMENT
    status.progress.done < status.progress.total -> PosPhase.IN_PREPARATION
    else -> PosPhase.DRAFTING
}

/** A drafted round commits then submits; a committed-unsent round only submits. */
fun planSendToBar(status: DineInStatus): SendPlan {
    val commit = status.draftItemCount > 0
    return SendPlan(commit = commit, submit = commit || status.hasUnsubmittedWork)
}

/** Uncommitted draft items have no frozen price, so collecting waits until sent or cleared. */
fun canCollect(status: DineInStatus): Boolean =
    status.openCheck != null && !status.hasMultipleOpenChecks && status.draftItemCount == 0

/** Adding an item between rounds in dine-in first opens the next draft. */
fun needsNewRound(session: ServiceSession?): Boolean {
    if (session == null || !isDineIn(session)) return false
    return session.draft?.state != DRAFT_EDITABLE && !hasUnsubmittedWork(session)
}

fun sessionTableLabel(session: ServiceSession?): String {
    val names = session?.tables.orEmpty().map { it.name }.filter { it.isNotBlank() }
    return if (names.isNotEmpty()) names.joinToString(", ") else UNASSIGNED_TABLE_LABEL
}

fun sessionName(session: ServiceSession?): String {
    val tables = session?.tables.orEmpty()
    if (tables.isNotEmpty()) return sessionTableLabel(session)
    return "$UNASSIGNED_TABLE_LABEL #${session?.serviceNumber.orEmpty()}"
}

/** Returns table names when assigned, or null so payment UI falls back to the order number. */
fun paymentTableLabel(session: ServiceSession?): String? {
    return if (session?.tables.orEmpty().any { it.name.isNotBlank() }) {
        sessionTableLabel(session)
    } else {
        null
    }
}
