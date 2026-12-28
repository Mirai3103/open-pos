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

class DineInTest {
    private fun allocation(submitted: Boolean) = Allocation(
        id = "a1",
        name = "Bạc xỉu",
        allocatedQuantity = 1,
        amountVnd = 30_000L,
        submitted = submitted,
    )

    private fun check(
        id: String? = null,
        state: String = "OPEN",
        submitted: Boolean = true,
        pendingRefundVnd: Long = 0L,
    ) = Check(
        id = id ?: "check-$state",
        state = state,
        chargeVnd = 30_000L,
        balanceVnd = if (state == "OPEN") 30_000L else 0L,
        createdAt = "2026-09-27T01:00:00Z",
        pendingRefundVnd = pendingRefundVnd,
        allocations = listOf(allocation(submitted)),
        payments = emptyList(),
    )

    private fun session(
        id: String = "s1",
        serviceNumber: String? = "012",
        serviceMode: String? = "DINE_IN",
        state: String? = "ACTIVE",
        tables: List<SessionTable> = listOf(
            SessionTable(id = "t1", name = "Bàn 1"),
            SessionTable(id = "t2", name = "Bàn 2"),
        ),
        draft: Draft? = null,
        checks: List<Check> = emptyList(),
        orders: List<Order> = emptyList(),
        preparationUnits: List<PreparationUnit> = emptyList(),
    ) = ServiceSession(
        id = id,
        serviceNumber = serviceNumber,
        serviceMode = serviceMode,
        state = state,
        tables = tables,
        draft = draft,
        checks = checks,
        orders = orders,
        preparationUnits = preparationUnits,
    )

    private fun editableDraft(count: Int) = Draft(
        state = "EDITABLE",
        items = List(count) { i ->
            DraftItem(id = "d$i", menuItemId = "m1", name = "Trà đào", quantity = 1)
        },
    )

    private val order = Order(id = "o1")
    private fun unit(state: String) = PreparationUnit(id = "u-$state", state = state)

    // --- deriveDineInStatus ---

    @Test
    fun deriveDineInStatusReadsFreshSessionWithEmptyEditableDraft() {
        val status = deriveDineInStatus(session(draft = editableDraft(0)))
        assertTrue(status.hasEditableDraft)
        assertEquals(0, status.draftItemCount)
        assertNull(status.openCheck)
        assertFalse(status.canClose)
        assertTrue(status.canOrder)
    }

    @Test
    fun deriveDineInStatusCountsDraftItemsOnlyWhileDraftIsEditable() {
        assertEquals(2, deriveDineInStatus(session(draft = editableDraft(2))).draftItemCount)
        assertEquals(
            0,
            deriveDineInStatus(
                session(
                    draft = Draft(
                        state = "COMMITTED",
                        items = listOf(DraftItem(id = "x", menuItemId = "m1", name = "Trà", quantity = 1)),
                    ),
                ),
            ).draftItemCount,
        )
    }

    @Test
    fun deriveDineInStatusBlocksOrderingWhileCommittedRoundUnsubmitted() {
        val status = deriveDineInStatus(session(checks = listOf(check(state = "OPEN", submitted = false))))
        assertTrue(status.hasUnsubmittedWork)
        assertFalse(status.canOrder)
    }

    @Test
    fun deriveDineInStatusExposesOpenCheckOnceSubmittedButUnpaid() {
        val status = deriveDineInStatus(
            session(
                checks = listOf(check(state = "OPEN", submitted = true)),
                orders = listOf(order),
                preparationUnits = listOf(unit("QUEUED")),
            ),
        )
        assertEquals("check-OPEN", status.openCheck?.id)
        assertTrue(status.canOrder)
        assertFalse(status.canClose)
    }

    @Test
    fun deriveDineInStatusAllowsCloseWhenSettledSubmittedOrderedAndAllUnitsTerminal() {
        val status = deriveDineInStatus(
            session(
                checks = listOf(check(state = "SETTLED", submitted = true)),
                orders = listOf(order),
                preparationUnits = listOf(unit("FULFILLED"), unit("WASTED")),
            ),
        )
        assertTrue(status.canClose)
    }

    @Test
    fun deriveDineInStatusDoesNotLetEmptyEditableDraftBlockClosure() {
        val status = deriveDineInStatus(
            session(
                draft = editableDraft(0),
                checks = listOf(check(state = "SETTLED", submitted = true)),
                orders = listOf(order),
                preparationUnits = listOf(unit("FULFILLED")),
            ),
        )
        assertTrue(status.canClose)
    }

    @Test
    fun deriveDineInStatusRefusesClosureWhileUnitInPreparation() {
        val status = deriveDineInStatus(
            session(
                checks = listOf(check(state = "SETTLED", submitted = true)),
                orders = listOf(order),
                preparationUnits = listOf(unit("READY")),
            ),
        )
        assertFalse(status.canClose)
    }

    @Test
    fun deriveDineInStatusRefusesClosureWhileRefundIsPending() {
        val status = deriveDineInStatus(
            session(
                checks = listOf(check(state = "SETTLED", submitted = true, pendingRefundVnd = 5_000L)),
                orders = listOf(order),
                preparationUnits = listOf(unit("FULFILLED")),
            ),
        )
        assertFalse(status.canClose)
    }

    @Test
    fun deriveDineInStatusFlagsMultipleOpenChecksAndBlocksCollect() {
        val status = deriveDineInStatus(
            session(
                checks = listOf(
                    check(id = "check-1", state = "OPEN", submitted = true),
                    check(id = "check-2", state = "OPEN", submitted = true),
                ),
                orders = listOf(order),
            ),
        )
        assertTrue(status.hasMultipleOpenChecks)
        assertFalse(canCollect(status))
    }

    // --- dineInPhase ---

    @Test
    fun dineInPhasePrefersClosureThenUnsentThenPaymentThenBarThenDrafting() {
        val ready = deriveDineInStatus(
            session(
                checks = listOf(check(state = "SETTLED", submitted = true)),
                orders = listOf(order),
                preparationUnits = listOf(unit("FULFILLED")),
            ),
        )
        assertEquals(PosPhase.READY_TO_CLOSE, dineInPhase(ready))

        val drafting = deriveDineInStatus(
            session(
                draft = editableDraft(1),
                checks = listOf(check(state = "OPEN", submitted = true)),
                orders = listOf(order),
            ),
        )
        assertEquals(PosPhase.AWAITING_SUBMIT, dineInPhase(drafting))

        val unpaid = deriveDineInStatus(
            session(
                checks = listOf(check(state = "OPEN", submitted = true)),
                orders = listOf(order),
                preparationUnits = listOf(unit("QUEUED")),
            ),
        )
        assertEquals(PosPhase.AWAITING_PAYMENT, dineInPhase(unpaid))

        val cooking = deriveDineInStatus(
            session(
                checks = listOf(check(state = "SETTLED", submitted = true)),
                orders = listOf(order),
                preparationUnits = listOf(unit("QUEUED")),
            ),
        )
        assertEquals(PosPhase.IN_PREPARATION, dineInPhase(cooking))

        assertEquals(PosPhase.DRAFTING, dineInPhase(deriveDineInStatus(session(draft = editableDraft(0)))))
    }

    // --- planSendToBar ---

    @Test
    fun planSendToBarCoversDraftCommitCommittedUnsentAndEmpty() {
        assertEquals(
            SendPlan(commit = true, submit = true),
            planSendToBar(deriveDineInStatus(session(draft = editableDraft(2)))),
        )
        assertEquals(
            SendPlan(commit = false, submit = true),
            planSendToBar(deriveDineInStatus(session(checks = listOf(check(state = "OPEN", submitted = false))))),
        )
        assertEquals(
            SendPlan(commit = false, submit = false),
            planSendToBar(deriveDineInStatus(session(draft = editableDraft(0)))),
        )
    }

    // --- canCollect ---

    @Test
    fun canCollectNeedsOneOpenCheckAndEmptyDraft() {
        assertTrue(
            canCollect(
                deriveDineInStatus(
                    session(checks = listOf(check(state = "OPEN", submitted = true)), orders = listOf(order)),
                ),
            ),
        )
        assertFalse(
            canCollect(
                deriveDineInStatus(
                    session(
                        draft = editableDraft(1),
                        checks = listOf(check(state = "OPEN", submitted = true)),
                        orders = listOf(order),
                    ),
                ),
            ),
        )
        assertFalse(canCollect(deriveDineInStatus(session(draft = editableDraft(0)))))
    }

    // --- needsNewRound ---

    @Test
    fun needsNewRoundOpensRoundOnlyForDineInWithoutEditableDraftOrUnsentWork() {
        assertTrue(
            needsNewRound(
                session(checks = listOf(check(state = "OPEN", submitted = true)), orders = listOf(order)),
            ),
        )
        assertFalse(needsNewRound(session(draft = editableDraft(0))))
        assertFalse(needsNewRound(session(checks = listOf(check(state = "OPEN", submitted = false)))))
        assertFalse(needsNewRound(session(serviceMode = "TAKEAWAY")))
        assertFalse(needsNewRound(null))
    }

    // --- canSwitchMode ---

    @Test
    fun canSwitchModeAllowsNullOrActiveDraftOnlyAndBlocksChecksOrdersOrClosed() {
        assertTrue(canSwitchMode(null))
        assertTrue(canSwitchMode(session(draft = editableDraft(2), checks = emptyList(), orders = emptyList())))
        assertFalse(canSwitchMode(session(checks = listOf(check(state = "OPEN", submitted = false)))))
        assertFalse(canSwitchMode(session(checks = listOf(Check(id = "c-merged", state = "MERGED")))))
        assertFalse(canSwitchMode(session(checks = listOf(Check(id = "c-voided", state = "ABANDONED")))))
        assertFalse(canSwitchMode(session(orders = listOf(order))))
        assertFalse(canSwitchMode(session(state = "CLOSED")))
    }

    // --- labels & isDineIn ---

    @Test
    fun labelsFormatTablesOrFallbackAndRecognizeDineIn() {
        assertEquals("Bàn 1, Bàn 2", sessionTableLabel(session()))
        assertEquals("Chưa có bàn", sessionTableLabel(session(tables = emptyList())))

        assertEquals("Bàn 1, Bàn 2", sessionName(session()))
        assertEquals("Chưa có bàn #012", sessionName(session(tables = emptyList())))
        assertEquals("Chưa có bàn #", sessionName(session(serviceNumber = null, tables = emptyList())))

        assertEquals("Bàn 1, Bàn 2", paymentTableLabel(session()))
        assertNull(paymentTableLabel(session(tables = emptyList())))
        assertNull(paymentTableLabel(null))

        assertTrue(isDineIn(session()))
        assertFalse(isDineIn(session(serviceMode = "TAKEAWAY")))
        assertFalse(isDineIn(null))
    }
}
