package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.R
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

internal fun dineInDraftSession(
    id: String = "s-1",
    serviceNumber: String = "D01",
    tableId: String = "t-1",
    tableName: String = "Bàn 1",
    totalVnd: Long = 55_000L,
    draftSubtotalVnd: Long = totalVnd,
) = ServiceSession(
    id = id,
    serviceNumber = serviceNumber,
    serviceMode = "DINE_IN",
    state = "ACTIVE",
    tables = listOf(SessionTable(id = tableId, name = tableName)),
    draft = Draft(
        id = "d-1",
        state = "EDITABLE",
        items = listOf(
            DraftItem(
                id = "line-1",
                menuItemId = "item-1",
                name = "Trà đào",
                priceVnd = draftSubtotalVnd,
                quantity = 1,
            ),
        ),
        estimate = Estimate(draftSubtotalVnd = draftSubtotalVnd, addedChargeVnd = totalVnd),
    ),
)

internal fun dineInCommittedUnsentSession(
    id: String = "s-1",
    serviceNumber: String = "D01",
    tableId: String = "t-1",
    tableName: String = "Bàn 1",
    balanceVnd: Long = 55_000L,
) = ServiceSession(
    id = id,
    serviceNumber = serviceNumber,
    serviceMode = "DINE_IN",
    state = "ACTIVE",
    tables = listOf(SessionTable(id = tableId, name = tableName)),
    draft = Draft(id = "d-1", state = "COMMITTED"),
    checks = listOf(
        Check(
            id = "c-1",
            state = "OPEN",
            balanceVnd = balanceVnd,
            chargeVnd = balanceVnd,
            allocations = listOf(
                Allocation(id = "a-1", name = "Trà đào", allocatedQuantity = 1, submitted = false),
            ),
        ),
    ),
)

internal fun dineInSubmittedSession(
    id: String = "s-1",
    serviceNumber: String = "D01",
    tableId: String = "t-1",
    tableName: String = "Bàn 1",
    balanceVnd: Long = 55_000L,
) = ServiceSession(
    id = id,
    serviceNumber = serviceNumber,
    serviceMode = "DINE_IN",
    state = "ACTIVE",
    tables = listOf(SessionTable(id = tableId, name = tableName)),
    draft = Draft(id = "d-1", state = "COMMITTED"),
    checks = listOf(
        Check(
            id = "c-1",
            state = "OPEN",
            balanceVnd = balanceVnd,
            chargeVnd = balanceVnd,
            allocations = listOf(
                Allocation(id = "a-1", name = "Trà đào", allocatedQuantity = 1, submitted = true),
            ),
        ),
    ),
)

@OptIn(ExperimentalCoroutinesApi::class)
class ServiceSessionCommandsDineInTest {
    private class Harness(
        val api: FakePosApi,
        val prefs: FakeAppPrefs,
        val store: SaleStore,
        val session: ServiceSessionCommands,
    )

    private fun idSequence(): () -> String {
        var n = 0
        return { "id-${++n}" }
    }

    private suspend fun setup(
        scope: CoroutineScope,
        initialSession: ServiceSession? = dineInDraftSession(),
        api: FakePosApi = FakePosApi(),
    ): Harness {
        val prefs = FakeAppPrefs(activeSessionId = initialSession?.id)
        api.onCurrentShift = { CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }
        api.onSessions = { listOfNotNull(initialSession) }
        api.onTablesOverview = { emptyList() }
        if (initialSession != null) {
            api.onSession = { initialSession }
        }
        val store = SaleStore(api = { api }, prefs = prefs, scope = scope, newId = idSequence())
        store.refresh()
        api.calls.clear()
        return Harness(api, prefs, store, ServiceSessionCommands(store))
    }

    @Test
    fun sendToBarCommitsThenSubmitsPreservesCommitIdOnNetworkRetryAndClearsOnDraftFailure() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val commitIds = mutableListOf<String>()
        val submitIds = mutableListOf<String>()
        h.api.onSession = { dineInDraftSession() }
        h.api.onCommit = { _, reqId, _ ->
            commitIds += reqId
            when (commitIds.size) {
                1 -> throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
                2 -> throw PosApiException(statusCode = 409, code = "COMMIT_SIZE_UNAVAILABLE", message = "size gone")
                else -> dineInCommittedUnsentSession()
            }
        }
        h.api.onSubmit = { _, reqId ->
            submitIds += reqId
            dineInSubmittedSession()
        }

        assertFalse(h.session.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(R.string.error_network, h.session.uiState.value.sendError)
        assertNull(h.store.state.value.notice)
        assertEquals(0, submitIds.size)

        assertFalse(h.session.sendToBar())
        assertEquals(2, commitIds.size)
        assertEquals(commitIds[0], commitIds[1])
        assertEquals(R.string.error_commit_size_unavailable, h.store.state.value.notice)
        assertNull(h.session.uiState.value.sendError)
        assertEquals(0, submitIds.size)

        assertTrue(h.session.sendToBar())
        assertEquals(3, commitIds.size)
        assertNotEquals(commitIds[1], commitIds[2])
        assertEquals(1, submitIds.size)
        assertNull(h.session.uiState.value.sendError)
        assertNull(h.store.state.value.notice)
        assertFalse(h.store.state.value.busy)
    }

    @Test
    fun sendToBarWhenCommitSucceedsAndSubmitFailsRetriesSubmitOnlyWithSameId() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val submitIds = mutableListOf<String>()
        h.api.onCommit = { _, _, _ -> dineInCommittedUnsentSession() }
        h.api.onSubmit = { _, reqId ->
            submitIds += reqId
            if (submitIds.size == 1) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
            }
            dineInSubmittedSession()
        }

        assertFalse(h.session.sendToBar())
        assertEquals(1, h.api.calls.count { it.startsWith("commit ") })
        assertEquals(1, submitIds.size)
        assertEquals(R.string.error_internal_error, h.session.uiState.value.sendError)

        assertTrue(h.session.sendToBar())
        assertEquals(1, h.api.calls.count { it.startsWith("commit ") })
        assertEquals(2, submitIds.size)
        assertEquals(submitIds[0], submitIds[1])
        assertNull(h.session.uiState.value.sendError)
    }

    @Test
    fun sendToBarTreatsNothingToSubmitAsSuccessAndClearsIds() = runTest {
        val h = setup(backgroundScope, dineInCommittedUnsentSession())
        val submitIds = mutableListOf<String>()
        h.api.onSession = { dineInSubmittedSession() }
        h.api.onSubmit = { _, reqId ->
            submitIds += reqId
            when (submitIds.size) {
                1 -> throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
                2 -> throw PosApiException(statusCode = 409, code = "NOTHING_TO_SUBMIT", message = "already done")
                else -> dineInSubmittedSession()
            }
        }

        assertFalse(h.session.sendToBar())
        assertNotNull(h.session.uiState.value.sendError)
        assertTrue(h.session.sendToBar())
        assertEquals(submitIds[0], submitIds[1])
        assertNull(h.session.uiState.value.sendError)

        h.store.applySession(dineInCommittedUnsentSession())
        assertTrue(h.session.sendToBar())
        assertEquals(3, submitIds.size)
        assertNotEquals(submitIds[1], submitIds[2])
    }

    @Test
    fun withdrawRoundReusesRequestIdAndClearsSendErrorOnSuccess() = runTest {
        val h = setup(backgroundScope, dineInCommittedUnsentSession())
        val submitIds = mutableListOf<String>()
        val withdrawIds = mutableListOf<String>()
        h.api.onSubmit = { _, reqId ->
            submitIds += reqId
            if (submitIds.size == 1) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
            }
            dineInSubmittedSession()
        }
        h.api.onWithdrawRound = { _, _, _, reqId ->
            withdrawIds += reqId
            if (withdrawIds.size <= 3) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "fail")
            }
            dineInSubmittedSession()
        }

        assertFalse(h.session.sendToBar())
        assertEquals(R.string.error_internal_error, h.session.uiState.value.sendError)

        assertTrue(h.session.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertEquals(R.string.error_internal_error, h.session.uiState.value.sendError)
        assertTrue(h.session.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertEquals(withdrawIds[0], withdrawIds[1])
        assertTrue(h.session.withdrawRound("OTHER", "Mất mạng bếp").isFailure)
        assertNotEquals(withdrawIds[1], withdrawIds[2])

        assertTrue(h.session.withdrawRound("OTHER", "Mất mạng bếp").isSuccess)
        assertEquals(withdrawIds[2], withdrawIds[3])
        assertNull(h.session.uiState.value.sendError)
        assertEquals(dineInSubmittedSession(), h.store.state.value.session)

        h.store.applySession(dineInCommittedUnsentSession())
        assertTrue(h.session.sendToBar())
        assertEquals(2, submitIds.size)
        assertNotEquals(submitIds[0], submitIds[1])
    }

    @Test
    fun mergeIntoReusesRequestIdForSameTargetOpensSurvivorAndRefreshes() = runTest {
        val h = setup(backgroundScope, dineInSubmittedSession(id = "s-1", tableId = "t-1", tableName = "Bàn 1"))
        val survivor = dineInSubmittedSession(id = "s-3", tableId = "t-3", tableName = "Bàn 3")
        val mergeIds = mutableListOf<String>()
        h.api.onSession = { id -> if (id == "s-3") survivor else dineInSubmittedSession(id = id) }
        h.api.onSessions = { listOf(survivor) }
        h.api.onMergeSessions = { _, into, reqId ->
            mergeIds += "$into:$reqId"
            if (mergeIds.size <= 2) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
            }
            survivor
        }

        assertTrue(h.session.mergeInto("s-2").isFailure)
        assertTrue(h.session.mergeInto("s-2").isFailure)
        assertEquals(mergeIds[0], mergeIds[1])

        h.api.calls.clear()
        val result = h.session.mergeInto("s-3")
        assertTrue(result.isSuccess)
        assertNotEquals(mergeIds[1].substringAfter(':'), mergeIds[2].substringAfter(':'))
        assertEquals("s-3", h.prefs.activeSessionId)
        assertEquals(survivor, h.store.state.value.session)

        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })
    }

    @Test
    fun clearDraftReusesRequestIdOnTransientFailureAndUpdatesActiveSession() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val cleared = dineInSubmittedSession()
        val clearIds = mutableListOf<String>()
        h.api.onClearDraft = { _, reqId ->
            clearIds += reqId
            if (clearIds.size == 1) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
            }
            cleared
        }

        assertFalse(h.session.clearDraft())
        assertEquals(R.string.error_internal_error, h.store.state.value.notice)
        assertTrue(h.session.clearDraft())
        assertEquals(clearIds[0], clearIds[1])
        assertEquals(cleared, h.store.state.value.session)
        assertNull(h.store.state.value.notice)

        h.store.applySession(dineInDraftSession())
        assertTrue(h.session.clearDraft())
        assertEquals(3, clearIds.size)
        assertNotEquals(clearIds[1], clearIds[2])
    }

    @Test
    fun cancelUnitReusesRequestIdWithTrimmedNoteAndRefreshes() = runTest {
        val h = setup(backgroundScope, dineInSubmittedSession())
        val cancelCalls = mutableListOf<Triple<String, String?, String>>()
        h.api.onCancelPreparationUnit = { unitId, _, note, reqId ->
            cancelCalls += Triple(unitId, note, reqId)
            if (cancelCalls.size == 1) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
            }
        }

        assertTrue(h.session.cancelUnit("u-1", "CUSTOMER_REQUEST", "  khách đổi ý  ").isFailure)
        assertEquals("khách đổi ý", cancelCalls[0].second)

        h.api.calls.clear()
        assertTrue(h.session.cancelUnit("u-1", "CUSTOMER_REQUEST", "khách đổi ý").isSuccess)
        assertEquals(cancelCalls[0].third, cancelCalls[1].third)
        runCurrent()
        assertTrue(h.api.calls.any { it == "session s-1" })
        assertTrue(h.api.calls.any { it == "sessions" })
        assertTrue(h.api.calls.any { it == "tablesOverview" })

        assertTrue(h.session.cancelUnit("u-2", "CUSTOMER_REQUEST", "khách đổi ý").isSuccess)
        assertNotEquals(cancelCalls[1].third, cancelCalls[2].third)
    }

    @Test
    fun switchingActiveSessionResetsDineInRequestIdsAndSendError() = runTest {
        val h = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        val commitIds = mutableListOf<String>()
        val withdrawIds = mutableListOf<String>()
        h.api.onCommit = { _, reqId, _ ->
            commitIds += reqId
            throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
        }
        h.api.onWithdrawRound = { _, _, _, reqId ->
            withdrawIds += reqId
            throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "fail")
        }
        h.api.onSession = { id -> dineInDraftSession(id = id) }

        assertFalse(h.session.sendToBar())
        assertTrue(h.session.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertNotNull(h.session.uiState.value.sendError)

        h.prefs.activeSessionId = "s-2"
        h.store.applySession(dineInDraftSession(id = "s-2"))
        runCurrent()
        assertNull(h.session.uiState.value.sendError)

        assertFalse(h.session.sendToBar())
        assertEquals(2, commitIds.size)
        assertNotEquals(commitIds[0], commitIds[1])
        assertTrue(h.session.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertEquals(2, withdrawIds.size)
        assertNotEquals(withdrawIds[0], withdrawIds[1])
    }

    @Test
    fun openTableSetTablesAndAbandonTableRefreshTablesAndSessions() = runTest {
        val h = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        val opened = dineInDraftSession(id = "s-9", tableId = "t-9", tableName = "Bàn 9")
        val updated = dineInDraftSession(id = "s-1", tableId = "t-3", tableName = "Bàn 3")
        h.api.onStartDineIn = { tableIds, _ ->
            assertEquals(listOf("t-9"), tableIds)
            opened
        }
        h.api.onSetSessionTables = { sessionId, tableIds, _ ->
            assertEquals("s-1", sessionId)
            assertEquals(listOf("t-3"), tableIds)
            updated
        }
        h.api.onAbandon = { _, _, _ -> updated.copy(state = "ABANDONED") }

        val openRes = h.session.openTable(listOf("t-9"))
        assertEquals(opened, openRes.getOrNull())
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })

        h.api.calls.clear()
        val setRes = h.session.setTables("s-1", listOf("t-3"))
        assertEquals(updated, setRes.getOrNull())
        assertEquals(updated, h.store.state.value.session)
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })

        h.api.calls.clear()
        assertTrue(h.session.abandonTable())
        assertNull(h.store.state.value.session)
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })
    }

    @Test
    fun busyStoreCommandReturnsFailureWithoutMutatingIdsOrSendError() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val gate = CompletableDeferred<Unit>()
        val commitIds = mutableListOf<String>()
        h.api.onCommit = { _, reqId, _ ->
            commitIds += reqId
            dineInCommittedUnsentSession()
        }
        h.api.onSubmit = { _, _ -> dineInSubmittedSession() }

        val blocker = async { h.store.command { gate.await() } }
        runCurrent()

        assertFalse(h.session.sendToBar())
        assertNull(h.session.uiState.value.sendError)
        assertTrue(h.session.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertTrue(h.session.mergeInto("s-2").isFailure)
        assertTrue(h.session.cancelUnit("u-1", "CUSTOMER_REQUEST", null).isFailure)
        assertEquals(0, commitIds.size)

        gate.complete(Unit)
        blocker.await()
        assertTrue(h.session.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals("id-1", commitIds[0])
    }

    @Test
    fun doubleSendToBarCommitsOnce() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val gate = CompletableDeferred<Unit>()
        h.api.onCommit = { _, _, _ ->
            gate.await()
            dineInCommittedUnsentSession()
        }
        h.api.onSubmit = { _, _ ->
            throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
        }

        val first = async { h.session.sendToBar() }
        val second = async { h.session.sendToBar() }
        runCurrent()
        assertTrue(h.store.state.value.busy)
        gate.complete(Unit)
        val results = awaitAll(first, second)
        assertEquals(listOf(false, false), results)
        assertEquals(1, h.api.calls.count { it.startsWith("commit ") })
        assertEquals(1, h.api.calls.count { it.startsWith("submit ") })
        assertNotNull(h.session.uiState.value.sendError)

        h.session.clearSendError()
        assertNull(h.session.uiState.value.sendError)
    }

    @Test
    fun saleOrderGoneNoticeIsPreservedWhenSubmitOrClearDraftEndsOnGoneSession() = runTest {
        val h1 = setup(backgroundScope, dineInCommittedUnsentSession())
        h1.api.onSubmit = { _, _ -> dineInSubmittedSession().copy(state = "CLOSED") }

        assertTrue(h1.session.sendToBar())
        assertNull(h1.store.state.value.session)
        assertEquals(R.string.sale_order_gone, h1.store.state.value.notice)

        val h2 = setup(backgroundScope, dineInDraftSession())
        h2.api.onClearDraft = { _, _ -> dineInDraftSession().copy(state = "CLOSED") }

        assertTrue(h2.session.clearDraft())
        assertNull(h2.store.state.value.session)
        assertEquals(R.string.sale_order_gone, h2.store.state.value.notice)

        val h3 = setup(backgroundScope, dineInDraftSession())
        h3.api.onClearDraft = { _, _ ->
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "closed elsewhere")
        }
        h3.api.onSession = { dineInDraftSession().copy(state = "CLOSED") }

        assertFalse(h3.session.clearDraft())
        assertNull(h3.store.state.value.session)
        assertEquals(R.string.sale_order_gone, h3.store.state.value.notice)
    }

    @Test
    fun sendToBarAbortsAndDoesNotLeakIdsWhenSessionSwitches() = runTest {
        val h1 = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        val commitCalls = mutableListOf<String>()
        h1.api.onCommit = { sessionId, reqId, _ ->
            commitCalls += "$sessionId:$reqId"
            throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
        }

        val pending = async(start = kotlinx.coroutines.CoroutineStart.UNDISPATCHED) { h1.session.sendToBar() }
        h1.prefs.activeSessionId = "s-2"
        h1.store.applySession(dineInDraftSession(id = "s-2"))
        runCurrent()

        assertFalse(pending.await())
        assertEquals(0, commitCalls.size)
        assertNull(h1.session.uiState.value.sendError)

        assertFalse(h1.session.sendToBar())
        assertEquals(listOf("s-2:id-1"), commitCalls)

        val h2 = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        val gate = CompletableDeferred<Unit>()
        val h2CommitCalls = mutableListOf<String>()
        val h2SubmitCalls = mutableListOf<String>()
        h2.api.onCommit = { sessionId, reqId, _ ->
            h2CommitCalls += "$sessionId:$reqId"
            if (sessionId == "s-1") {
                gate.await()
                dineInCommittedUnsentSession(id = "s-1")
            } else {
                dineInCommittedUnsentSession(id = "s-2")
            }
        }
        h2.api.onSubmit = { sessionId, reqId ->
            h2SubmitCalls += "$sessionId:$reqId"
            dineInSubmittedSession(id = sessionId)
        }

        val inFlightSend = async { h2.session.sendToBar() }
        runCurrent()
        h2.prefs.activeSessionId = "s-2"
        h2.store.applySession(dineInDraftSession(id = "s-2"))
        gate.complete(Unit)

        assertFalse(inFlightSend.await())
        assertEquals(0, h2SubmitCalls.size)
        assertEquals(listOf("s-1:id-1"), h2CommitCalls)

        assertTrue(h2.session.sendToBar())
        assertEquals(listOf("s-1:id-1", "s-2:id-2"), h2CommitCalls)
        assertEquals(listOf("s-2:id-3"), h2SubmitCalls)
    }

    @Test
    fun openTableAndSetTablesRefreshOn409OnlyAndReuseIds() = runTest {
        val h = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        val ids = mutableListOf<String>()
        var attempts = 0
        val opened = dineInDraftSession(id = "s-9", tableId = "t-9", tableName = "Bàn 9")
        h.api.onStartDineIn = { _, reqId ->
            ids += reqId
            attempts += 1
            when (attempts) {
                1 -> throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
                2 -> throw PosApiException(statusCode = 409, code = "TABLE_UNAVAILABLE", message = "taken")
                else -> opened
            }
        }
        h.api.onSession = { dineInDraftSession(id = "s-1") }

        assertTrue(h.session.openTable(listOf("t-8", "t-9")).isFailure)
        runCurrent()
        assertFalse(h.api.calls.any { it == "tablesOverview" })
        h.api.calls.clear()

        assertTrue(h.session.openTable(listOf("t-9", "t-8")).isFailure)
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertEquals(ids[0], ids[1])

        assertTrue(h.session.openTable(listOf("t-9", "t-8")).isSuccess)
        assertEquals(3, ids.size)
        assertNotEquals(ids[1], ids[2])

        assertTrue(h.session.openTable(listOf("t-9")).isSuccess)
        assertNotEquals(ids[2], ids[3])
    }

    @Test
    fun sendToBarZeroUnconfirmedPromptsThenConfirmsWithFreshCommitId() = runTest {
        val zeroDraft = dineInDraftSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val h = setup(backgroundScope, zeroDraft)
        val commitCalls = mutableListOf<Pair<String, Boolean>>()
        val submitIds = mutableListOf<String>()
        h.api.onCommit = { _, reqId, confirmZero ->
            commitCalls += reqId to confirmZero
            if (!confirmZero) {
                throw PosApiException(statusCode = 409, code = ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, message = "confirm zero")
            }
            dineInCommittedUnsentSession(balanceVnd = 0L)
        }
        h.api.onSubmit = { _, reqId ->
            submitIds += reqId
            dineInSubmittedSession(balanceVnd = 0L)
        }

        assertFalse(h.session.sendToBar())
        assertEquals(70_000L, h.session.uiState.value.zeroConfirm?.amountVnd)
        assertEquals(ZeroConfirmKind.DINE_IN_SEND, h.session.uiState.value.zeroConfirm?.kind)
        assertNull(h.session.uiState.value.sendError)
        assertNull(h.store.state.value.notice)
        assertEquals(1, commitCalls.size)
        assertFalse(commitCalls[0].second)
        assertEquals(0, submitIds.size)

        assertTrue(h.session.confirmZero())
        assertNull(h.session.uiState.value.zeroConfirm)
        assertEquals(2, commitCalls.size)
        assertNotEquals(commitCalls[0].first, commitCalls[1].first)
        assertTrue(commitCalls[1].second)
        assertEquals(1, submitIds.size)
    }

    @Test
    fun dismissZeroAndSessionSwitchClearPendingPrompt() = runTest {
        val zeroDraft = dineInDraftSession(id = "s-1", totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val h = setup(backgroundScope, zeroDraft)
        h.api.onCommit = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, message = "confirm zero")
        }

        assertFalse(h.session.sendToBar())
        assertEquals(70_000L, h.session.uiState.value.zeroConfirm?.amountVnd)
        h.session.dismissZero()
        assertNull(h.session.uiState.value.zeroConfirm)

        assertFalse(h.session.sendToBar())
        assertEquals(70_000L, h.session.uiState.value.zeroConfirm?.amountVnd)
        h.prefs.activeSessionId = "s-2"
        h.store.applySession(dineInDraftSession(id = "s-2", totalVnd = 50_000L))
        runCurrent()
        assertNull(h.session.uiState.value.zeroConfirm)
    }

    @Test
    fun sendToBarDraftDiscountConflictClearsCommitIdAndSurfacesNotice() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val commitIds = mutableListOf<String>()
        h.api.onCommit = { _, reqId, _ ->
            commitIds += reqId
            if (commitIds.size == 1) {
                throw PosApiException(statusCode = 409, code = "DRAFT_DISCOUNT_CONFLICT", message = "conflict")
            }
            dineInCommittedUnsentSession()
        }
        h.api.onSubmit = { _, _ -> dineInSubmittedSession() }

        assertFalse(h.session.sendToBar())
        assertEquals(R.string.error_draft_discount_conflict, h.store.state.value.notice)
        assertNull(h.session.uiState.value.sendError)
        assertEquals(1, commitIds.size)

        assertTrue(h.session.sendToBar())
        assertEquals(2, commitIds.size)
        assertNotEquals(commitIds[0], commitIds[1])
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun confirmZeroSendTransientIoExceptionThenSendToBarMintsFreshCommitId() = runTest {
        val zeroDraft = dineInDraftSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val h = setup(backgroundScope, zeroDraft)
        val commitCalls = mutableListOf<Pair<String, Boolean>>()
        h.api.onSession = { zeroDraft }
        h.api.onCommit = { _, reqId, confirmZero ->
            commitCalls += reqId to confirmZero
            when (commitCalls.size) {
                1 -> throw PosApiException(statusCode = 409, code = ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, message = "confirm zero")
                2 -> throw IOException("network drop")
                else -> throw PosApiException(statusCode = 409, code = ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, message = "confirm zero")
            }
        }

        assertFalse(h.session.sendToBar())
        assertEquals(70_000L, h.session.uiState.value.zeroConfirm?.amountVnd)

        assertFalse(h.session.confirmZero())
        assertNull(h.session.uiState.value.zeroConfirm)
        assertFalse(h.store.state.value.busy)

        assertFalse(h.session.sendToBar())
        assertEquals(3, commitCalls.size)
        assertEquals(false, commitCalls[0].second)
        assertEquals(true, commitCalls[1].second)
        assertEquals(false, commitCalls[2].second)
        assertNotEquals(commitCalls[0].first, commitCalls[1].first)
        assertNotEquals(commitCalls[1].first, commitCalls[2].first)
    }

    @Test
    fun confirmZeroSendClearsPromptWhenSessionNoLongerSubmittable() = runTest {
        val zeroDraft = dineInDraftSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val h = setup(backgroundScope, zeroDraft)
        h.api.onCommit = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, message = "confirm zero")
        }

        assertFalse(h.session.sendToBar())
        assertEquals(70_000L, h.session.uiState.value.zeroConfirm?.amountVnd)

        h.store.applySession(dineInSubmittedSession(balanceVnd = 0L))
        assertFalse(h.session.confirmZero())
        assertNull(h.session.uiState.value.zeroConfirm)
    }

    @Test
    fun round2MintsFreshCommitIdAfterRound1CommitTimedOutThenSubmitted() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val commitIds = mutableListOf<String>()
        val submitIds = mutableListOf<String>()
        h.api.onSession = { dineInCommittedUnsentSession() }
        h.api.onCommit = { _, reqId, _ ->
            commitIds += reqId
            if (commitIds.size == 1) {
                throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
            }
            dineInCommittedUnsentSession()
        }
        h.api.onSubmit = { _, reqId ->
            submitIds += reqId
            dineInSubmittedSession()
        }

        assertFalse(h.session.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(0, submitIds.size)

        assertTrue(h.session.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(1, submitIds.size)

        h.store.applySession(dineInDraftSession())
        assertTrue(h.session.sendToBar())
        assertEquals(2, commitIds.size)
        assertNotEquals(commitIds[0], commitIds[1])
        assertEquals(2, submitIds.size)
        assertNotEquals(submitIds[0], submitIds[1])
    }

    @Test
    fun round2MintsFreshSubmitIdAfterRound1SubmitTimedOutThenRecovered() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val commitIds = mutableListOf<String>()
        val submitIds = mutableListOf<String>()
        h.api.onSession = { dineInSubmittedSession() }
        h.api.onCommit = { _, reqId, _ ->
            commitIds += reqId
            dineInCommittedUnsentSession()
        }
        h.api.onSubmit = { _, reqId ->
            submitIds += reqId
            if (submitIds.size == 1) {
                throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
            }
            dineInSubmittedSession()
        }

        assertFalse(h.session.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(1, submitIds.size)

        h.store.applySession(dineInDraftSession())
        assertTrue(h.session.sendToBar())
        assertEquals(2, commitIds.size)
        assertNotEquals(commitIds[0], commitIds[1])
        assertEquals(2, submitIds.size)
        assertNotEquals(submitIds[0], submitIds[1])
    }
}
