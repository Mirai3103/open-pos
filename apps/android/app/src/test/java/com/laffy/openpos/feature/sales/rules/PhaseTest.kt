package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.Order
import com.laffy.openpos.core.network.Payment
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.Refund
import com.laffy.openpos.core.network.RefundCompletion
import com.laffy.openpos.core.network.SelectedOption
import com.laffy.openpos.core.network.ServiceSession
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PhaseTest {
    private fun session(
        id: String = "session-1",
        serviceNumber: String? = "007",
        serviceMode: String? = "TAKEAWAY",
        state: String? = "ACTIVE",
        draft: Draft? = null,
        checks: List<Check> = emptyList(),
        orders: List<Order> = emptyList(),
        preparationUnits: List<PreparationUnit> = emptyList(),
    ) = ServiceSession(
        id = id,
        serviceNumber = serviceNumber,
        serviceMode = serviceMode,
        state = state,
        salesShiftId = "shift-1",
        draft = draft,
        checks = checks,
        orders = orders,
        preparationUnits = preparationUnits,
    )

    private fun check(
        id: String = "check-1",
        state: String? = "OPEN",
        mergedInto: String? = null,
        createdAt: String? = "2026-12-12T01:00:00Z",
        balanceVnd: Long = 60_000L,
        chargeVnd: Long = 60_000L,
        totalAppliedVnd: Long = 0L,
        totalRefundedVnd: Long = 0L,
        effectiveReceivedVnd: Long = 0L,
        pendingRefundVnd: Long = 0L,
        allocations: List<Allocation> = listOf(Allocation(id = "a1", name = "Bạc xỉu", submitted = true)),
        payments: List<Payment> = emptyList(),
        refunds: List<Refund> = emptyList(),
    ) = Check(
        id = id,
        state = state,
        mergedInto = mergedInto,
        createdAt = createdAt,
        balanceVnd = balanceVnd,
        chargeVnd = chargeVnd,
        totalAppliedVnd = totalAppliedVnd,
        totalRefundedVnd = totalRefundedVnd,
        effectiveReceivedVnd = effectiveReceivedVnd,
        pendingRefundVnd = pendingRefundVnd,
        allocations = allocations,
        payments = payments,
        refunds = refunds,
    )

    private val editableDraft = Draft(id = "draft-1", state = "EDITABLE", checkTarget = "SAME_CHECK", items = emptyList())

    // --- derivePosPhase (from phase.test.ts) ---

    @Test
    fun reportsNoSessionWithoutASession() {
        assertEquals(PosPhase.NO_SESSION, derivePosPhase(null))
    }

    @Test
    fun reportsDraftingWhileAnEditableDraftStands() {
        assertEquals(PosPhase.DRAFTING, derivePosPhase(session(draft = editableDraft)))
    }

    @Test
    fun reportsAwaitingPaymentOnceDraftCommittedAndCheckIsOpen() {
        val committed = session(
            checks = listOf(check(id = "check-1", state = "OPEN", balanceVnd = 47_000L, createdAt = "2026-09-24T01:00:00Z")),
        )
        assertEquals(PosPhase.AWAITING_PAYMENT, derivePosPhase(committed))
    }

    @Test
    fun reportsReadyToCloseForSettledSessionWithNothingUnsubmittedAndNoUnits() {
        val settled = session(
            checks = listOf(check(id = "check-1", state = "SETTLED", balanceVnd = 0L, totalAppliedVnd = 47_000L, allocations = emptyList())),
        )
        assertEquals(PosPhase.READY_TO_CLOSE, derivePosPhase(settled))
    }

    @Test
    fun reportsAwaitingSubmitWhileSettledCheckCarriesUnsubmittedWork() {
        val paid = session(
            checks = listOf(
                check(
                    id = "check-1",
                    state = "SETTLED",
                    balanceVnd = 0L,
                    allocations = listOf(Allocation(id = "a1", name = "Cà phê", submitted = false)),
                ),
            ),
        )
        assertEquals(PosPhase.AWAITING_SUBMIT, derivePosPhase(paid))
    }

    @Test
    fun reportsInPreparationOnceSubmittedWhileUnitIsStillInKitchen() {
        val submitted = session(
            checks = listOf(check(id = "check-1", state = "SETTLED", balanceVnd = 0L)),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", state = "FULFILLED"),
                PreparationUnit(id = "u2", state = "IN_PREPARATION"),
            ),
        )
        assertEquals(PosPhase.IN_PREPARATION, derivePosPhase(submitted))
    }

    @Test
    fun reportsReadyToCloseWhenEveryUnitIsTerminal() {
        val done = session(
            checks = listOf(check(id = "check-1", state = "SETTLED", balanceVnd = 0L)),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", state = "FULFILLED"),
                PreparationUnit(id = "u2", state = "CANCELLED"),
                PreparationUnit(id = "u3", state = "WASTED"),
            ),
        )
        assertEquals(PosPhase.READY_TO_CLOSE, derivePosPhase(done))
    }

    @Test
    fun keepsInPreparationWhileRemakeOfWastedUnitIsQueued() {
        val remaking = session(
            checks = listOf(check(id = "check-1", state = "SETTLED", balanceVnd = 0L)),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", state = "WASTED"),
                PreparationUnit(id = "u2", state = "QUEUED"),
            ),
        )
        assertEquals(PosPhase.IN_PREPARATION, derivePosPhase(remaking))
    }

    @Test
    fun reportsAwaitingPaymentWhenSettledCheckSitsBesideOpenOne() {
        val mixed = session(
            checks = listOf(
                check(id = "check-1", state = "SETTLED", balanceVnd = 0L, allocations = emptyList()),
                check(id = "check-2", state = "OPEN", balanceVnd = 12_000L, allocations = emptyList()),
            ),
        )
        assertEquals(PosPhase.AWAITING_PAYMENT, derivePosPhase(mixed))
    }

    @Test
    fun fallsBackToNoSessionWhenDraftGoneAndNoCheckExists() {
        assertEquals(PosPhase.NO_SESSION, derivePosPhase(session(checks = emptyList())))
    }

    @Test
    fun ignoresCheckThatWasMergedAway() {
        val merged = session(
            checks = listOf(
                check(id = "check-1", state = "MERGED", mergedInto = "check-2", allocations = emptyList()),
                check(id = "check-2", state = "SETTLED", balanceVnd = 0L, allocations = emptyList()),
            ),
        )
        assertEquals(PosPhase.READY_TO_CLOSE, derivePosPhase(merged))
    }

    // --- selectOpenCheck (from phase.test.ts) ---

    @Test
    fun selectsOldestOpenCheck() {
        val s = session(
            checks = listOf(
                check(id = "newer", state = "OPEN", createdAt = "2026-09-24T03:00:00Z"),
                check(id = "older", state = "OPEN", createdAt = "2026-09-24T01:00:00Z"),
            ),
        )
        assertEquals("older", selectOpenCheck(s)?.id)
    }

    @Test
    fun selectOpenCheckComparesInstantsAcrossOffsets() {
        val s = session(
            checks = listOf(
                check(id = "later", state = "OPEN", createdAt = "2026-09-24T09:00:00+07:00"), // 02:00Z
                check(id = "earlier", state = "OPEN", createdAt = "2026-09-24T01:30:00Z"),
            ),
        )
        assertEquals("earlier", selectOpenCheck(s)?.id)
    }

    @Test
    fun selectOpenCheckReturnsNullWhenNothingIsOpen() {
        assertNull(selectOpenCheck(session(checks = listOf(check(id = "c", state = "SETTLED")))))
        assertNull(selectOpenCheck(null))
    }

    // --- listLiveChecks and findCheckById (from phase.test.ts) ---

    @Test
    fun dropsMergedChecksAndFindsById() {
        val s = session(
            checks = listOf(
                check(id = "gone", state = "MERGED", mergedInto = "kept"),
                check(id = "kept", state = "SETTLED"),
            ),
        )
        assertEquals(listOf("kept"), listLiveChecks(s).map { it.id })
        assertEquals("kept", findCheckById(s, "kept")?.id)
        assertNull(findCheckById(s, "gone"))
    }

    // --- preparation helpers (from phase.test.ts) ---

    @Test
    fun treatsFulfilledCancelledAndWastedAsTerminal() {
        assertTrue(isTerminalUnit(PreparationUnit(id = "1", state = "FULFILLED")))
        assertTrue(isTerminalUnit(PreparationUnit(id = "2", state = "CANCELLED")))
        assertTrue(isTerminalUnit(PreparationUnit(id = "3", state = "WASTED")))
        assertFalse(isTerminalUnit(PreparationUnit(id = "4", state = "QUEUED")))
        assertFalse(isTerminalUnit(PreparationUnit(id = "5", state = "READY")))
        assertFalse(isTerminalUnit(PreparationUnit(id = "6")))
    }

    @Test
    fun countsTerminalUnitsOverAllUnits() {
        val s = session(
            preparationUnits = listOf(
                PreparationUnit(id = "1", state = "FULFILLED"),
                PreparationUnit(id = "2", state = "READY"),
                PreparationUnit(id = "3", state = "WASTED"),
            ),
        )
        assertEquals(Progress(done = 2, total = 3), preparationProgress(s))
        assertEquals(Progress(done = 0, total = 0), preparationProgress(null))
    }

    @Test
    fun findsUnsubmittedWorkOnlyOnLiveChecks() {
        val merged = session(
            checks = listOf(
                check(id = "c1", state = "MERGED", mergedInto = "c2", allocations = listOf(Allocation(id = "a", name = "X", submitted = false))),
                check(id = "c2", state = "SETTLED", allocations = listOf(Allocation(id = "b", name = "Y", submitted = true))),
            ),
        )
        assertFalse(hasUnsubmittedWork(merged))
        assertTrue(
            hasUnsubmittedWork(
                session(checks = listOf(check(id = "c1", state = "SETTLED", allocations = listOf(Allocation(id = "a", name = "X"))))),
            ),
        )
    }

    @Test
    fun ignoresWithdrawnAllocationsForUnsubmittedWork() {
        val withdrawn = session(
            checks = listOf(
                check(allocations = listOf(Allocation(id = "a1", name = "X", submitted = false, withdrawn = true))),
            ),
        )
        assertFalse(hasUnsubmittedWork(withdrawn))

        val stuck = session(
            checks = listOf(
                check(
                    allocations = listOf(
                        Allocation(id = "a1", name = "X", submitted = false, withdrawn = true),
                        Allocation(id = "a2", name = "Y", submitted = false),
                    ),
                ),
            ),
        )
        assertTrue(hasUnsubmittedWork(stuck))
    }

    @Test
    fun groupsTheThreePhasesThatFollowPayment() {
        assertTrue(isPostPaymentPhase(PosPhase.AWAITING_SUBMIT))
        assertTrue(isPostPaymentPhase(PosPhase.IN_PREPARATION))
        assertTrue(isPostPaymentPhase(PosPhase.READY_TO_CLOSE))
        assertFalse(isPostPaymentPhase(PosPhase.AWAITING_PAYMENT))
        assertFalse(isPostPaymentPhase(PosPhase.DRAFTING))
        assertFalse(isPostPaymentPhase(PosPhase.NO_SESSION))
    }

    // --- latestPayment (from payment.test.ts) ---

    @Test
    fun readsMostRecentPaymentAcrossLiveChecks() {
        val s = session(
            checks = listOf(
                check(
                    id = "c1",
                    state = "SETTLED",
                    payments = listOf(
                        Payment(id = "p1", changeDueVnd = 3_000L, receivedAt = "2026-09-24T02:00:00Z"),
                    ),
                ),
                check(
                    id = "c2",
                    state = "SETTLED",
                    payments = listOf(
                        Payment(id = "p2", changeDueVnd = 7_000L, receivedAt = "2026-09-24T03:00:00Z"),
                    ),
                ),
                check(
                    id = "c-merged",
                    state = "MERGED",
                    mergedInto = "c2",
                    payments = listOf(
                        Payment(id = "p3", changeDueVnd = 99_000L, receivedAt = "2026-09-24T05:00:00Z"),
                    ),
                ),
            ),
        )
        assertEquals(7_000L, latestPayment(s)?.changeDueVnd)
    }

    @Test
    fun latestPaymentAllowsMissingChangeField() {
        val s = session(
            checks = listOf(
                check(payments = listOf(Payment(receivedAt = "2026-09-24T02:00:00Z"))),
            ),
        )
        assertNull(latestPayment(s)?.changeDueVnd)
    }

    @Test
    fun latestPaymentReturnsNullWhenNoPayments() {
        assertNull(latestPayment(session(checks = listOf(check(payments = emptyList())))))
        assertNull(latestPayment(null))
    }

    // --- canAbandon (from session-actions.test.ts) ---

    @Test
    fun canAbandonAllowsSessionWithNoOrderAndNoCheck() {
        assertTrue(canAbandon(session()))
    }

    @Test
    fun canAbandonAllowsUnpaidOpenCheck() {
        assertTrue(canAbandon(session(checks = listOf(check()))))
    }

    @Test
    fun canAbandonRefusesOnceAnOrderExists() {
        assertFalse(canAbandon(session(orders = listOf(Order(id = "o1")))))
    }

    @Test
    fun canAbandonRefusesWhilePaymentIsHeld() {
        val paid = check(
            state = "SETTLED",
            balanceVnd = 0L,
            totalAppliedVnd = 60_000L,
            effectiveReceivedVnd = 60_000L,
        )
        assertFalse(canAbandon(session(checks = listOf(paid))))
    }

    @Test
    fun canAbandonAllowsFullyRefundedTakeaway() {
        val refunded = check(
            totalAppliedVnd = 60_000L,
            totalRefundedVnd = 60_000L,
            effectiveReceivedVnd = 0L,
            refunds = listOf(Refund(id = "r1", amountVnd = 60_000L, state = "COMPLETED")),
        )
        assertTrue(canAbandon(session(checks = listOf(refunded))))
    }

    @Test
    fun canAbandonAllowsRefundWithCompletionEvenWhenStateIsNull() {
        val refundedByCompletion = check(
            totalAppliedVnd = 60_000L,
            totalRefundedVnd = 60_000L,
            effectiveReceivedVnd = 0L,
            refunds = listOf(
                Refund(
                    id = "r1",
                    amountVnd = 60_000L,
                    state = null,
                    completion = RefundCompletion(id = "rc1"),
                ),
            ),
        )
        assertTrue(canAbandon(session(checks = listOf(refundedByCompletion))))
    }

    @Test
    fun canAbandonRefusesWhileRefundIsPendingOwedBack() {
        val owed = check(effectiveReceivedVnd = 0L, pendingRefundVnd = 60_000L)
        assertFalse(canAbandon(session(checks = listOf(owed))))
    }

    @Test
    fun canAbandonRefusesWhileRefundHasNoCompletion() {
        val unfinished = check(
            effectiveReceivedVnd = 0L,
            pendingRefundVnd = 0L,
            refunds = listOf(Refund(id = "r1", amountVnd = 60_000L, state = "PENDING", completion = null)),
        )
        assertFalse(canAbandon(session(checks = listOf(unfinished))))

        val unknownState = check(
            effectiveReceivedVnd = 0L,
            pendingRefundVnd = 0L,
            refunds = listOf(Refund(id = "r2", amountVnd = 60_000L, state = null, completion = null)),
        )
        assertFalse(canAbandon(session(checks = listOf(unknownState))))
    }

    @Test
    fun canAbandonRefusesNonActiveAndMissingSession() {
        assertFalse(canAbandon(session(state = "CLOSED")))
        assertFalse(canAbandon(null))
    }

    // --- draftSubtotal (from pricing.test.ts) ---

    @Test
    fun draftSubtotalComputesTotalAcrossMultipleItems() {
        val items = listOf(
            DraftItem(
                id = "d1",
                menuItemId = "m1",
                name = "Trà sữa",
                priceVnd = 30_000L,
                quantity = 2,
                selectedOptions = listOf(SelectedOption(id = "o1", name = "Trân châu", surchargeVnd = 5_000L)),
            ),
            DraftItem(
                id = "d2",
                menuItemId = "m2",
                name = "Cà phê đen",
                priceVnd = 25_000L,
                quantity = 1,
                selectedOptions = emptyList(),
            ),
        )
        assertEquals(95_000L, draftSubtotal(items))
    }

    @Test
    fun draftSubtotalReturnsZeroForEmptyItems() {
        assertEquals(0L, draftSubtotal(emptyList()))
    }

    @Test
    fun draftSubtotalDefaultsMissingQuantityToOneAndMissingPriceToZero() {
        val items = listOf(
            DraftItem(
                id = "d1",
                menuItemId = "m1",
                name = "Topping",
                priceVnd = null,
                quantity = 0,
                selectedOptions = listOf(SelectedOption(id = "o1", name = "Kem", surchargeVnd = 5_000L)),
            ),
        )
        assertEquals(5_000L, draftSubtotal(items))
    }

    // --- amountDue ---

    @Test
    fun amountDuePrefersCheckThenEstimateThenSubtotal() {
        val item = DraftItem(id = "d1", menuItemId = "m1", name = "Cà phê", priceVnd = 40_000L, quantity = 2)
        val draftNoEstimate = Draft(id = "dr1", state = "EDITABLE", items = listOf(item))
        val draftWithEstimate = Draft(
            id = "dr1",
            state = "EDITABLE",
            items = listOf(item),
            estimate = Estimate(draftSubtotalVnd = 80_000L, addedChargeVnd = 65_000L),
        )
        val draftWithZeroEstimate = Draft(
            id = "dr1",
            state = "EDITABLE",
            items = listOf(item),
            estimate = Estimate(draftSubtotalVnd = 80_000L, addedChargeVnd = 0L),
        )
        val openCheck = check(id = "c1", state = "OPEN", balanceVnd = 50_000L)

        // Open check wins over draft estimate and subtotal
        assertEquals(50_000L, amountDue(session(draft = draftWithEstimate, checks = listOf(openCheck))))
        // Estimate wins over draft subtotal (including 0 đ)
        assertEquals(65_000L, amountDue(session(draft = draftWithEstimate)))
        assertEquals(0L, amountDue(session(draft = draftWithZeroEstimate)))
        // Subtotal when no open check and no estimate
        assertEquals(80_000L, amountDue(session(draft = draftNoEstimate)))
        // Nothing due when null or settled with no draft
        assertEquals(0L, amountDue(null))
        assertEquals(0L, amountDue(session(checks = listOf(check(state = "SETTLED", balanceVnd = 0L)))))
    }
}
