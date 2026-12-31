package com.laffy.openpos.core.state

import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.features.FEATURE_KDS
import com.laffy.openpos.core.features.StoreFeaturesStore
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.SalesShiftOpened
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailHeader
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftState
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.rules.OpenShiftIntent
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class StateGatesTest {
    @Test
    fun refreshGateTracksEpochAndGeneration() {
        val gate = RefreshGate()
        val first = gate.begin()
        val second = gate.begin()

        assertFalse(gate.isCurrent(first))
        assertFalse(gate.isLatest(first))
        assertTrue(gate.isCurrent(second))
        assertTrue(gate.isLatest(second))

        gate.advanceEpoch()

        assertFalse(gate.isCurrent(second))
        assertFalse(gate.isLatest(second))
        assertFalse(gate.isEpochCurrent(second.epoch))
        val third = gate.begin()
        assertEquals(second.epoch + 1, third.epoch)
        assertTrue(gate.isCurrent(third))
    }

    @Test
    fun commandGateIsSingleFlightDefersMergedPayloadAndDrainsAfterRelease() = runTest {
        val gate = CommandGate<Set<String>> { existing, incoming ->
            existing.orEmpty() + incoming
        }
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val drained = mutableListOf<Set<String>>()
        var acquired = 0
        var released = 0
        val versionBefore = gate.commandVersion()

        val first = async {
            gate.runCommand(
                onAcquired = { acquired += 1 },
                onReleased = { released += 1 },
                block = { started.complete(Unit); release.await(); "done" },
                onDeferred = { drained += it },
            )
        }
        started.await()

        assertTrue(gate.isCommandInFlight())
        assertNotEquals(versionBefore, gate.commandVersion())
        assertNull(
            gate.runCommand(
                block = { fail("second command must not run"); "never" },
                onDeferred = {},
            ),
        )
        gate.deferRefresh(setOf("sales"))
        gate.deferRefresh(setOf("tables", "sales"))

        release.complete(Unit)
        val run = first.await()

        assertEquals("done", run?.value)
        assertEquals(setOf("sales", "tables"), drained.single())
        assertEquals(1, acquired)
        assertEquals(1, released)
        assertFalse(gate.isCommandInFlight())
    }

    @Test
    fun commandGateResetMidCommandDropsDeferredRefresh() = runTest {
        val gate = CommandGate<Unit> { _, _ -> }
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        var drained = 0

        val job = async {
            gate.runCommand(
                block = { started.complete(Unit); release.await(); "done" },
                onDeferred = { drained += 1 },
            )
        }
        started.await()
        gate.deferRefresh(Unit)
        gate.reset()
        gate.deferRefresh(Unit)
        release.complete(Unit)

        val run = job.await()

        assertEquals("done", run?.value)
        assertEquals(0, drained)
        assertFalse(gate.isCommandInFlight())
    }

    @Test
    fun commandGatePropagatesCancellationAndReleasesSingleFlight() = runTest {
        val gate = CommandGate<Unit> { _, _ -> }
        val started = CompletableDeferred<Unit>()
        val caught = CompletableDeferred<CancellationException>()
        var released = 0
        var drained = 0

        val job = launch {
            try {
                gate.runCommand(
                    onReleased = { released += 1 },
                    block = { started.complete(Unit); CompletableDeferred<Unit>().await(); Unit },
                    onDeferred = { drained += 1 },
                )
            } catch (e: CancellationException) {
                caught.complete(e)
                throw e
            }
        }
        started.await()
        gate.deferRefresh(Unit)
        job.cancelAndJoin()

        assertTrue(caught.isCompleted)
        assertEquals(1, released)
        assertEquals(0, drained)
        assertFalse(gate.isCommandInFlight())
        val next = gate.runCommand(
            block = { "next" },
            onDeferred = { drained += 1 },
        )
        assertEquals("next", next?.value)
    }

    @Test
    fun readCatchingPropagatesCancellation() = runTest {
        val cancellation = CancellationException("stop")
        try {
            readCatching { throw cancellation }
            fail("CancellationException must propagate")
        } catch (e: CancellationException) {
            assertEquals(cancellation, e)
        }
        val failure = readCatching<Int> { throw IllegalStateException("read failed") }
        assertTrue(failure.isFailure)
    }

    @Test
    fun storeFeaturesStoreDropsRefreshResetMidFetch() = runTest {
        val gate = CompletableDeferred<Map<String, Boolean>>()
        val api = FakePosApi()
        api.onFeatures = { gate.await() }
        val store = StoreFeaturesStore(api = { api })

        val job = async { store.refresh() }
        runCurrent()
        store.reset()
        gate.complete(mapOf(FEATURE_KDS to false))
        job.await()

        assertFalse(store.state.value.loaded)
        assertNull(store.state.value.features)
    }

    @Test
    fun shiftDetailStoreDropsStaleResponseAndCancellationCleansCurrentTicket() = runTest {
        val firstGate = CompletableDeferred<ShiftDetail>()
        val secondGate = CompletableDeferred<ShiftDetail>()
        val api = FakePosApi()
        var call = 0
        api.onShiftDetail = { id ->
            call += 1
            if (call == 1) {
                firstGate.await()
            } else {
                secondGate.await()
            }
        }
        val store = ShiftDetailStore(api = { api })
        val detail = { id: String, expected: Long ->
            ShiftDetail(
                shift = ShiftDetailHeader(id = id, state = "OPEN"),
                drawer = com.laffy.openpos.core.network.ShiftDetailDrawer(expectedCashVnd = expected),
            )
        }

        val first = async { store.refresh("sh-1") }
        runCurrent()
        val second = async { store.refresh("sh-1") }
        runCurrent()
        secondGate.complete(detail("sh-1", 2_000_000L))
        second.await()
        firstGate.complete(detail("sh-1", 1_000_000L))
        first.await()

        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        val cancelGate = CompletableDeferred<ShiftDetail>()
        api.onShiftDetail = { cancelGate.await() }
        val cancelling = async { store.refresh("sh-2") }
        runCurrent()
        assertTrue(store.state.value.loading)
        cancelling.cancelAndJoin()
        assertFalse(store.state.value.loading)
        assertFalse(store.state.value.refreshing)
        assertEquals("sh-2", store.state.value.shiftId)
    }

    @Test
    fun saleStoreDefersRefreshDuringCommandAndRunsAfterward() = runTest {
        val api = FakePosApi()
        api.onSessions = { emptyList() }
        val store = SaleStore(
            api = { api },
            prefs = FakeAppPrefs(),
            scope = backgroundScope,
            newId = { "req" },
        )
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()

        val command = async {
            store.command {
                started.complete(Unit)
                release.await()
                "done"
            }
        }
        started.await()

        store.refresh(setOf("sales"))
        assertTrue(api.calls.isEmpty())

        release.complete(Unit)
        val result = command.await()
        assertEquals("done", result?.getOrNull())
        assertEquals(listOf("tablesOverview", "sessions"), api.calls)
        assertTrue(store.state.value.connected)
    }

    @Test
    fun saleStoreSignOutMidCommandDropsDeferredRefresh() = runTest {
        val api = FakePosApi()
        api.onSessions = { emptyList() }
        val store = SaleStore(
            api = { api },
            prefs = FakeAppPrefs(activeSessionId = "s-1"),
            scope = backgroundScope,
            newId = { "req" },
        )
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()

        val command = async {
            store.command {
                started.complete(Unit)
                release.await()
                "done"
            }
        }
        started.await()
        store.refresh(setOf("sales"))
        store.clearInMemoryState()
        release.complete(Unit)

        val result = command.await()

        assertEquals("done", result?.getOrNull())
        assertTrue(api.calls.isEmpty())
        assertFalse(store.state.value.connected)
        assertNull(store.state.value.session)
    }

    @Test
    fun shiftStoreDefersRefreshDuringCommandUntilItFinishes() = runTest {
        val api = FakePosApi()
        val features = StoreFeaturesStore(api = { api })
        val detail = ShiftDetailStore(api = { api }, onForbidden = features::refresh)
        val store = ShiftStore(
            api = { api },
            commands = AppCommands(backgroundScope) { "req" },
            detailStore = detail,
            features = features,
        )
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val refreshed = CurrentShift(id = "sh-refreshed", state = "OPEN")
        var currentShiftCalls = 0
        api.onOpenShift = { _, _ ->
            started.complete(Unit)
            release.await()
            SalesShiftOpened(id = "sh-opened", state = "OPEN")
        }
        api.onCurrentShift = {
            currentShiftCalls += 1
            refreshed
        }

        val command = async { store.openShift(OpenShiftIntent(500_000L)) }
        started.await()
        store.refresh()
        assertEquals(0, currentShiftCalls)

        release.complete(Unit)
        command.await()

        assertEquals(1, currentShiftCalls)
        assertEquals(refreshed, store.state.value.shift)
        assertFalse(store.state.value.busy)
    }

    @Test
    fun shiftStoreSignOutMidCommandDropsDeferredRefresh() = runTest {
        val api = FakePosApi()
        val features = StoreFeaturesStore(api = { api })
        val detail = ShiftDetailStore(api = { api }, onForbidden = features::refresh)
        val store = ShiftStore(
            api = { api },
            commands = AppCommands(backgroundScope) { "req" },
            detailStore = detail,
            features = features,
        )
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        var currentShiftCalls = 0
        api.onOpenShift = { _, _ ->
            started.complete(Unit)
            release.await()
            SalesShiftOpened(id = "sh-old-epoch", state = "OPEN")
        }
        api.onCurrentShift = {
            currentShiftCalls += 1
            CurrentShift(id = "sh-new-epoch", state = "OPEN")
        }

        val command = async { store.openShift(OpenShiftIntent(500_000L)) }
        started.await()
        store.refresh()
        assertEquals(0, currentShiftCalls)
        store.reset()
        store.refresh()
        assertEquals(0, currentShiftCalls)

        release.complete(Unit)
        command.await()

        assertEquals(0, currentShiftCalls)
        assertFalse(store.state.value.busy)
        assertEquals(ShiftState(), store.state.value)
    }
}
