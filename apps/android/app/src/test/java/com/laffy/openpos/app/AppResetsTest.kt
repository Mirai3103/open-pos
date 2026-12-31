package com.laffy.openpos.app

import com.laffy.openpos.core.features.StoreFeaturesState
import com.laffy.openpos.core.features.StoreFeaturesStore
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailDrawer
import com.laffy.openpos.core.network.ShiftDetailHeader
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.checkout.CheckoutState
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.pending.PendingOrdersController
import com.laffy.openpos.feature.pending.PendingOrdersUiState
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.feature.sales.session.SessionUiState
import com.laffy.openpos.feature.shift.ShiftDetailState
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftState
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class AppResetsTest {
    @Test
    fun resetAllRunsEveryRegisteredResetInOrder() {
        val calls = mutableListOf<String>()
        val resets = AppResets()
        resets.register { calls += "first" }
        resets.register { calls += "second" }
        resets.register { calls += "third" }

        resets.resetAll()

        assertEquals(listOf("first", "second", "third"), calls)
    }

    @Test
    fun newlyRegisteredResetRunsOnTheNextResetAll() {
        val calls = mutableListOf<String>()
        val resets = AppResets()
        resets.register { calls += "store" }
        resets.resetAll()

        resets.register { calls += "new-store" }
        resets.resetAll()

        assertEquals(listOf("store", "store", "new-store"), calls)
    }

    @Test
    fun appStoreResetsResetsEveryStore() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(serverUrl = "http://192.168.1.10:8080", token = "tok-1")
        var nextId = 0
        val newId: () -> String = { "req-${++nextId}" }
        val saleStore = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = newId)
        val sessionCommands = ServiceSessionCommands(saleStore)
        val checkoutController = CheckoutController(saleStore, sessionCommands)
        val features = StoreFeaturesStore(api = { api })
        val shiftDetailStore = ShiftDetailStore(api = { api }, onForbidden = features::refresh)
        val shiftStore = ShiftStore(
            api = { api },
            commands = saleStore.commands,
            detailStore = shiftDetailStore,
            features = features,
            onShiftChanged = saleStore::applyShift,
        )
        val pendingOrdersController = PendingOrdersController(
            api = { api },
            sessionCommands = sessionCommands,
            onRefreshFeatures = features::refresh,
            onRefreshSessions = saleStore::refreshTablesAndSessions,
            newId = newId,
            scope = backgroundScope,
        )
        val resets = appStoreResets(
            saleStore = saleStore,
            shiftStore = shiftStore,
            shiftDetailStore = shiftDetailStore,
            checkoutController = checkoutController,
            sessionCommands = sessionCommands,
            storeFeaturesStore = features,
            pendingOrdersController = pendingOrdersController,
        )

        val staff = ShiftStaffSummary(id = "staff-1", displayName = "Lan", loginCode = "TH01")
        val openShift = CurrentShift(
            id = "sh-1",
            state = "OPEN",
            openedAt = "2026-12-28T06:00:00Z",
            opener = staff,
        )
        val session = ServiceSession(
            id = "s-1",
            serviceNumber = "M01",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            createdAt = "2026-12-28T06:00:00Z",
            checks = listOf(Check(id = "chk-1", state = "OPEN", balanceVnd = 10_000L)),
        )
        api.onSession = { session }
        api.onCurrentShift = { openShift }
        api.onFeatures = { mapOf("blind_shift_count" to false) }
        api.onShiftDetail = { id ->
            ShiftDetail(
                shift = ShiftDetailHeader(id = id, state = "OPEN"),
                drawer = ShiftDetailDrawer(expectedCashVnd = 1_500_000L),
            )
        }
        api.onSetCheckDiscount = { _, _, _, _, _, _ ->
            throw PosApiException(409, ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, "zero")
        }
        api.onFulfillPreparationUnits = { _, _ ->
            throw PosApiException(500, "UNKNOWN", "boom")
        }

        prefs.activeSessionId = "s-1"
        saleStore.applyShift(openShift)
        saleStore.applySession(session)
        saleStore.setConnected(true)
        checkoutController.open()
        features.refresh()
        shiftDetailStore.refresh("sh-1")
        shiftStore.refresh()
        sessionCommands.applyDiscount(
            target = ManualDiscountTarget.CheckBill("s-1", "chk-1"),
            kind = ManualDiscountKind.FIXED,
            value = 10_000L,
            reason = "test",
        )
        pendingOrdersController.fulfillUnits(listOf("u-1"))
        runCurrent()

        assertTrue(saleStore.state.value.connected)
        assertTrue(shiftStore.state.value.loaded)
        assertNotNull(shiftDetailStore.state.value.detail)
        assertTrue(features.state.value.loaded)
        assertTrue(checkoutController.state.value is CheckoutState.Collecting)
        assertNotNull(sessionCommands.uiState.value.zeroConfirm)
        assertNotNull(pendingOrdersController.state.value.notice)

        resets.resetAll()

        assertEquals(SaleState(), saleStore.state.value)
        assertEquals(ShiftState(), shiftStore.state.value)
        assertEquals(ShiftDetailState(), shiftDetailStore.state.value)
        assertEquals(StoreFeaturesState(), features.state.value)
        assertEquals(CheckoutState.Closed, checkoutController.state.value)
        assertEquals(SessionUiState(), sessionCommands.uiState.value)
        assertEquals(PendingOrdersUiState(), pendingOrdersController.state.value)
    }
}
