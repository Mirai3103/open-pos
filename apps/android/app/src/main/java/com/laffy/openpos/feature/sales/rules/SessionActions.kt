package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession

private const val SESSION_ACTIVE = "ACTIVE"
private const val SESSION_CLOSED = "CLOSED"
private const val SESSION_MERGED = "MERGED"
private const val DRAFT_EDITABLE = "EDITABLE"
private const val CHECK_OPEN = "OPEN"
private const val UNIT_QUEUED = "QUEUED"
private const val ABANDON_REASON_CUSTOMER_REQUEST = "CUSTOMER_REQUEST"
private const val ABANDON_REASON_CUSTOMER_LEFT = "CUSTOMER_LEFT"

/** Cancel reason for abandoning a takeaway session (`CUSTOMER_LEFT` once committed unpaid). */
fun takeawayAbandonReason(phase: PosPhase): String =
    if (phase == PosPhase.AWAITING_PAYMENT) ABANDON_REASON_CUSTOMER_LEFT else ABANDON_REASON_CUSTOMER_REQUEST

/** Cancel command triggered by a screen's cancel button, or none when unavailable. */
enum class CancelAction {
    ABANDON_TAKEAWAY,
    CLEAR_DRAFT,
    ABANDON_TABLE,
}

/** UI surface requesting the applicable cancel action for the current session. */
enum class CancelSurface {
    DRAFT,
    CHECK,
    DINE_IN_PANEL,
}

/**
 * True when an active takeaway session has no order yet but holds money or an unfinished refund,
 * so Abandon is blocked until the cashier refunds the customer first.
 */
fun holdsMoneyWithoutOrder(session: ServiceSession?): Boolean {
    if (session == null || session.state != SESSION_ACTIVE || isDineIn(session)) return false
    return session.orders.isEmpty() && !canAbandon(session)
}

private fun hasDraftItems(session: ServiceSession): Boolean {
    return session.draft?.state == DRAFT_EDITABLE && session.draft.items.isNotEmpty()
}

/** Returns which cancel action [surface] should offer for [session], or null if hidden. */
fun cancelActionFor(session: ServiceSession?, surface: CancelSurface): CancelAction? {
    if (session == null) return null
    val dineIn = isDineIn(session)
    return when (surface) {
        CancelSurface.DRAFT -> when {
            !dineIn -> if (canAbandon(session)) CancelAction.ABANDON_TAKEAWAY else null
            hasDraftItems(session) -> CancelAction.CLEAR_DRAFT
            else -> null
        }

        CancelSurface.CHECK ->
            if (!dineIn && canAbandon(session)) CancelAction.ABANDON_TAKEAWAY else null

        CancelSurface.DINE_IN_PANEL ->
            if (dineIn && canAbandon(session)) CancelAction.ABANDON_TABLE else null
    }
}

/**
 * True only when a dine-in session already has an order, still holds unsubmitted allocations,
 * and sending to the bar failed.
 */
fun canWithdrawRound(session: ServiceSession?, hasSendError: Boolean): Boolean {
    if (session == null || !isDineIn(session) || !hasSendError) return false
    return session.orders.isNotEmpty() && hasUnsubmittedWork(session)
}

/**
 * True when a live check carrying unsubmitted work still holds net received money
 * (`effectiveReceivedVnd > 0`), so withdrawing the round leaves a refund owed.
 */
fun withdrawRoundIsPaid(session: ServiceSession?): Boolean {
    return listLiveChecks(session).any { check ->
        check.effectiveReceivedVnd > 0L &&
            check.allocations.any { allocation -> !allocation.submitted && !allocation.withdrawn }
    }
}

private fun Check.holdsMoney(): Boolean {
    return effectiveReceivedVnd > 0L || pendingRefundVnd > 0L
}

/**
 * Returns `QUEUED` preparation units whose owning live check holds no money, avoiding
 * `PENDING_REFUND_FOR_CLOSURE` until POS has a refund flow. Falls back to checking all live
 * checks when a unit cannot be mapped to a specific check via `orderItemId`.
 */
fun selectCancellableQueuedUnits(session: ServiceSession?): List<PreparationUnit> {
    if (session == null || session.state != SESSION_ACTIVE) return emptyList()
    val queuedUnits = session.preparationUnits.filter { unit ->
        unit.id.isNotBlank() && unit.state == UNIT_QUEUED
    }
    if (queuedUnits.isEmpty()) return emptyList()

    val liveChecks = listLiveChecks(session)
    val anyLiveCheckHoldsMoney = liveChecks.any { it.holdsMoney() }

    val committedItemByOrderItem = buildMap {
        for (order in session.orders) {
            for (item in order.items) {
                if (item.id.isNotBlank() && !item.committedItemId.isNullOrBlank()) {
                    put(item.id, item.committedItemId)
                }
            }
        }
    }

    val checksByCommittedItem = mutableMapOf<String, MutableList<Check>>()
    for (check in liveChecks) {
        for (allocation in check.allocations) {
            val committedId = allocation.committedItemId?.takeIf { it.isNotBlank() } ?: continue
            if (allocation.withdrawn) continue
            val owners = checksByCommittedItem.getOrPut(committedId) { mutableListOf() }
            if (check !in owners) owners.add(check)
        }
    }

    return queuedUnits.filter { unit ->
        val committedId = unit.orderItemId?.takeIf { it.isNotBlank() }?.let { committedItemByOrderItem[it] }
        val owningChecks = committedId?.let { checksByCommittedItem[it] }
        if (!owningChecks.isNullOrEmpty()) {
            owningChecks.none { it.holdsMoney() }
        } else {
            !anyLiveCheckHoldsMoney
        }
    }
}

/** Summary of a dine-in session eligible as a target in the merge dialog. */
data class MergeCandidate(
    val sessionId: String,
    val tableLabel: String,
    val rounds: Int,
    val openTotalVnd: Long,
)

/** Converts [session] into a [MergeCandidate] summarizing its label, round count, and open bill. */
fun toMergeCandidate(session: ServiceSession): MergeCandidate {
    val openTotalVnd = listLiveChecks(session)
        .filter { it.state == CHECK_OPEN }
        .sumOf { it.balanceVnd }
    return MergeCandidate(
        sessionId = session.id,
        tableLabel = sessionName(session),
        rounds = session.orders.size,
        openTotalVnd = openTotalVnd,
    )
}

/** Returns all other active dine-in sessions in [active] formatted as [MergeCandidate]s. */
fun mergeCandidates(
    self: ServiceSession,
    active: List<ServiceSession>,
): List<MergeCandidate> {
    return active
        .filter { other ->
            other.id != self.id && other.state == SESSION_ACTIVE && isDineIn(other)
        }
        .map(::toMergeCandidate)
}

/** Decision for what the active session pointer should do after a read or refresh attempt. */
sealed interface SessionPointerAction {
    data object Keep : SessionPointerAction
    data object Drop : SessionPointerAction
    data class Follow(val sessionId: String) : SessionPointerAction
}

/**
 * Decides whether to keep, drop, or follow the active session pointer. Keeps cached `ACTIVE` or
 * `CLOSED` sessions on transient refresh errors; drops on 404 or when nothing has been read yet.
 */
fun nextSessionPointer(
    session: ServiceSession?,
    isNotFoundError: Boolean,
    hasAnyError: Boolean,
): SessionPointerAction {
    val anyError = hasAnyError || isNotFoundError
    if (anyError && (session == null || isNotFoundError)) {
        return SessionPointerAction.Drop
    }

    val state = session?.state
    if (state == SESSION_MERGED) {
        val into = session.mergedInto?.takeIf { it.isNotBlank() }
        return if (into != null) SessionPointerAction.Follow(into) else SessionPointerAction.Drop
    }
    if (!state.isNullOrEmpty() && state != SESSION_ACTIVE && state != SESSION_CLOSED) {
        return SessionPointerAction.Drop
    }
    return SessionPointerAction.Keep
}

/** Snapshot of an active session's tables captured before a merge removes them from the merged record. */
data class TableSnapshot(
    val label: String,
    val tableIds: List<String>,
)

/** Captures table label and ids for a dine-in or table-holding session, or null otherwise. */
fun tableSnapshot(session: ServiceSession?): TableSnapshot? {
    if (session == null) return null
    val tables = session.tables
    if (tables.isEmpty() && !isDineIn(session)) return null
    return TableSnapshot(
        label = sessionName(session),
        tableIds = tables.map { it.id }.filter { it.isNotBlank() },
    )
}

/** In-progress merge follow state tracking the original absorbed label and all absorbed table ids. */
data class PendingFollow(
    val fromLabel: String?,
    val absorbedTableIds: List<String>,
    val intoSessionId: String,
)

/**
 * Advances [current] by one merge hop into [intoSessionId], preserving the initial [fromLabel]
 * and accumulating absorbed table ids without duplicates.
 */
fun extendFollow(
    current: PendingFollow?,
    absorbed: TableSnapshot?,
    intoSessionId: String,
): PendingFollow {
    val ids = linkedSetOf<String>()
    current?.absorbedTableIds?.let(ids::addAll)
    absorbed?.tableIds?.let(ids::addAll)
    return PendingFollow(
        fromLabel = current?.fromLabel ?: absorbed?.label,
        absorbedTableIds = ids.toList(),
        intoSessionId = intoSessionId,
    )
}

/** Returns the survivor session id when [session] is `MERGED` and names one, else null. */
fun mergedSurvivorId(session: ServiceSession?): String? {
    return when (val next = nextSessionPointer(session, isNotFoundError = false, hasAnyError = false)) {
        is SessionPointerAction.Follow -> next.sessionId
        else -> null
    }
}

/** Resolved merge-follow banner strings after the survivor session loads. */
data class FollowNoticeData(
    val fromLabel: String?,
    val intoLabel: String,
)

/**
 * Resolves the merge notice once [into] is loaded and `ACTIVE`, stripping [absorbedTableIds] from
 * the survivor's table label so the notice reads "Bàn 4 -> Bàn 3" instead of "Bàn 3, Bàn 4".
 */
fun resolveFollowNotice(
    fromLabel: String?,
    into: ServiceSession?,
    absorbedTableIds: List<String> = emptyList(),
): FollowNoticeData? {
    if (into == null || into.state != SESSION_ACTIVE) return null
    val absorbedSet = absorbedTableIds.toSet()
    val own = into.tables.filter { it.id !in absorbedSet }
    val intoLabel = sessionName(if (own.isNotEmpty()) into.copy(tables = own) else into)
    return FollowNoticeData(
        fromLabel = fromLabel,
        intoLabel = intoLabel,
    )
}
