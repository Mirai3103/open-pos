package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.R
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.feature.discount.ManualDiscountOutcome
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.pending.PendingOrdersController
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private fun crossFlowSession(
    checkChargeVnd: Long = 50_000L,
    checkDiscountVnd: Long = 0L,
    checkManualDiscount: ManualDiscount? = null,
    draftState: String = "EDITABLE",
    submitted: Boolean = false,
    state: String = "ACTIVE",
): ServiceSession = ServiceSession(
    id = "s-1",
    serviceNumber = "D01",
    serviceMode = "DINE_IN",
    state = state,
    tables = listOf(SessionTable(id = "t-1", name = "Bàn 1")),
    draft = Draft(
        id = "d-1",
        state = draftState,
        items = if (draftState == "EDITABLE") {
            listOf(
                DraftItem(
                    id = "di-1",
                    menuItemId = "item-1",
                    name = "Trà đào",
                    priceVnd = 30_000L,
                    quantity = 1,
                ),
            )
        } else {
            emptyList()
        },
        estimate = Estimate(draftSubtotalVnd = 30_000L, addedChargeVnd = 0L),
    ),
    checks = listOf(
        Check(
            id = "c-1",
            state = "OPEN",
            chargeVnd = checkChargeVnd,
            discountVnd = checkDiscountVnd,
            balanceVnd = checkChargeVnd,
            manualDiscount = checkManualDiscount,
            allocations = listOf(
                Allocation(
                    id = "a-1",
                    committedItemId = "ci-1",
                    name = "Cà phê",
                    allocatedQuantity = 1,
                    amountVnd = checkChargeVnd,
                    submitted = submitted,
                ),
            ),
        ),
    ),
)

@OptIn(ExperimentalCoroutinesApi::class)
class ServiceSessionCommandsCrossFlowTest {
    @Test
    fun percentManualDiscountThenSendToBarThenCloseFromPendingOrdersThroughSingleSeam() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
        val initial = crossFlowSession()
        val discounted = crossFlowSession(
            checkChargeVnd = 0L,
            checkDiscountVnd = 50_000L,
            checkManualDiscount = ManualDiscount("PERCENT", 100L, "Mời bạn"),
        )
        val committed = crossFlowSession(
            checkChargeVnd = 0L,
            checkDiscountVnd = 50_000L,
            checkManualDiscount = ManualDiscount("PERCENT", 100L, "Mời bạn"),
            draftState = "COMMITTED",
            submitted = false,
        )
        val submitted = committed.copy(
            checks = committed.checks.map { check ->
                check.copy(allocations = check.allocations.map { it.copy(submitted = true) })
            },
        )
        api.onCurrentShift = { CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }
        api.onSessions = { listOf(initial) }
        api.onTablesOverview = { emptyList() }
        api.onStoreProfile = { com.laffy.openpos.core.network.StoreProfile(storeName = "Quán") }
        api.onSession = { initial }

        val discountCalls = mutableListOf<Pair<String, Boolean>>()
        api.onSetCheckDiscount = { _, _, _, _, reqId, confirmZero ->
            discountCalls += reqId to confirmZero
            if (!confirmZero) {
                throw PosApiException(409, ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, "confirm zero")
            }
            discounted
        }
        val commitCalls = mutableListOf<Pair<String, Boolean>>()
        api.onCommit = { _, reqId, confirmZero ->
            commitCalls += reqId to confirmZero
            if (!confirmZero) {
                throw PosApiException(409, ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, "confirm zero")
            }
            committed
        }
        val submitIds = mutableListOf<String>()
        api.onSubmit = { _, reqId ->
            submitIds += reqId
            submitted
        }
        val closeIds = mutableListOf<String>()
        api.onClose = { sessionId, reqId ->
            closeIds += "$sessionId:$reqId"
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "D01")
        }
        api.onSessions = { listOf(initial) }

        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = sequenceIds())
        store.refresh()
        val session = ServiceSessionCommands(store)
        api.calls.clear()

        // 1. 100% manual bill discount hits the unified zero gate.
        assertEquals(
            ManualDiscountOutcome.NeedsZeroConfirm(50_000L),
            session.applyDiscount(
                ManualDiscountTarget.CheckBill("s-1", "c-1"),
                ManualDiscountKind.PERCENT,
                100L,
                "Mời bạn",
            ),
        )
        assertEquals(ZeroConfirmKind.MANUAL_DISCOUNT, session.uiState.value.zeroConfirm?.kind)
        assertEquals(50_000L, session.uiState.value.zeroConfirm?.amountVnd)
        assertEquals(50_000L, store.state.value.session?.checks?.single()?.chargeVnd)

        assertTrue(session.confirmZero())
        assertNull(session.uiState.value.zeroConfirm)
        assertEquals(0L, store.state.value.session?.checks?.single()?.chargeVnd)
        assertEquals(50_000L, store.state.value.session?.checks?.single()?.discountVnd)
        assertEquals(2, discountCalls.size)
        assertNotEquals(discountCalls[0].first, discountCalls[1].first)
        assertTrue(discountCalls[1].second)

        // 2. Send to bar commits the zero-bill draft through the same unified gate.
        assertFalse(session.sendToBar())
        assertEquals(ZeroConfirmKind.DINE_IN_SEND, session.uiState.value.zeroConfirm?.kind)
        assertEquals(30_000L, session.uiState.value.zeroConfirm?.amountVnd)
        assertNull(session.uiState.value.sendError)

        assertTrue(session.confirmZero())
        assertNull(session.uiState.value.zeroConfirm)
        assertEquals(2, commitCalls.size)
        assertNotEquals(commitCalls[0].first, commitCalls[1].first)
        assertTrue(commitCalls[1].second)
        assertEquals(1, submitIds.size)

        // 4. Close from Pending Orders executes through the same serialized close path.
        val pending = PendingOrdersController(
            api = { api },
            sessionCommands = session,
            onRefreshFeatures = {},
            onRefreshSessions = { store.refreshTablesAndSessions() },
            newId = sequenceIds(),
            scope = backgroundScope,
        )
        pending.closeSession("s-1", "D01")
        runCurrent()
        assertEquals(1, closeIds.size)
        assertTrue(closeIds.single().startsWith("s-1:"))
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertNull(store.state.value.notice)
        val notice = pending.state.value.notice
        assertNotNull(notice)
        assertEquals(PosNoticeTone.Success, notice!!.tone)
        assertEquals(R.string.pending_close_success, notice.messageRes)
    }

    @Test
    fun closeFromSalesPanelAndPendingShareSerializedPathAndRequestIds() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
        api.onCurrentShift = { CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }
        api.onSessions = { emptyList() }
        api.onTablesOverview = { emptyList() }
        api.onStoreProfile = { com.laffy.openpos.core.network.StoreProfile(storeName = "Quán") }
        api.onSession = { crossFlowSession(state = "ACTIVE").copy(draft = Draft(id = "d-1", state = "COMMITTED")) }
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = sequenceIds())
        store.refresh()
        val session = ServiceSessionCommands(store)
        api.calls.clear()

        val closeStarted = CompletableDeferred<Unit>()
        val releaseClose = CompletableDeferred<Unit>()
        val closeIds = mutableListOf<String>()
        api.onClose = { sessionId, reqId ->
            closeIds += "$sessionId:$reqId"
            closeStarted.complete(Unit)
            releaseClose.await()
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "D01")
        }
        val pending = PendingOrdersController(
            api = { api },
            sessionCommands = session,
            onRefreshFeatures = {},
            onRefreshSessions = { store.refreshTablesAndSessions() },
            newId = sequenceIds(),
            scope = backgroundScope,
        )

        val pendingJob = async { pending.closeSession("s-1", "D01") }
        closeStarted.await()
        assertTrue(store.state.value.busy)
        // Sales panel close while Pending Orders close is in flight is refused by the shared gate.
        assertNull(session.close())
        assertEquals(1, closeIds.size)
        assertEquals("s-1", store.state.value.session?.id)

        releaseClose.complete(Unit)
        pendingJob.await()
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertNull(store.state.value.notice)
        assertEquals(1, closeIds.size)
    }

    @Test
    fun closeNetworkRetryKeepsRequestIdAcrossSurfaces() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
        val active = crossFlowSession().copy(draft = Draft(id = "d-1", state = "COMMITTED"))
        api.onCurrentShift = { CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }
        api.onSessions = { listOf(active) }
        api.onTablesOverview = { emptyList() }
        api.onStoreProfile = { com.laffy.openpos.core.network.StoreProfile(storeName = "Quán") }
        api.onSession = { active }
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = sequenceIds())
        store.refresh()
        val session = ServiceSessionCommands(store)
        api.calls.clear()

        val closeIds = mutableListOf<String>()
        var attempts = 0
        api.onClose = { sessionId, reqId ->
            closeIds += reqId
            attempts += 1
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "timeout")
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "D01")
        }

        assertNull(session.close())
        runCurrent()
        val pending = PendingOrdersController(
            api = { api },
            sessionCommands = session,
            onRefreshFeatures = {},
            onRefreshSessions = {},
            newId = sequenceIds(),
            scope = backgroundScope,
        )
        pending.closeSession("s-1", "D01")
        assertEquals(2, closeIds.size)
        assertEquals(closeIds[0], closeIds[1])
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertEquals(PosNoticeTone.Success, pending.state.value.notice?.tone)
    }

    private fun sequenceIds(): () -> String {
        var n = 0
        return { "req-${++n}" }
    }
}
