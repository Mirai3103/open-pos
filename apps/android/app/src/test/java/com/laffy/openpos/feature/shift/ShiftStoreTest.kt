package com.laffy.openpos.feature.shift

import com.laffy.openpos.R
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.network.CashCountAttempt
import com.laffy.openpos.core.network.CashCountResult
import com.laffy.openpos.core.network.CashMovement
import com.laffy.openpos.core.network.CashMovementResult
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.QrObservationAttempt
import com.laffy.openpos.core.network.QrObservationResult
import com.laffy.openpos.core.network.ReconciliationDimension
import com.laffy.openpos.core.network.ReconciliationPreview
import com.laffy.openpos.core.network.SalesShiftOpened
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import com.laffy.openpos.core.network.ShiftReconciliation
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.feature.shift.rules.CashMovementMethod
import com.laffy.openpos.feature.shift.rules.CashMovementReason
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private val sampleOpener = ShiftStaffSummary(
    id = "staff-1",
    displayName = "Thu ngân Lan",
    loginCode = "TH01",
)

private fun openShiftModel(id: String = "sh-1") = CurrentShift(
    id = id,
    state = "OPEN",
    openedAt = "2026-12-28T06:00:00Z",
    opener = sampleOpener,
    reconciliation = null,
)

private fun closingShiftModel(
    id: String = "sh-1",
    cashCounts: List<CashCountAttempt> = listOf(
        CashCountAttempt(id = "cc-1", sequence = 1, countedCashVnd = 1_500_000L),
    ),
    qrObservations: List<QrObservationAttempt> = emptyList(),
    preview: ReconciliationPreview = ReconciliationPreview(
        dimensions = listOf(
            ReconciliationDimension(
                dimension = "CASH",
                expectedVnd = 1_500_000L,
                observedVnd = 1_500_000L,
                differenceVnd = 0L,
                recheckRequired = false,
            ),
        ),
        canClose = false,
    ),
) = CurrentShift(
    id = id,
    state = "CLOSING",
    openedAt = "2026-12-28T06:00:00Z",
    opener = sampleOpener,
    reconciliation = ShiftReconciliation(
        id = "rec-1",
        starter = sampleOpener,
        startedAt = "2026-12-28T14:00:00Z",
        openingFloatVnd = 1_000_000L,
        expectedCashVnd = 1_500_000L,
        cashCounts = cashCounts,
        qrObservations = qrObservations,
        preview = preview,
    ),
)

private fun testCommands(
    scope: CoroutineScope,
    fixedId: String? = null,
): AppCommands {
    var counter = 0
    return if (fixedId != null) {
        AppCommands(scope) { fixedId }
    } else {
        AppCommands(scope) { "req-${++counter}" }
    }
}

@OptIn(ExperimentalCoroutinesApi::class)
class ShiftStoreTest {
    @Test
    fun initialRefreshSuccessUpdatesLoadedAndNotifiesListener() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope), onShiftChanged = { observed += it })

        api.onCurrentShift = { null }
        store.refresh()
        assertTrue(store.state.value.loaded)
        assertNull(store.state.value.loadError)
        assertNull(store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(null), observed)

        val open = openShiftModel()
        api.onCurrentShift = { open }
        store.refresh()
        assertTrue(store.state.value.loaded)
        assertNull(store.state.value.loadError)
        assertEquals(open, store.state.value.shift)
        assertEquals(listOf(null, open), observed)

        val closing = closingShiftModel()
        api.onCurrentShift = { closing }
        store.refresh()
        assertTrue(store.state.value.loaded)
        assertNull(store.state.value.loadError)
        assertEquals(closing, store.state.value.shift)
        assertEquals(listOf(null, open, closing), observed)
    }

    @Test
    fun initialRefreshFailureSetsLoadErrorAndSubsequentSuccessClearsIt() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope), onShiftChanged = { observed += it })

        api.onCurrentShift = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh()

        assertFalse(store.state.value.loaded)
        assertEquals(R.string.error_network, store.state.value.loadError)
        assertTrue(observed.isEmpty())

        val open = openShiftModel()
        api.onCurrentShift = { open }
        store.refresh()

        assertTrue(store.state.value.loaded)
        assertNull(store.state.value.loadError)
        assertEquals(open, store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(open), observed)
    }

    @Test
    fun openShiftUpdatesShiftRedactedClearsClosedBannerAndNotifiesListener() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(
            api = { api },
            commands = testCommands(backgroundScope, fixedId = "req-open"),
            onShiftChanged = { observed += it },
        )

        // First close a previous shift so lastClosedShift and closedBannerVisible are populated.
        val closedDetail = ClosedShiftDetail(id = "sh-old", openingFloatVnd = 500_000L)
        api.onCloseShift = { _, _, _, _, _, _, _ -> closedDetail }
        val closeResult = store.closeShift(
            shiftId = "sh-old",
            finalCashCountId = "cc-1",
            finalQrObservationId = "qr-1",
            discrepancies = emptyList(),
            approverLoginCode = null,
            managerPin = null,
        )
        assertTrue(closeResult is ShiftCommandResult.Success)
        assertEquals(closedDetail, store.state.value.lastClosedShift)
        assertTrue(store.state.value.closedBannerVisible)
        observed.clear()

        api.onOpenShift = { openingFloatVnd, reqId ->
            assertEquals(1_000_000L, openingFloatVnd)
            assertEquals("req-open", reqId)
            SalesShiftOpened(
                id = "sh-new",
                state = "OPEN",
                openedAt = "2026-12-28T07:00:00Z",
                opener = sampleOpener,
                openingFloatVnd = 1_000_000L,
            )
        }

        val result = store.openShift(1_000_000L)

        val expectedRedacted = CurrentShift(
            id = "sh-new",
            state = "OPEN",
            openedAt = "2026-12-28T07:00:00Z",
            opener = sampleOpener,
            reconciliation = null,
        )
        assertEquals(ShiftCommandResult.Success(expectedRedacted), result)
        assertEquals(expectedRedacted, store.state.value.shift)
        assertTrue(store.state.value.loaded)
        assertNull(store.state.value.lastClosedShift)
        assertFalse(store.state.value.closedBannerVisible)
        assertEquals(listOf<CurrentShift?>(expectedRedacted), observed)
    }

    @Test
    fun recordCashMovementKeepsBlindCountMetadataAndSetsNotice() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))
        val open = openShiftModel()
        api.onCurrentShift = { open }
        store.refresh()

        val payInResult = CashMovementResult(
            movement = CashMovement(
                id = "cm-1",
                salesShiftId = "sh-1",
                method = "PAY_IN",
                amountVnd = 200_000L,
                reason = "ADD_CHANGE_FUND",
            ),
        )
        api.onRecordCashMovement = { _, _, _, _, _, _, _, _ -> payInResult }

        val first = store.recordCashMovement(
            shiftId = "sh-1",
            method = CashMovementMethod.PAY_IN,
            amountVnd = 200_000L,
            reason = CashMovementReason.ADD_CHANGE_FUND,
            note = null,
            approverLoginCode = "QL01",
            managerPin = "1234",
        )
        assertEquals(ShiftCommandResult.Success(payInResult), first)
        assertEquals(open, store.state.value.shift)
        assertNull(store.state.value.shift?.reconciliation)
        assertEquals(R.string.shift_pay_in_recorded, store.state.value.notice)

        store.dismissNotice()
        assertNull(store.state.value.notice)

        val payOutResult = CashMovementResult(
            movement = CashMovement(
                id = "cm-2",
                salesShiftId = "sh-1",
                method = "PAY_OUT",
                amountVnd = 100_000L,
                reason = "SAFE_DROP",
            ),
        )
        api.onRecordCashMovement = { _, _, _, _, _, _, _, _ -> payOutResult }

        val second = store.recordCashMovement(
            shiftId = "sh-1",
            method = CashMovementMethod.PAY_OUT,
            amountVnd = 100_000L,
            reason = CashMovementReason.SAFE_DROP,
            note = "Nộp két",
            approverLoginCode = "QL01",
            managerPin = "1234",
        )
        assertEquals(ShiftCommandResult.Success(payOutResult), second)
        assertEquals(open, store.state.value.shift)
        assertEquals(R.string.shift_pay_out_recorded, store.state.value.notice)
    }

    @Test
    fun startReconciliationTransitionsToClosingAndNotifiesListener() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope), onShiftChanged = { observed += it })
        val closing = closingShiftModel()
        api.onStartReconciliation = { shiftId, countedCashVnd, _ ->
            assertEquals("sh-1", shiftId)
            assertEquals(1_500_000L, countedCashVnd)
            closing
        }

        val result = store.startReconciliation("sh-1", 1_500_000L)

        assertEquals(ShiftCommandResult.Success(closing), result)
        assertEquals(closing, store.state.value.shift)
        assertEquals("CLOSING", store.state.value.shift?.state)
        assertNotNull(store.state.value.shift?.reconciliation)
        assertEquals(listOf<CurrentShift?>(closing), observed)
    }

    @Test
    fun recordCashCountAppendsDeduplicatesAndReplacesPreview() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))
        api.onCurrentShift = { closingShiftModel() }
        store.refresh()

        val secondAttempt = CashCountAttempt(id = "cc-2", sequence = 2, countedCashVnd = 1_490_000L)
        val updatedPreview = ReconciliationPreview(
            dimensions = listOf(
                ReconciliationDimension(
                    dimension = "CASH",
                    expectedVnd = 1_500_000L,
                    observedVnd = 1_490_000L,
                    differenceVnd = -10_000L,
                    recheckRequired = true,
                ),
            ),
            canClose = false,
        )
        api.onRecordCashCount = { _, _, _ -> CashCountResult(secondAttempt, updatedPreview) }

        val res1 = store.recordCashCount("sh-1", 1_490_000L)
        assertEquals(ShiftCommandResult.Success(CashCountResult(secondAttempt, updatedPreview)), res1)
        assertEquals(
            listOf("cc-1", "cc-2"),
            store.state.value.shift?.reconciliation?.cashCounts?.map { it.id },
        )
        assertEquals(updatedPreview, store.state.value.shift?.reconciliation?.preview)

        // Idempotent replay with same attempt id must not duplicate in memory.
        val res2 = store.recordCashCount("sh-1", 1_490_000L)
        assertTrue(res2 is ShiftCommandResult.Success)
        assertEquals(
            listOf("cc-1", "cc-2"),
            store.state.value.shift?.reconciliation?.cashCounts?.map { it.id },
        )
    }

    @Test
    fun recordCashCountRefreshesWhenShiftStateIsMissing() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))
        val attempt = CashCountAttempt(id = "cc-2", sequence = 2, countedCashVnd = 1_500_000L)
        val preview = ReconciliationPreview(canClose = true)
        val hydrated = closingShiftModel(
            cashCounts = listOf(
                CashCountAttempt(id = "cc-1", sequence = 1, countedCashVnd = 1_400_000L),
                attempt,
            ),
            preview = preview,
        )
        api.onRecordCashCount = { _, _, _ -> CashCountResult(attempt, preview) }
        api.onCurrentShift = { hydrated }

        val result = store.recordCashCount("sh-1", 1_500_000L)

        assertTrue(result is ShiftCommandResult.Success)
        assertEquals(hydrated, store.state.value.shift)
        assertTrue(api.calls.contains("currentShift"))
    }

    @Test
    fun recordQrObservationAppendsDeduplicatesAndReplacesPreview() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))
        api.onCurrentShift = { closingShiftModel() }
        store.refresh()

        val qrAttempt = QrObservationAttempt(
            id = "qr-1",
            sequence = 1,
            observedReceivedVnd = 300_000L,
            observedRefundedVnd = 0L,
        )
        val updatedPreview = ReconciliationPreview(
            dimensions = listOf(
                ReconciliationDimension(
                    dimension = "MANUAL_QR_RECEIVED",
                    expectedVnd = 300_000L,
                    observedVnd = 300_000L,
                    differenceVnd = 0L,
                    recheckRequired = false,
                ),
            ),
            canClose = true,
        )
        api.onRecordQrObservation = { _, _, _, _ -> QrObservationResult(qrAttempt, updatedPreview) }

        val res1 = store.recordQrObservation("sh-1", 300_000L, 0L)
        assertEquals(ShiftCommandResult.Success(QrObservationResult(qrAttempt, updatedPreview)), res1)
        assertEquals(
            listOf(qrAttempt),
            store.state.value.shift?.reconciliation?.qrObservations,
        )
        assertEquals(updatedPreview, store.state.value.shift?.reconciliation?.preview)

        // Idempotent replay with same id must not duplicate.
        val res2 = store.recordQrObservation("sh-1", 300_000L, 0L)
        assertTrue(res2 is ShiftCommandResult.Success)
        assertEquals(1, store.state.value.shift?.reconciliation?.qrObservations?.size)
    }

    @Test
    fun closeShiftClearsShiftSetsClosedBannerAndNotifiesListener() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope), onShiftChanged = { observed += it })
        api.onCurrentShift = { closingShiftModel() }
        store.refresh()
        observed.clear()

        val detail = ClosedShiftDetail(
            id = "sh-1",
            openingFloatVnd = 1_000_000L,
            expectedCashVnd = 1_500_000L,
            observedCashVnd = 1_500_000L,
            hasDiscrepancy = false,
        )
        api.onCloseShift = { _, _, _, _, _, _, _ -> detail }

        val result = store.closeShift(
            shiftId = "sh-1",
            finalCashCountId = "cc-1",
            finalQrObservationId = "qr-1",
            discrepancies = emptyList(),
            approverLoginCode = null,
            managerPin = null,
        )

        assertEquals(ShiftCommandResult.Success(detail), result)
        assertNull(store.state.value.shift)
        assertEquals(detail, store.state.value.lastClosedShift)
        assertTrue(store.state.value.closedBannerVisible)
        assertEquals(listOf<CurrentShift?>(null), observed)

        store.dismissClosedBanner()
        assertFalse(store.state.value.closedBannerVisible)
        assertEquals(detail, store.state.value.lastClosedShift)
    }

    @Test
    fun closeShiftStaleReconciliationRefreshesShiftBeforeReturningFailure() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(
            api = { api },
            commands = testCommands(backgroundScope, fixedId = "req-close-stale"),
            onShiftChanged = { observed += it },
        )
        val initial = closingShiftModel()
        val refreshed = closingShiftModel(
            cashCounts = listOf(
                CashCountAttempt(id = "cc-1", sequence = 1, countedCashVnd = 1_500_000L),
                CashCountAttempt(id = "cc-2", sequence = 2, countedCashVnd = 1_520_000L),
            ),
        )
        api.onCurrentShift = { initial }
        store.refresh()
        observed.clear()

        val staleError = PosApiException(409, "SHIFT_RECONCILIATION_STALE", "stale")
        api.onCloseShift = { _, _, _, _, _, _, _ -> throw staleError }
        api.onCurrentShift = { refreshed }

        val result = store.closeShift(
            shiftId = "sh-1",
            finalCashCountId = "cc-1",
            finalQrObservationId = "qr-1",
            discrepancies = listOf(ShiftDiscrepancyInput("CASH", "UNEXPLAINED")),
            approverLoginCode = "QL01",
            managerPin = "1234",
        )

        assertEquals(
            ShiftCommandResult.Failure(staleError, R.string.error_shift_reconciliation_stale),
            result,
        )
        assertEquals(refreshed, store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(refreshed), observed)
        assertEquals(
            listOf("currentShift", "closeShift sh-1 cc-1 qr-1 req-close-stale", "currentShift"),
            api.calls,
        )
    }

    @Test
    fun closeShiftAlreadyClosedRefreshesShiftBeforeReturningFailure() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope), onShiftChanged = { observed += it })
        api.onCurrentShift = { closingShiftModel() }
        store.refresh()
        observed.clear()

        val closedError = PosApiException(409, "SALES_SHIFT_ALREADY_CLOSED", "already closed")
        api.onCloseShift = { _, _, _, _, _, _, _ -> throw closedError }
        api.onCurrentShift = { null }

        val result = store.closeShift(
            shiftId = "sh-1",
            finalCashCountId = "cc-1",
            finalQrObservationId = "qr-1",
            discrepancies = emptyList(),
            approverLoginCode = null,
            managerPin = null,
        )

        assertEquals(
            ShiftCommandResult.Failure(closedError, R.string.error_sales_shift_already_closed),
            result,
        )
        assertNull(store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(null), observed)
    }

    @Test
    fun resetClearsAllStateAndIgnoresStaleInFlightRefresh() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope), onShiftChanged = { observed += it })

        // Populate state first
        val closedDetail = ClosedShiftDetail(id = "sh-old")
        api.onCloseShift = { _, _, _, _, _, _, _ -> closedDetail }
        store.closeShift("sh-old", "cc-1", "qr-1", emptyList(), null, null)
        api.onCurrentShift = { openShiftModel() }
        store.refresh()
        api.onRecordCashMovement = { _, _, _, _, _, _, _, _ ->
            CashMovementResult(CashMovement("cm-1", "sh-1", "PAY_IN", 50_000L, "ADD_CHANGE_FUND"))
        }
        store.recordCashMovement("sh-1", CashMovementMethod.PAY_IN, 50_000L, CashMovementReason.ADD_CHANGE_FUND, null, "QL01", "1234")
        observed.clear()

        // Start a slow refresh, then call reset() before it finishes.
        val readStarted = CompletableDeferred<Unit>()
        val releaseRead = CompletableDeferred<Unit>()
        api.onCurrentShift = {
            readStarted.complete(Unit)
            releaseRead.await()
            openShiftModel("sh-stale")
        }

        val refreshJob = launch { store.refresh() }
        readStarted.await()

        store.reset()
        assertEquals(ShiftState(), store.state.value)

        releaseRead.complete(Unit)
        refreshJob.join()

        // Stale refresh must be discarded completely.
        assertEquals(ShiftState(), store.state.value)
        assertTrue(observed.isEmpty())
    }

    @Test
    fun staleRefreshDoesNotOverwriteCommandAndDeferredRefreshRunsAfterCommand() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))

        val readStarted = CompletableDeferred<Unit>()
        val releaseRead = CompletableDeferred<Unit>()
        val openedShift = openShiftModel("sh-fresh")
        var currentShiftCalls = 0

        api.onCurrentShift = {
            currentShiftCalls += 1
            if (currentShiftCalls == 1) {
                readStarted.complete(Unit)
                releaseRead.await()
                null // stale pre-command response
            } else {
                openedShift
            }
        }
        api.onOpenShift = { _, _ ->
            SalesShiftOpened(
                id = "sh-fresh",
                state = "OPEN",
                openedAt = "2026-12-28T06:00:00Z",
                opener = sampleOpener,
                openingFloatVnd = 500_000L,
            )
        }

        val staleRefresh = launch { store.refresh() }
        readStarted.await()

        val openRes = store.openShift(500_000L)
        assertTrue(openRes is ShiftCommandResult.Success)
        assertEquals(openedShift, store.state.value.shift)

        releaseRead.complete(Unit)
        staleRefresh.join()

        assertEquals(2, currentShiftCalls)
        assertEquals(openedShift, store.state.value.shift)

        // Now verify a refresh arriving while a command is in flight is deferred until after command completes.
        val cmdStarted = CompletableDeferred<Unit>()
        val releaseCmd = CompletableDeferred<Unit>()
        val closingShift = closingShiftModel("sh-fresh")
        api.onStartReconciliation = { _, _, _ ->
            cmdStarted.complete(Unit)
            releaseCmd.await()
            closingShift
        }
        api.onCurrentShift = {
            currentShiftCalls += 1
            closingShift
        }

        val cmdJob = async { store.startReconciliation("sh-fresh", 1_500_000L) }
        cmdStarted.await()
        assertTrue(store.state.value.busy)

        // Arrives during command -> must defer instead of calling currentShift immediately.
        store.refresh()
        assertEquals(2, currentShiftCalls)

        releaseCmd.complete(Unit)
        assertTrue(cmdJob.await() is ShiftCommandResult.Success)
        assertFalse(store.state.value.busy)
        assertEquals(3, currentShiftCalls)
        assertEquals(closingShift, store.state.value.shift)
    }

    @Test
    fun secondCommandWhileBusyIsRejectedWithoutCallingApi() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        api.onOpenShift = { _, _ ->
            started.complete(Unit)
            release.await()
            SalesShiftOpened(id = "sh-1", state = "OPEN")
        }

        val first = async { store.openShift(500_000L) }
        started.await()
        assertTrue(store.state.value.busy)

        val second = store.openShift(500_000L)
        assertTrue(second is ShiftCommandResult.Failure)
        assertEquals(listOf("openShift 500000 req-1"), api.calls)

        release.complete(Unit)
        assertTrue(first.await() is ShiftCommandResult.Success)
        assertFalse(store.state.value.busy)
    }

    @Test
    fun subsequentRefreshFailureAfterLoadedKeepsExistingShiftAndLoaded() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))
        val open = openShiftModel()
        api.onCurrentShift = { open }
        store.refresh()

        api.onCurrentShift = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh()

        assertTrue(store.state.value.loaded)
        assertNull(store.state.value.loadError)
        assertEquals(open, store.state.value.shift)
    }

    @Test
    fun callerCancellationDoesNotCancelShiftCommandAndReleasesBusyWhenItFinishes() = runTest {
        val api = FakePosApi()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        api.onOpenShift = { _, _ ->
            started.complete(Unit)
            release.await()
            SalesShiftOpened(id = "sh-1", state = "OPEN")
        }

        val job = launch { store.openShift(500_000L) }
        started.await()
        assertTrue(store.state.value.busy)

        job.cancel()
        job.join()

        // Caller cancellation did not cancel the app-scope command.
        assertTrue(store.state.value.busy)
        assertTrue(store.openShift(500_000L) is ShiftCommandResult.Failure)

        release.complete(Unit)
        runCurrent()

        assertFalse(store.state.value.busy)
        assertEquals("sh-1", store.state.value.shift?.id)

        api.onOpenShift = { _, _ -> SalesShiftOpened(id = "sh-2", state = "OPEN") }
        val next = store.openShift(500_000L)
        assertTrue(next is ShiftCommandResult.Success)
        assertEquals("sh-2", store.state.value.shift?.id)
    }

    @Test
    fun openShiftReusesRequestIdOnUnknownFailureAndMintsFreshAfter4xxOrSuccess() = runTest {
        val api = FakePosApi()
        val ids = mutableListOf<String>()
        var attempts = 0
        api.onOpenShift = { _, reqId ->
            ids += reqId
            attempts += 1
            when (attempts) {
                1 -> throw PosApiException(null, "NETWORK_ERROR", "timeout")
                2 -> throw PosApiException(409, "CONFLICT", "rejected")
                else -> SalesShiftOpened(id = "sh-$attempts", state = "OPEN")
            }
        }
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))

        assertTrue(store.openShift(500_000L) is ShiftCommandResult.Failure)
        assertTrue(store.openShift(500_000L) is ShiftCommandResult.Failure)
        assertEquals(ids[0], ids[1])

        assertTrue(store.openShift(500_000L) is ShiftCommandResult.Success)
        assertNotEquals(ids[1], ids[2])

        assertTrue(store.openShift(500_000L) is ShiftCommandResult.Success)
        assertNotEquals(ids[2], ids[3])
    }

    @Test
    fun resetClearsPendingShiftRequestIds() = runTest {
        val api = FakePosApi()
        val ids = mutableListOf<String>()
        var attempts = 0
        api.onOpenShift = { _, reqId ->
            ids += reqId
            attempts += 1
            if (attempts == 1) {
                throw PosApiException(null, "NETWORK_ERROR", "timeout")
            }
            SalesShiftOpened(id = "sh-1", state = "OPEN")
        }
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope))

        assertTrue(store.openShift(500_000L) is ShiftCommandResult.Failure)
        store.reset()
        assertTrue(store.openShift(500_000L) is ShiftCommandResult.Success)
        assertEquals(2, ids.size)
        assertNotEquals(ids[0], ids[1])
    }

    @Test
    fun deferredRefreshAfterResetStillDrainsWhenOldCommandFinishes() = runTest {
        val api = FakePosApi()
        val observed = mutableListOf<CurrentShift?>()
        val store = ShiftStore(api = { api }, commands = testCommands(backgroundScope), onShiftChanged = { observed += it })

        val cmdStarted = CompletableDeferred<Unit>()
        val releaseCmd = CompletableDeferred<Unit>()
        api.onOpenShift = { _, _ ->
            cmdStarted.complete(Unit)
            releaseCmd.await()
            SalesShiftOpened(
                id = "sh-old-epoch",
                state = "OPEN",
                openedAt = "2026-12-28T06:00:00Z",
                opener = sampleOpener,
                openingFloatVnd = 500_000L,
            )
        }

        val oldCmdJob = async { store.openShift(500_000L) }
        cmdStarted.await()
        assertTrue(store.state.value.busy)

        // Reset advances epoch and clears pre-reset state while the old command is still unwinding.
        store.reset()
        assertEquals(ShiftState(), store.state.value)

        // Post-reset refresh arrives before the old command finishes -> gets deferred.
        val postResetShift = openShiftModel("sh-new-epoch")
        var refreshCalls = 0
        api.onCurrentShift = {
            refreshCalls += 1
            postResetShift
        }
        store.refresh()
        assertEquals(0, refreshCalls)

        // Once the old command finishes, its stale result is ignored and the post-reset refresh drains.
        releaseCmd.complete(Unit)
        assertTrue(oldCmdJob.await() is ShiftCommandResult.Success)
        assertFalse(store.state.value.busy)
        assertEquals(1, refreshCalls)
        assertEquals(postResetShift, store.state.value.shift)
        assertTrue(store.state.value.loaded)
        assertEquals(listOf<CurrentShift?>(postResetShift), observed)
    }
}
