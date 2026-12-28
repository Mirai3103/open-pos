package com.laffy.openpos.feature.tables.rules

import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.rules.minutesSince
import com.laffy.openpos.feature.sales.rules.parseInstant

data class UnassignedOrder(
    val sessionId: String,
    val serviceNumber: String,
    val minutes: Long,
)

private const val SESSION_ACTIVE = "ACTIVE"
private const val SERVICE_MODE_DINE_IN = "DINE_IN"

/** Active dine-in sessions with no table assigned, ordered oldest-first. */
fun unassignedOrders(sessions: List<ServiceSession>, nowMs: Long): List<UnassignedOrder> {
    return sessions
        .filter { session ->
            session.id.isNotBlank() &&
                session.state == SESSION_ACTIVE &&
                session.serviceMode == SERVICE_MODE_DINE_IN &&
                session.tables.isEmpty()
        }
        .sortedBy { session ->
            parseInstant(session.createdAt)?.toEpochMilli() ?: 0L
        }
        .map { session ->
            UnassignedOrder(
                sessionId = session.id,
                serviceNumber = session.serviceNumber.orEmpty(),
                minutes = minutesSince(session.createdAt.orEmpty(), nowMs),
            )
        }
}
