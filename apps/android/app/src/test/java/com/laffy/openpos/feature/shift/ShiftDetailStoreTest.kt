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
}
