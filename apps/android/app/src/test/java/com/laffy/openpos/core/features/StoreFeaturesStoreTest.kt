package com.laffy.openpos.core.features

import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.feature.sales.ALL_TOPICS
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class StoreFeaturesStoreTest {
    @Test
    fun isKdsEnabledFailsClosedUntilExplicitFalse() {
        assertTrue(isKdsEnabled(null))
        assertTrue(isKdsEnabled(emptyMap()))
        assertTrue(isKdsEnabled(mapOf("blind_shift_count" to false)))
        assertTrue(isKdsEnabled(mapOf(FEATURE_KDS to true)))
        assertFalse(isKdsEnabled(mapOf(FEATURE_KDS to false)))
    }

    @Test
    fun allTopicsIncludesFeaturesTopic() {
        assertTrue(SaleStore.TOPIC_FEATURES in ALL_TOPICS)
    }

    @Test
    fun refreshLoadsFeaturesAndFailurePreservesPreviousState() = runTest {
        val api = FakePosApi()
        api.onFeatures = { mapOf(FEATURE_KDS to false) }
        val store = StoreFeaturesStore(api = { api })

        assertFalse(store.state.value.loaded)
        assertTrue(isKdsEnabled(store.state.value.features))

        store.refresh()

        assertTrue(store.state.value.loaded)
        assertFalse(isKdsEnabled(store.state.value.features))

        api.onFeatures = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh()

        assertTrue(store.state.value.loaded)
        assertEquals(mapOf(FEATURE_KDS to false), store.state.value.features)
    }

    @Test
    fun staleRefreshIsDiscardedWhenSupersededOrReset() = runTest {
        val firstGate = CompletableDeferred<Map<String, Boolean>>()
        val secondGate = CompletableDeferred<Map<String, Boolean>>()
        var call = 0
        val api = FakePosApi()
        api.onFeatures = {
            call += 1
            if (call == 1) firstGate.await() else secondGate.await()
        }
        val store = StoreFeaturesStore(api = { api })

        val first = async { store.refresh() }
        val second = async { store.refresh() }
        testScheduler.runCurrent()

        secondGate.complete(mapOf(FEATURE_KDS to false))
        second.await()
        assertFalse(isKdsEnabled(store.state.value.features))

        firstGate.complete(mapOf(FEATURE_KDS to true))
        first.await()
        assertFalse(isKdsEnabled(store.state.value.features))

        store.reset()
        assertFalse(store.state.value.loaded)
        assertNull(store.state.value.features)
    }

    @Test
    fun isBlindShiftCountEnabledFailsClosedUntilExplicitFalse() {
        assertTrue(isBlindShiftCountEnabled(null))
        assertTrue(isBlindShiftCountEnabled(emptyMap()))
        assertTrue(isBlindShiftCountEnabled(mapOf(FEATURE_KDS to false)))
        assertTrue(isBlindShiftCountEnabled(mapOf(FEATURE_BLIND_SHIFT_COUNT to true)))
        assertFalse(isBlindShiftCountEnabled(mapOf(FEATURE_BLIND_SHIFT_COUNT to false)))
    }

    @Test
    fun refreshUpdatesBlindShiftCountAndResetFailsClosed() = runTest {
        val api = FakePosApi()
        api.onFeatures = { mapOf(FEATURE_KDS to true, FEATURE_BLIND_SHIFT_COUNT to false) }
        val store = StoreFeaturesStore(api = { api })

        assertTrue(store.state.value.blindShiftCountEnabled)

        store.refresh()
        assertFalse(store.state.value.blindShiftCountEnabled)

        api.onFeatures = { mapOf(FEATURE_KDS to true, FEATURE_BLIND_SHIFT_COUNT to true) }
        store.refresh()
        assertTrue(store.state.value.blindShiftCountEnabled)

        api.onFeatures = { mapOf(FEATURE_KDS to true, FEATURE_BLIND_SHIFT_COUNT to false) }
        store.refresh()
        assertFalse(store.state.value.blindShiftCountEnabled)

        store.reset()
        assertTrue(store.state.value.blindShiftCountEnabled)
    }
}
