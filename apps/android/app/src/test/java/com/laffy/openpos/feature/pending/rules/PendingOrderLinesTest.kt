package com.laffy.openpos.feature.pending.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Order
import com.laffy.openpos.core.network.OrderItem
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.SelectedOption
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.core.network.UnitModifier
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PendingOrderLinesTest {
    @Test
    fun groupsUnitsByOrderItemSeparatingRemakeAndAssigningRounds() {
        val session = ServiceSession(
            id = "s-1",
            serviceNumber = "105",
            serviceMode = "DINE_IN",
            state = "ACTIVE",
            createdAt = "2026-12-28T10:00:00Z",
            orders = listOf(
                Order(
                    id = "o-2",
                    submittedAt = "2026-12-28T10:10:00Z",
                    items = listOf(OrderItem(id = "oi-2")),
                ),
                Order(
                    id = "o-1",
                    submittedAt = "2026-12-28T10:01:00Z",
                    items = listOf(OrderItem(id = "oi-1")),
                ),
            ),
            preparationUnits = listOf(
                PreparationUnit(
                    id = "u-2",
                    orderItemId = "oi-2",
                    state = "QUEUED",
                    itemName = "Trà đào",
                    sizeName = "M",
                    modifiers = listOf(UnitModifier("Đá", "Ít đá")),
                    preparationNote = "Không ống hút",
                    stationName = "Quầy trà",
                    priority = "STANDARD",
                ),
                PreparationUnit(
                    id = "u-1a",
                    orderItemId = "oi-1",
                    state = "WASTED",
                    itemName = "Cà phê sữa",
                    priority = "STANDARD",
                ),
                PreparationUnit(
                    id = "u-1b",
                    orderItemId = "oi-1",
                    state = "FULFILLED",
                    itemName = "Cà phê sữa",
                    priority = "STANDARD",
                ),
                PreparationUnit(
                    id = "u-1r",
                    orderItemId = "oi-1",
                    state = "IN_PREPARATION",
                    itemName = "Cà phê sữa",
                    priority = "REMAKE",
                ),
            ),
        )

        val lines = projectSessionLineItems(session)

        assertEquals(3, lines.size)
        // Round 1 original comes before Round 1 remake, then Round 2
        val original = lines[0]
        assertEquals(1, original.roundNumber)
        assertFalse(original.isRemake)
        assertEquals(1, original.quantity) // 2 total - 1 wasted
        assertEquals(1, original.fulfilledCount)
        assertEquals(1, original.wastedCount)
        assertTrue(original.allFulfilled)
        assertTrue(original.hasPartialRemoval)
        assertTrue(original.activeUnitIds.isEmpty())

        val remake = lines[1]
        assertEquals(1, remake.roundNumber)
        assertTrue(remake.isRemake)
        assertEquals(listOf("u-1r"), remake.activeUnitIds)
        assertEquals(1, remake.inPrepCount)

        val round2 = lines[2]
        assertEquals(2, round2.roundNumber)
        assertEquals("Trà đào", round2.itemName)
        assertEquals(listOf("Ít đá"), round2.modifiers)
        assertEquals("Không ống hút", round2.preparationNote)
        assertEquals("Quầy trà", round2.stationName)
        assertEquals(listOf("u-2"), round2.activeUnitIds)
    }

    @Test
    fun includesUnsubmittedAllocationsAndEditableDraftItemsAfterSubmitted() {
        val session = ServiceSession(
            id = "s-2",
            serviceNumber = "106",
            serviceMode = "DINE_IN",
            state = "ACTIVE",
            checks = listOf(
                Check(
                    id = "c-1",
                    state = "OPEN",
                    allocations = listOf(
                        Allocation(
                            id = "a-1",
                            name = "Bánh mì",
                            committedQuantity = 2,
                            allocatedQuantity = null,
                            submitted = false,
                            withdrawn = false,
                            modifiers = listOf(UnitModifier("Sốt", "Thêm pate")),
                        ),
                        Allocation(
                            id = "a-withdrawn",
                            name = "Bỏ qua",
                            allocatedQuantity = 1,
                            submitted = false,
                            withdrawn = true,
                        ),
                    ),
                ),
            ),
            draft = Draft(
                state = "EDITABLE",
                items = listOf(
                    DraftItem(
                        id = "d-1",
                        menuItemId = "m-1",
                        name = "Matcha đá xay",
                        sizeName = "L",
                        quantity = 3,
                        preparationNote = "Ít đá",
                        selectedOptions = listOf(SelectedOption(id = "o-1", name = "Trân châu")),
                    ),
                ),
            ),
        )

        val lines = projectSessionLineItems(session)

        assertEquals(2, lines.size)
        assertEquals(PendingOrderLineItemKind.UNSUBMITTED, lines[0].kind)
        assertEquals(2, lines[0].quantity)
        assertEquals(listOf("Thêm pate"), lines[0].modifiers)
        assertEquals(PendingOrderLineItemKind.DRAFT, lines[1].kind)
        assertEquals(3, lines[1].quantity)
        assertEquals(listOf("Trân châu"), lines[1].modifiers)
        assertNull(lines[1].roundNumber)
    }

    @Test
    fun unpaidDineInWithActiveUnitsEmitsDualBadgesAndMatchesBothFilters() {
        val dineInBoth = ServiceSession(
            id = "s-dine",
            serviceNumber = "201",
            serviceMode = "DINE_IN",
            state = "ACTIVE",
            createdAt = "2026-12-28T10:00:00Z",
            orderNote = "  Bàn gần cửa sổ  ",
            tables = listOf(SessionTable("t-1", "Bàn 3")),
            orders = listOf(Order(id = "o-1", submittedAt = "2026-12-28T10:01:00Z", items = listOf(OrderItem("oi-1")))),
            checks = listOf(Check(id = "c-1", state = "OPEN", chargeVnd = 45_000L, balanceVnd = 45_000L)),
            preparationUnits = listOf(
                PreparationUnit(id = "u-1", orderItemId = "oi-1", state = "QUEUED", itemName = "Bạc xỉu"),
            ),
        )
        val takeawayReady = ServiceSession(
            id = "s-ready",
            serviceNumber = "202",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            createdAt = "2026-12-28T10:05:00Z",
            orders = listOf(Order(id = "o-2", submittedAt = "2026-12-28T10:05:00Z", items = listOf(OrderItem("oi-2")))),
            checks = listOf(Check(id = "c-2", state = "SETTLED", chargeVnd = 35_000L, balanceVnd = 0L)),
            preparationUnits = listOf(
                PreparationUnit(id = "u-2", orderItemId = "oi-2", state = "FULFILLED", itemName = "Cà phê đen"),
            ),
        )

        val cards = buildPendingOrderCards(listOf(dineInBoth, takeawayReady))

        // READY_TO_CLOSE sorts first
        assertEquals(listOf("s-ready", "s-dine"), cards.map { it.sessionId })
        assertEquals(listOf(PendingOrderStatusBadge.READY_TO_CLOSE), cards[0].badges)
        assertEquals(PosPhase.READY_TO_CLOSE, cards[0].phase)

        val dineCard = cards[1]
        assertEquals(ServiceMode.DINE_IN, dineCard.serviceMode)
        assertEquals("Bàn gần cửa sổ", dineCard.orderNote)
        assertEquals(
            listOf(PendingOrderStatusBadge.IN_PREPARATION, PendingOrderStatusBadge.AWAITING_PAYMENT),
            dineCard.badges,
        )

        val counts = countByStatusFilter(cards)
        assertEquals(2, counts[PendingOrderStatusFilter.ALL])
        assertEquals(1, counts[PendingOrderStatusFilter.IN_PREPARATION])
        assertEquals(1, counts[PendingOrderStatusFilter.READY_TO_CLOSE])
        assertEquals(1, counts[PendingOrderStatusFilter.AWAITING_PAYMENT])
        assertEquals(0, counts[PendingOrderStatusFilter.OTHER])

        assertEquals(
            listOf("s-dine"),
            filterPendingOrderCards(cards, PendingOrderModeFilter.DINE_IN, PendingOrderStatusFilter.IN_PREPARATION, "bạc xỉu")
                .map { it.sessionId },
        )
        assertEquals(
            listOf("s-dine"),
            filterPendingOrderCards(cards, PendingOrderModeFilter.ALL, PendingOrderStatusFilter.AWAITING_PAYMENT, "bàn 3")
                .map { it.sessionId },
        )
    }

    @Test
    fun allCancelledLineKeepsTotalCountAndNoActiveUnits() {
        val session = ServiceSession(
            id = "s-cancel",
            serviceNumber = "203",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            preparationUnits = listOf(
                PreparationUnit(id = "u-1", orderItemId = "oi-1", state = "CANCELLED", itemName = "Trà sen"),
                PreparationUnit(id = "u-2", orderItemId = "oi-1", state = "CANCELLED", itemName = "Trà sen"),
            ),
        )

        val line = projectSessionLineItems(session).single()
        assertEquals(2, line.quantity)
        assertTrue(line.allCancelled)
        assertFalse(line.allFulfilled)
        assertFalse(line.hasPartialRemoval)
        assertTrue(line.activeUnitIds.isEmpty())
    }
}
