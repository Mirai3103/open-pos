package com.laffy.openpos.feature.pending

import com.laffy.openpos.R
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.FulfillUnitsResult
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class PendingOrdersControllerTest {
    private class Harness(
        val api: FakePosApi,
        val store: SaleStore,
        val sessionCommands: ServiceSessionCommands,
        val controller: PendingOrdersController,
    )

    private fun activeSession(id: String = "s-1") = ServiceSession(
        id = id,
        serviceNumber = "101",
        serviceMode = "TAKEAWAY",
        state = "ACTIVE",
        draft = Draft(id = "d-1", state = "COMMITTED", items = listOf(DraftItem(id = "l-1", menuItemId = "item-1", name = "Cà phê", quantity = 1))),
    )

    private fun TestScope.harness(
        api: FakePosApi = FakePosApi(),
        initialSession: ServiceSession? = null,
        onRefreshFeatures: suspend () -> Unit = {},
        onRefreshSessions: suspend () -> Unit = {},
        idPrefix: String = "req",
        scope: CoroutineScope = backgroundScope,
    ): Harness {
        var idCounter = 0
        val newId = { "$idPrefix-${++idCounter}" }
        val prefs = FakeAppPrefs(activeSessionId = initialSession?.id)
        val store = SaleStore(api = { api }, prefs = prefs, scope = scope, newId = newId)
        val sessionCommands = ServiceSessionCommands(store)
        if (initialSession != null) {
            api.onSession = { initialSession }
            store.applySession(initialSession)
        }
        val controller = PendingOrdersController(
            api = { api },
            sessionCommands = sessionCommands,
            onRefreshFeatures = onRefreshFeatures,
            onRefreshSessions = onRefreshSessions,
            newId = newId,
            scope = scope,
        )
        return Harness(api, store, sessionCommands, controller)
    }

    @Test
    fun fulfillUnitsChunksOverFiftyAndRefreshesSessions() = runTest {
        val api = FakePosApi()
        val batches = mutableListOf<Pair<List<String>, String>>()
        api.onFulfillPreparationUnits = { ids, reqId ->
            batches += ids to reqId
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            onRefreshSessions = { sessionRefreshes += 1 },
            idPrefix = "req",
        )

        val unitIds = (1..55).map { "u-$it" } + listOf("u-1", "")
        h.controller.fulfillUnits(unitIds)

        assertEquals(2, batches.size)
        assertEquals(50, batches[0].first.size)
        assertEquals(5, batches[1].first.size)
        assertEquals("req-1", batches[0].second)
        assertEquals("req-2", batches[1].second)
        assertTrue(h.controller.state.value.pendingUnitIds.isEmpty())
        assertNull(h.controller.state.value.notice)
        assertEquals(1, sessionRefreshes)
    }

    @Test
    fun fulfillUnitsOn409KdsModeActiveRefreshesFeaturesAndShowsInfoNotice() = runTest {
        val api = FakePosApi()
        api.onFulfillPreparationUnits = { _, _ ->
            throw PosApiException(409, "KDS_MODE_ACTIVE", "kds on")
        }
        var featureRefreshes = 0
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            onRefreshFeatures = { featureRefreshes += 1 },
            onRefreshSessions = { sessionRefreshes += 1 },
        )

        h.controller.fulfillUnits(listOf("u-1"))

        assertEquals(1, featureRefreshes)
        assertEquals(1, sessionRefreshes)
        val notice = h.controller.state.value.notice!!
        assertEquals(PosNoticeTone.Info, notice.tone)
        assertEquals(R.string.error_kds_mode_active, notice.messageRes)
    }

    @Test
    fun fulfillUnitsOn409KdsModeActiveStillShowsNoticeWhenFeatureRefreshFails() = runTest {
        val api = FakePosApi()
        api.onFulfillPreparationUnits = { _, _ ->
            throw PosApiException(409, "KDS_MODE_ACTIVE", "kds on")
        }
        var featureRefreshes = 0
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            onRefreshFeatures = {
                featureRefreshes += 1
                throw RuntimeException("feature refresh boom")
            },
            onRefreshSessions = { sessionRefreshes += 1 },
        )

        h.controller.fulfillUnits(listOf("u-1"))

        assertEquals(1, featureRefreshes)
        assertEquals(1, sessionRefreshes)
        assertTrue(h.controller.state.value.pendingUnitIds.isEmpty())
        val notice = h.controller.state.value.notice!!
        assertEquals(PosNoticeTone.Info, notice.tone)
        assertEquals(R.string.error_kds_mode_active, notice.messageRes)
    }

    @Test
    fun fulfillUnitsAllInvalidTransitionRefreshesSilentlyWithoutNotice() = runTest {
        val api = FakePosApi()
        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FAILED", "INVALID_TRANSITION") })
        }
        var sessionRefreshes = 0
        val h = harness(api = api, onRefreshSessions = { sessionRefreshes += 1 })

        h.controller.fulfillUnits(listOf("u-1", "u-2"))

        assertNull(h.controller.state.value.notice)
        assertEquals(1, sessionRefreshes)
    }

    @Test
    fun fulfillUnitsPartialFailureShowsInfoNoticeWithCounts() = runTest {
        val api = FakePosApi()
        api.onFulfillPreparationUnits = { _, _ ->
            FulfillUnitsResult(
                listOf(
                    FulfillUnitOutcome("u-1", "FULFILLED"),
                    FulfillUnitOutcome("u-2", "FAILED", "INVALID_TRANSITION"),
                ),
            )
        }
        val h = harness(api = api)

        h.controller.fulfillUnits(listOf("u-1", "u-2"))

        val notice = h.controller.state.value.notice!!
        assertEquals(PosNoticeTone.Info, notice.tone)
        assertEquals(R.string.pending_fulfill_partial, notice.messageRes)
        assertEquals(listOf(1, 1), notice.args)
    }

    @Test
    fun fulfillUnitsAllFailedShowsErrorAndAllFulfilledClearsOnlyErrorNotice() = runTest {
        val api = FakePosApi()
        val h = harness(api = api)

        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FAILED", "INTERNAL_ERROR") })
        }
        h.controller.fulfillUnits(listOf("u-1"))
        assertEquals(PosNoticeTone.Error, h.controller.state.value.notice?.tone)
        assertEquals(R.string.pending_fulfill_failed, h.controller.state.value.notice?.messageRes)

        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        h.controller.fulfillUnits(listOf("u-1"))
        assertNull(h.controller.state.value.notice)

        api.onFulfillPreparationUnits = { _, _ ->
            FulfillUnitsResult(
                listOf(
                    FulfillUnitOutcome("u-1", "FULFILLED"),
                    FulfillUnitOutcome("u-2", "FAILED", "INVALID_TRANSITION"),
                ),
            )
        }
        h.controller.fulfillUnits(listOf("u-1", "u-2"))
        assertEquals(PosNoticeTone.Info, h.controller.state.value.notice?.tone)

        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        h.controller.fulfillUnits(listOf("u-3"))
        assertEquals(PosNoticeTone.Info, h.controller.state.value.notice?.tone)
        assertEquals(R.string.pending_fulfill_partial, h.controller.state.value.notice?.messageRes)
    }

    @Test
    fun overlappingFulfillUnitsRefCountsSharedUnitIdUntilBothFinish() = runTest {
        val api = FakePosApi()
        val gate1 = CompletableDeferred<Unit>()
        val gate2 = CompletableDeferred<Unit>()
        val started1 = CompletableDeferred<Unit>()
        val started2 = CompletableDeferred<Unit>()
        api.onFulfillPreparationUnits = { ids, _ ->
            if ("u-1" in ids) {
                started1.complete(Unit)
                gate1.await()
            } else {
                started2.complete(Unit)
                gate2.await()
            }
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        val h = harness(api = api)

        val job1 = launch { h.controller.fulfillUnits(listOf("u-shared", "u-1")) }
        val job2 = launch { h.controller.fulfillUnits(listOf("u-shared", "u-2")) }
        started1.await()
        started2.await()
        assertEquals(setOf("u-shared", "u-1", "u-2"), h.controller.state.value.pendingUnitIds)

        gate1.complete(Unit)
        job1.join()
        assertEquals(setOf("u-shared", "u-2"), h.controller.state.value.pendingUnitIds)

        gate2.complete(Unit)
        job2.join()
        assertTrue(h.controller.state.value.pendingUnitIds.isEmpty())
    }

    @Test
    fun resetSuppressesStaleFulfillCompletion() = runTest {
        val api = FakePosApi()
        val epoch0Gate = CompletableDeferred<Unit>()
        val epoch1Gate = CompletableDeferred<Unit>()
        val epoch0Started = CompletableDeferred<Unit>()
        val epoch1Started = CompletableDeferred<Unit>()
        api.onFulfillPreparationUnits = { ids, _ ->
            if ("u-old" in ids) {
                epoch0Started.complete(Unit)
                epoch0Gate.await()
                FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FAILED", "INTERNAL_ERROR") })
            } else {
                epoch1Started.complete(Unit)
                epoch1Gate.await()
                FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
            }
        }
        var sessionRefreshes = 0
        val h = harness(api = api, onRefreshSessions = { sessionRefreshes += 1 })

        val epoch0Job = launch { h.controller.fulfillUnits(listOf("u-old")) }
        epoch0Started.await()
        assertEquals(setOf("u-old"), h.controller.state.value.pendingUnitIds)

        h.controller.reset()
        assertTrue(h.controller.state.value.pendingUnitIds.isEmpty())

        val epoch1Job = launch { h.controller.fulfillUnits(listOf("u-new")) }
        epoch1Started.await()
        assertEquals(setOf("u-new"), h.controller.state.value.pendingUnitIds)

        epoch0Gate.complete(Unit)
        epoch0Job.join()
        assertEquals(setOf("u-new"), h.controller.state.value.pendingUnitIds)
        assertNull(h.controller.state.value.notice)
        assertEquals(0, sessionRefreshes)

        epoch1Gate.complete(Unit)
        epoch1Job.join()
        assertTrue(h.controller.state.value.pendingUnitIds.isEmpty())
        assertEquals(1, sessionRefreshes)
    }

    @Test
    fun closeSessionDelegatesToSharedPathClearsActiveSessionAndRefreshes() = runTest {
        val api = FakePosApi()
        val session = activeSession("s-1")
        val closeIds = mutableListOf<String>()
        api.onClose = { sessionId, reqId ->
            closeIds += reqId
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            initialSession = session,
            onRefreshSessions = { sessionRefreshes += 1 },
            idPrefix = "close",
        )

        h.controller.closeSession("s-1", "105")

        assertEquals(1, closeIds.size)
        assertNull(h.store.state.value.session)
        assertNull(h.store.state.value.notice)
        assertEquals(1, sessionRefreshes)
        val notice = h.controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(R.string.pending_close_success, notice.messageRes)
        assertEquals(listOf("105"), notice.args)
    }

    @Test
    fun closeSessionPreservesRequestIdOnNetworkRetry() = runTest {
        val api = FakePosApi()
        val session = activeSession("s-1")
        val seenIds = mutableListOf<String>()
        var attempts = 0
        api.onClose = { sessionId, reqId ->
            attempts += 1
            seenIds += reqId
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "timeout")
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            initialSession = session,
            onRefreshSessions = { sessionRefreshes += 1 },
            idPrefix = "close",
        )

        h.controller.closeSession("s-1", "105")
        assertEquals(PosNoticeTone.Error, h.controller.state.value.notice?.tone)
        assertEquals(R.string.error_network, h.controller.state.value.notice?.messageRes)
        assertEquals("s-1", h.store.state.value.session?.id)

        h.controller.closeSession("s-1", "105")
        assertEquals(listOf("close-1", "close-1"), seenIds)
        assertNull(h.store.state.value.session)
        assertEquals(1, sessionRefreshes)
        val notice = h.controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(listOf("105"), notice.args)
    }

    @Test
    fun closeSessionOnConflictRefreshesAndShowsErrorNotice() = runTest {
        val api = FakePosApi()
        api.onClose = { _, _ ->
            throw PosApiException(409, "UNFULFILLED_PREPARATION_FOR_CLOSURE", "not ready")
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            initialSession = activeSession("s-1"),
            onRefreshSessions = { sessionRefreshes += 1 },
            idPrefix = "close",
        )

        h.controller.closeSession("s-1", "105")

        assertEquals(1, sessionRefreshes)
        assertEquals("s-1", h.store.state.value.session?.id)
        assertEquals(PosNoticeTone.Error, h.controller.state.value.notice?.tone)
        assertEquals(R.string.error_unfulfilled_preparation_for_closure, h.controller.state.value.notice?.messageRes)
    }

    @Test
    fun closeSessionOnAlreadyClosedClearsPointerMintsFreshAndShowsError() = runTest {
        val api = FakePosApi()
        val session = activeSession("s-1")
        val seenIds = mutableListOf<String>()
        var attempts = 0
        api.onClose = { sessionId, reqId ->
            attempts += 1
            seenIds += reqId
            if (attempts == 1) {
                throw PosApiException(409, ServerErrorCodes.SERVICE_SESSION_ALREADY_CLOSED, "already closed")
            }
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            initialSession = session,
            onRefreshSessions = { sessionRefreshes += 1 },
            idPrefix = "close",
        )

        h.controller.closeSession("s-1", "105")
        assertNull(h.store.state.value.session)
        assertNull(h.store.state.value.notice)
        assertEquals(1, sessionRefreshes)
        assertEquals(PosNoticeTone.Error, h.controller.state.value.notice?.tone)
        assertEquals(R.string.error_service_session_already_closed, h.controller.state.value.notice?.messageRes)

        h.controller.closeSession("s-1", "105")
        assertEquals(listOf("close-1", "close-2"), seenIds)
    }

    @Test
    fun closeSessionWithBlankServiceNumberEmitsPlainSuccessNotice() = runTest {
        val api = FakePosApi()
        api.onClose = { sessionId, _ ->
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = null)
        }
        val h = harness(api = api, idPrefix = "close")

        h.controller.closeSession("s-1", "   ")

        val notice = h.controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(R.string.pending_close_success_plain, notice.messageRes)
        assertTrue(notice.args.isEmpty())
    }

    @Test
    fun closeSessionSingleFlightGuardIgnoresConcurrentCloseCall() = runTest {
        val api = FakePosApi()
        val gate = CompletableDeferred<Unit>()
        val started = CompletableDeferred<Unit>()
        val calledSessions = mutableListOf<String>()
        api.onClose = { sessionId, _ ->
            calledSessions += sessionId
            started.complete(Unit)
            gate.await()
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "101")
        }
        val h = harness(api = api, initialSession = activeSession("s-1"))

        val firstJob = launch { h.controller.closeSession("s-1", "101") }
        started.await()
        assertEquals("s-1", h.controller.state.value.closingSessionId)
        assertTrue(h.store.state.value.busy)

        h.controller.closeSession("s-2", "102")
        assertEquals(listOf("s-1"), calledSessions)
        assertEquals("s-1", h.controller.state.value.closingSessionId)

        gate.complete(Unit)
        firstJob.join()
        assertEquals(1, calledSessions.size)
        assertNull(h.controller.state.value.closingSessionId)
    }

    @Test
    fun resetDuringSignOutSuppressesStaleCloseAndFreshRetryMintsNewId() = runTest {
        val api = FakePosApi()
        val epoch0Gate = CompletableDeferred<Unit>()
        val epoch1Gate = CompletableDeferred<Unit>()
        val epoch0Started = CompletableDeferred<Unit>()
        val epoch1Started = CompletableDeferred<Unit>()
        val calls = mutableListOf<Pair<String, String>>()
        api.onClose = { sessionId, reqId ->
            calls += sessionId to reqId
            if (reqId == "close-1") {
                epoch0Started.complete(Unit)
                epoch0Gate.await()
            } else {
                epoch1Started.complete(Unit)
                epoch1Gate.await()
            }
            CompletedSale(id = "sale-$reqId", serviceSessionId = sessionId, serviceNumber = "101")
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            initialSession = activeSession("s-1"),
            onRefreshSessions = { sessionRefreshes += 1 },
            idPrefix = "close",
        )

        val epoch0Job = launch { h.controller.closeSession("s-1", "101") }
        epoch0Started.await()
        assertEquals("s-1", h.controller.state.value.closingSessionId)

        // Sign-out: shared gate epoch resets, command slots clear, pending UI resets.
        h.store.clearInMemoryState()
        h.sessionCommands.reset()
        h.controller.reset()
        assertNull(h.controller.state.value.closingSessionId)

        // A new-epoch close while the old one is still in flight is refused by the shared gate.
        h.controller.closeSession("s-1", "101")
        assertEquals(listOf("s-1" to "close-1"), calls)
        assertEquals(PosNoticeTone.Error, h.controller.state.value.notice?.tone)

        epoch0Gate.complete(Unit)
        epoch0Job.join()
        assertNull(h.controller.state.value.notice?.takeIf { it.tone == PosNoticeTone.Success })
        assertNull(h.store.state.value.session)
        assertEquals(0, sessionRefreshes)

        val epoch1Job = launch { h.controller.closeSession("s-1", "101") }
        epoch1Started.await()
        assertEquals("s-1" to "close-2", calls.last())
        assertEquals("s-1", h.controller.state.value.closingSessionId)

        epoch1Gate.complete(Unit)
        epoch1Job.join()
        assertEquals(1, sessionRefreshes)
        assertNull(h.controller.state.value.closingSessionId)
        assertEquals(PosNoticeTone.Success, h.controller.state.value.notice?.tone)
    }

    @Test
    fun callerCancellationDoesNotCancelInFlightCommandsOnAppScope() = runTest {
        val api = FakePosApi()
        val fulfillStarted = CompletableDeferred<Unit>()
        val fulfillGate = CompletableDeferred<Unit>()
        val closeStarted = CompletableDeferred<Unit>()
        val closeGate = CompletableDeferred<Unit>()
        api.onFulfillPreparationUnits = { ids, _ ->
            fulfillStarted.complete(Unit)
            fulfillGate.await()
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        api.onClose = { sessionId, _ ->
            closeStarted.complete(Unit)
            closeGate.await()
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "109")
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            initialSession = activeSession("s-1"),
            onRefreshSessions = { sessionRefreshes += 1 },
        )

        val fulfillCaller = launch { h.controller.fulfillUnits(listOf("u-1")) }
        val closeCaller = launch { h.controller.closeSession("s-1", "109") }
        fulfillStarted.await()
        closeStarted.await()

        fulfillCaller.cancel()
        closeCaller.cancel()
        fulfillCaller.join()
        closeCaller.join()

        fulfillGate.complete(Unit)
        closeGate.complete(Unit)
        runCurrent()

        assertTrue(h.controller.state.value.pendingUnitIds.isEmpty())
        assertNull(h.controller.state.value.closingSessionId)
        assertNull(h.store.state.value.session)
        assertEquals(2, sessionRefreshes)
        assertEquals(PosNoticeTone.Success, h.controller.state.value.notice?.tone)
    }

    @Test
    fun closeSessionOnAlreadyCancelledScopeReleasesClosingStateAndPropagatesCancellation() = runTest {
        val cancelledScope = CoroutineScope(Job().apply { cancel() })
        val h = harness(
            api = FakePosApi(),
            scope = cancelledScope,
            idPrefix = "close",
        )

        val error = runCatching { h.controller.closeSession("s-1", "101") }.exceptionOrNull()

        assertTrue(error is CancellationException)
        assertNull(h.controller.state.value.closingSessionId)
    }

    @Test
    fun closeSessionSameEpochRetryHoldsSingleFlightLockAndReusesRequestId() = runTest {
        val api = FakePosApi()
        val retryStarted = CompletableDeferred<Unit>()
        val retryGate = CompletableDeferred<Unit>()
        val calls = mutableListOf<Pair<String, String>>()
        var attempts = 0
        api.onClose = { sessionId, reqId ->
            attempts += 1
            calls += sessionId to reqId
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "timeout")
            retryStarted.complete(Unit)
            retryGate.await()
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        val h = harness(
            api = api,
            initialSession = activeSession("s-1"),
            idPrefix = "close",
        )

        h.controller.closeSession("s-1", "105")
        assertNull(h.controller.state.value.closingSessionId)
        assertEquals(PosNoticeTone.Error, h.controller.state.value.notice?.tone)

        val retryJob = launch { h.controller.closeSession("s-1", "105") }
        retryStarted.await()
        assertEquals("s-1", h.controller.state.value.closingSessionId)
        assertEquals(listOf("s-1" to "close-1", "s-1" to "close-1"), calls)

        h.controller.closeSession("s-1", "105")
        h.controller.closeSession("s-2", "106")
        assertEquals(listOf("s-1" to "close-1", "s-1" to "close-1"), calls)
        assertEquals("s-1", h.controller.state.value.closingSessionId)

        retryGate.complete(Unit)
        retryJob.join()
        assertNull(h.controller.state.value.closingSessionId)
        assertNull(h.store.state.value.session)
        assertEquals(PosNoticeTone.Success, h.controller.state.value.notice?.tone)
    }

    @Test
    fun closeSessionKeepsSuccessNoticeWhenRefreshSessionsThrows() = runTest {
        val api = FakePosApi()
        api.onClose = { sessionId, _ ->
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        var sessionRefreshes = 0
        val h = harness(
            api = api,
            initialSession = activeSession("s-1"),
            onRefreshSessions = {
                sessionRefreshes += 1
                throw RuntimeException("refresh boom")
            },
            idPrefix = "close",
        )

        h.controller.closeSession("s-1", "105")

        assertEquals(1, sessionRefreshes)
        assertNull(h.controller.state.value.closingSessionId)
        val notice = h.controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(R.string.pending_close_success, notice.messageRes)
    }
}
