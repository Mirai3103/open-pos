package com.laffy.openpos.feature.dinein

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
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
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

private fun dineInDraftSession(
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

private fun dineInCommittedUnsentSession(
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

private fun dineInSubmittedSession(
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
class DineInControllerTest {
    private fun idSequence(): () -> String {
        var n = 0
        return { "id-${++n}" }
    }

    private data class Harness(
        val api: FakePosApi,
        val prefs: FakeAppPrefs,
        val store: SaleStore,
        val controller: DineInController,
    )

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
        val mint = idSequence()
        val store = SaleStore(api = { api }, prefs = prefs, scope = scope, newId = mint)
        store.refresh()
        api.calls.clear()
        val controller = DineInController(store = store)
        return Harness(api = api, prefs = prefs, store = store, controller = controller)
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

        // Attempt 1: network failure preserves commitId and sets sendError
        assertFalse(h.controller.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(R.string.error_network, h.controller.state.value.sendError)
        assertNull(h.store.state.value.notice)
        assertEquals(0, submitIds.size)

        // Attempt 2: retry reuses commitId; COMMIT_FAILURE_CODES clears commitId & surfaces via notice (not sendError)
        assertFalse(h.controller.sendToBar())
        assertEquals(2, commitIds.size)
        assertEquals(commitIds[0], commitIds[1])
        assertEquals(R.string.error_commit_size_unavailable, h.store.state.value.notice)
        assertNull(h.controller.state.value.sendError)
        assertEquals(0, submitIds.size)

        // Attempt 3: fresh commitId minted, commit -> submit succeeds, notice dismissed
        assertTrue(h.controller.sendToBar())
        assertEquals(3, commitIds.size)
        assertNotEquals(commitIds[1], commitIds[2])
        assertEquals(1, submitIds.size)
        assertNull(h.controller.state.value.sendError)
        assertNull(h.store.state.value.notice)
        assertFalse(h.controller.state.value.sending)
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

        assertFalse(h.controller.sendToBar())
        assertEquals(1, h.api.calls.count { it.startsWith("commit ") })
        assertEquals(1, submitIds.size)
        assertEquals(R.string.error_internal_error, h.controller.state.value.sendError)

        assertTrue(h.controller.sendToBar())
        assertEquals(1, h.api.calls.count { it.startsWith("commit ") })
        assertEquals(2, submitIds.size)
        assertEquals(submitIds[0], submitIds[1])
        assertNull(h.controller.state.value.sendError)
    }

    @Test
    fun sendToBarTreatsNothingToSubmitAsSuccessAndClearsSendErrorAndSubmitId() = runTest {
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

        assertFalse(h.controller.sendToBar())
        assertNotNull(h.controller.state.value.sendError)

        assertTrue(h.controller.sendToBar())
        assertEquals(submitIds[0], submitIds[1])
        assertNull(h.controller.state.value.sendError)

        // Next round must mint a fresh submitId because NOTHING_TO_SUBMIT cleared it
        h.store.applySession(dineInCommittedUnsentSession())
        assertTrue(h.controller.sendToBar())
        assertEquals(3, submitIds.size)
        assertNotEquals(submitIds[1], submitIds[2])
    }

    @Test
    fun withdrawRoundReusesRequestIdForSameFingerprintMintsOnChangeAndClearsSendErrorOnSuccess() = runTest {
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

        // Seed sendError and ids.submit via failed submit
        assertFalse(h.controller.sendToBar())
        assertEquals(1, submitIds.size)
        assertEquals(R.string.error_internal_error, h.controller.state.value.sendError)

        // Attempt 1 fails -> keeps sendError and request id
        assertTrue(h.controller.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertEquals(R.string.error_internal_error, h.controller.state.value.sendError)

        // Attempt 2 same fingerprint -> reuses request id
        assertTrue(h.controller.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertEquals(withdrawIds[0], withdrawIds[1])
        assertEquals(R.string.error_internal_error, h.controller.state.value.sendError)

        // Attempt 3 changed reason/note -> mints fresh request id
        assertTrue(h.controller.withdrawRound("OTHER", "Mất mạng bếp").isFailure)
        assertNotEquals(withdrawIds[1], withdrawIds[2])
        assertEquals(R.string.error_internal_error, h.controller.state.value.sendError)

        // Attempt 4 succeeds -> clears sendError, clears submitId, and updates active session
        val result = h.controller.withdrawRound("OTHER", "Mất mạng bếp")
        assertTrue(result.isSuccess)
        assertEquals(withdrawIds[2], withdrawIds[3])
        assertNull(h.controller.state.value.sendError)
        assertEquals(dineInSubmittedSession(), h.store.state.value.session)

        // Subsequent round must mint a fresh submitId instead of reusing the withdrawn round's ID
        h.store.applySession(dineInCommittedUnsentSession())
        assertTrue(h.controller.sendToBar())
        assertEquals(2, submitIds.size)
        assertNotEquals(submitIds[0], submitIds[1])
    }

    @Test
    fun mergeIntoReusesRequestIdForSameTargetOpensSurvivorAndRefreshesTablesAndSessions() = runTest {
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

        assertTrue(h.controller.mergeInto("s-2").isFailure)
        assertTrue(h.controller.mergeInto("s-2").isFailure)
        assertEquals(mergeIds[0], mergeIds[1])

        // Different target mints a fresh id
        h.api.calls.clear()
        val result = h.controller.mergeInto("s-3")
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

        assertFalse(h.controller.clearDraft())
        assertEquals(R.string.error_internal_error, h.store.state.value.notice)

        assertTrue(h.controller.clearDraft())
        assertEquals(clearIds[0], clearIds[1])
        assertEquals(cleared, h.store.state.value.session)
        assertNull(h.store.state.value.notice)

        // Fresh id minted after success
        h.store.applySession(dineInDraftSession())
        assertTrue(h.controller.clearDraft())
        assertEquals(3, clearIds.size)
        assertNotEquals(clearIds[1], clearIds[2])
    }

    @Test
    fun cancelUnitReusesRequestIdWithTrimmedNoteAndRefreshesActiveSessionAndSessions() = runTest {
        val h = setup(backgroundScope, dineInSubmittedSession())
        val cancelCalls = mutableListOf<Triple<String, String?, String>>()
        h.api.onCancelPreparationUnit = { unitId, _, note, reqId ->
            cancelCalls += Triple(unitId, note, reqId)
            if (cancelCalls.size == 1) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
            }
        }

        assertTrue(h.controller.cancelUnit("u-1", "CUSTOMER_REQUEST", "  khách đổi ý  ").isFailure)
        assertEquals("khách đổi ý", cancelCalls[0].second)

        h.api.calls.clear()
        assertTrue(h.controller.cancelUnit("u-1", "CUSTOMER_REQUEST", "khách đổi ý").isSuccess)
        assertEquals(cancelCalls[0].third, cancelCalls[1].third)

        runCurrent()
        assertTrue(h.api.calls.any { it == "session s-1" })
        assertTrue(h.api.calls.any { it == "sessions" })
        assertTrue(h.api.calls.any { it == "tablesOverview" })

        // Different unit mints fresh id
        assertTrue(h.controller.cancelUnit("u-2", "CUSTOMER_REQUEST", "khách đổi ý").isSuccess)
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

        assertFalse(h.controller.sendToBar())
        assertTrue(h.controller.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertNotNull(h.controller.state.value.sendError)

        // Switch active session to s-2
        h.prefs.activeSessionId = "s-2"
        h.store.applySession(dineInDraftSession(id = "s-2"))
        runCurrent()

        assertNull(h.controller.state.value.sendError)

        assertFalse(h.controller.sendToBar())
        assertEquals(2, commitIds.size)
        assertNotEquals(commitIds[0], commitIds[1])

        assertTrue(h.controller.withdrawRound("SYSTEM_FAILURE", null).isFailure)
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

        val openRes = h.controller.openTable(listOf("t-9"))
        assertEquals(opened, openRes.getOrNull())
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })

        h.api.calls.clear()
        val setRes = h.controller.setTables("s-1", listOf("t-3"))
        assertEquals(updated, setRes.getOrNull())
        assertEquals(updated, h.store.state.value.session)
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })

        h.api.calls.clear()
        assertTrue(h.controller.abandonTable())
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

        assertFalse(h.controller.sendToBar())
        assertNull(h.controller.state.value.sendError)
        assertTrue(h.controller.withdrawRound("SYSTEM_FAILURE", null).isFailure)
        assertTrue(h.controller.mergeInto("s-2").isFailure)
        assertTrue(h.controller.cancelUnit("u-1", "CUSTOMER_REQUEST", null).isFailure)
        assertEquals(0, commitIds.size)

        gate.complete(Unit)
        blocker.await()

        assertTrue(h.controller.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals("id-1", commitIds[0])
    }

    @Test
    fun doubleSendToBarCommitsOnceAndClearSendErrorAndResetWork() = runTest {
        val h = setup(backgroundScope, dineInDraftSession())
        val gate = CompletableDeferred<Unit>()
        h.api.onCommit = { _, _, _ ->
            gate.await()
            dineInCommittedUnsentSession()
        }
        h.api.onSubmit = { _, _ ->
            throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
        }

        val first = async { h.controller.sendToBar() }
        val second = async { h.controller.sendToBar() }
        runCurrent()
        assertTrue(h.controller.state.value.sending)
        gate.complete(Unit)
        val results = awaitAll(first, second)

        assertEquals(listOf(false, false), results)
        assertEquals(1, h.api.calls.count { it.startsWith("commit ") })
        assertEquals(1, h.api.calls.count { it.startsWith("submit ") })
        assertNotNull(h.controller.state.value.sendError)

        h.controller.clearSendError()
        assertNull(h.controller.state.value.sendError)

        h.controller.reset()
        assertEquals(DineInUiState(), h.controller.state.value)
    }

    @Test
    fun saleOrderGoneNoticeIsPreservedWhenSubmitOrClearDraftEndsOnGoneSession() = runTest {
        // 1. submit returns a closed session -> must not dismiss sale_order_gone
        val h1 = setup(backgroundScope, dineInCommittedUnsentSession())
        h1.api.onSubmit = { _, _ -> dineInSubmittedSession().copy(state = "CLOSED") }

        assertTrue(h1.controller.sendToBar())
        assertNull(h1.store.state.value.session)
        assertEquals(R.string.sale_order_gone, h1.store.state.value.notice)

        // 2. clearDraft returns a closed session -> must not dismiss sale_order_gone
        val h2 = setup(backgroundScope, dineInDraftSession())
        h2.api.onClearDraft = { _, _ -> dineInDraftSession().copy(state = "CLOSED") }

        assertTrue(h2.controller.clearDraft())
        assertNull(h2.store.state.value.session)
        assertEquals(R.string.sale_order_gone, h2.store.state.value.notice)

        // 3. clearDraft fails with 409 whose reread sees a closed session -> must not overwrite sale_order_gone
        val h3 = setup(backgroundScope, dineInDraftSession())
        h3.api.onClearDraft = { _, _ ->
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "closed elsewhere")
        }
        h3.api.onSession = { dineInDraftSession().copy(state = "CLOSED") }

        assertFalse(h3.controller.clearDraft())
        assertNull(h3.store.state.value.session)
        assertEquals(R.string.sale_order_gone, h3.store.state.value.notice)
    }

    @Test
    fun sendToBarAbortsAndDoesNotLeakIdsWhenSessionSwitchesBeforeCommitOrSubmit() = runTest {
        // Switch before launched sendToBar executes commit
        val h1 = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        val commitCalls = mutableListOf<String>()
        h1.api.onCommit = { sessionId, reqId, _ ->
            commitCalls += "$sessionId:$reqId"
            throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
        }

        val pending = async(start = CoroutineStart.UNDISPATCHED) { h1.controller.sendToBar() }
        h1.prefs.activeSessionId = "s-2"
        h1.store.applySession(dineInDraftSession(id = "s-2"))
        runCurrent()

        assertFalse(pending.await())
        assertEquals(0, commitCalls.size)
        assertNull(h1.controller.state.value.sendError)

        // Next sendToBar on s-2 starts cleanly with the first minted ID
        assertFalse(h1.controller.sendToBar())
        assertEquals(listOf("s-2:id-1"), commitCalls)

        // Switch while commit is in flight -> submit must not run for s-1 and s-2 ids stay clean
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

        val inFlightSend = async { h2.controller.sendToBar() }
        runCurrent()
        h2.prefs.activeSessionId = "s-2"
        h2.store.applySession(dineInDraftSession(id = "s-2"))
        gate.complete(Unit)

        assertFalse(inFlightSend.await())
        assertEquals(0, h2SubmitCalls.size)
        assertEquals(listOf("s-1:id-1"), h2CommitCalls)

        assertTrue(h2.controller.sendToBar())
        assertEquals(listOf("s-1:id-1", "s-2:id-2"), h2CommitCalls)
        assertEquals(listOf("s-2:id-3"), h2SubmitCalls)
    }

    @Test
    fun openTableAndSetTablesRefreshTablesAndSessionsOn409ConflictOnly() = runTest {
        val h = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        h.api.onSession = { dineInDraftSession(id = "s-1") }
        h.api.onStartDineIn = { _, _ ->
            throw PosApiException(statusCode = 409, code = "TABLE_UNAVAILABLE", message = "taken")
        }
        h.api.onSetSessionTables = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "TABLE_UNAVAILABLE", message = "taken")
        }

        assertTrue(h.controller.openTable(listOf("t-9")).isFailure)
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })

        h.api.calls.clear()
        assertTrue(h.controller.setTables("s-1", listOf("t-3")).isFailure)
        runCurrent()
        assertTrue(h.api.calls.any { it == "tablesOverview" })
        assertTrue(h.api.calls.any { it == "sessions" })

        h.api.calls.clear()
        h.api.onStartDineIn = { _, _ ->
            throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
        }
        h.api.onSetSessionTables = { _, _, _ ->
            throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
        }
        assertTrue(h.controller.openTable(listOf("t-9")).isFailure)
        assertTrue(h.controller.setTables("s-1", listOf("t-3")).isFailure)
        runCurrent()
        assertFalse(h.api.calls.any { it == "tablesOverview" })
        assertFalse(h.api.calls.any { it == "sessions" })
    }

    @Test
    fun openTableReusesRequestIdOnUnknownFailureAndMintsFreshOn409OrSelectionChange() = runTest {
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

        // Unknown failure preserves the id for the identical selection.
        assertTrue(h.controller.openTable(listOf("t-8", "t-9")).isFailure)
        assertTrue(h.controller.openTable(listOf("t-9", "t-8")).isFailure)
        assertEquals(ids[0], ids[1])

        // 409 cleared it: the next identical selection mints fresh and succeeds.
        assertTrue(h.controller.openTable(listOf("t-9", "t-8")).isSuccess)
        assertEquals(3, ids.size)
        assertNotEquals(ids[1], ids[2])

        // Changing the selection is a new intent even on success.
        assertTrue(h.controller.openTable(listOf("t-9")).isSuccess)
        assertNotEquals(ids[2], ids[3])
    }

    @Test
    fun setTablesReusesRequestIdOnUnknownFailureAndMintsFreshOn409OrSelectionChange() = runTest {
        val h = setup(backgroundScope, dineInDraftSession(id = "s-1"))
        val ids = mutableListOf<String>()
        var attempts = 0
        val updated = dineInDraftSession(id = "s-1", tableId = "t-3", tableName = "Bàn 3")
        h.api.onSetSessionTables = { _, _, reqId ->
            ids += reqId
            attempts += 1
            when (attempts) {
                1 -> throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
                2 -> throw PosApiException(statusCode = 409, code = "TABLE_UNAVAILABLE", message = "taken")
                else -> updated
            }
        }
        h.api.onSession = { dineInDraftSession(id = "s-1") }

        assertTrue(h.controller.setTables("s-1", listOf("t-2", "t-3")).isFailure)
        assertTrue(h.controller.setTables("s-1", listOf("t-3", "t-2")).isFailure)
        assertEquals(ids[0], ids[1])

        assertTrue(h.controller.setTables("s-1", listOf("t-3", "t-2")).isSuccess)
        assertEquals(3, ids.size)
        assertNotEquals(ids[1], ids[2])

        assertTrue(h.controller.setTables("s-1", listOf("t-3")).isSuccess)
        assertNotEquals(ids[2], ids[3])
    }

    @Test
    fun sendToBarZeroUnconfirmedPromptsThenConfirmZeroSendMintsFreshCommitIdAndSubmits() = runTest {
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

        assertFalse(h.controller.sendToBar())
        assertEquals(70_000L, h.controller.state.value.pendingZeroConfirmVnd)
        assertNull(h.controller.state.value.sendError)
        assertNull(h.store.state.value.notice)
        assertEquals(1, commitCalls.size)
        assertFalse(commitCalls[0].second)
        assertEquals(0, submitIds.size)

        assertTrue(h.controller.confirmZeroSend())
        assertNull(h.controller.state.value.pendingZeroConfirmVnd)
        assertEquals(2, commitCalls.size)
        assertNotEquals(commitCalls[0].first, commitCalls[1].first)
        assertTrue(commitCalls[1].second)
        assertEquals(1, submitIds.size)
    }

    @Test
    fun dismissZeroSendAndSessionSwitchClearPendingZeroConfirm() = runTest {
        val zeroDraft = dineInDraftSession(id = "s-1", totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val h = setup(backgroundScope, zeroDraft)
        h.api.onCommit = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, message = "confirm zero")
        }

        assertFalse(h.controller.sendToBar())
        assertEquals(70_000L, h.controller.state.value.pendingZeroConfirmVnd)

        h.controller.dismissZeroSend()
        assertNull(h.controller.state.value.pendingZeroConfirmVnd)

        assertFalse(h.controller.sendToBar())
        assertEquals(70_000L, h.controller.state.value.pendingZeroConfirmVnd)

        h.prefs.activeSessionId = "s-2"
        h.store.applySession(dineInDraftSession(id = "s-2", totalVnd = 50_000L))
        runCurrent()
        assertNull(h.controller.state.value.pendingZeroConfirmVnd)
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

        assertFalse(h.controller.sendToBar())
        assertEquals(R.string.error_draft_discount_conflict, h.store.state.value.notice)
        assertNull(h.controller.state.value.sendError)
        assertEquals(1, commitIds.size)

        assertTrue(h.controller.sendToBar())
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

        assertFalse(h.controller.sendToBar())
        assertEquals(70_000L, h.controller.state.value.pendingZeroConfirmVnd)

        assertFalse(h.controller.confirmZeroSend())
        assertNull(h.controller.state.value.pendingZeroConfirmVnd)
        assertFalse(h.controller.state.value.sending)

        assertFalse(h.controller.sendToBar())
        assertEquals(3, commitCalls.size)
        assertEquals(false, commitCalls[0].second)
        assertEquals(true, commitCalls[1].second)
        assertEquals(false, commitCalls[2].second)
        assertNotEquals(commitCalls[0].first, commitCalls[1].first)
        assertNotEquals(commitCalls[1].first, commitCalls[2].first)
    }

    @Test
    fun confirmZeroSendClearsPendingZeroConfirmWhenSessionNoLongerSubmittable() = runTest {
        val zeroDraft = dineInDraftSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val h = setup(backgroundScope, zeroDraft)
        h.api.onCommit = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED, message = "confirm zero")
        }

        assertFalse(h.controller.sendToBar())
        assertEquals(70_000L, h.controller.state.value.pendingZeroConfirmVnd)

        // Concurrent terminal submits the round so plan.submit is now false
        h.store.applySession(dineInSubmittedSession(balanceVnd = 0L))
        assertFalse(h.controller.confirmZeroSend())
        assertNull(h.controller.state.value.pendingZeroConfirmVnd)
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

        // Round 1: commit times out (actually landed on server), reread shows committed-unsent
        assertFalse(h.controller.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(0, submitIds.size)

        // Round 1 retry: plan.commit is false, only submit runs and succeeds (must also clear stale commitId)
        assertTrue(h.controller.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(1, submitIds.size)

        // Round 2: new editable draft must mint a fresh commitId instead of replaying Round 1's commitId
        h.store.applySession(dineInDraftSession())
        assertTrue(h.controller.sendToBar())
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

        // Round 1: commit succeeds, submit times out (actually landed on server), reread shows submitted
        assertFalse(h.controller.sendToBar())
        assertEquals(1, commitIds.size)
        assertEquals(1, submitIds.size)

        // Round 2: new draft commits (must clear stale submitId from Round 1) and submits with a fresh submitId
        h.store.applySession(dineInDraftSession())
        assertTrue(h.controller.sendToBar())
        assertEquals(2, commitIds.size)
        assertNotEquals(commitIds[0], commitIds[1])
        assertEquals(2, submitIds.size)
        assertNotEquals(submitIds[0], submitIds[1])
    }
}
