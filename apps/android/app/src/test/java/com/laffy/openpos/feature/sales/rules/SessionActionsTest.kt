package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Order
import com.laffy.openpos.core.network.OrderItem
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.Refund
import com.laffy.openpos.core.network.RefundCompletion
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SessionActionsTest {
    private fun session(
        id: String = "s1",
        serviceNumber: String? = "007",
        serviceMode: String? = "TAKEAWAY",
        state: String? = "ACTIVE",
        mergedInto: String? = null,
        tables: List<SessionTable> = emptyList(),
        draft: Draft? = null,
        checks: List<Check> = emptyList(),
        orders: List<Order> = emptyList(),
        preparationUnits: List<PreparationUnit> = emptyList(),
    ) = ServiceSession(
        id = id,
        serviceNumber = serviceNumber,
        serviceMode = serviceMode,
        state = state,
        mergedInto = mergedInto,
        tables = tables,
        draft = draft,
        checks = checks,
        orders = orders,
        preparationUnits = preparationUnits,
    )

    private fun dineIn(
        label: String,
        id: String = "s-$label",
        state: String? = "ACTIVE",
        mergedInto: String? = null,
        serviceNumber: String? = "007",
        tables: List<SessionTable> = listOf(SessionTable(id = "t-$label", name = label)),
        draft: Draft? = null,
        checks: List<Check> = emptyList(),
        orders: List<Order> = emptyList(),
        preparationUnits: List<PreparationUnit> = emptyList(),
    ) = session(
        id = id,
        serviceNumber = serviceNumber,
        serviceMode = "DINE_IN",
        state = state,
        mergedInto = mergedInto,
        tables = tables,
        draft = draft,
        checks = checks,
        orders = orders,
        preparationUnits = preparationUnits,
    )

    private fun check(
        id: String = "check-1",
        state: String? = "OPEN",
        mergedInto: String? = null,
        balanceVnd: Long = 60_000L,
        chargeVnd: Long = 60_000L,
        totalAppliedVnd: Long = 0L,
        totalRefundedVnd: Long = 0L,
        effectiveReceivedVnd: Long = 0L,
        pendingRefundVnd: Long = 0L,
        allocations: List<Allocation> = listOf(Allocation(id = "a1", name = "Bạc xỉu", submitted = true)),
        refunds: List<Refund> = emptyList(),
    ) = Check(
        id = id,
        state = state,
        mergedInto = mergedInto,
        createdAt = "2026-12-12T01:00:00Z",
        balanceVnd = balanceVnd,
        chargeVnd = chargeVnd,
        totalAppliedVnd = totalAppliedVnd,
        totalRefundedVnd = totalRefundedVnd,
        effectiveReceivedVnd = effectiveReceivedVnd,
        pendingRefundVnd = pendingRefundVnd,
        allocations = allocations,
        refunds = refunds,
    )

    private fun draftWith(count: Int) = Draft(
        id = "draft-1",
        state = "EDITABLE",
        items = List(count) { i ->
            DraftItem(id = "d$i", menuItemId = "m1", name = "Trà đào", quantity = 1)
        },
    )

    private val order = Order(id = "o1")

    // --- holdsMoneyWithoutOrder ---

    @Test
    fun holdsMoneyWithoutOrderTrueForTakeawayWithMoneyOrPendingRefundAndNoOrder() {
        val held = check(effectiveReceivedVnd = 60_000L)
        val pendingRefund = check(effectiveReceivedVnd = 0L, pendingRefundVnd = 25_000L)
        val unfinishedRefund = check(
            effectiveReceivedVnd = 0L,
            pendingRefundVnd = 0L,
            refunds = listOf(Refund(id = "r1", amountVnd = 30_000L, state = "PENDING")),
        )

        assertTrue(holdsMoneyWithoutOrder(session(checks = listOf(held))))
        assertTrue(holdsMoneyWithoutOrder(session(checks = listOf(pendingRefund))))
        assertTrue(holdsMoneyWithoutOrder(session(checks = listOf(unfinishedRefund))))
    }

    @Test
    fun holdsMoneyWithoutOrderFalseWhenAbandonableOrderedDineInOrMissing() {
        val held = check(effectiveReceivedVnd = 60_000L)
        val refunded = check(
            totalAppliedVnd = 60_000L,
            totalRefundedVnd = 60_000L,
            effectiveReceivedVnd = 0L,
            refunds = listOf(Refund(id = "r1", amountVnd = 60_000L, completion = RefundCompletion("rc1"))),
        )

        assertFalse(holdsMoneyWithoutOrder(session()))
        assertFalse(holdsMoneyWithoutOrder(session(checks = listOf(refunded))))
        assertFalse(holdsMoneyWithoutOrder(session(checks = listOf(held), orders = listOf(order))))
        assertFalse(holdsMoneyWithoutOrder(dineIn("Bàn 4", checks = listOf(held))))
        assertFalse(holdsMoneyWithoutOrder(session(state = "CLOSED", checks = listOf(held))))
        assertFalse(holdsMoneyWithoutOrder(null))
    }

    // --- cancelActionFor ---

    @Test
    fun cancelActionForMatrixAcrossSurfacesAndModes() {
        val paid = check(
            state = "SETTLED",
            balanceVnd = 0L,
            totalAppliedVnd = 60_000L,
            effectiveReceivedVnd = 60_000L,
        )

        // DRAFT surface
        assertEquals(CancelAction.ABANDON_TAKEAWAY, cancelActionFor(session(draft = draftWith(1)), CancelSurface.DRAFT))
        assertEquals(CancelAction.ABANDON_TAKEAWAY, cancelActionFor(session(draft = draftWith(0)), CancelSurface.DRAFT))
        assertNull(cancelActionFor(session(draft = draftWith(1), checks = listOf(paid)), CancelSurface.DRAFT))
        assertNull(cancelActionFor(session(draft = draftWith(1), orders = listOf(order)), CancelSurface.DRAFT))

        assertEquals(CancelAction.CLEAR_DRAFT, cancelActionFor(dineIn("Bàn 4", draft = draftWith(2)), CancelSurface.DRAFT))
        assertEquals(
            CancelAction.CLEAR_DRAFT,
            cancelActionFor(dineIn("Bàn 4", draft = draftWith(1), orders = listOf(order)), CancelSurface.DRAFT),
        )
        assertNull(cancelActionFor(dineIn("Bàn 4", draft = draftWith(0)), CancelSurface.DRAFT))
        assertNull(cancelActionFor(dineIn("Bàn 4"), CancelSurface.DRAFT))

        // CHECK surface
        assertEquals(CancelAction.ABANDON_TAKEAWAY, cancelActionFor(session(checks = listOf(check())), CancelSurface.CHECK))
        assertNull(cancelActionFor(session(checks = listOf(paid)), CancelSurface.CHECK))
        assertNull(cancelActionFor(session(checks = listOf(check()), orders = listOf(order)), CancelSurface.CHECK))
        assertNull(cancelActionFor(dineIn("Bàn 4", checks = listOf(check())), CancelSurface.CHECK))

        // DINE_IN_PANEL surface
        assertEquals(CancelAction.ABANDON_TABLE, cancelActionFor(dineIn("Bàn 4"), CancelSurface.DINE_IN_PANEL))
        assertEquals(
            CancelAction.ABANDON_TABLE,
            cancelActionFor(dineIn("Bàn 4", draft = draftWith(1), checks = listOf(check())), CancelSurface.DINE_IN_PANEL),
        )
        assertNull(
            cancelActionFor(dineIn("Bàn 4", orders = listOf(order), checks = listOf(check())), CancelSurface.DINE_IN_PANEL),
        )
        assertNull(cancelActionFor(dineIn("Bàn 4", checks = listOf(paid)), CancelSurface.DINE_IN_PANEL))
        assertNull(cancelActionFor(session(), CancelSurface.DINE_IN_PANEL))

        // Null session
        assertNull(cancelActionFor(null, CancelSurface.DRAFT))
        assertNull(cancelActionFor(null, CancelSurface.CHECK))
        assertNull(cancelActionFor(null, CancelSurface.DINE_IN_PANEL))
    }

    // --- takeawayAbandonReason ---

    @Test
    fun takeawayAbandonReasonUsesCustomerLeftOnlyWhenAwaitingPayment() {
        assertEquals("CUSTOMER_LEFT", takeawayAbandonReason(PosPhase.AWAITING_PAYMENT))
        assertEquals("CUSTOMER_REQUEST", takeawayAbandonReason(PosPhase.DRAFTING))
        assertEquals("CUSTOMER_REQUEST", takeawayAbandonReason(PosPhase.NO_SESSION))
        assertEquals("CUSTOMER_REQUEST", takeawayAbandonReason(PosPhase.AWAITING_SUBMIT))
        assertEquals("CUSTOMER_REQUEST", takeawayAbandonReason(PosPhase.IN_PREPARATION))
        assertEquals("CUSTOMER_REQUEST", takeawayAbandonReason(PosPhase.READY_TO_CLOSE))
    }

    // --- canWithdrawRound ---

    @Test
    fun canWithdrawRoundRequiresDineInSendErrorOrderAndUnsubmittedWork() {
        val stuck = dineIn(
            "Bàn 4",
            orders = listOf(order),
            checks = listOf(check(allocations = listOf(Allocation(id = "a1", name = "Bạc xỉu", submitted = false)))),
        )
        assertTrue(canWithdrawRound(stuck, hasSendError = true))
        assertFalse(canWithdrawRound(stuck, hasSendError = false))

        val noOrder = dineIn(
            "Bàn 4",
            checks = listOf(check(allocations = listOf(Allocation(id = "a1", name = "Bạc xỉu", submitted = false)))),
        )
        assertFalse(canWithdrawRound(noOrder, hasSendError = true))

        val sent = dineIn("Bàn 4", orders = listOf(order), checks = listOf(check()))
        assertFalse(canWithdrawRound(sent, hasSendError = true))

        assertFalse(canWithdrawRound(stuck.copy(serviceMode = "TAKEAWAY"), hasSendError = true))
        assertFalse(canWithdrawRound(null, hasSendError = true))
    }

    // --- withdrawRoundIsPaid ---

    @Test
    fun withdrawRoundIsPaidReadsNetReceivedOnLiveChecksWithUnsentWork() {
        val unsent = listOf(Allocation(id = "a1", name = "Bạc xỉu", submitted = false))
        val paid = dineIn(
            "Bàn 4",
            orders = listOf(order),
            checks = listOf(check(allocations = unsent, totalAppliedVnd = 30_000L, effectiveReceivedVnd = 30_000L)),
        )
        assertTrue(withdrawRoundIsPaid(paid))

        val unpaid = dineIn(
            "Bàn 4",
            orders = listOf(order),
            checks = listOf(check(allocations = unsent)),
        )
        assertFalse(withdrawRoundIsPaid(unpaid))

        val paidOtherCheck = dineIn(
            "Bàn 4",
            orders = listOf(order),
            checks = listOf(
                check(id = "c-sent", totalAppliedVnd = 50_000L, effectiveReceivedVnd = 50_000L),
                check(id = "c-unsent", allocations = unsent),
            ),
        )
        assertFalse(withdrawRoundIsPaid(paidOtherCheck))

        val withdrawnOrMerged = dineIn(
            "Bàn 4",
            orders = listOf(order),
            checks = listOf(
                check(
                    id = "c1",
                    allocations = listOf(Allocation(id = "a1", name = "X", submitted = false, withdrawn = true)),
                    effectiveReceivedVnd = 30_000L,
                ),
                check(id = "c2", state = "MERGED", allocations = unsent, effectiveReceivedVnd = 30_000L),
            ),
        )
        assertFalse(withdrawRoundIsPaid(withdrawnOrMerged))

        val fullyRefunded = dineIn(
            "Bàn 4",
            orders = listOf(order),
            checks = listOf(check(allocations = unsent, totalAppliedVnd = 30_000L, effectiveReceivedVnd = 0L)),
        )
        assertFalse(withdrawRoundIsPaid(fullyRefunded))

        val partiallyRefunded = dineIn(
            "Bàn 4",
            orders = listOf(order),
            checks = listOf(check(allocations = unsent, totalAppliedVnd = 30_000L, effectiveReceivedVnd = 10_000L)),
        )
        assertTrue(withdrawRoundIsPaid(partiallyRefunded))
        assertFalse(withdrawRoundIsPaid(null))
    }

    // --- selectCancellableQueuedUnits ---

    @Test
    fun selectCancellableQueuedUnitsFiltersByStateAndCheckMoney() {
        val paidTakeaway = session(
            orders = listOf(Order(id = "o1", items = listOf(OrderItem(id = "oi1", committedItemId = "ci1")))),
            checks = listOf(
                check(
                    state = "SETTLED",
                    balanceVnd = 0L,
                    totalAppliedVnd = 60_000L,
                    effectiveReceivedVnd = 60_000L,
                    allocations = listOf(
                        Allocation(id = "a1", committedItemId = "ci1", name = "Bạc xỉu", submitted = true),
                    ),
                ),
            ),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", orderItemId = "oi1", itemName = "Bạc xỉu", state = "QUEUED"),
            ),
        )
        assertEquals(emptyList<PreparationUnit>(), selectCancellableQueuedUnits(paidTakeaway))

        val mixedDineIn = dineIn(
            "Bàn 4",
            orders = listOf(
                Order(id = "o1", items = listOf(OrderItem(id = "oi1", committedItemId = "ci1"))),
                Order(id = "o2", items = listOf(OrderItem(id = "oi2", committedItemId = "ci2"))),
                Order(id = "o3", items = listOf(OrderItem(id = "oi3", committedItemId = "ci3"))),
            ),
            checks = listOf(
                check(
                    id = "chk-paid",
                    state = "SETTLED",
                    balanceVnd = 0L,
                    effectiveReceivedVnd = 45_000L,
                    allocations = listOf(
                        Allocation(id = "a1", committedItemId = "ci1", name = "Cà phê", submitted = true),
                    ),
                ),
                check(
                    id = "chk-unpaid",
                    state = "OPEN",
                    balanceVnd = 35_000L,
                    effectiveReceivedVnd = 0L,
                    allocations = listOf(
                        Allocation(id = "a2", committedItemId = "ci2", name = "Trà đào", submitted = true),
                    ),
                ),
                check(
                    id = "chk-pending-refund",
                    state = "OPEN",
                    balanceVnd = 0L,
                    effectiveReceivedVnd = 0L,
                    pendingRefundVnd = 10_000L,
                    allocations = listOf(
                        Allocation(id = "a3", committedItemId = "ci3", name = "Matcha", submitted = true),
                    ),
                ),
            ),
            preparationUnits = listOf(
                PreparationUnit(id = "u-paid", orderItemId = "oi1", itemName = "Cà phê", state = "QUEUED"),
                PreparationUnit(id = "u-unpaid", orderItemId = "oi2", itemName = "Trà đào", state = "QUEUED"),
                PreparationUnit(id = "u-refund", orderItemId = "oi3", itemName = "Matcha", state = "QUEUED"),
                PreparationUnit(id = "u-prep", orderItemId = "oi2", itemName = "Trà đào", state = "IN_PREPARATION"),
                PreparationUnit(id = "u-done", orderItemId = "oi2", itemName = "Trà đào", state = "FULFILLED"),
                PreparationUnit(id = "u-cancelled", orderItemId = "oi2", itemName = "Trà đào", state = "CANCELLED"),
            ),
        )
        assertEquals(listOf("u-unpaid"), selectCancellableQueuedUnits(mixedDineIn).map { it.id })
    }

    @Test
    fun selectCancellableQueuedUnitsFallsBackToAllLiveChecksWhenOrderItemIdMissing() {
        val unmappedWithPaidCheck = dineIn(
            "Bàn 4",
            checks = listOf(
                check(id = "c1", effectiveReceivedVnd = 30_000L),
                check(id = "c2", effectiveReceivedVnd = 0L),
            ),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", orderItemId = null, itemName = "Trà đào", state = "QUEUED"),
            ),
        )
        assertEquals(emptyList<PreparationUnit>(), selectCancellableQueuedUnits(unmappedWithPaidCheck))

        val unmappedAllUnpaid = dineIn(
            "Bàn 4",
            checks = listOf(
                check(id = "c1", effectiveReceivedVnd = 0L),
                check(id = "c-merged", state = "MERGED", effectiveReceivedVnd = 50_000L),
            ),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", orderItemId = null, itemName = "Trà đào", state = "QUEUED"),
            ),
        )
        assertEquals(listOf("u1"), selectCancellableQueuedUnits(unmappedAllUnpaid).map { it.id })

        assertEquals(emptyList<PreparationUnit>(), selectCancellableQueuedUnits(null))
        assertEquals(
            emptyList<PreparationUnit>(),
            selectCancellableQueuedUnits(
                session(state = "CLOSED", preparationUnits = listOf(PreparationUnit(id = "u1", state = "QUEUED"))),
            ),
        )
    }

    // --- mergeCandidates ---

    @Test
    fun mergeCandidatesExcludesSelfTakeawayAndNonActiveAndSumsOpenLiveChecks() {
        val self = dineIn("Bàn 4")
        val ban3 = dineIn(
            "Bàn 3",
            orders = listOf(order, Order(id = "o2")),
            checks = listOf(
                check(balanceVnd = 100_000L),
                check(id = "c2", balanceVnd = 85_000L),
                check(id = "c-settled", state = "SETTLED", balanceVnd = 20_000L),
                check(id = "c-merged", state = "MERGED", balanceVnd = 99_000L),
                check(id = "c-into", mergedInto = "c2", balanceVnd = 77_000L),
            ),
        )

        val candidates = mergeCandidates(
            self,
            listOf(
                self,
                ban3,
                session(id = "take"),
                dineIn("Bàn 7", state = "CLOSED"),
                dineIn("Bàn 8", state = "MERGED"),
            ),
        )

        assertEquals(
            listOf(
                MergeCandidate(
                    sessionId = "s-Bàn 3",
                    tableLabel = "Bàn 3",
                    rounds = 2,
                    openTotalVnd = 185_000L,
                ),
            ),
            candidates,
        )

        val tableless = dineIn("none", id = "s-none", serviceNumber = "S00008", tables = emptyList())
        assertEquals("Chưa có bàn #S00008", toMergeCandidate(tableless).tableLabel)
    }

    // --- nextSessionPointer ---

    @Test
    fun nextSessionPointerHandlesStatesAndErrors() {
        assertEquals(
            SessionPointerAction.Follow("s3"),
            nextSessionPointer(session(id = "s4", state = "MERGED", mergedInto = "s3"), isNotFoundError = false, hasAnyError = false),
        )
        assertEquals(
            SessionPointerAction.Drop,
            nextSessionPointer(session(id = "s4", state = "MERGED", mergedInto = null), isNotFoundError = false, hasAnyError = false),
        )
        assertEquals(
            SessionPointerAction.Drop,
            nextSessionPointer(session(id = "s4", state = "ABANDONED"), isNotFoundError = false, hasAnyError = false),
        )
        assertEquals(
            SessionPointerAction.Keep,
            nextSessionPointer(session(id = "s4", state = "ACTIVE"), isNotFoundError = false, hasAnyError = false),
        )
        assertEquals(
            SessionPointerAction.Keep,
            nextSessionPointer(session(id = "s4", state = "CLOSED"), isNotFoundError = false, hasAnyError = false),
        )
        assertEquals(
            SessionPointerAction.Keep,
            nextSessionPointer(null, isNotFoundError = false, hasAnyError = false),
        )
        assertEquals(
            SessionPointerAction.Keep,
            nextSessionPointer(session(id = "s4", state = null), isNotFoundError = false, hasAnyError = false),
        )

        // Error without session drops
        assertEquals(
            SessionPointerAction.Drop,
            nextSessionPointer(null, isNotFoundError = false, hasAnyError = true),
        )
        assertEquals(
            SessionPointerAction.Drop,
            nextSessionPointer(null, isNotFoundError = true, hasAnyError = true),
        )

        // Refresh error with cached session keeps ACTIVE/CLOSED, drops on 404, applies MERGED/ABANDONED
        assertEquals(
            SessionPointerAction.Keep,
            nextSessionPointer(session(id = "s4", state = "ACTIVE"), isNotFoundError = false, hasAnyError = true),
        )
        assertEquals(
            SessionPointerAction.Keep,
            nextSessionPointer(session(id = "s4", state = "CLOSED"), isNotFoundError = false, hasAnyError = true),
        )
        assertEquals(
            SessionPointerAction.Drop,
            nextSessionPointer(session(id = "s4", state = "ACTIVE"), isNotFoundError = true, hasAnyError = true),
        )
        assertEquals(
            SessionPointerAction.Follow("s3"),
            nextSessionPointer(session(id = "s4", state = "MERGED", mergedInto = "s3"), isNotFoundError = false, hasAnyError = true),
        )
        assertEquals(
            SessionPointerAction.Drop,
            nextSessionPointer(session(id = "s4", state = "ABANDONED"), isNotFoundError = false, hasAnyError = true),
        )
    }

    // --- tableSnapshot, extendFollow, mergedSurvivorId, resolveFollowNotice ---

    @Test
    fun tableSnapshotAndMergeFollowHelpersTrackChainedMergesAndCleanSurvivorLabel() {
        assertEquals(
            TableSnapshot(label = "Bàn 4", tableIds = listOf("t-Bàn 4")),
            tableSnapshot(dineIn("Bàn 4")),
        )
        assertEquals(
            TableSnapshot(label = "Chưa có bàn #S00008", tableIds = emptyList()),
            tableSnapshot(dineIn("none", serviceNumber = "S00008", tables = emptyList())),
        )
        assertNull(tableSnapshot(session(tables = emptyList())))
        assertNull(tableSnapshot(null))

        val four = TableSnapshot(label = "Bàn 4", tableIds = listOf("t4"))
        val five = TableSnapshot(label = "Bàn 3, Bàn 4", tableIds = listOf("t3", "t4"))
        val first = extendFollow(null, four, "s3")
        assertEquals(PendingFollow(fromLabel = "Bàn 4", absorbedTableIds = listOf("t4"), intoSessionId = "s3"), first)

        val chained = extendFollow(first, five, "s9")
        assertEquals(PendingFollow(fromLabel = "Bàn 4", absorbedTableIds = listOf("t4", "t3"), intoSessionId = "s9"), chained)
        assertEquals(first, extendFollow(first, four, "s3"))
        assertEquals(PendingFollow(fromLabel = null, absorbedTableIds = emptyList(), intoSessionId = "s3"), extendFollow(null, null, "s3"))

        assertEquals("s3", mergedSurvivorId(dineIn("Bàn 4", state = "MERGED", mergedInto = "s3")))
        assertNull(mergedSurvivorId(dineIn("Bàn 4", state = "ACTIVE")))
        assertNull(mergedSurvivorId(dineIn("Bàn 4", state = "CLOSED")))
        assertNull(mergedSurvivorId(dineIn("Bàn 4", state = "MERGED", mergedInto = null)))
        assertNull(mergedSurvivorId(null))

        fun survivor(vararg names: String) = dineIn(
            "Bàn 3",
            tables = names.map { SessionTable(id = "t-$it", name = it) },
        )

        assertEquals(
            FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 3"),
            resolveFollowNotice("Bàn 4", survivor("Bàn 3", "Bàn 4"), listOf("t-Bàn 4")),
        )
        assertEquals(
            FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 3"),
            resolveFollowNotice("Bàn 4", survivor("Bàn 3", "Bàn 4", "Bàn 5"), listOf("t-Bàn 4", "t-Bàn 5")),
        )
        assertEquals(
            FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 2, Bàn 3"),
            resolveFollowNotice("Bàn 4", survivor("Bàn 2", "Bàn 3", "Bàn 4"), listOf("t-Bàn 4")),
        )
        assertEquals(
            FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 4"),
            resolveFollowNotice("Bàn 4", survivor("Bàn 4"), listOf("t-Bàn 4")),
        )
        assertEquals(
            FollowNoticeData(fromLabel = null, intoLabel = "Bàn 3"),
            resolveFollowNotice(null, dineIn("Bàn 3"), emptyList()),
        )
        assertNull(resolveFollowNotice("Bàn 4", null, emptyList()))
        assertNull(resolveFollowNotice("Bàn 4", dineIn("Bàn 3", state = "MERGED"), emptyList()))
    }
}
