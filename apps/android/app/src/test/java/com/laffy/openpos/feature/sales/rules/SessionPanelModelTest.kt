package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.R
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.CheckDiscount
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.EstimateItem
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.Order
import com.laffy.openpos.core.network.Payment
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.feature.sales.SaleState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SessionPanelModelTest {
    private fun draftItem(
        id: String = "l-1",
        name: String = "Cà phê sữa đá",
        priceVnd: Long = 25_000L,
        quantity: Int = 1,
        available: Boolean = true,
        unavailableReason: String? = null,
        manualDiscount: ManualDiscount? = null,
    ) = DraftItem(
        id = id,
        menuItemId = "m-$id",
        name = name,
        priceVnd = priceVnd,
        quantity = quantity,
        available = available,
        unavailableReason = unavailableReason,
        manualDiscount = manualDiscount,
    )

    private fun check(
        id: String = "c-1",
        state: String = WireStates.OPEN,
        balanceVnd: Long = 0L,
        chargeVnd: Long = 0L,
        baseChargeVnd: Long? = null,
        totalAppliedVnd: Long = 0L,
        effectiveReceivedVnd: Long = 0L,
        pendingRefundVnd: Long = 0L,
        discountsLocked: Boolean = false,
        manualDiscount: ManualDiscount? = null,
        allocations: List<Allocation> = emptyList(),
        payments: List<Payment> = emptyList(),
        discounts: List<CheckDiscount> = emptyList(),
    ) = Check(
        id = id,
        state = state,
        createdAt = "2026-12-30T01:00:00Z",
        balanceVnd = balanceVnd,
        chargeVnd = chargeVnd,
        baseChargeVnd = baseChargeVnd,
        totalAppliedVnd = totalAppliedVnd,
        effectiveReceivedVnd = effectiveReceivedVnd,
        pendingRefundVnd = pendingRefundVnd,
        discountsLocked = discountsLocked,
        manualDiscount = manualDiscount,
        allocations = allocations,
        payments = payments,
        discounts = discounts,
    )

    private fun session(
        id: String = "s-1",
        mode: String = WireValues.SERVICE_MODE_TAKEAWAY,
        state: String = WireStates.ACTIVE,
        serviceNumber: String? = "M01",
        orderNote: String? = null,
        draft: Draft? = null,
        checks: List<Check> = emptyList(),
        orders: List<Order> = emptyList(),
        preparationUnits: List<PreparationUnit> = emptyList(),
        tables: List<SessionTable> = emptyList(),
    ) = ServiceSession(
        id = id,
        serviceNumber = serviceNumber,
        serviceMode = mode,
        state = state,
        orderNote = orderNote,
        createdAt = "2026-12-30T01:00:00Z",
        draft = draft,
        checks = checks,
        orders = orders,
        preparationUnits = preparationUnits,
        tables = tables,
    )

    private fun state(
        session: ServiceSession? = null,
        connected: Boolean = true,
        shiftOpen: Boolean? = true,
        busy: Boolean = false,
        preferredMode: ServiceMode = ServiceMode.TAKEAWAY,
        preferredPaymentMethod: PaymentMethod = PaymentMethod.CASH,
        notice: Int? = null,
    ) = SaleState(
        session = session,
        connected = connected,
        shiftOpen = shiftOpen,
        busy = busy,
        preferredMode = preferredMode,
        preferredPaymentMethod = preferredPaymentMethod,
        notice = notice,
    )

    private fun deriveTakeaway(
        model: SessionPanelModel,
    ): SessionPanelModel.Takeaway = model as SessionPanelModel.Takeaway

    private fun deriveDineIn(
        model: SessionPanelModel,
    ): SessionPanelModel.DineIn = model as SessionPanelModel.DineIn

    @Test
    fun takeawayNoSessionShowsSelectTableOnlyInPreferredDineInAndHasNoFooter() {
        val idleDineIn = deriveTakeaway(
            deriveSessionPanelModel(state(preferredMode = ServiceMode.DINE_IN)),
        )
        assertEquals(PosPhase.NO_SESSION, idleDineIn.phase)
        assertTrue(idleDineIn.showSelectTableButton)
        assertEquals(OrderPanelTitleKind.DINE_IN_NO_TABLE, idleDineIn.titleKind)
        assertNull(idleDineIn.footer)
        assertEquals(0, idleDineIn.totalItemCount)
        assertFalse(idleDineIn.showAbandon)
        assertFalse(idleDineIn.modeLocked)

        val idleTakeaway = deriveTakeaway(
            deriveSessionPanelModel(state(preferredMode = ServiceMode.TAKEAWAY)),
        )
        assertFalse(idleTakeaway.showSelectTableButton)
        assertEquals(OrderPanelTitleKind.TAKEAWAY, idleTakeaway.titleKind)
    }

    @Test
    fun takeawayDraftingDerivesDraftSummaryAndCheckoutEnablement() {
        val session = session(
            draft = Draft(
                state = WireStates.EDITABLE,
                items = listOf(
                    draftItem(id = "l-1", quantity = 2, priceVnd = 20_000L),
                    draftItem(id = "l-2", quantity = 1, priceVnd = 15_000L),
                ),
                estimate = Estimate(
                    draftSubtotalVnd = 55_000L,
                    addedChargeVnd = 50_000L,
                    checkChargeVnd = 55_000L,
                    discounts = listOf(
                        com.laffy.openpos.core.network.Discount(amountVnd = 5_000L, promotionName = "Giảm 10%"),
                    ),
                    items = listOf(EstimateItem(draftItemId = "l-1", netVnd = 40_000L)),
                ),
            ),
        )
        val model = deriveTakeaway(deriveSessionPanelModel(state(session = session)))

        assertEquals(PosPhase.DRAFTING, model.phase)
        assertEquals(3, model.totalItemCount)
        assertEquals(2, model.draftItems.size)
        assertEquals(setOf("l-1"), model.estimateByLineId.keys)
        assertTrue(model.showOrderNoteAdd)
        assertFalse(model.showEmptyDraft)

        val footer = model.footer!!
        val draft = footer.draft!!
        assertNull(footer.check)
        assertTrue(draft.showSubtotal)
        assertEquals(55_000L, draft.subtotalVnd)
        assertTrue(draft.showEstimate)
        assertEquals(50_000L, draft.expectedTotalVnd)
        assertEquals(55_000L, draft.projectedBillVnd)
        assertFalse(draft.showTotalRow)
        assertEquals(listOf(PanelDiscountRow("Giảm 10%", 5_000L)), draft.discountRows)
        assertTrue(footer.showHoldButton)
        assertTrue(footer.holdEnabled)
        assertTrue(footer.showCheckoutButton)
        assertTrue(footer.checkoutEnabled)
        assertTrue(footer.paymentMethodEnabled)

        val busyFooter = deriveTakeaway(
            deriveSessionPanelModel(state(session = session, busy = true)),
        ).footer!!
        assertFalse(busyFooter.holdEnabled)
        assertFalse(busyFooter.paymentMethodEnabled)
        assertFalse(busyFooter.checkoutEnabled)

        val discountBusyFooter = deriveTakeaway(
            deriveSessionPanelModel(state(session = session), discountBusy = true),
        ).footer!!
        assertFalse(discountBusyFooter.checkoutEnabled)
        assertFalse(discountBusyFooter.draft!!.billDiscountControl.enabled)
    }

    @Test
    fun takeawayWarningLineDisablesCheckout() {
        val session = session(
            draft = Draft(
                state = WireStates.EDITABLE,
                items = listOf(
                    draftItem(available = false, unavailableReason = "MENU_ITEM_UNAVAILABLE"),
                ),
            ),
        )
        val model = deriveTakeaway(deriveSessionPanelModel(state(session = session)))
        val footer = model.footer!!
        assertTrue(footer.showCheckoutButton)
        assertFalse(footer.checkoutEnabled)
    }

    @Test
    fun takeawayAbandonVisibilityRespectsRefundBlockAndOrders() {
        val abandonable = deriveTakeaway(deriveSessionPanelModel(state(session = session())))
        assertTrue(abandonable.showAbandon)
        assertTrue(abandonable.abandonEnabled)

        val refundBlocked = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(
                        checks = listOf(
                            check(effectiveReceivedVnd = 20_000L, balanceVnd = 20_000L),
                        ),
                    ),
                ),
            ),
        )
        assertTrue(refundBlocked.showAbandon)
        assertFalse(refundBlocked.abandonEnabled)

        val withOrder = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(
                        checks = listOf(
                            check(effectiveReceivedVnd = 20_000L, balanceVnd = 20_000L),
                        ),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )
        assertFalse(withOrder.showAbandon)
    }

    @Test
    fun takeawayCheckDiscountDisplayStatesCoverUnlockedLockedAndMultipleChecks() {
        val manual = ManualDiscount(kind = "FIXED", value = 10_000L, reason = "Khách quen")
        val allocation = Allocation(
            id = "a-1",
            name = "Cà phê sữa đá",
            allocatedQuantity = 1,
            amountVnd = 100_000L,
            submitted = true,
            committedItemId = "ci-1",
        )
        val discountedCheck = check(
            balanceVnd = 100_000L,
            chargeVnd = 100_000L,
            baseChargeVnd = 100_000L,
            manualDiscount = manual,
            allocations = listOf(allocation),
            discounts = listOf(
                CheckDiscount(
                    id = "d-1",
                    promotionName = "Combo sáng",
                    scope = WireValues.DISCOUNT_SCOPE_BILL,
                    source = "PROMOTION",
                    amountVnd = 10_000L,
                ),
            ),
        )
        val unlocked = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(
                        checks = listOf(discountedCheck),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )

        assertEquals(PosPhase.AWAITING_PAYMENT, unlocked.phase)
        assertEquals(1, unlocked.allocationRows.size)
        assertTrue(unlocked.allocationRows.single().showDiscountControls)
        val unlockedCheck = unlocked.footer!!.check!!
        assertTrue(unlockedCheck.showSubtotal)
        assertEquals(100_000L, unlockedCheck.baseChargeVnd)
        assertEquals(listOf("Combo sáng" to 10_000L), unlockedCheck.deductions.map { it.label to it.amountVnd })
        assertTrue(unlockedCheck.billDiscountControl.visible)
        assertEquals(manual, unlockedCheck.billDiscountControl.current)
        assertTrue(unlockedCheck.billDiscountControl.enabled)
        assertEquals(100_000L, unlockedCheck.payableVnd)
        assertFalse(unlockedCheck.showPaidRow)
        assertFalse(unlockedCheck.showOwedRow)

        val locked = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(
                        checks = listOf(discountedCheck.copy(discountsLocked = true)),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )
        val lockedCheck = locked.footer!!.check!!
        assertFalse(lockedCheck.billDiscountControl.visible)
        assertNull(lockedCheck.billDiscountControl.current)
        assertFalse(locked.allocationRows.single().showDiscountControls)

        val secondOpen = check(id = "c-2", balanceVnd = 20_000L, chargeVnd = 20_000L)
        val multiple = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(
                        checks = listOf(discountedCheck, secondOpen),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )
        assertFalse(multiple.footer!!.check!!.billDiscountControl.visible)
        assertTrue(multiple.allocationRows.all { !it.showDiscountControls })
    }

    @Test
    fun takeawayPartialPaymentPostPaymentPaidAndChangeRows() {
        val partiallyPaid = check(
            balanceVnd = 60_000L,
            chargeVnd = 100_000L,
            baseChargeVnd = 100_000L,
            totalAppliedVnd = 40_000L,
            allocations = listOf(Allocation(id = "a-1", name = "Trà đào", allocatedQuantity = 1, submitted = true)),
        )
        val awaiting = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(
                        checks = listOf(partiallyPaid),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )
        val awaitingCheck = awaiting.footer!!.check!!
        assertEquals(100_000L, awaitingCheck.payableVnd)
        assertTrue(awaitingCheck.showOwedRow)
        assertEquals(60_000L, awaitingCheck.owedVnd)
        assertFalse(awaitingCheck.showPaidRow)

        val settled = check(
            id = "c-paid",
            state = WireStates.SETTLED,
            balanceVnd = 0L,
            chargeVnd = 100_000L,
            baseChargeVnd = 100_000L,
            totalAppliedVnd = 100_000L,
            payments = listOf(Payment(id = "p-1", appliedAmountVnd = 100_000L, changeDueVnd = 15_000L)),
        )
        val ready = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(
                        checks = listOf(settled),
                        orders = listOf(Order(id = "o-1")),
                        preparationUnits = listOf(PreparationUnit(id = "u-1", state = WireStates.FULFILLED)),
                    ),
                ),
            ),
        )
        assertEquals(PosPhase.READY_TO_CLOSE, ready.phase)
        val readyFooter = ready.footer!!
        val readyCheck = readyFooter.check!!
        assertEquals(100_000L, readyCheck.payableVnd)
        assertTrue(readyCheck.showPaidRow)
        assertEquals(100_000L, readyCheck.paidVnd)
        assertTrue(readyCheck.showChangeRow)
        assertEquals(15_000L, readyCheck.changeVnd)
        assertFalse(readyCheck.showOwedRow)
        assertTrue(readyFooter.showCloseButton)
        assertTrue(readyFooter.closeEnabled)
    }

    @Test
    fun takeawayShiftBannerHiddenForEmptyDraftAndNoSession() {
        val emptyDraftSession = session(
            draft = Draft(state = WireStates.EDITABLE, items = emptyList()),
        )
        val emptyDraft = deriveTakeaway(
            deriveSessionPanelModel(state(session = emptyDraftSession, shiftOpen = false, connected = false)),
        )
        assertTrue(emptyDraft.showEmptyDraft)
        assertFalse(emptyDraft.shiftBannerVisible)
        assertTrue(emptyDraft.showOrderNoteAdd)

        val nonEmptyDraft = deriveTakeaway(
            deriveSessionPanelModel(
                state(
                    session = session(draft = Draft(state = WireStates.EDITABLE, items = listOf(draftItem()))),
                    shiftOpen = false,
                    connected = false,
                ),
            ),
        )
        assertTrue(nonEmptyDraft.shiftBannerVisible)

        val noSession = deriveTakeaway(
            deriveSessionPanelModel(state(session = null, shiftOpen = false, connected = false)),
        )
        assertFalse(noSession.shiftBannerVisible)
    }

    @Test
    fun dineInDraftingSendCollectCloseVisibilityAndBusyEnablement() {
        val session = session(
            mode = WireValues.SERVICE_MODE_DINE_IN,
            tables = listOf(SessionTable(id = "t-1", name = "Bàn 1")),
            orderNote = "Ít đá",
            draft = Draft(
                state = WireStates.EDITABLE,
                items = listOf(draftItem(quantity = 2, priceVnd = 20_000L)),
            ),
        )
        val model = deriveDineIn(deriveSessionPanelModel(state(session = session)))

        assertEquals(ServiceMode.DINE_IN, model.activeMode)
        assertEquals("Bàn 1", model.tableLabel)
        assertTrue(model.hasNamedTables)
        assertTrue(model.abandonUsesTableLabel)
        assertEquals("Ít đá", model.orderNote)
        assertFalse(model.showOrderNoteAdd)
        assertTrue(model.showClearDraft)
        assertTrue(model.showAbandonTable)
        assertTrue(model.showSend)
        assertTrue(model.canSend)
        assertFalse(model.showCollect)
        assertFalse(model.canCollect)
        assertFalse(model.showClose)
        assertFalse(model.canClose)
        assertFalse(model.showEmptyRound)
        assertEquals(1, model.draftItems.size)
        assertEquals(2, model.draftItems.single().quantity)
        assertTrue(model.showExpectedTotal)
        assertEquals(40_000L, model.expectedTotalVnd)
        assertFalse(model.hasAnyCheckDiscounts)
        assertFalse(model.showOwedSummary)

        val busy = deriveDineIn(deriveSessionPanelModel(state(session = session, busy = true)))
        assertTrue(busy.sending)
        assertFalse(busy.canSend)
        assertFalse(busy.canAct)
        assertFalse(busy.backEnabled)
        assertFalse(busy.abandonEnabled)
        assertFalse(busy.withdrawEnabled)

        val discountBusy = deriveDineIn(deriveSessionPanelModel(state(session = session), discountBusy = true))
        assertFalse(discountBusy.canSend)
        assertFalse(discountBusy.canCollect)
        assertFalse(discountBusy.canClose)
    }

    @Test
    fun dineInDraftingWarningBlocksSendAndDraftBlocksCollect() {
        val warningDraft = session(
            mode = WireValues.SERVICE_MODE_DINE_IN,
            draft = Draft(
                state = WireStates.EDITABLE,
                items = listOf(draftItem(available = false, unavailableReason = "MENU_ITEM_UNAVAILABLE")),
            ),
        )
        val warningModel = deriveDineIn(deriveSessionPanelModel(state(session = warningDraft)))
        assertTrue(warningModel.showSend)
        assertFalse(warningModel.canSend)

        val openCheck = check(
            balanceVnd = 50_000L,
            chargeVnd = 50_000L,
            baseChargeVnd = 50_000L,
            allocations = listOf(Allocation(id = "a-1", name = "Trà đào", allocatedQuantity = 1)),
        )
        val draftWithOpenCheck = session(
            mode = WireValues.SERVICE_MODE_DINE_IN,
            checks = listOf(openCheck),
            draft = Draft(state = WireStates.EDITABLE, items = listOf(draftItem())),
        )
        val model = deriveDineIn(deriveSessionPanelModel(state(session = draftWithOpenCheck)))
        assertTrue(model.showCollect)
        assertFalse(model.canCollect)
        assertTrue(model.showCollectBlockedHint)
        assertTrue(model.showSend)
        assertTrue(model.canSend)
    }

    @Test
    fun dineInSubmitOnlyAndCanCloseFollowStatus() {
        val unsubmittedOnly = session(
            mode = WireValues.SERVICE_MODE_DINE_IN,
            orders = listOf(Order(id = "o-1")),
            checks = listOf(
                check(
                    balanceVnd = 50_000L,
                    chargeVnd = 50_000L,
                    baseChargeVnd = 50_000L,
                    allocations = listOf(
                        Allocation(
                            id = "a-1",
                            name = "Trà đào",
                            allocatedQuantity = 1,
                            submitted = false,
                        ),
                    ),
                ),
            ),
        )
        val submitModel = deriveDineIn(deriveSessionPanelModel(state(session = unsubmittedOnly)))
        assertTrue(submitModel.showSend)
        assertTrue(submitModel.canSend)
        assertTrue(submitModel.showCollect)
        assertTrue(submitModel.canCollect)
        assertTrue(submitModel.showCannotOrderWarning)
        assertEquals(1, submitModel.unsubmittedAllocationRows.size)
        assertFalse(submitModel.unsubmittedAllocationRows.single().showDiscountControls)

        val closeable = session(
            mode = WireValues.SERVICE_MODE_DINE_IN,
            orders = listOf(Order(id = "o-1")),
            checks = listOf(
                check(
                    id = "c-settled",
                    state = WireStates.SETTLED,
                    balanceVnd = 0L,
                    chargeVnd = 50_000L,
                    baseChargeVnd = 50_000L,
                    allocations = listOf(
                        Allocation(
                            id = "a-1",
                            name = "Trà đào",
                            allocatedQuantity = 1,
                            submitted = true,
                        ),
                    ),
                ),
            ),
            preparationUnits = listOf(PreparationUnit(id = "u-1", state = WireStates.FULFILLED)),
        )
        val closeModel = deriveDineIn(deriveSessionPanelModel(state(session = closeable)))
        assertFalse(closeModel.showSend)
        assertFalse(closeModel.showCollect)
        assertTrue(closeModel.showClose)
        assertTrue(closeModel.canClose)
        assertTrue(closeModel.showOwedSummary)
        assertEquals(0L, closeModel.money.owedVnd)

        val refundPending = closeable.copy(
            checks = listOf(closeable.checks.single().copy(pendingRefundVnd = 10_000L)),
        )
        val refundModel = deriveDineIn(deriveSessionPanelModel(state(session = refundPending)))
        assertFalse(refundModel.showClose)
        assertFalse(refundModel.canClose)
    }

    @Test
    fun dineInWithdrawRoundOnlyVisibleOnSendErrorWithOrdersAndUnsubmittedWork() {
        val session = session(
            mode = WireValues.SERVICE_MODE_DINE_IN,
            orders = listOf(Order(id = "o-1")),
            checks = listOf(
                check(
                    allocations = listOf(
                        Allocation(id = "a-1", name = "Bạc xỉu", allocatedQuantity = 1, submitted = false),
                    ),
                ),
            ),
        )
        val withoutError = deriveDineIn(deriveSessionPanelModel(state(session = session)))
        assertFalse(withoutError.showWithdrawRound)
        assertNull(withoutError.sendErrorRes)

        val withError = deriveDineIn(
            deriveSessionPanelModel(state(session = session), sendErrorRes = R.string.error_generic),
        )
        assertTrue(withError.showWithdrawRound)
        assertEquals(R.string.error_generic, withError.sendErrorRes)
        assertTrue(withError.withdrawEnabled)

        val busyWithError = deriveDineIn(
            deriveSessionPanelModel(state(session = session, busy = true), sendErrorRes = R.string.error_generic),
        )
        assertFalse(busyWithError.withdrawEnabled)

        val noOrders = deriveDineIn(
            deriveSessionPanelModel(
                state(
                    session = session(
                        mode = WireValues.SERVICE_MODE_DINE_IN,
                        checks = listOf(
                            check(
                                allocations = listOf(
                                    Allocation(id = "a-1", name = "Bạc xỉu", allocatedQuantity = 1, submitted = false),
                                ),
                            ),
                        ),
                    ),
                ),
                sendErrorRes = R.string.error_generic,
            ),
        )
        assertFalse(noOrders.showWithdrawRound)
    }

    @Test
    fun dineInCheckDiscountSummaryAndExpectedTotalDisplayStates() {
        val empty = deriveDineIn(
            deriveSessionPanelModel(
                state(session = session(mode = WireValues.SERVICE_MODE_DINE_IN)),
            ),
        )
        assertTrue(empty.showEmptyRound)
        assertFalse(empty.showSentSection)
        assertFalse(empty.hasAnyCheckDiscounts)
        assertFalse(empty.showExpectedTotal)
        assertFalse(empty.showOwedSummary)
        assertFalse(empty.billDiscountControl.visible)

        val draftEstimateModel = deriveDineIn(
            deriveSessionPanelModel(
                state(
                    session = session(
                        mode = WireValues.SERVICE_MODE_DINE_IN,
                        draft = Draft(
                            state = WireStates.EDITABLE,
                            items = listOf(draftItem()),
                            estimate = Estimate(
                                draftSubtotalVnd = 30_000L,
                                addedChargeVnd = 27_000L,
                                discounts = listOf(
                                    com.laffy.openpos.core.network.Discount(amountVnd = 3_000L, promotionName = "Promo"),
                                ),
                            ),
                        ),
                    ),
                ),
            ),
        )
        assertTrue(draftEstimateModel.showDraftEstimateSummary)
        assertTrue(draftEstimateModel.showExpectedTotal)
        assertEquals(27_000L, draftEstimateModel.expectedTotalVnd)
        assertEquals(30_000L, draftEstimateModel.draftEstimate?.draftSubtotalVnd)

        val manual = ManualDiscount(kind = "FIXED", value = 5_000L, reason = "Khách quen")
        val discountedOpen = check(
            balanceVnd = 85_000L,
            chargeVnd = 85_000L,
            baseChargeVnd = 100_000L,
            totalAppliedVnd = 30_000L,
            manualDiscount = manual,
            allocations = listOf(
                Allocation(
                    id = "a-1",
                    name = "Trà đào",
                    allocatedQuantity = 1,
                    amountVnd = 85_000L,
                    submitted = true,
                    committedItemId = "ci-1",
                ),
            ),
            discounts = listOf(
                CheckDiscount(
                    id = "d-1",
                    promotionName = "Combo",
                    scope = WireValues.DISCOUNT_SCOPE_BILL,
                    source = "PROMOTION",
                    amountVnd = 15_000L,
                ),
            ),
        )
        val discounted = deriveDineIn(
            deriveSessionPanelModel(
                state(
                    session = session(
                        mode = WireValues.SERVICE_MODE_DINE_IN,
                        checks = listOf(discountedOpen),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )
        assertTrue(discounted.hasAnyCheckDiscounts)
        assertEquals(100_000L, discounted.money.baseChargeVnd)
        assertEquals(85_000L, discounted.money.totalChargeVnd)
        assertEquals(30_000L, discounted.money.totalAppliedVnd)
        assertEquals(85_000L, discounted.money.owedVnd)
        assertEquals(listOf("Combo" to 15_000L), discounted.money.deductions.map { it.label to it.amountVnd })
        assertTrue(discounted.showOwedRowInCheckSummary)
        assertFalse(discounted.showExpectedTotal)
        assertFalse(discounted.showOwedSummary)
        assertTrue(discounted.billDiscountControl.visible)
        assertEquals(manual, discounted.billDiscountControl.current)
        assertTrue(discounted.submittedAllocationRows.single().showDiscountControls)
        assertTrue(discounted.showSentSection)
        assertTrue(discounted.showEmptyRound)

        val multiple = deriveDineIn(
            deriveSessionPanelModel(
                state(
                    session = session(
                        mode = WireValues.SERVICE_MODE_DINE_IN,
                        checks = listOf(discountedOpen, check(id = "c-2", balanceVnd = 10_000L, chargeVnd = 10_000L)),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )
        assertTrue(multiple.showMultipleOpenChecksWarning)
        assertFalse(multiple.showCollect)
        assertFalse(multiple.billDiscountControl.visible)
        assertTrue(multiple.submittedAllocationRows.all { !it.showDiscountControls })

        val locked = deriveDineIn(
            deriveSessionPanelModel(
                state(
                    session = session(
                        mode = WireValues.SERVICE_MODE_DINE_IN,
                        checks = listOf(discountedOpen.copy(discountsLocked = true)),
                        orders = listOf(Order(id = "o-1")),
                    ),
                ),
            ),
        )
        assertFalse(locked.billDiscountControl.visible)
        assertFalse(locked.submittedAllocationRows.single().showDiscountControls)
    }

    @Test
    fun dineInStrandedDraftDiscountAndCancellableUnits() {
        val stranded = ManualDiscount(kind = "PERCENT", value = 10L, reason = "Khuyến mãi")
        val session = session(
            mode = WireValues.SERVICE_MODE_DINE_IN,
            orderNote = "  ",
            draft = Draft(
                state = WireStates.EDITABLE,
                items = listOf(draftItem()),
                manualDiscount = stranded,
            ),
            checks = listOf(
                check(
                    balanceVnd = 20_000L,
                    chargeVnd = 20_000L,
                    baseChargeVnd = 20_000L,
                    allocations = listOf(
                        Allocation(id = "a-1", name = "Trà đào", allocatedQuantity = 1, submitted = true),
                    ),
                ),
            ),
            orders = listOf(Order(id = "o-1")),
            preparationUnits = listOf(PreparationUnit(id = "u-1", orderItemId = "oi-1", state = WireStates.QUEUED)),
        )
        val model = deriveDineIn(deriveSessionPanelModel(state(session = session)))
        assertEquals(stranded, model.strandedDiscount)
        assertTrue(model.showOrderNoteAdd)
        assertTrue(model.showClearDraft)
        assertEquals(1, model.cancellableUnits.size)
        assertTrue(model.showSentSection)
        assertTrue(model.submittedAllocationRows.isNotEmpty())

        val inlineNotice = deriveDineIn(
            deriveSessionPanelModel(
                state(
                    session = session(
                        mode = WireValues.SERVICE_MODE_DINE_IN,
                        draft = Draft(state = WireStates.EDITABLE, items = listOf(draftItem())),
                    ),
                    notice = R.string.error_conflict,
                ),
                showInlineNotice = false,
            ),
        )
        assertNull(inlineNotice.inlineNoticeRes)
        val visibleNotice = deriveDineIn(
            deriveSessionPanelModel(
                state(
                    session = session(
                        mode = WireValues.SERVICE_MODE_DINE_IN,
                        draft = Draft(state = WireStates.EDITABLE, items = listOf(draftItem())),
                    ),
                    notice = R.string.error_conflict,
                ),
            ),
        )
        assertEquals(R.string.error_conflict, visibleNotice.inlineNoticeRes)
    }
}
