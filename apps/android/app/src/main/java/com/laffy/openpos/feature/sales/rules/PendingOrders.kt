package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates

data class PendingOrder(
    val sessionId: String,
    val serviceNumber: String,
    val phase: PosPhase,
    val progress: Progress,
    val totalVnd: Long,
    val isEstimate: Boolean,
    val itemNames: List<String>,
    val createdAt: String,
    val tableLabel: String? = null,
)


private const val DEFAULT_PRIORITY = 2
private const val MILLIS_PER_MINUTE = 60_000L

private fun phasePriority(phase: PosPhase): Int {
    return when (phase) {
        PosPhase.READY_TO_CLOSE -> 0
        PosPhase.AWAITING_SUBMIT -> 1
        else -> DEFAULT_PRIORITY
    }
}

private fun editableDraftItems(session: ServiceSession): List<DraftItem> {
    return if (session.draft?.state == WireStates.EDITABLE) session.draft.items else emptyList()
}

private fun itemNames(session: ServiceSession): List<String> {
    val committed = listLiveChecks(session).flatMap { check ->
        check.allocations.map { it.name }
    }
    return committed + editableDraftItems(session).map { it.name }
}

private fun pendingTotalVnd(session: ServiceSession): Long {
    val charged = listLiveChecks(session).sumOf { it.chargeVnd }
    return charged + draftSubtotal(editableDraftItems(session))
}

fun toPendingOrders(sessions: List<ServiceSession>): List<PendingOrder> {
    return sessions
        .filter { it.id.isNotBlank() }
        .map { session ->
            val dineIn = isDineIn(session)
            PendingOrder(
                sessionId = session.id,
                serviceNumber = session.serviceNumber.orEmpty(),
                phase = if (dineIn) dineInPhase(deriveDineInStatus(session)) else derivePosPhase(session),
                progress = preparationProgress(session),
                totalVnd = pendingTotalVnd(session),
                isEstimate = session.draft?.state == WireStates.EDITABLE,
                itemNames = itemNames(session).filter { it.isNotEmpty() },
                createdAt = session.createdAt.orEmpty(),
                tableLabel = if (dineIn) sessionTableLabel(session) else null,
            )
        }
        .sortedWith { a, b ->
            val byPriority = phasePriority(a.phase) - phasePriority(b.phase)
            if (byPriority != 0) {
                byPriority
            } else {
                val aInstant = parseInstant(a.createdAt)
                val bInstant = parseInstant(b.createdAt)
                if (aInstant != null && bInstant != null) {
                    aInstant.compareTo(bInstant)
                } else {
                    a.createdAt.compareTo(b.createdAt)
                }
            }
        }
}

fun countReadyToClose(orders: List<PendingOrder>): Int {
    return orders.count { it.phase == PosPhase.READY_TO_CLOSE }
}

fun minutesSince(createdAt: String, nowMs: Long): Long {
    val atMs = parseInstant(createdAt)?.toEpochMilli() ?: return 0L
    return maxOf(0L, (nowMs - atMs) / MILLIS_PER_MINUTE)
}

