package com.laffy.openpos.feature.shift

import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailDrawer
import com.laffy.openpos.core.network.ShiftDetailHeader
import com.laffy.openpos.core.network.ShiftDetailSalesSummary
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ShiftDetailStoreTest {
    private fun detail(shiftId: String, expectedCash: Long, netRevenue: Long = 0L) = ShiftDetail(
        shift = ShiftDetailHeader(id = shiftId, state = "OPEN"),
        salesSummary = ShiftDetailSalesSummary(netRevenueVnd = netRevenue),
        drawer = ShiftDetailDrawer(expectedCashVnd = expectedCash),
    )

    @Test
    fun refreshLoadsDetailAndBackgroundRefreshKeepsCachedDataOnError() = runTest {
        val api = FakePosApi()
        api.onShiftDetail = { id -> detail(id, expectedCash = 1_500_000L, netRevenue = 500_000L) }
        val store = ShiftDetailStore(api = { api })

        store.refresh("sh-1")

        assertEquals("sh-1", store.state.value.shiftId)
        assertEquals(1_500_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertFalse(store.state.value.loading)
        assertFalse(store.state.value.refreshing)
        assertNull(store.state.value.errorRes)

        api.onShiftDetail = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh("sh-1")

        assertEquals(1_500_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertFalse(store.state.value.loading)
        assertFalse(store.state.value.refreshing)
        assertNotNull(store.state.value.errorRes)
    }

    @Test
    fun switchingShiftIdClearsPreviousShiftDetailBeforeLoadingNewOne() = runTest {
        val gate = CompletableDeferred<ShiftDetail>()
        val api = FakePosApi()
        api.onShiftDetail = { id ->
            if (id == "sh-1") detail(id, expectedCash = 1_000_000L) else gate.await()
        }
        val store = ShiftDetailStore(api = { api })

        store.refresh("sh-1")
        assertEquals("sh-1", store.state.value.detail?.shift?.id)

        val job = async { store.refresh("sh-2") }
        testScheduler.runCurrent()

        assertEquals("sh-2", store.state.value.shiftId)
        assertNull(store.state.value.detail)
        assertTrue(store.state.value.loading)

        gate.complete(detail("sh-2", expectedCash = 2_000_000L))
        job.await()

        assertEquals("sh-2", store.state.value.detail?.shift?.id)
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertFalse(store.state.value.loading)
    }

    @Test
    fun staleResponseIsDiscardedWhenSupersededOrCleared() = runTest {
        val firstGate = CompletableDeferred<ShiftDetail>()
        val secondGate = CompletableDeferred<ShiftDetail>()
        var call = 0
        val api = FakePosApi()
        api.onShiftDetail = {
            call += 1
            if (call == 1) firstGate.await() else secondGate.await()
        }
        val store = ShiftDetailStore(api = { api })

        val first = async { store.refresh("sh-1") }
        val second = async { store.refresh("sh-1") }
        testScheduler.runCurrent()

        secondGate.complete(detail("sh-1", expectedCash = 2_000_000L))
        second.await()
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        firstGate.complete(detail("sh-1", expectedCash = 1_000_000L))
        first.await()
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        store.clear()
        assertNull(store.state.value.shiftId)
        assertNull(store.state.value.detail)
        assertFalse(store.state.value.loading)
        assertNull(store.state.value.errorRes)
    }

    @Test
    fun clearDropsInFlightResultWhenBlindCountTurnsOnMidFetch() = runTest {
        val gate = CompletableDeferred<ShiftDetail>()
        val api = FakePosApi()
        api.onShiftDetail = { gate.await() }
        val store = ShiftDetailStore(api = { api })

        val job = async { store.refresh("sh-1") }
        testScheduler.runCurrent()

        store.clear()
        gate.complete(detail("sh-1", expectedCash = 9_999_000L))
        job.await()

        assertNull(store.state.value.detail)
        assertNull(store.state.value.shiftId)
        assertFalse(store.state.value.loading)
    }

    @Test
    fun forbidden403ClearsCachedDetailAndTriggersOnForbiddenCallback() = runTest {
        val api = FakePosApi()
        api.onShiftDetail = { id -> detail(id, expectedCash = 1_500_000L) }
        var forbiddenCalls = 0
        val store = ShiftDetailStore(
            api = { api },
            onForbidden = { forbiddenCalls += 1 },
        )

        store.refresh("sh-1")
        assertNotNull(store.state.value.detail)

        api.onShiftDetail = { throw PosApiException(403, "FORBIDDEN", "blind count active") }
        store.refresh("sh-1")

        assertNull(store.state.value.detail)
        assertNull(store.state.value.shiftId)
        assertNull(store.state.value.errorRes)
        assertEquals(1, forbiddenCalls)
    }

    @Test
    fun initialFailureSetsErrorResWithoutDetail() = runTest {
        val api = FakePosApi()
        api.onShiftDetail = { throw PosApiException(500, "INTERNAL_ERROR", "boom") }
        val store = ShiftDetailStore(api = { api })

        store.refresh("sh-1")

        assertNull(store.state.value.detail)
        assertEquals(R.string.error_internal_error, store.state.value.errorRes)
        assertFalse(store.state.value.loading)
    }

    @Test
    fun cancellingInFlightRefreshClearsLoadingAndRefreshingWithoutClobberingNewerRefresh() = runTest {
        val initialGate = CompletableDeferred<ShiftDetail>()
        val api = FakePosApi()
        api.onShiftDetail = { initialGate.await() }
        val store = ShiftDetailStore(api = { api })

        val initialJob = async { store.refresh("sh-1") }
        testScheduler.runCurrent()
        assertTrue(store.state.value.loading)
        assertFalse(store.state.value.refreshing)

        initialJob.cancelAndJoin()
        assertFalse(store.state.value.loading)
        assertFalse(store.state.value.refreshing)
        assertNull(store.state.value.detail)

        api.onShiftDetail = { id -> detail(id, expectedCash = 1_500_000L) }
        store.refresh("sh-1")
        assertEquals(1_500_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        val bgGate = CompletableDeferred<ShiftDetail>()
        api.onShiftDetail = { bgGate.await() }
        val bgJob = async { store.refresh("sh-1") }
        testScheduler.runCurrent()
        assertFalse(store.state.value.loading)
        assertTrue(store.state.value.refreshing)

        bgJob.cancelAndJoin()
        assertFalse(store.state.value.loading)
        assertFalse(store.state.value.refreshing)
        assertEquals(1_500_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        val olderBgGate = CompletableDeferred<ShiftDetail>()
        val newerBgGate = CompletableDeferred<ShiftDetail>()
        var call = 0
        api.onShiftDetail = {
            call += 1
            if (call == 1) olderBgGate.await() else newerBgGate.await()
        }
        val olderBg = async { store.refresh("sh-1") }
        testScheduler.runCurrent()
        val newerBg = async { store.refresh("sh-1") }
        testScheduler.runCurrent()
        assertTrue(store.state.value.refreshing)

        olderBg.cancelAndJoin()
        assertTrue(store.state.value.refreshing)

        newerBgGate.complete(detail("sh-1", expectedCash = 2_000_000L))
        newerBg.await()
        assertFalse(store.state.value.refreshing)
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        val olderSwitchGate = CompletableDeferred<ShiftDetail>()
        val newerSwitchGate = CompletableDeferred<ShiftDetail>()
        var switchCall = 0
        api.onShiftDetail = {
            switchCall += 1
            if (switchCall == 1) olderSwitchGate.await() else newerSwitchGate.await()
        }
        val olderSwitch = async { store.refresh("sh-1") }
        testScheduler.runCurrent()
        val newerSwitch = async { store.refresh("sh-2") }
        testScheduler.runCurrent()
        assertEquals("sh-2", store.state.value.shiftId)
        assertTrue(store.state.value.loading)

        olderSwitch.cancelAndJoin()
        assertEquals("sh-2", store.state.value.shiftId)
        assertTrue(store.state.value.loading)

        newerSwitchGate.complete(detail("sh-2", expectedCash = 3_000_000L))
        newerSwitch.await()
        assertFalse(store.state.value.loading)
        assertEquals(3_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)
    }

    @Test
    fun stale403FromSupersededGenerationOrPreClearEpochDoesNotClearOrNotify() = runTest {
        val firstGate = CompletableDeferred<Unit>()
        val secondGate = CompletableDeferred<ShiftDetail>()
        var call = 0
        var forbiddenCalls = 0
        val api = FakePosApi()
        api.onShiftDetail = {
            call += 1
            if (call == 1) {
                firstGate.await()
                throw PosApiException(403, "FORBIDDEN", "stale")
            } else {
                secondGate.await()
            }
        }
        val store = ShiftDetailStore(
            api = { api },
            onForbidden = { forbiddenCalls += 1 },
        )

        val first = async { store.refresh("sh-1") }
        testScheduler.runCurrent()
        val second = async { store.refresh("sh-1") }
        testScheduler.runCurrent()

        secondGate.complete(detail("sh-1", expectedCash = 2_000_000L))
        second.await()
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        firstGate.complete(Unit)
        first.await()
        assertEquals("sh-1", store.state.value.shiftId)
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertEquals(0, forbiddenCalls)

        val preClearGate = CompletableDeferred<Unit>()
        api.onShiftDetail = {
            preClearGate.await()
            throw PosApiException(403, "FORBIDDEN", "pre-clear")
        }
        val preClear = async { store.refresh("sh-1") }
        testScheduler.runCurrent()

        store.clear()

        val postClearGate = CompletableDeferred<ShiftDetail>()
        api.onShiftDetail = { postClearGate.await() }
        val postClear = async { store.refresh("sh-2") }
        testScheduler.runCurrent()

        preClearGate.complete(Unit)
        preClear.await()
        assertEquals("sh-2", store.state.value.shiftId)
        assertTrue(store.state.value.loading)
        assertEquals(0, forbiddenCalls)

        postClearGate.complete(detail("sh-2", expectedCash = 4_000_000L))
        postClear.await()
        assertEquals(4_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertEquals(0, forbiddenCalls)
    }

    @Test
    fun refreshTopicsMatchExpectedLiveTopics() {
        assertEquals(setOf("sales", "shift", "tables"), ShiftDetailStore.REFRESH_TOPICS)
    }
}
