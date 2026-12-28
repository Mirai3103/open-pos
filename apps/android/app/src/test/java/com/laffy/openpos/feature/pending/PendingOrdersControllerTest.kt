package com.laffy.openpos.feature.pending

import com.laffy.openpos.R
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.FulfillUnitsResult
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.testing.FakePosApi
import com.laffy.openpos.ui.components.PosNoticeTone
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
}
