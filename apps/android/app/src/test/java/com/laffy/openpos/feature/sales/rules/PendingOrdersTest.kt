package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Order
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

class PendingOrdersTest {
    private fun s(
        id: String = "s",
        serviceNumber: String? = "000",
        serviceMode: String? = "TAKEAWAY",
        state: String? = "ACTIVE",
        createdAt: String? = null,
        draft: Draft? = null,
        checks: List<Check> = emptyList(),
        orders: List<Order> = emptyList(),
        preparationUnits: List<PreparationUnit> = emptyList(),
        tables: List<SessionTable> = emptyList(),
    ) = ServiceSession(
        id = id,
        serviceNumber = serviceNumber,
        serviceMode = serviceMode,
        state = state,
        createdAt = createdAt,
        draft = draft,
        checks = checks,
        orders = orders,
        preparationUnits = preparationUnits,
        tables = tables,
    )

    private fun paid(submitted: Boolean) = listOf(
        Check(
            id = "c",
            state = "SETTLED",
            chargeVnd = 47_000L,
            allocations = listOf(Allocation(id = "a", name = "Cà phê sữa đá", submitted = submitted)),
        ),
    )

    @Test
    fun includesBothTakeawayAndDineInSessionsWithTableLabelsAndDineInPhase() {
        val orders = toPendingOrders(
            listOf(
                s(
                    id = "takeaway",
                    serviceMode = "TAKEAWAY",
                    createdAt = "2026-09-25T01:00:00Z",
                    checks = paid(false),
                ),
                s(
                    id = "dine-in-seated",
                    serviceMode = "DINE_IN",
                    createdAt = "2026-09-25T02:00:00Z",
                    tables = listOf(SessionTable(id = "t3", name = "Bàn 3")),
                    checks = paid(true),
                    orders = listOf(Order(id = "o1")),
                    preparationUnits = listOf(PreparationUnit(id = "u1", state = "FULFILLED")),
                ),
                s(
                    id = "dine-in-unassigned",
                    serviceMode = "DINE_IN",
                    createdAt = "2026-09-25T01:30:00Z",
                    tables = emptyList(),
                    checks = listOf(
                        Check(
                            id = "c-open",
                            state = "OPEN",
                            balanceVnd = 30_000L,
                            chargeVnd = 30_000L,
                            allocations = listOf(Allocation(id = "a2", name = "Bạc xỉu", submitted = true)),
                        ),
                    ),
                    orders = listOf(Order(id = "o2")),
                    preparationUnits = listOf(PreparationUnit(id = "u2", state = "QUEUED")),
                ),
            ),
        )
        // Ready-to-close dine-in comes first, then awaiting-submit takeaway, then awaiting-payment dine-in
        assertEquals(listOf("dine-in-seated", "takeaway", "dine-in-unassigned"), orders.map { it.sessionId })
        assertEquals(
            listOf(PosPhase.READY_TO_CLOSE, PosPhase.AWAITING_SUBMIT, PosPhase.AWAITING_PAYMENT),
            orders.map { it.phase },
        )
        assertEquals("Bàn 3", orders[0].tableLabel)
        assertNull(orders[1].tableLabel)
        assertEquals("Chưa có bàn", orders[2].tableLabel)
    }

    @Test
    fun putsReadyToCloseFirstThenAwaitingSubmitThenRestOldestFirst() {
        val orders = toPendingOrders(
            listOf(
                s(id = "drafting-old", createdAt = "2026-09-25T01:00:00Z", draft = Draft(state = "EDITABLE", items = emptyList())),
                s(
                    id = "cooking",
                    createdAt = "2026-09-25T00:30:00Z",
                    checks = paid(true),
                    preparationUnits = listOf(PreparationUnit(id = "u1", state = "QUEUED")),
                ),
                s(id = "unsent", createdAt = "2026-09-25T02:00:00Z", checks = paid(false)),
                s(
                    id = "ready",
                    createdAt = "2026-09-25T03:00:00Z",
                    checks = paid(true),
                    preparationUnits = listOf(PreparationUnit(id = "u2", state = "FULFILLED")),
                ),
            ),
        )
        assertEquals(listOf("ready", "unsent", "cooking", "drafting-old"), orders.map { it.sessionId })
        assertEquals(
            listOf(PosPhase.READY_TO_CLOSE, PosPhase.AWAITING_SUBMIT, PosPhase.IN_PREPARATION, PosPhase.DRAFTING),
            orders.map { it.phase },
        )
    }

    @Test
    fun totalsCommittedSessionFromItsChecksAndSummarizesItems() {
        val (order) = toPendingOrders(listOf(s(id = "x", checks = paid(false))))
        assertEquals(47_000L, order.totalVnd)
        assertEquals(listOf("Cà phê sữa đá"), order.itemNames)
    }

    @Test
    fun draftRowIsAnEstimateCommittedRowIsNot() {
        val draftSession = s(
            id = "draft-1",
            draft = Draft(
                state = "EDITABLE",
                items = listOf(DraftItem(id = "i1", menuItemId = "m1", name = "Trà đào", priceVnd = 35_000L, quantity = 1)),
            ),
        )
        val committedSession = s(id = "committed-1", checks = paid(false))

        val orders = toPendingOrders(listOf(draftSession, committedSession))
        val byId = orders.associateBy { it.sessionId }

        assertTrue(byId.getValue("draft-1").isEstimate)
        assertEquals(35_000L, byId.getValue("draft-1").totalVnd)
        assertFalse(byId.getValue("committed-1").isEstimate)
        assertEquals(47_000L, byId.getValue("committed-1").totalVnd)
    }

    @Test
    fun toleratesEmptyList() {
        assertEquals(emptyList<PendingOrder>(), toPendingOrders(emptyList()))
    }

    @Test
    fun countsOrdersReadyToClose() {
        val orders = toPendingOrders(
            listOf(
                s(id = "a", checks = paid(true), preparationUnits = listOf(PreparationUnit(id = "u1", state = "FULFILLED"))),
                s(id = "b", checks = paid(false)),
            ),
        )
        assertEquals(1, countReadyToClose(orders))
    }

    @Test
    fun ageCountsWholeMinutesNeverNegative() {
        val now = Instant.parse("2026-09-25T01:10:30Z").toEpochMilli()
        assertEquals(10L, minutesSince("2026-09-25T01:00:00Z", now))
        assertEquals(0L, minutesSince("2026-09-25T02:00:00Z", now))
        assertEquals(0L, minutesSince("garbage", now))

        val sevenLater = Instant.parse("2026-09-25T01:07:00Z").toEpochMilli()
        assertEquals(7L, minutesSince("2026-09-25T01:00:00Z", sevenLater))
        val thirtySecondsLater = Instant.parse("2026-09-25T01:00:30Z").toEpochMilli()
        assertEquals(0L, minutesSince("2026-09-25T01:00:00Z", thirtySecondsLater))
    }
}
