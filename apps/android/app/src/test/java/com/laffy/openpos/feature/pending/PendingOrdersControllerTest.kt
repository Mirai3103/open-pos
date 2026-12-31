package com.laffy.openpos.feature.pending

import com.laffy.openpos.R
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.FulfillUnitsResult
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.testing.FakePosApi
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PendingOrdersControllerTest {
    @Test
    fun fulfillUnitsChunksOverFiftyAndRefreshesSessions() = runTest {
        val api = FakePosApi()
        val batches = mutableListOf<Pair<List<String>, String>>()
        api.onFulfillPreparationUnits = { ids, reqId ->
            batches += ids to reqId
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        var sessionRefreshes = 0
        var idCounter = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-${++idCounter}" },
            scope = backgroundScope,
        )

        val unitIds = (1..55).map { "u-$it" } + listOf("u-1", "")
        controller.fulfillUnits(unitIds)

        assertEquals(2, batches.size)
        assertEquals(50, batches[0].first.size)
        assertEquals(5, batches[1].first.size)
        assertEquals("req-1", batches[0].second)
        assertEquals("req-2", batches[1].second)
        assertTrue(controller.state.value.pendingUnitIds.isEmpty())
        assertNull(controller.state.value.notice)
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
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = { featureRefreshes += 1 },
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        controller.fulfillUnits(listOf("u-1"))

        assertEquals(1, featureRefreshes)
        assertEquals(1, sessionRefreshes)
        val notice = controller.state.value.notice!!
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
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {
                featureRefreshes += 1
                throw RuntimeException("feature refresh boom")
            },
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        controller.fulfillUnits(listOf("u-1"))

        assertEquals(1, featureRefreshes)
        assertEquals(1, sessionRefreshes)
        assertTrue(controller.state.value.pendingUnitIds.isEmpty())
        val notice = controller.state.value.notice!!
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
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        controller.fulfillUnits(listOf("u-1", "u-2"))

        assertNull(controller.state.value.notice)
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
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        controller.fulfillUnits(listOf("u-1", "u-2"))

        val notice = controller.state.value.notice!!
        assertEquals(PosNoticeTone.Info, notice.tone)
        assertEquals(R.string.pending_fulfill_partial, notice.messageRes)
        assertEquals(listOf(1, 1), notice.args)
    }

    @Test
    fun closeSessionPreservesRequestIdOnNetworkRetryAndMarksClosedOnSuccess() = runTest {
        val api = FakePosApi()
        val seenIds = mutableListOf<String>()
        var attempts = 0
        api.onClose = { sessionId, reqId ->
            attempts += 1
            seenIds += reqId
            if (attempts == 1) {
                throw PosApiException(null, "NETWORK_ERROR", "timeout")
            }
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        val closedSessions = mutableListOf<String>()
        var sessionRefreshes = 0
        var counter = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = { closedSessions += it },
            newId = { "close-${++counter}" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "105")
        assertEquals(PosNoticeTone.Error, controller.state.value.notice?.tone)
        assertEquals(R.string.error_network, controller.state.value.notice?.messageRes)
        assertTrue(closedSessions.isEmpty())

        controller.closeSession("s-1", "105")
        assertEquals(listOf("close-1", "close-1"), seenIds)
        assertEquals(listOf("s-1"), closedSessions)
        assertEquals(1, sessionRefreshes)
        val notice = controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(R.string.pending_close_success, notice.messageRes)
        assertEquals(listOf("105"), notice.args)
    }

    @Test
    fun closeSessionOnConflictRefreshesSessionsAndShowsErrorNotice() = runTest {
        val api = FakePosApi()
        api.onClose = { _, _ ->
            throw PosApiException(409, "UNFULFILLED_PREPARATION_FOR_CLOSURE", "not ready")
        }
        var sessionRefreshes = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "close-1" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "105")

        assertEquals(1, sessionRefreshes)
        assertEquals(PosNoticeTone.Error, controller.state.value.notice?.tone)
        assertEquals(R.string.error_unfulfilled_preparation_for_closure, controller.state.value.notice?.messageRes)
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
        val closedSessions = mutableListOf<String>()
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = { closedSessions += it },
            newId = { "close-1" },
            scope = backgroundScope,
        )

        val firstJob = launch { controller.closeSession("s-1", "101") }
        started.await()
        assertEquals("s-1", controller.state.value.closingSessionId)

        controller.closeSession("s-2", "102")
        assertEquals(listOf("s-1"), calledSessions)
        assertEquals("s-1", controller.state.value.closingSessionId)

        gate.complete(Unit)
        firstJob.join()
        assertEquals(listOf("s-1"), closedSessions)
        assertNull(controller.state.value.closingSessionId)
    }

    @Test
    fun closeSessionOnAlreadyClosedClearsRequestIdAndMarksClosed() = runTest {
        val api = FakePosApi()
        val seenIds = mutableListOf<String>()
        var attempts = 0
        api.onClose = { sessionId, reqId ->
            attempts += 1
            seenIds += reqId
            if (attempts == 1) {
                throw PosApiException(409, "SERVICE_SESSION_ALREADY_CLOSED", "already closed")
            }
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        val closedSessions = mutableListOf<String>()
        var sessionRefreshes = 0
        var counter = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = { closedSessions += it },
            newId = { "close-${++counter}" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "105")
        assertEquals(listOf("s-1"), closedSessions)
        assertEquals(1, sessionRefreshes)
        assertEquals(PosNoticeTone.Error, controller.state.value.notice?.tone)
        assertEquals(R.string.error_service_session_already_closed, controller.state.value.notice?.messageRes)

        controller.closeSession("s-1", "105")
        assertEquals(listOf("close-1", "close-2"), seenIds)
    }

    @Test
    fun closeSessionWithBlankServiceNumberEmitsPlainSuccessNotice() = runTest {
        val api = FakePosApi()
        api.onClose = { sessionId, _ ->
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = null)
        }
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = {},
            newId = { "close-1" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "   ")

        val notice = controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(R.string.pending_close_success_plain, notice.messageRes)
        assertTrue(notice.args.isEmpty())
    }

    @Test
    fun fulfillUnitsAllFailedShowsErrorAndAllFulfilledClearsOnlyErrorNotice() = runTest {
        val api = FakePosApi()
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        // All failed (non-INVALID_TRANSITION) -> Error pending_fulfill_failed
        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FAILED", "INTERNAL_ERROR") })
        }
        controller.fulfillUnits(listOf("u-1"))
        assertEquals(PosNoticeTone.Error, controller.state.value.notice?.tone)
        assertEquals(R.string.pending_fulfill_failed, controller.state.value.notice?.messageRes)

        // All fulfilled -> clears prior Error notice
        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        controller.fulfillUnits(listOf("u-1"))
        assertNull(controller.state.value.notice)

        // Info notice (partial) is preserved across a subsequent all-fulfilled call
        api.onFulfillPreparationUnits = { _, _ ->
            FulfillUnitsResult(
                listOf(
                    FulfillUnitOutcome("u-1", "FULFILLED"),
                    FulfillUnitOutcome("u-2", "FAILED", "INVALID_TRANSITION"),
                ),
            )
        }
        controller.fulfillUnits(listOf("u-1", "u-2"))
        assertEquals(PosNoticeTone.Info, controller.state.value.notice?.tone)

        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        controller.fulfillUnits(listOf("u-3"))
        assertEquals(PosNoticeTone.Info, controller.state.value.notice?.tone)
        assertEquals(R.string.pending_fulfill_partial, controller.state.value.notice?.messageRes)

        // Success notice (close) is preserved across a subsequent all-fulfilled call
        api.onClose = { sessionId, _ ->
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        controller.closeSession("s-1", "105")
        assertEquals(PosNoticeTone.Success, controller.state.value.notice?.tone)

        controller.fulfillUnits(listOf("u-4"))
        assertEquals(PosNoticeTone.Success, controller.state.value.notice?.tone)
        assertEquals(R.string.pending_close_success, controller.state.value.notice?.messageRes)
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
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = {},
            newId = { "req" },
            scope = backgroundScope,
        )

        val job1 = launch { controller.fulfillUnits(listOf("u-shared", "u-1")) }
        val job2 = launch { controller.fulfillUnits(listOf("u-shared", "u-2")) }
        started1.await()
        started2.await()
        assertEquals(setOf("u-shared", "u-1", "u-2"), controller.state.value.pendingUnitIds)

        gate1.complete(Unit)
        job1.join()
        assertEquals(setOf("u-shared", "u-2"), controller.state.value.pendingUnitIds)

        gate2.complete(Unit)
        job2.join()
        assertTrue(controller.state.value.pendingUnitIds.isEmpty())
    }

    @Test
    fun resetSuppressesStaleCloseAndPreservesNewEpochSingleFlightLockAndClearsRequestIds() = runTest {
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
        val closedSessions = mutableListOf<String>()
        var sessionRefreshes = 0
        var counter = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = { closedSessions += it },
            newId = { "close-${++counter}" },
            scope = backgroundScope,
        )

        val epoch0Job = launch { controller.closeSession("s-1", "101") }
        epoch0Started.await()
        assertEquals("s-1", controller.state.value.closingSessionId)

        controller.reset()
        assertNull(controller.state.value.closingSessionId)

        val epoch1Job = launch { controller.closeSession("s-1", "101") }
        epoch1Started.await()
        // Cached requestId was cleared by reset(), so epoch-1 gets close-2.
        assertEquals(listOf("s-1" to "close-1", "s-1" to "close-2"), calls)
        assertEquals("s-1", controller.state.value.closingSessionId)

        // Complete stale epoch-0 call while epoch-1 is still in flight.
        epoch0Gate.complete(Unit)
        epoch0Job.join()
        assertTrue(closedSessions.isEmpty())
        assertEquals(0, sessionRefreshes)
        assertNull(controller.state.value.notice)
        assertEquals("s-1", controller.state.value.closingSessionId)

        // Epoch-1's single-flight lock must still be active.
        controller.closeSession("s-2", "102")
        assertEquals(listOf("s-1" to "close-1", "s-1" to "close-2"), calls)

        epoch1Gate.complete(Unit)
        epoch1Job.join()
        assertEquals(listOf("s-1"), closedSessions)
        assertEquals(1, sessionRefreshes)
        assertNull(controller.state.value.closingSessionId)
        assertEquals(PosNoticeTone.Success, controller.state.value.notice?.tone)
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
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        val epoch0Job = launch { controller.fulfillUnits(listOf("u-old")) }
        epoch0Started.await()
        assertEquals(setOf("u-old"), controller.state.value.pendingUnitIds)

        controller.reset()
        assertTrue(controller.state.value.pendingUnitIds.isEmpty())

        val epoch1Job = launch { controller.fulfillUnits(listOf("u-new")) }
        epoch1Started.await()
        assertEquals(setOf("u-new"), controller.state.value.pendingUnitIds)

        epoch0Gate.complete(Unit)
        epoch0Job.join()
        assertEquals(setOf("u-new"), controller.state.value.pendingUnitIds)
        assertNull(controller.state.value.notice)
        assertEquals(0, sessionRefreshes)

        epoch1Gate.complete(Unit)
        epoch1Job.join()
        assertTrue(controller.state.value.pendingUnitIds.isEmpty())
        assertEquals(1, sessionRefreshes)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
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
        val closedSessions = mutableListOf<String>()
        var sessionRefreshes = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = { closedSessions += it },
            newId = { "req-1" },
            scope = backgroundScope,
        )

        val fulfillCaller = launch { controller.fulfillUnits(listOf("u-1")) }
        val closeCaller = launch { controller.closeSession("s-1", "109") }
        fulfillStarted.await()
        closeStarted.await()

        fulfillCaller.cancel()
        closeCaller.cancel()
        fulfillCaller.join()
        closeCaller.join()

        fulfillGate.complete(Unit)
        closeGate.complete(Unit)
        runCurrent()

        assertTrue(controller.state.value.pendingUnitIds.isEmpty())
        assertNull(controller.state.value.closingSessionId)
        assertEquals(listOf("s-1"), closedSessions)
        assertEquals(2, sessionRefreshes)
        assertEquals(PosNoticeTone.Success, controller.state.value.notice?.tone)
    }

    @Test
    fun closeSessionOnAlreadyCancelledScopeReleasesClosingStateAndPropagatesCancellation() = runTest {
        val cancelledScope = CoroutineScope(Job().apply { cancel() })
        val controller = PendingOrdersController(
            api = { FakePosApi() },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = {},
            newId = { "close-1" },
            scope = cancelledScope,
        )

        val error = runCatching { controller.closeSession("s-1", "101") }.exceptionOrNull()

        assertTrue(error is CancellationException)
        assertNull(controller.state.value.closingSessionId)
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
            if (attempts == 1) {
                throw PosApiException(null, "NETWORK_ERROR", "timeout")
            }
            retryStarted.complete(Unit)
            retryGate.await()
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        val closedSessions = mutableListOf<String>()
        var counter = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = { closedSessions += it },
            newId = { "close-${++counter}" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "105")
        assertNull(controller.state.value.closingSessionId)
        assertEquals(PosNoticeTone.Error, controller.state.value.notice?.tone)

        val retryJob = launch { controller.closeSession("s-1", "105") }
        retryStarted.await()
        assertEquals("s-1", controller.state.value.closingSessionId)
        assertEquals(listOf("s-1" to "close-1", "s-1" to "close-1"), calls)

        // Concurrent calls during the retry must still be blocked by the retry's lock.
        controller.closeSession("s-1", "105")
        controller.closeSession("s-2", "106")
        assertEquals(listOf("s-1" to "close-1", "s-1" to "close-1"), calls)
        assertEquals("s-1", controller.state.value.closingSessionId)

        retryGate.complete(Unit)
        retryJob.join()
        assertNull(controller.state.value.closingSessionId)
        assertEquals(listOf("s-1"), closedSessions)
        assertEquals(PosNoticeTone.Success, controller.state.value.notice?.tone)
    }

    @Test
    fun closeSessionKeepsSuccessNoticeWhenRefreshSessionsThrows() = runTest {
        val api = FakePosApi()
        api.onClose = { sessionId, _ ->
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        val closedSessions = mutableListOf<String>()
        var sessionRefreshes = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {
                sessionRefreshes += 1
                throw RuntimeException("refresh boom")
            },
            onSessionClosed = { closedSessions += it },
            newId = { "close-1" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "105")

        assertEquals(1, sessionRefreshes)
        assertEquals(listOf("s-1"), closedSessions)
        assertNull(controller.state.value.closingSessionId)
        val notice = controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(R.string.pending_close_success, notice.messageRes)
        assertEquals(listOf("105"), notice.args)
    }
}
