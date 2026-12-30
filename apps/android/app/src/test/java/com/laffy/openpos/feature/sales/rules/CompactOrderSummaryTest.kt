package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.Order
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.feature.sales.SaleState
import org.junit.Assert.assertEquals
import org.junit.Test

class CompactOrderSummaryTest {
    private fun draftItem(
        id: String = "d1",
        priceVnd: Long? = null,
        quantity: Int = 1,
    ) = DraftItem(
        id = id,
        menuItemId = "m1",
        name = "Trà đào",
        priceVnd = priceVnd,
        quantity = quantity,
    )

    private fun draft(
        items: List<DraftItem> = emptyList(),
        addedChargeVnd: Long? = null,
        state: String = "EDITABLE",
    ) = Draft(
        state = state,
        items = items,
        estimate = addedChargeVnd?.let { Estimate(addedChargeVnd = it) },
    )

    private fun allocation(
        id: String = "a1",
        quantity: Int? = 1,
        submitted: Boolean = true,
        withdrawn: Boolean = false,
    ) = Allocation(
        id = id,
        name = "Bạc xỉu",
        allocatedQuantity = quantity,
        amountVnd = 50_000L,
        submitted = submitted,
        withdrawn = withdrawn,
    )

    private fun check(
        id: String = "c1",
        state: String = "OPEN",
        mergedInto: String? = null,
        chargeVnd: Long = 150_000L,
        baseChargeVnd: Long? = null,
        balanceVnd: Long = chargeVnd,
        totalAppliedVnd: Long = 0L,
        allocations: List<Allocation> = listOf(allocation()),
    ) = Check(
        id = id,
        state = state,
        mergedInto = mergedInto,
        chargeVnd = chargeVnd,
        baseChargeVnd = baseChargeVnd,
        balanceVnd = balanceVnd,
        totalAppliedVnd = totalAppliedVnd,
        allocations = allocations,
    )

    private fun session(
        id: String = "s1",
        serviceNumber: String? = null,
        serviceMode: String = "TAKEAWAY",
        state: String? = "ACTIVE",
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
        tables = tables,
        draft = draft,
        checks = checks,
        orders = orders,
        preparationUnits = preparationUnits,
    )

    private fun assertSummary(
        summary: CompactOrderSummary,
        titleKind: CompactOrderTitleKind,
        itemCount: Int,
        mainTotalVnd: Long,
        unbilledDraftVnd: Long,
        tableLabel: String? = null,
        serviceNumber: String? = null,
    ) {
        assertEquals(titleKind, summary.titleKind)
        assertEquals(tableLabel, summary.tableLabel)
        assertEquals(serviceNumber, summary.serviceNumber)
        assertEquals(itemCount, summary.itemCount)
        assertEquals(mainTotalVnd, summary.mainTotalVnd)
        assertEquals(unbilledDraftVnd, summary.unbilledDraftVnd)
    }

    @Test
    fun emptyStateHasNoOrderAndPrefersDineInWhenSelected() {
        val summary = compactOrderSummary(SaleState())
        assertEquals(CompactOrderTitleKind.NEW_ORDER, summary.titleKind)
        assertEquals(0, summary.itemCount)
        assertEquals(0L, summary.mainTotalVnd)
        assertEquals(0L, summary.unbilledDraftVnd)
        assertEquals(
            CompactOrderTitleKind.DINE_IN_NO_TABLE,
            compactOrderSummary(SaleState(preferredMode = ServiceMode.DINE_IN)).titleKind,
        )
    }

    @Test
    fun takeawayDraftingUsesEstimateOverDraftSubtotal() {
        val state = SaleState(
            session = session(
                serviceNumber = "012",
                draft = draft(
                    items = listOf(
                        draftItem(id = "d1", priceVnd = 10_000L, quantity = 2),
                        draftItem(id = "d2", priceVnd = 10_000L, quantity = 1),
                    ),
                    addedChargeVnd = 111_000L,
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.SERVICE_NUMBER,
            serviceNumber = "012",
            itemCount = 3,
            mainTotalVnd = 111_000L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun takeawayDraftingWithoutEstimateFallsBackToDraftSubtotal() {
        val state = SaleState(
            session = session(
                draft = draft(
                    items = listOf(
                        draftItem(id = "d1", priceVnd = 50_000L, quantity = 1),
                        draftItem(id = "d2", priceVnd = 20_000L, quantity = 2),
                    ),
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TAKEAWAY,
            itemCount = 3,
            mainTotalVnd = 90_000L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun takeawayAwaitingPaymentUnpaidShowsOwedAmount() {
        val state = SaleState(
            session = session(
                checks = listOf(
                    check(
                        state = "OPEN",
                        chargeVnd = 150_000L,
                        balanceVnd = 150_000L,
                    ),
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TAKEAWAY,
            itemCount = 1,
            mainTotalVnd = 150_000L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun takeawayAwaitingPaymentPartiallyAppliedShowsTotalCharge() {
        val state = SaleState(
            session = session(
                checks = listOf(
                    check(
                        state = "OPEN",
                        chargeVnd = 150_000L,
                        balanceVnd = 100_000L,
                        totalAppliedVnd = 50_000L,
                    ),
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TAKEAWAY,
            itemCount = 1,
            mainTotalVnd = 150_000L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun postPaymentPhasesSumCheckCharges() {
        val cases = listOf(
            "AWAITING_SUBMIT" to session(
                checks = listOf(
                    check(
                        id = "c1",
                        state = "SETTLED",
                        chargeVnd = 150_000L,
                        baseChargeVnd = 150_000L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 150_000L,
                        allocations = listOf(allocation(submitted = true)),
                    ),
                    check(
                        id = "c2",
                        state = "SETTLED",
                        chargeVnd = 40_000L,
                        baseChargeVnd = 40_000L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 40_000L,
                        allocations = listOf(allocation(id = "a2", submitted = false)),
                    ),
                ),
            ),
            "IN_PREPARATION" to session(
                checks = listOf(
                    check(
                        id = "c1",
                        state = "SETTLED",
                        chargeVnd = 150_000L,
                        baseChargeVnd = 150_000L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 150_000L,
                    ),
                    check(
                        id = "c2",
                        state = "SETTLED",
                        chargeVnd = 40_000L,
                        baseChargeVnd = 40_000L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 40_000L,
                        allocations = listOf(allocation(id = "a2")),
                    ),
                ),
                preparationUnits = listOf(PreparationUnit(id = "u1", state = "QUEUED")),
            ),
            "READY_TO_CLOSE" to session(
                checks = listOf(
                    check(
                        id = "c1",
                        state = "SETTLED",
                        chargeVnd = 150_000L,
                        baseChargeVnd = 150_000L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 150_000L,
                    ),
                    check(
                        id = "c2",
                        state = "SETTLED",
                        chargeVnd = 40_000L,
                        baseChargeVnd = 40_000L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 40_000L,
                        allocations = listOf(allocation(id = "a2")),
                    ),
                ),
            ),
        )

        for ((expectedPhase, session) in cases) {
            val state = SaleState(session = session)
            assertEquals(PosPhase.valueOf(expectedPhase), state.phase)
            assertSummary(
                compactOrderSummary(state),
                titleKind = CompactOrderTitleKind.TAKEAWAY,
                itemCount = 2,
                mainTotalVnd = 190_000L,
                unbilledDraftVnd = 0L,
            )
        }
    }

    @Test
    fun ownerRuleKeepsBilledTotalAndReportsUnbilledDraftSeparately() {
        val state = SaleState(
            session = session(
                serviceMode = "DINE_IN",
                tables = listOf(SessionTable(id = "t1", name = "Bàn 1")),
                checks = listOf(
                    check(
                        state = "OPEN",
                        chargeVnd = 150_000L,
                        baseChargeVnd = 150_000L,
                        balanceVnd = 150_000L,
                        allocations = listOf(
                            allocation(id = "a1"),
                            allocation(id = "a2"),
                            allocation(id = "a3"),
                        ),
                    ),
                ),
                draft = draft(
                    items = listOf(draftItem(id = "d1", priceVnd = 40_000L, quantity = 1)),
                    addedChargeVnd = 40_000L,
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TABLE,
            tableLabel = "Bàn 1",
            itemCount = 4,
            mainTotalVnd = 150_000L,
            unbilledDraftVnd = 40_000L,
        )
    }

    @Test
    fun dineInNothingBilledYetShowsDraftAsMainTotal() {
        val state = SaleState(
            session = session(
                serviceMode = "DINE_IN",
                tables = listOf(SessionTable(id = "t1", name = "Bàn 1")),
                checks = listOf(
                    check(
                        state = "OPEN",
                        chargeVnd = 0L,
                        baseChargeVnd = 0L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 0L,
                        allocations = emptyList(),
                    ),
                ),
                draft = draft(
                    items = listOf(draftItem(id = "d1", priceVnd = 40_000L, quantity = 1)),
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TABLE,
            tableLabel = "Bàn 1",
            itemCount = 1,
            mainTotalVnd = 40_000L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun dineInFullyPaidChecksShowTotalChargeAndAllocationCount() {
        val state = SaleState(
            session = session(
                serviceMode = "DINE_IN",
                tables = listOf(SessionTable(id = "t1", name = "Bàn 2")),
                checks = listOf(
                    check(
                        state = "SETTLED",
                        chargeVnd = 150_000L,
                        baseChargeVnd = 150_000L,
                        balanceVnd = 0L,
                        totalAppliedVnd = 150_000L,
                        allocations = listOf(
                            allocation(id = "a1"),
                            allocation(id = "a2"),
                        ),
                    ),
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TABLE,
            tableLabel = "Bàn 2",
            itemCount = 2,
            mainTotalVnd = 150_000L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun withdrawnAllocationsAreExcludedAndDraftQuantitiesUseMaxOfOne() {
        val state = SaleState(
            session = session(
                draft = draft(
                    items = listOf(
                        draftItem(id = "d1", priceVnd = 10_000L, quantity = 0),
                        draftItem(id = "d2", priceVnd = 10_000L, quantity = 3),
                    ),
                    addedChargeVnd = 40_000L,
                ),
                checks = listOf(
                    check(
                        state = "OPEN",
                        chargeVnd = 150_000L,
                        balanceVnd = 150_000L,
                        allocations = listOf(
                            allocation(id = "withdrawn", quantity = 2, withdrawn = true),
                            allocation(id = "a1", quantity = 2),
                            allocation(id = "a2", quantity = null),
                        ),
                    ),
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TAKEAWAY,
            itemCount = 3 + 4,
            mainTotalVnd = 150_000L,
            unbilledDraftVnd = 40_000L,
        )
    }

    @Test
    fun titlePrefersServiceNumberThenTablesThenDineInFallback() {
        val servedDineIn = SaleState(
            session = session(
                serviceNumber = "042",
                serviceMode = "DINE_IN",
                tables = listOf(SessionTable(id = "t1", name = "Bàn 1")),
            ),
        )
        assertSummary(
            compactOrderSummary(servedDineIn),
            titleKind = CompactOrderTitleKind.SERVICE_NUMBER,
            serviceNumber = "042",
            itemCount = 0,
            mainTotalVnd = 0L,
            unbilledDraftVnd = 0L,
        )

        val blankTables = SaleState(
            session = session(
                serviceNumber = "   ",
                serviceMode = "DINE_IN",
                tables = listOf(SessionTable(id = "t1", name = "  ")),
            ),
        )
        assertSummary(
            compactOrderSummary(blankTables),
            titleKind = CompactOrderTitleKind.DINE_IN_NO_TABLE,
            itemCount = 0,
            mainTotalVnd = 0L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun committedDraftIsExcludedFromBilledAndUnbilledTotals() {
        val state = SaleState(
            session = session(
                checks = listOf(
                    check(
                        id = "c1",
                        state = "OPEN",
                        chargeVnd = 150_000L,
                        baseChargeVnd = 150_000L,
                        balanceVnd = 150_000L,
                    ),
                ),
                draft = draft(
                    items = listOf(draftItem(id = "d1", priceVnd = 40_000L, quantity = 2)),
                    state = "COMMITTED",
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TAKEAWAY,
            itemCount = 1,
            mainTotalVnd = 150_000L,
            unbilledDraftVnd = 0L,
        )
    }

    @Test
    fun mergedChecksAreExcludedFromAllSummaryTotals() {
        val state = SaleState(
            session = session(
                checks = listOf(
                    check(
                        id = "c1",
                        state = "OPEN",
                        chargeVnd = 150_000L,
                        baseChargeVnd = 150_000L,
                        balanceVnd = 150_000L,
                    ),
                    check(
                        id = "c2",
                        state = "MERGED",
                        chargeVnd = 999_000L,
                        baseChargeVnd = 999_000L,
                        balanceVnd = 999_000L,
                        allocations = listOf(
                            allocation(id = "m1"),
                            allocation(id = "m2"),
                            allocation(id = "m3"),
                        ),
                    ),
                    check(
                        id = "c3",
                        state = "OPEN",
                        mergedInto = "c1",
                        chargeVnd = 500_000L,
                        baseChargeVnd = 500_000L,
                        balanceVnd = 500_000L,
                        allocations = listOf(
                            allocation(id = "m4"),
                            allocation(id = "m5"),
                        ),
                    ),
                ),
            ),
        )

        assertSummary(
            compactOrderSummary(state),
            titleKind = CompactOrderTitleKind.TAKEAWAY,
            itemCount = 1,
            mainTotalVnd = 150_000L,
            unbilledDraftVnd = 0L,
        )
    }
}
