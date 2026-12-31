package com.laffy.openpos.app

import com.laffy.openpos.core.features.StoreFeaturesStore
import com.laffy.openpos.core.features.StoreFeaturesState
import com.laffy.openpos.core.network.AuthSession
import com.laffy.openpos.core.network.ChangeSignal
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailDrawer
import com.laffy.openpos.core.network.ShiftDetailHeader
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.feature.auth.AuthState
import com.laffy.openpos.feature.auth.SessionManager
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.checkout.CheckoutState
import com.laffy.openpos.feature.discount.ManualDiscountOutcome
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.pending.PendingOrdersController
import com.laffy.openpos.feature.pending.PendingOrdersUiState
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.feature.sales.session.SessionUiState
import com.laffy.openpos.feature.sales.session.dineInSession
import com.laffy.openpos.feature.sales.session.takeawaySession
import com.laffy.openpos.feature.shift.ShiftDetailState
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftState
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import com.laffy.openpos.ui.components.PosTab
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private val staff = ShiftStaffSummary(id = "staff-1", displayName = "Lan", loginCode = "TH01")

private fun openShift(id: String = "sh-1") = CurrentShift(
    id = id,
    state = "OPEN",
    openedAt = "2026-12-28T06:00:00Z",
    opener = staff,
)

private fun shiftDetail(id: String = "sh-1") = ShiftDetail(
    shift = ShiftDetailHeader(id = id, state = "OPEN"),
    drawer = ShiftDetailDrawer(expectedCashVnd = 1_500_000L),
)

private fun activeSession() = AuthSession(
    state = "authenticated",
    displayName = "Lan",
    loginCode = "TH01",
    workspace = "cashier",
)

private class ChangeFeed {
    private var pending = CompletableDeferred<ChangeSignal>()
    val cursors = mutableListOf<String?>()
    var fetches = 0
        private set

    suspend fun fetch(since: String?): ChangeSignal {
        fetches += 1
        cursors += since
        val current = pending
        return current.await()
    }

    fun emit(signal: ChangeSignal) {
        val current = pending
        pending = CompletableDeferred()
        current.complete(signal)
    }
}

@OptIn(ExperimentalCoroutinesApi::class)
private class CoordinatorHarness(
    val scope: CoroutineScope,
    val feed: ChangeFeed = ChangeFeed(),
) {
    val api = FakePosApi()
    val prefs = FakeAppPrefs(
        serverUrl = "http://192.168.1.10:8080",
        token = "tok-1",
    )
    private var nextId = 0
    private val newId: () -> String = { "req-${++nextId}" }

    val sessionManager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = scope)
    val saleStore = SaleStore(api = { api }, prefs = prefs, scope = scope, newId = newId)
    val sessionCommands = ServiceSessionCommands(saleStore)
    val checkoutController = CheckoutController(saleStore, sessionCommands)
    val storeFeaturesStore = StoreFeaturesStore(api = { api })
    val shiftDetailStore = ShiftDetailStore(api = { api }, onForbidden = storeFeaturesStore::refresh)
    val shiftStore = ShiftStore(
        api = { api },
        commands = saleStore.commands,
        detailStore = shiftDetailStore,
        features = storeFeaturesStore,
        onShiftChanged = saleStore::applyShift,
    )
    val pendingOrdersController = PendingOrdersController(
        api = { api },
        sessionCommands = sessionCommands,
        onRefreshFeatures = storeFeaturesStore::refresh,
        onRefreshSessions = saleStore::refreshTablesAndSessions,
        newId = newId,
        scope = scope,
    )
    val resets: AppResets = appStoreResets(
        saleStore = saleStore,
        shiftStore = shiftStore,
        shiftDetailStore = shiftDetailStore,
        checkoutController = checkoutController,
        sessionCommands = sessionCommands,
        storeFeaturesStore = storeFeaturesStore,
        pendingOrdersController = pendingOrdersController,
    )
    val coordinator = AppCoordinator(
        scope = scope,
        prefs = prefs,
        sessionManager = sessionManager,
        changes = { api },
        saleStore = saleStore,
        shiftStore = shiftStore,
        shiftDetailStore = shiftDetailStore,
        storeFeaturesStore = storeFeaturesStore,
        sessionCommands = sessionCommands,
        checkoutController = checkoutController,
        pendingOrdersController = pendingOrdersController,
        resetAllStores = resets::resetAll,
    )

    init {
        api.onChanges = { since -> feed.fetch(since) }
        api.onCurrentShift = { null }
        api.onFeatures = { mapOf("blind_shift_count" to false) }
    }

    suspend fun activate() {
        api.onAuthSession = { activeSession() }
        sessionManager.refresh()
        coordinator.setForeground(true)
    }
}

private fun CoordinatorHarness.callsTo(prefix: String): Int =
    api.calls.count { it.startsWith(prefix) }

@OptIn(ExperimentalCoroutinesApi::class)
class AppCoordinatorTest {
    @Test
    fun shiftTopicRefreshesShiftStoreAndUpdatesSaleStore() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.activate()
        runCurrent()
        assertEquals(false, h.saleStore.state.value.shiftOpen)

        h.api.onCurrentShift = { openShift() }
        h.feed.emit(ChangeSignal(cursor = "c1", topics = listOf("shift"), reset = false))
        runCurrent()

        assertEquals(openShift(), h.shiftStore.state.value.shift)
        assertEquals(true, h.saleStore.state.value.shiftOpen)
        assertEquals("OPEN", h.saleStore.state.value.shiftState)
    }

    @Test
    fun salesTopicRefreshesSaleStoreTablesAndSessions() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.activate()
        runCurrent()
        val tablesBefore = h.callsTo("tablesOverview")
        val sessionsBefore = h.callsTo("sessions")

        h.feed.emit(ChangeSignal(cursor = "c1", topics = listOf("sales"), reset = false))
        runCurrent()

        assertTrue(h.callsTo("tablesOverview") > tablesBefore)
        assertTrue(h.callsTo("sessions") > sessionsBefore)
    }

    @Test
    fun resetSignalRefreshesEveryTopic() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.activate()
        runCurrent()
        val menuBefore = h.callsTo("sellableMenu")
        val shiftBefore = h.callsTo("currentShift")
        val featuresBefore = h.callsTo("features")
        val tablesBefore = h.callsTo("tablesOverview")

        h.feed.emit(ChangeSignal(cursor = "c9", topics = emptyList(), reset = true))
        runCurrent()

        assertTrue(h.callsTo("sellableMenu") > menuBefore)
        assertTrue(h.callsTo("currentShift") > shiftBefore)
        assertTrue(h.callsTo("features") > featuresBefore)
        assertTrue(h.callsTo("tablesOverview") > tablesBefore)
    }

    @Test
    fun featuresTopicBlindOnImmediatelyClearsShiftDetailAndTogglingOffReloads() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.api.onFeatures = { mapOf("blind_shift_count" to false) }
        h.api.onCurrentShift = { openShift() }
        h.api.onShiftDetail = { id -> shiftDetail(id) }
        h.activate()
        runCurrent()

        h.coordinator.selectTab(PosTab.SHIFT)
        runCurrent()
        assertEquals("sh-1", h.shiftDetailStore.state.value.detail?.shift?.id)
        assertEquals(1, h.callsTo("shiftDetail"))

        h.api.onFeatures = { mapOf("blind_shift_count" to true) }
        h.feed.emit(ChangeSignal(cursor = "c1", topics = listOf("features"), reset = false))
        runCurrent()
        assertEquals(ShiftDetailState(), h.shiftDetailStore.state.value)

        h.api.onFeatures = { mapOf("blind_shift_count" to false) }
        advanceTimeBy(200)
        runCurrent()
        h.feed.emit(ChangeSignal(cursor = "c2", topics = listOf("features"), reset = false))
        runCurrent()
        assertEquals("sh-1", h.shiftDetailStore.state.value.detail?.shift?.id)
        assertEquals(2, h.callsTo("shiftDetail"))
    }

    @Test
    fun unloadedFeaturesFailClosedAndBlockShiftDetail() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.api.onFeatures = { mapOf("kds" to true) }
        h.api.onCurrentShift = { openShift() }
        h.api.onShiftDetail = { id -> shiftDetail(id) }
        h.activate()
        runCurrent()

        h.coordinator.selectTab(PosTab.SHIFT)
        runCurrent()

        assertEquals(0, h.callsTo("shiftDetail"))
        assertEquals(ShiftDetailState(), h.shiftDetailStore.state.value)
    }

    @Test
    fun tabDrivenShiftDetailLoadingCachesOnLeaveAndClearsOnClosingShift() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.api.onFeatures = { mapOf("blind_shift_count" to false) }
        h.api.onCurrentShift = { openShift() }
        h.api.onShiftDetail = { id -> shiftDetail(id) }
        h.activate()
        runCurrent()
        assertEquals(0, h.callsTo("shiftDetail"))

        h.coordinator.selectTab(PosTab.SHIFT)
        runCurrent()
        assertEquals(1, h.callsTo("shiftDetail"))
        assertEquals("sh-1", h.shiftDetailStore.state.value.detail?.shift?.id)

        h.coordinator.selectTab(PosTab.TABLES)
        runCurrent()
        assertEquals("sh-1", h.shiftDetailStore.state.value.detail?.shift?.id)

        h.coordinator.selectTab(PosTab.SHIFT)
        runCurrent()
        assertEquals(2, h.callsTo("shiftDetail"))

        h.api.onCurrentShift = {
            CurrentShift(id = "sh-1", state = "CLOSING", openedAt = "2026-12-28T06:00:00Z", opener = staff)
        }
        h.shiftStore.refresh()
        runCurrent()
        assertEquals(ShiftDetailState(), h.shiftDetailStore.state.value)

        h.coordinator.selectTab(PosTab.TABLES)
        runCurrent()
        h.coordinator.selectTab(PosTab.SHIFT)
        runCurrent()
        assertEquals(2, h.callsTo("shiftDetail"))
    }

    @Test
    fun forbiddenChangesRetriesWhileActiveAndStopsWhenSessionLeavesActive() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        var changesCalls = 0
        h.api.onChanges = {
            changesCalls += 1
            throw PosApiException(403, "FORBIDDEN", "locked")
        }
        h.api.onAuthSession = { activeSession() }
        h.sessionManager.refresh()
        h.coordinator.setForeground(true)
        runCurrent()
        assertEquals(1, changesCalls)
        assertEquals(AuthState.Active("Lan", "TH01"), h.sessionManager.state.value)

        advanceTimeBy(1_000)
        runCurrent()
        assertEquals(2, changesCalls)
        assertEquals(AuthState.Active("Lan", "TH01"), h.sessionManager.state.value)

        h.api.onAuthSession = {
            AuthSession(state = "locked", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        advanceTimeBy(2_000)
        runCurrent()
        assertEquals(3, changesCalls)
        assertTrue(h.sessionManager.state.value is AuthState.Locked)

        advanceTimeBy(10_000)
        runCurrent()
        assertEquals(3, changesCalls)
    }

    @Test
    fun signedOutResetsEveryStoreAndCoordinatorUiState() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val session = ServiceSession(
            id = "s-1",
            serviceNumber = "M01",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            createdAt = "2026-12-28T06:00:00Z",
            checks = listOf(Check(id = "chk-1", state = "OPEN", balanceVnd = 10_000L)),
        )
        h.api.onSession = { session }
        h.api.onSetCheckDiscount = { _, _, _, _, _, _ ->
            throw PosApiException(409, ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, "zero")
        }
        h.api.onFulfillPreparationUnits = { _, _ ->
            throw PosApiException(500, "UNKNOWN", "boom")
        }
        h.api.onClose = { _, _ ->
            CompletedSale(id = "sale-1", serviceMode = "TAKEAWAY")
        }
        val takeawaySale = CompletedSale(id = "sale-1", serviceMode = "TAKEAWAY")

        h.saleStore.applyShift(openShift())
        h.saleStore.applySession(session)
        h.saleStore.setConnected(true)
        h.checkoutController.open()
        assertTrue(h.checkoutController.state.value is CheckoutState.Collecting)
        h.storeFeaturesStore.refresh()
        assertTrue(h.storeFeaturesStore.state.value.loaded)
        h.api.onShiftDetail = { id -> shiftDetail(id) }
        h.shiftDetailStore.refresh("sh-1")
        assertNotNull(h.shiftDetailStore.state.value.detail)
        h.api.onCurrentShift = { openShift() }
        h.shiftStore.refresh()
        assertNotNull(h.shiftStore.state.value.shift)
        val discountOutcome = h.sessionCommands.applyDiscount(
            target = ManualDiscountTarget.CheckBill("s-1", "chk-1"),
            kind = ManualDiscountKind.FIXED,
            value = 10_000L,
            reason = "test",
        )
        assertTrue(discountOutcome is ManualDiscountOutcome.NeedsZeroConfirm)
        assertNotNull(h.sessionCommands.uiState.value.zeroConfirm)
        h.pendingOrdersController.fulfillUnits(listOf("u-1"))
        runCurrent()
        assertNotNull(h.pendingOrdersController.state.value.notice)
        h.coordinator.selectTab(PosTab.SHIFT)
        h.api.onClose = { _, _ -> takeawaySale }
        h.coordinator.closeOrder()
        runCurrent()
        assertNotNull(h.coordinator.uiState.value.completedSale)
        // Re-seed the active session projection cleared by close so the sign-out check is non-trivial.
        h.prefs.activeSessionId = "s-1"
        h.saleStore.applySession(session)
        h.saleStore.applyShift(openShift())
        h.saleStore.setConnected(true)
        h.coordinator.selectTab(PosTab.SHIFT)

        h.coordinator.signOut()
        runCurrent()

        assertEquals(SaleState(), h.saleStore.state.value)
        assertEquals(ShiftState(), h.shiftStore.state.value)
        assertEquals(ShiftDetailState(), h.shiftDetailStore.state.value)
        assertEquals(StoreFeaturesState(), h.storeFeaturesStore.state.value)
        assertEquals(CheckoutState.Closed, h.checkoutController.state.value)
        assertEquals(SessionUiState(), h.sessionCommands.uiState.value)
        assertEquals(PendingOrdersUiState(), h.pendingOrdersController.state.value)
        assertEquals(AppUiState(), h.coordinator.uiState.value)
    }

    @Test
    fun foregroundStopCancelsInFlightLongPoll() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        val started = CompletableDeferred<Unit>()
        val cancelled = CompletableDeferred<Unit>()
        h.api.onChanges = {
            started.complete(Unit)
            try {
                CompletableDeferred<ChangeSignal>().await()
                ChangeSignal()
            } catch (e: CancellationException) {
                cancelled.complete(Unit)
                throw e
            }
        }
        h.activate()
        runCurrent()
        started.await()

        h.coordinator.setForeground(false)
        runCurrent()
        cancelled.await()
        assertTrue(cancelled.isCompleted)
    }

    @Test
    fun cancellingCoordinatorScopeCancelsInFlightLongPoll() = runTest {
        val childScope = CoroutineScope(SupervisorJob() + StandardTestDispatcher(testScheduler))
        val h = CoordinatorHarness(scope = childScope)
        val started = CompletableDeferred<Unit>()
        val cancelled = CompletableDeferred<Unit>()
        h.api.onChanges = {
            started.complete(Unit)
            try {
                CompletableDeferred<ChangeSignal>().await()
                ChangeSignal()
            } catch (e: CancellationException) {
                cancelled.complete(Unit)
                throw e
            }
        }
        h.activate()
        runCurrent()
        started.await()

        childScope.cancel()
        runCurrent()

        assertTrue(cancelled.isCompleted)
    }

    @Test
    fun serverConnectResetsUiAndRestartsSyncWhileChangeServerStopsSync() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.activate()
        runCurrent()
        assertEquals(1, h.feed.fetches)

        h.coordinator.selectTab(PosTab.TABLES)
        h.coordinator.onServerConnected()
        runCurrent()

        assertEquals(PosTab.SALES, h.coordinator.uiState.value.activeTab)
        assertEquals(2, h.feed.fetches)

        h.coordinator.onChangeServer()
        runCurrent()
        assertNull(h.coordinator.serverUrl.value)
        assertEquals(AppUiState(), h.coordinator.uiState.value)
        val fetchesAfterClear = h.feed.fetches
        advanceTimeBy(1_000)
        runCurrent()
        assertEquals(fetchesAfterClear, h.feed.fetches)
    }

    @Test
    fun awaitingCoordinatorWriteSurvivesCallerCancellation() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val session = takeawaySession(id = "s-1")
        h.saleStore.applySession(session)
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        h.api.onSetOrderNote = { _, _, _ ->
            started.complete(Unit)
            release.await()
            session.copy(orderNote = "ghi chú")
        }

        val caller = launch { h.coordinator.setOrderNote("ghi chú") }
        started.await()
        caller.cancel()
        caller.join()
        assertTrue(caller.isCancelled)

        release.complete(Unit)
        runCurrent()
        assertEquals("ghi chú", h.saleStore.state.value.session?.orderNote)
    }

    @Test
    fun fireAndForgetCoordinatorWriteRunsOnAppScope() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        val session = takeawaySession(id = "s-1", items = listOf(line))
        h.saleStore.applySession(session)
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        h.api.onSetQuantity = { _, _, qty, _ ->
            started.complete(Unit)
            release.await()
            session.copy(draft = Draft(id = "d-1", state = "EDITABLE", items = listOf(line.copy(quantity = qty))))
        }

        h.coordinator.setQuantity(line, 2)
        started.await()
        release.complete(Unit)
        runCurrent()

        assertEquals(2, h.saleStore.state.value.session?.draft?.items?.single()?.quantity)
    }

    @Test
    fun closeOrderSetsCompletedSaleAndDismissSwitchesTabOnlyForDineInWithTables() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        val takeawaySale = CompletedSale(id = "sale-1", serviceMode = "TAKEAWAY")
        val dineInSale = CompletedSale(
            id = "sale-2",
            serviceMode = "DINE_IN",
            tableNames = listOf("Bàn 1"),
        )
        h.api.onClose = { _, _ -> takeawaySale }
        h.prefs.activeSessionId = "s-1"
        h.saleStore.applySession(takeawaySession(id = "s-1"))

        h.coordinator.closeOrder()
        runCurrent()
        assertEquals(takeawaySale, h.coordinator.uiState.value.completedSale)
        h.coordinator.dismissCompletedSale()
        assertNull(h.coordinator.uiState.value.completedSale)
        assertEquals(PosTab.SALES, h.coordinator.uiState.value.activeTab)

        h.api.onClose = { _, _ -> dineInSale }
        h.prefs.activeSessionId = "d-1"
        h.saleStore.applySession(dineInSession(id = "d-1"))
        h.coordinator.closeOrder()
        runCurrent()
        assertEquals(dineInSale, h.coordinator.uiState.value.completedSale)
        h.coordinator.dismissCompletedSale()
        assertNull(h.coordinator.uiState.value.completedSale)
        assertEquals(PosTab.TABLES, h.coordinator.uiState.value.activeTab)
    }

    @Test
    fun openTableSwitchesTabAfterAppScopeSuccess() = runTest {
        val h = CoordinatorHarness(backgroundScope)
        val session = dineInSession(id = "d-1")
        h.api.onStartDineIn = { _, _ -> session }
        h.api.onSession = { session }
        h.coordinator.selectTab(PosTab.TABLES)

        val result = h.coordinator.openTable(listOf("t-1"))

        assertTrue(result.isSuccess)
        assertEquals(PosTab.SALES, h.coordinator.uiState.value.activeTab)
        assertEquals("d-1", h.prefs.activeSessionId)
        assertEquals(session, h.saleStore.state.value.session)
        assertTrue(h.api.calls.any { it.startsWith("startDineIn [t-1]") })
    }
}
