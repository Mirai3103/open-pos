package com.laffy.openpos.feature.tables.rules

import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.Instant

class UnassignedTest {
    private val nowMs = Instant.parse("2026-12-27T10:15:00Z").toEpochMilli()

    @Test
    fun excludesTakeawayAssignedAndNonActiveSessionsAndOrdersOldestFirst() {
        val sessions = listOf(
            ServiceSession(
                id = "s-takeaway",
                serviceNumber = "S00001",
                serviceMode = "TAKEAWAY",
                state = "ACTIVE",
                tables = emptyList(),
                createdAt = "2026-12-27T10:00:00Z",
            ),
            ServiceSession(
                id = "s-assigned",
                serviceNumber = "S00002",
                serviceMode = "DINE_IN",
                state = "ACTIVE",
                tables = listOf(SessionTable(id = "t1", name = "Bàn 1")),
                createdAt = "2026-12-27T10:01:00Z",
            ),
            ServiceSession(
                id = "s-closed",
                serviceNumber = "S00003",
                serviceMode = "DINE_IN",
                state = "CLOSED",
                tables = emptyList(),
                createdAt = "2026-12-27T10:02:00Z",
            ),
            ServiceSession(
                id = "s-newer",
                serviceNumber = "S00011",
                serviceMode = "DINE_IN",
                state = "ACTIVE",
                tables = emptyList(),
                createdAt = "2026-12-27T10:14:40Z",
            ),
            ServiceSession(
                id = "s-future",
                serviceNumber = "S00012",
                serviceMode = "DINE_IN",
                state = "ACTIVE",
                tables = emptyList(),
                createdAt = "2026-12-27T10:20:00Z",
            ),
            ServiceSession(
                id = "s-older",
                serviceNumber = "S00008",
                serviceMode = "DINE_IN",
                state = "ACTIVE",
                tables = emptyList(),
                createdAt = "2026-12-27T10:03:00Z",
            ),
        )

        assertEquals(
            listOf(
                UnassignedOrder(sessionId = "s-older", serviceNumber = "S00008", minutes = 12L),
                UnassignedOrder(sessionId = "s-newer", serviceNumber = "S00011", minutes = 0L),
                UnassignedOrder(sessionId = "s-future", serviceNumber = "S00012", minutes = 0L),
            ),
            unassignedOrders(sessions, nowMs),
        )
    }

    @Test
    fun handlesEmptySessionsAndMissingIdOrTimestamp() {
        assertEquals(emptyList<UnassignedOrder>(), unassignedOrders(emptyList(), nowMs))
        assertEquals(
            listOf(UnassignedOrder(sessionId = "s1", serviceNumber = "", minutes = 0L)),
            unassignedOrders(
                listOf(
                    ServiceSession(id = "", serviceMode = "DINE_IN", state = "ACTIVE"),
                    ServiceSession(id = "s1", serviceNumber = null, serviceMode = "DINE_IN", state = "ACTIVE", createdAt = null),
                ),
                nowMs,
            ),
        )
    }
}
