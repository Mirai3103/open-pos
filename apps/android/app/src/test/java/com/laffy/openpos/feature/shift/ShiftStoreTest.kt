package com.laffy.openpos.feature.shift

import com.laffy.openpos.R
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.features.StoreFeaturesStore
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
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailDrawer
import com.laffy.openpos.core.network.ShiftDetailHeader
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import com.laffy.openpos.core.network.ShiftReconciliation
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.feature.shift.rules.CashCountIntent
import com.laffy.openpos.feature.shift.rules.CashMovementIntent
import com.laffy.openpos.feature.shift.rules.CashMovementMethod
import com.laffy.openpos.feature.shift.rules.CashMovementReason
import com.laffy.openpos.feature.shift.rules.CloseShiftIntent
import com.laffy.openpos.feature.shift.rules.OpenShiftIntent
import com.laffy.openpos.feature.shift.rules.QrObservationIntent
import com.laffy.openpos.feature.shift.rules.StartReconciliationIntent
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

private val sampleQrAttempt = QrObservationAttempt(
    id = "qr-1",
    sequence = 1,
    observedReceivedVnd = 0L,
    observedRefundedVnd = 0L,
)

private fun closingShiftWithQr(id: String = "sh-1") = closingShiftModel(
    id = id,
    qrObservations = listOf(sampleQrAttempt),
)

private fun sampleDetail(shiftId: String = "sh-1") = ShiftDetail(
    shift = ShiftDetailHeader(id = shiftId, state = "OPEN"),
    drawer = ShiftDetailDrawer(expectedCashVnd = 1_500_000L),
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
private class ShiftHarness(
    val api: FakePosApi = FakePosApi(),
    val scope: CoroutineScope,
    fixedId: String? = null,
) {
    val observed: MutableList<CurrentShift?> = mutableListOf()
    val commands: AppCommands = testCommands(scope, fixedId)
    val features: StoreFeaturesStore = StoreFeaturesStore(api = { api })
    val detail: ShiftDetailStore = ShiftDetailStore(api = { api }, onForbidden = features::refresh)
    val store: ShiftStore = ShiftStore(
        api = { api },
        commands = commands,
        detailStore = detail,
        features = features,
        onShiftChanged = { observed += it },
    )

    suspend fun enableLiveDetail() {
        api.onFeatures = { mapOf("blind_shift_count" to false) }
        features.refresh()
    }
}

private fun cashMovementIntent(
    shiftId: String = "sh-1",
    method: CashMovementMethod = CashMovementMethod.PAY_IN,
    amountVnd: Long = 200_000L,
    reason: CashMovementReason = CashMovementReason.ADD_CHANGE_FUND,
    note: String? = null,
    approverLoginCode: String = "QL01",
) = CashMovementIntent(
    shiftId = shiftId,
    method = method,
    amountVnd = amountVnd,
    reason = reason,
    note = note,
    approverLoginCode = approverLoginCode,
)

private fun payInResult(
    id: String = "cm-1",
    shiftId: String = "sh-1",
    amountVnd: Long = 200_000L,
) = CashMovementResult(
    movement = CashMovement(
        id = id,
        salesShiftId = shiftId,
        method = "PAY_IN",
        amountVnd = amountVnd,
        reason = "ADD_CHANGE_FUND",
    ),
)

private fun payOutResult(
    id: String = "cm-2",
    shiftId: String = "sh-1",
    amountVnd: Long = 100_000L,
) = CashMovementResult(
    movement = CashMovement(
        id = id,
        salesShiftId = shiftId,
        method = "PAY_OUT",
        amountVnd = amountVnd,
        reason = "SAFE_DROP",
    ),
)

@OptIn(ExperimentalCoroutinesApi::class)
class ShiftStoreTest {
    @Test
    fun initialRefreshSuccessUpdatesLoadedAndNotifiesListener() = runTest {
        val h = ShiftHarness(scope = backgroundScope)

        h.api.onCurrentShift = { null }
        h.store.refresh()
        assertTrue(h.store.state.value.loaded)
        assertNull(h.store.state.value.loadError)
        assertNull(h.store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(null), h.observed)

        val open = openShiftModel()
        h.api.onCurrentShift = { open }
        h.store.refresh()
        assertTrue(h.store.state.value.loaded)
        assertNull(h.store.state.value.loadError)
        assertEquals(open, h.store.state.value.shift)
        assertEquals(listOf(null, open), h.observed)

        val closing = closingShiftModel()
        h.api.onCurrentShift = { closing }
        h.store.refresh()
        assertTrue(h.store.state.value.loaded)
        assertNull(h.store.state.value.loadError)
        assertEquals(closing, h.store.state.value.shift)
        assertEquals(listOf(null, open, closing), h.observed)
    }

    @Test
    fun initialRefreshFailureSetsLoadErrorAndSubsequentSuccessClearsIt() = runTest {
        val h = ShiftHarness(scope = backgroundScope)

        h.api.onCurrentShift = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        h.store.refresh()

        assertFalse(h.store.state.value.loaded)
        assertEquals(R.string.error_network, h.store.state.value.loadError)
        assertTrue(h.observed.isEmpty())

        val open = openShiftModel()
        h.api.onCurrentShift = { open }
        h.store.refresh()

        assertTrue(h.store.state.value.loaded)
        assertNull(h.store.state.value.loadError)
        assertEquals(open, h.store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(open), h.observed)
    }

    @Test
    fun openShiftUpdatesShiftRedactedClearsClosedBannerAndNotifiesListener() = runTest {
        val h = ShiftHarness(scope = backgroundScope, fixedId = "req-open")
        h.api.onCurrentShift = { closingShiftWithQr() }
        h.store.refresh()

        val closedDetail = ClosedShiftDetail(id = "sh-old", openingFloatVnd = 500_000L)
        h.api.onCloseShift = { _, _, _, _, _, _, _ -> closedDetail }
        val closeResult = h.store.closeShift(
            CloseShiftIntent(
                shiftId = "sh-1",
                finalCashCountId = "cc-1",
                finalQrObservationId = "qr-1",
                discrepancies = emptyList(),
            ),
        )
        assertEquals(ShiftOutcome.Approved(closedDetail), closeResult)
        assertEquals(closedDetail, h.store.state.value.lastClosedShift)
        assertTrue(h.store.state.value.closedBannerVisible)
        h.observed.clear()

        h.api.onOpenShift = { openingFloatVnd, reqId ->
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

        val result = h.store.openShift(OpenShiftIntent(1_000_000L))

        val expectedRedacted = CurrentShift(
            id = "sh-new",
            state = "OPEN",
            openedAt = "2026-12-28T07:00:00Z",
            opener = sampleOpener,
            reconciliation = null,
        )
        assertEquals(ShiftOutcome.Approved(expectedRedacted), result)
        assertEquals(expectedRedacted, h.store.state.value.shift)
        assertTrue(h.store.state.value.loaded)
        assertNull(h.store.state.value.lastClosedShift)
        assertFalse(h.store.state.value.closedBannerVisible)
        assertEquals(listOf<CurrentShift?>(expectedRedacted), h.observed)
    }

    @Test
    fun recordCashMovementKeepsBlindCountMetadataAndSetsNotice() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val open = openShiftModel()
        h.api.onCurrentShift = { open }
        h.store.refresh()

        val payIn = payInResult()
        h.api.onRecordCashMovement = { _, _, _, _, _, _, _, _ -> payIn }

        val first = h.store.recordCashMovement(cashMovementIntent(), "1234")
        assertEquals(ShiftOutcome.Approved(payIn), first)
        assertEquals(open, h.store.state.value.shift)
        assertNull(h.store.state.value.shift?.reconciliation)
        assertEquals(R.string.shift_pay_in_recorded, h.store.state.value.notice)

        h.store.dismissNotice()
        assertNull(h.store.state.value.notice)

        val payOut = payOutResult()
        h.api.onRecordCashMovement = { _, _, _, _, _, _, _, _ -> payOut }

        val second = h.store.recordCashMovement(
            cashMovementIntent(
                method = CashMovementMethod.PAY_OUT,
                amountVnd = 100_000L,
                reason = CashMovementReason.SAFE_DROP,
                note = "Nộp két",
            ),
            "1234",
        )
        assertEquals(ShiftOutcome.Approved(payOut), second)
        assertEquals(open, h.store.state.value.shift)
        assertEquals(R.string.shift_pay_out_recorded, h.store.state.value.notice)
    }

    @Test
    fun startReconciliationTransitionsToClosingAndNotifiesListener() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val closing = closingShiftModel()
        h.api.onStartReconciliation = { shiftId, countedCashVnd, _ ->
            assertEquals("sh-1", shiftId)
            assertEquals(1_500_000L, countedCashVnd)
            closing
        }

        val result = h.store.startReconciliation(StartReconciliationIntent("sh-1", 1_500_000L))

        assertEquals(ShiftOutcome.Approved(closing), result)
        assertEquals(closing, h.store.state.value.shift)
        assertEquals("CLOSING", h.store.state.value.shift?.state)
        assertNotNull(h.store.state.value.shift?.reconciliation)
        assertEquals(listOf<CurrentShift?>(closing), h.observed)
    }

    @Test
    fun recordCashCountAppendsDeduplicatesAndReplacesPreview() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftModel() }
        h.store.refresh()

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
        h.api.onRecordCashCount = { _, _, _ -> CashCountResult(secondAttempt, updatedPreview) }

        val res1 = h.store.recordCashCount(CashCountIntent("sh-1", 1_490_000L))
        assertEquals(ShiftOutcome.Approved(CashCountResult(secondAttempt, updatedPreview)), res1)
        assertEquals(
            listOf("cc-1", "cc-2"),
            h.store.state.value.shift?.reconciliation?.cashCounts?.map { it.id },
        )
        assertEquals(updatedPreview, h.store.state.value.shift?.reconciliation?.preview)

        // Idempotent replay with same attempt id must not duplicate in memory.
        val res2 = h.store.recordCashCount(CashCountIntent("sh-1", 1_490_000L))
        assertTrue(res2 is ShiftOutcome.Approved)
        assertEquals(
            listOf("cc-1", "cc-2"),
            h.store.state.value.shift?.reconciliation?.cashCounts?.map { it.id },
        )
    }

    @Test
    fun recordCashCountRefreshesWhenShiftStateIsMissing() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val attempt = CashCountAttempt(id = "cc-2", sequence = 2, countedCashVnd = 1_500_000L)
        val preview = ReconciliationPreview(canClose = true)
        val hydrated = closingShiftModel(
            cashCounts = listOf(
                CashCountAttempt(id = "cc-1", sequence = 1, countedCashVnd = 1_400_000L),
                attempt,
            ),
            preview = preview,
        )
        h.api.onRecordCashCount = { _, _, _ -> CashCountResult(attempt, preview) }
        h.api.onCurrentShift = { hydrated }

        val result = h.store.recordCashCount(CashCountIntent("sh-1", 1_500_000L))

        assertTrue(result is ShiftOutcome.Approved)
        assertEquals(hydrated, h.store.state.value.shift)
        assertTrue(h.api.calls.contains("currentShift"))
    }

    @Test
    fun recordQrObservationAppendsDeduplicatesAndReplacesPreview() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftModel() }
        h.store.refresh()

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
        h.api.onRecordQrObservation = { _, _, _, _ -> QrObservationResult(qrAttempt, updatedPreview) }

        val res1 = h.store.recordQrObservation(QrObservationIntent("sh-1", 300_000L, 0L))
        assertEquals(ShiftOutcome.Approved(QrObservationResult(qrAttempt, updatedPreview)), res1)
        assertEquals(
            listOf(qrAttempt),
            h.store.state.value.shift?.reconciliation?.qrObservations,
        )
        assertEquals(updatedPreview, h.store.state.value.shift?.reconciliation?.preview)

        // Idempotent replay with same id must not duplicate.
        val res2 = h.store.recordQrObservation(QrObservationIntent("sh-1", 300_000L, 0L))
        assertTrue(res2 is ShiftOutcome.Approved)
        assertEquals(1, h.store.state.value.shift?.reconciliation?.qrObservations?.size)
    }

    @Test
    fun closeShiftClearsShiftSetsClosedBannerAndNotifiesListener() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftWithQr() }
        h.store.refresh()
        h.observed.clear()

        val detail = ClosedShiftDetail(
            id = "sh-1",
            openingFloatVnd = 1_000_000L,
            expectedCashVnd = 1_500_000L,
            observedCashVnd = 1_500_000L,
            hasDiscrepancy = false,
        )
        h.api.onCloseShift = { _, _, _, _, _, _, _ -> detail }

        val result = h.store.closeShift(
            CloseShiftIntent(
                shiftId = "sh-1",
                finalCashCountId = "cc-1",
                finalQrObservationId = "qr-1",
                discrepancies = emptyList(),
            ),
        )

        assertEquals(ShiftOutcome.Approved(detail), result)
        assertNull(h.store.state.value.shift)
        assertEquals(detail, h.store.state.value.lastClosedShift)
        assertTrue(h.store.state.value.closedBannerVisible)
        assertEquals(listOf<CurrentShift?>(null), h.observed)

        h.store.dismissClosedBanner()
        assertFalse(h.store.state.value.closedBannerVisible)
        assertEquals(detail, h.store.state.value.lastClosedShift)
    }

    @Test
    fun closeShiftStaleReconciliationRefreshesShiftBeforeReturningFailure() = runTest {
        val h = ShiftHarness(scope = backgroundScope, fixedId = "req-close-stale")
        val initial = closingShiftWithQr()
        val refreshed = closingShiftModel(
            cashCounts = listOf(
                CashCountAttempt(id = "cc-1", sequence = 1, countedCashVnd = 1_500_000L),
                CashCountAttempt(id = "cc-2", sequence = 2, countedCashVnd = 1_520_000L),
            ),
            qrObservations = listOf(sampleQrAttempt),
        )
        h.api.onCurrentShift = { initial }
        h.store.refresh()
        h.observed.clear()

        val staleError = PosApiException(409, "SHIFT_RECONCILIATION_STALE", "stale")
        h.api.onCloseShift = { _, _, _, _, _, _, _ -> throw staleError }
        h.api.onCurrentShift = { refreshed }

        val result = h.store.closeShift(
            CloseShiftIntent(
                shiftId = "sh-1",
                finalCashCountId = "cc-1",
                finalQrObservationId = "qr-1",
                discrepancies = listOf(ShiftDiscrepancyInput("CASH", "UNEXPLAINED")),
            ),
            approverLoginCode = "QL01",
            managerPin = "1234",
        )

        assertEquals(
            ShiftOutcome.Rejected(R.string.error_shift_reconciliation_stale),
            result,
        )
        assertEquals(refreshed, h.store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(refreshed), h.observed)
        assertEquals(
            listOf("currentShift", "closeShift sh-1 cc-1 qr-1 req-close-stale", "currentShift"),
            h.api.calls,
        )
    }

    @Test
    fun closeShiftAlreadyClosedRefreshesShiftBeforeReturningFailure() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftWithQr() }
        h.store.refresh()
        h.observed.clear()

        val closedError = PosApiException(409, "SALES_SHIFT_ALREADY_CLOSED", "already closed")
        h.api.onCloseShift = { _, _, _, _, _, _, _ -> throw closedError }
        h.api.onCurrentShift = { null }

        val result = h.store.closeShift(
            CloseShiftIntent(
                shiftId = "sh-1",
                finalCashCountId = "cc-1",
                finalQrObservationId = "qr-1",
                discrepancies = emptyList(),
            ),
        )

        assertEquals(
            ShiftOutcome.Rejected(R.string.error_sales_shift_already_closed),
            result,
        )
        assertNull(h.store.state.value.shift)
        assertEquals(listOf<CurrentShift?>(null), h.observed)
    }

    @Test
    fun resetClearsAllStateAndIgnoresStaleInFlightRefresh() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        h.api.onRecordCashMovement = { _, _, _, _, _, _, _, _ -> payInResult(amountVnd = 50_000L) }
        h.store.recordCashMovement(
            cashMovementIntent(amountVnd = 50_000L),
            "1234",
        )
        h.observed.clear()

        // Start a slow refresh, then call reset() before it finishes.
        val readStarted = CompletableDeferred<Unit>()
        val releaseRead = CompletableDeferred<Unit>()
        h.api.onCurrentShift = {
            readStarted.complete(Unit)
            releaseRead.await()
            openShiftModel("sh-stale")
        }

        val refreshJob = launch { h.store.refresh() }
        readStarted.await()

        h.store.reset()
        assertEquals(ShiftState(), h.store.state.value)

        releaseRead.complete(Unit)
        refreshJob.join()

        // Stale refresh must be discarded completely.
        assertEquals(ShiftState(), h.store.state.value)
        assertTrue(h.observed.isEmpty())
    }

    @Test
    fun staleRefreshDoesNotOverwriteCommandAndDeferredRefreshRunsAfterCommand() = runTest {
        val h = ShiftHarness(scope = backgroundScope)

        val readStarted = CompletableDeferred<Unit>()
        val releaseRead = CompletableDeferred<Unit>()
        val openedShift = openShiftModel("sh-fresh")
        var currentShiftCalls = 0

        h.api.onCurrentShift = {
            currentShiftCalls += 1
            if (currentShiftCalls == 1) {
                readStarted.complete(Unit)
                releaseRead.await()
                null // stale pre-command response
            } else {
                openedShift
            }
        }
        h.api.onOpenShift = { _, _ ->
            SalesShiftOpened(
                id = "sh-fresh",
                state = "OPEN",
                openedAt = "2026-12-28T06:00:00Z",
                opener = sampleOpener,
                openingFloatVnd = 500_000L,
            )
        }

        val staleRefresh = launch { h.store.refresh() }
        readStarted.await()

        val openRes = h.store.openShift(OpenShiftIntent(500_000L))
        assertTrue(openRes is ShiftOutcome.Approved)
        assertEquals(openedShift, h.store.state.value.shift)

        releaseRead.complete(Unit)
        staleRefresh.join()

        assertEquals(2, currentShiftCalls)
        assertEquals(openedShift, h.store.state.value.shift)

        // Now verify a refresh arriving while a command is in flight is deferred until after command completes.
        val cmdStarted = CompletableDeferred<Unit>()
        val releaseCmd = CompletableDeferred<Unit>()
        val closingShift = closingShiftModel("sh-fresh")
        h.api.onStartReconciliation = { _, _, _ ->
            cmdStarted.complete(Unit)
            releaseCmd.await()
            closingShift
        }
        h.api.onCurrentShift = {
            currentShiftCalls += 1
            closingShift
        }

        val cmdJob = async { h.store.startReconciliation(StartReconciliationIntent("sh-fresh", 1_500_000L)) }
        cmdStarted.await()
        assertTrue(h.store.state.value.busy)

        // Arrives during command -> must defer instead of calling currentShift immediately.
        h.store.refresh()
        assertEquals(2, currentShiftCalls)

        releaseCmd.complete(Unit)
        assertTrue(cmdJob.await() is ShiftOutcome.Approved)
        assertFalse(h.store.state.value.busy)
        assertEquals(3, currentShiftCalls)
        assertEquals(closingShift, h.store.state.value.shift)
    }

    @Test
    fun secondCommandWhileBusyIsRejectedWithoutCallingApi() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        h.api.onOpenShift = { _, _ ->
            started.complete(Unit)
            release.await()
            SalesShiftOpened(id = "sh-1", state = "OPEN")
        }

        val first = async { h.store.openShift(OpenShiftIntent(500_000L)) }
        started.await()
        assertTrue(h.store.state.value.busy)

        val second = h.store.openShift(OpenShiftIntent(500_000L))
        assertEquals(ShiftOutcome.Rejected(R.string.error_conflict), second)
        assertEquals(listOf("openShift 500000 req-1"), h.api.calls)

        release.complete(Unit)
        assertTrue(first.await() is ShiftOutcome.Approved)
        assertFalse(h.store.state.value.busy)
    }

    @Test
    fun subsequentRefreshFailureAfterLoadedKeepsExistingShiftAndLoaded() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val open = openShiftModel()
        h.api.onCurrentShift = { open }
        h.store.refresh()

        h.api.onCurrentShift = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        h.store.refresh()

        assertTrue(h.store.state.value.loaded)
        assertNull(h.store.state.value.loadError)
        assertEquals(open, h.store.state.value.shift)
    }

    @Test
    fun callerCancellationDoesNotCancelShiftCommandAndReleasesBusyWhenItFinishes() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        h.api.onOpenShift = { _, _ ->
            started.complete(Unit)
            release.await()
            SalesShiftOpened(id = "sh-1", state = "OPEN")
        }

        val job = launch { h.store.openShift(OpenShiftIntent(500_000L)) }
        started.await()
        assertTrue(h.store.state.value.busy)

        job.cancel()
        job.join()

        // Caller cancellation did not cancel the app-scope command.
        assertTrue(h.store.state.value.busy)
        assertEquals(ShiftOutcome.Rejected(R.string.error_conflict), h.store.openShift(OpenShiftIntent(500_000L)))

        release.complete(Unit)
        runCurrent()

        assertFalse(h.store.state.value.busy)
        assertEquals("sh-1", h.store.state.value.shift?.id)

        h.api.onOpenShift = { _, _ -> SalesShiftOpened(id = "sh-2", state = "OPEN") }
        val next = h.store.openShift(OpenShiftIntent(500_000L))
        assertTrue(next is ShiftOutcome.Approved)
        assertEquals("sh-2", h.store.state.value.shift?.id)
    }

    @Test
    fun callerCancellationDoesNotCancelCashMovementWrite() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        h.api.onRecordCashMovement = { shiftId, _, amountVnd, reason, _, _, _, _ ->
            started.complete(Unit)
            release.await()
            CashMovementResult(CashMovement("cm-1", shiftId, "PAY_IN", amountVnd, reason))
        }

        val job = launch {
            h.store.recordCashMovement(cashMovementIntent(amountVnd = 50_000L), "1234")
        }
        started.await()
        assertTrue(h.store.state.value.busy)
        job.cancel()
        job.join()

        assertTrue(h.store.state.value.busy)
        release.complete(Unit)
        runCurrent()
        assertFalse(h.store.state.value.busy)
        assertEquals(R.string.shift_pay_in_recorded, h.store.state.value.notice)
    }

    @Test
    fun callerCancellationDoesNotCancelStartReconciliationWrite() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val closing = closingShiftModel()
        h.api.onStartReconciliation = { _, _, _ ->
            started.complete(Unit)
            release.await()
            closing
        }

        val job = launch { h.store.startReconciliation(StartReconciliationIntent("sh-1", 1_500_000L)) }
        started.await()
        job.cancel()
        job.join()

        assertTrue(h.store.state.value.busy)
        release.complete(Unit)
        runCurrent()
        assertFalse(h.store.state.value.busy)
        assertEquals(closing, h.store.state.value.shift)
    }

    @Test
    fun callerCancellationDoesNotCancelCashCountWrite() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftModel() }
        h.store.refresh()
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val attempt = CashCountAttempt("cc-2", 2, 1_490_000L)
        h.api.onRecordCashCount = { _, _, _ ->
            started.complete(Unit)
            release.await()
            CashCountResult(attempt, ReconciliationPreview())
        }

        val job = launch { h.store.recordCashCount(CashCountIntent("sh-1", 1_490_000L)) }
        started.await()
        job.cancel()
        job.join()

        assertTrue(h.store.state.value.busy)
        release.complete(Unit)
        runCurrent()
        assertFalse(h.store.state.value.busy)
        assertEquals(
            listOf("cc-1", "cc-2"),
            h.store.state.value.shift?.reconciliation?.cashCounts?.map { it.id },
        )
    }

    @Test
    fun callerCancellationDoesNotCancelQrObservationWrite() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftModel() }
        h.store.refresh()
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val attempt = QrObservationAttempt("qr-1", 1, 300_000L, 0L)
        h.api.onRecordQrObservation = { _, _, _, _ ->
            started.complete(Unit)
            release.await()
            QrObservationResult(attempt, ReconciliationPreview())
        }

        val job = launch { h.store.recordQrObservation(QrObservationIntent("sh-1", 300_000L, 0L)) }
        started.await()
        job.cancel()
        job.join()

        assertTrue(h.store.state.value.busy)
        release.complete(Unit)
        runCurrent()
        assertFalse(h.store.state.value.busy)
        assertEquals(listOf(attempt), h.store.state.value.shift?.reconciliation?.qrObservations)
    }

    @Test
    fun callerCancellationDoesNotCancelCloseShiftWrite() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftWithQr() }
        h.store.refresh()
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val detail = ClosedShiftDetail(id = "sh-1")
        h.api.onCloseShift = { _, _, _, _, _, _, _ ->
            started.complete(Unit)
            release.await()
            detail
        }

        val job = launch {
            h.store.closeShift(
                CloseShiftIntent("sh-1", "cc-1", "qr-1", emptyList()),
            )
        }
        started.await()
        job.cancel()
        job.join()

        assertTrue(h.store.state.value.busy)
        release.complete(Unit)
        runCurrent()
        assertFalse(h.store.state.value.busy)
        assertEquals(detail, h.store.state.value.lastClosedShift)
    }

    @Test
    fun openShiftReusesRequestIdOnUnknownFailureAndMintsFreshAfter4xxOrSuccess() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val ids = mutableListOf<String>()
        var attempts = 0
        h.api.onOpenShift = { _, reqId ->
            ids += reqId
            attempts += 1
            when (attempts) {
                1 -> throw PosApiException(null, "NETWORK_ERROR", "timeout")
                2 -> throw PosApiException(409, "CONFLICT", "rejected")
                else -> SalesShiftOpened(id = "sh-$attempts", state = "OPEN")
            }
        }

        assertEquals(
            ShiftOutcome.OutcomeUnknown(R.string.shift_unknown_outcome),
            h.store.openShift(OpenShiftIntent(500_000L)),
        )
        assertEquals(
            ShiftOutcome.Rejected(R.string.error_conflict),
            h.store.openShift(OpenShiftIntent(500_000L)),
        )
        assertEquals(ids[0], ids[1])

        assertTrue(h.store.openShift(OpenShiftIntent(500_000L)) is ShiftOutcome.Approved)
        assertNotEquals(ids[1], ids[2])

        assertTrue(h.store.openShift(OpenShiftIntent(500_000L)) is ShiftOutcome.Approved)
        assertNotEquals(ids[2], ids[3])
    }

    @Test
    fun outcomeUnknownPreservesRequestIdOnGatewayTimeoutForCashMovement() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        val ids = mutableListOf<String>()
        var attempts = 0
        h.api.onRecordCashMovement = { shiftId, _, amountVnd, reason, _, _, _, reqId ->
            ids += reqId
            attempts += 1
            when (attempts) {
                1 -> throw PosApiException(504, "GATEWAY_TIMEOUT", "timeout")
                2 -> throw PosApiException(403, ServerErrorCodes.FORBIDDEN, "forbidden")
                else -> CashMovementResult(CashMovement("cm-1", shiftId, "PAY_IN", amountVnd, reason))
            }
        }

        assertEquals(
            ShiftOutcome.OutcomeUnknown(R.string.shift_unknown_outcome),
            h.store.recordCashMovement(cashMovementIntent(amountVnd = 50_000L), "1234"),
        )
        assertEquals(
            ShiftOutcome.Rejected(R.string.error_forbidden),
            h.store.recordCashMovement(cashMovementIntent(amountVnd = 50_000L), "1234"),
        )
        assertEquals(ids[0], ids[1])

        assertTrue(
            h.store.recordCashMovement(cashMovementIntent(amountVnd = 50_000L), "1234") is ShiftOutcome.Approved,
        )
        assertNotEquals(ids[1], ids[2])
    }

    @Test
    fun recordCashMovementWrongManagerPinRetryReusesRequestIdAndReturnsRetryApproval() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        val requestIds = mutableListOf<String>()
        var attempts = 0
        h.api.onRecordCashMovement = { shiftId, method, amountVnd, reason, _, _, _, reqId ->
            requestIds += reqId
            attempts += 1
            if (attempts == 1) {
                throw PosApiException(403, ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE, "wrong pin")
            }
            CashMovementResult(CashMovement("cm-1", shiftId, method, amountVnd, reason))
        }
        val intent = cashMovementIntent()

        val first = h.store.recordCashMovement(intent, "0000")
        assertEquals(
            ShiftOutcome.RetryApproval(R.string.error_manager_approval_unavailable),
            first,
        )
        val second = h.store.recordCashMovement(intent, "1234")
        assertTrue(second is ShiftOutcome.Approved)
        assertEquals(2, requestIds.size)
        assertEquals(requestIds[0], requestIds[1])
        assertEquals(R.string.shift_pay_in_recorded, h.store.state.value.notice)
    }

    @Test
    fun closeShiftWrongManagerPinRetryReusesRequestIdAndReturnsRetryApproval() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftWithQr() }
        h.store.refresh()
        val requestIds = mutableListOf<String>()
        var attempts = 0
        val detail = ClosedShiftDetail(id = "sh-1", openingFloatVnd = 1_000_000L)
        h.api.onCloseShift = { _, _, _, _, _, _, reqId ->
            requestIds += reqId
            attempts += 1
            if (attempts == 1) {
                throw PosApiException(403, ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE, "wrong pin")
            }
            detail
        }
        val intent = CloseShiftIntent(
            shiftId = "sh-1",
            finalCashCountId = "cc-1",
            finalQrObservationId = "qr-1",
            discrepancies = listOf(ShiftDiscrepancyInput("CASH", "UNEXPLAINED")),
        )

        assertEquals(
            ShiftOutcome.RetryApproval(R.string.error_manager_approval_unavailable),
            h.store.closeShift(intent, "QL01", "0000"),
        )
        assertEquals(ShiftOutcome.Approved(detail), h.store.closeShift(intent, "QL01", "1234"))
        assertEquals(2, requestIds.size)
        assertEquals(requestIds[0], requestIds[1])
        assertEquals(detail, h.store.state.value.lastClosedShift)
    }

    @Test
    fun closeShiftRejectsStaleReconciliationSnapshotWithoutCallingApi() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { closingShiftWithQr() }
        h.store.refresh()
        val snapshot = CloseShiftIntent(
            shiftId = "sh-1",
            finalCashCountId = "cc-1",
            finalQrObservationId = "qr-1",
            discrepancies = listOf(ShiftDiscrepancyInput("CASH", "UNEXPLAINED")),
        )

        val refreshed = closingShiftModel(
            cashCounts = listOf(
                CashCountAttempt(id = "cc-1", sequence = 1, countedCashVnd = 1_500_000L),
                CashCountAttempt(id = "cc-2", sequence = 2, countedCashVnd = 1_520_000L),
            ),
            qrObservations = listOf(
                QrObservationAttempt(id = "qr-1", sequence = 1, observedReceivedVnd = 0L, observedRefundedVnd = 0L),
                QrObservationAttempt(id = "qr-2", sequence = 2, observedReceivedVnd = 0L, observedRefundedVnd = 0L),
            ),
        )
        h.api.onCurrentShift = { refreshed }
        h.store.refresh()

        val outcome = h.store.closeShift(snapshot, "QL01", "1234")

        assertEquals(ShiftOutcome.Rejected(R.string.error_shift_reconciliation_stale), outcome)
        assertFalse(h.api.calls.any { it.startsWith("closeShift") })
        assertEquals(refreshed, h.store.state.value.shift)
    }

    @Test
    fun cashMovementRefreshesDetailWhenBlindCountOffAndSkipsWhenOn() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        h.api.onShiftDetail = { id -> sampleDetail(id) }
        h.api.onRecordCashMovement = { _, _, _, _, _, _, _, _ -> payInResult(amountVnd = 50_000L) }
        h.enableLiveDetail()

        val outcome = h.store.recordCashMovement(cashMovementIntent(amountVnd = 50_000L), "1234")
        assertTrue(outcome is ShiftOutcome.Approved)
        runCurrent()

        assertEquals("sh-1", h.detail.state.value.shiftId)
        assertEquals(1_500_000L, h.detail.state.value.detail?.drawer?.expectedCashVnd)
        assertEquals(1, h.api.calls.count { it == "shiftDetail sh-1" })

        // Blind count turns on: the next write clears cached detail and makes no detail read.
        h.api.onFeatures = { mapOf("blind_shift_count" to true) }
        h.features.refresh()
        val second = h.store.recordCashMovement(cashMovementIntent(amountVnd = 50_000L), "1234")
        assertTrue(second is ShiftOutcome.Approved)
        runCurrent()

        assertNull(h.detail.state.value.shiftId)
        assertNull(h.detail.state.value.detail)
        assertEquals(1, h.api.calls.count { it == "shiftDetail sh-1" })

        // Fail-closed default (features unloaded) never reads detail either.
        val blind = ShiftHarness(scope = backgroundScope)
        blind.api.onCurrentShift = { openShiftModel() }
        blind.store.refresh()
        blind.api.onShiftDetail = { id -> sampleDetail(id) }
        blind.api.onRecordCashMovement = { _, _, _, _, _, _, _, _ -> payInResult() }
        assertTrue(
            blind.store.recordCashMovement(cashMovementIntent(), "1234") is ShiftOutcome.Approved,
        )
        runCurrent()
        assertNull(blind.detail.state.value.shiftId)
        assertFalse(blind.api.calls.any { it.startsWith("shiftDetail") })
    }

    @Test
    fun refreshDetailRespectsBlindAndOpenShiftGates() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        h.api.onShiftDetail = { id -> sampleDetail(id) }
        h.enableLiveDetail()

        h.store.refreshDetail("sh-1")
        runCurrent()
        assertEquals("sh-1", h.detail.state.value.shiftId)
        assertEquals(1, h.api.calls.count { it == "shiftDetail sh-1" })

        // A different shift id is never fetched and the trailing detail is cleared.
        h.store.refreshDetail("sh-other")
        runCurrent()
        assertNull(h.detail.state.value.shiftId)
        assertEquals(1, h.api.calls.count { it == "shiftDetail sh-1" })

        // CLOSING shift: refresh() clears detail and refreshDetail does not fetch.
        val closing = closingShiftWithQr()
        h.api.onCurrentShift = { closing }
        h.store.refresh()
        assertNull(h.detail.state.value.shiftId)
        h.store.refreshDetail("sh-1")
        runCurrent()
        assertNull(h.detail.state.value.shiftId)
        assertEquals(1, h.api.calls.count { it == "shiftDetail sh-1" })

        // Blind count on: never fetches (features state already observed by refreshDetail).
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        h.store.refreshDetail("sh-1")
        runCurrent()
        assertEquals("sh-1", h.detail.state.value.shiftId)
        h.api.onFeatures = { mapOf("blind_shift_count" to true) }
        h.features.refresh()
        h.store.refreshDetail("sh-1")
        runCurrent()
        assertNull(h.detail.state.value.shiftId)
        assertEquals(2, h.api.calls.count { it == "shiftDetail sh-1" })
    }

    @Test
    fun startReconciliationAndCloseAndResetClearShiftDetailStore() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        h.api.onCurrentShift = { openShiftModel() }
        h.store.refresh()
        h.api.onShiftDetail = { id -> sampleDetail(id) }
        h.enableLiveDetail()
        h.store.refreshDetail("sh-1")
        runCurrent()
        assertEquals("sh-1", h.detail.state.value.shiftId)

        val closing = closingShiftWithQr()
        h.api.onStartReconciliation = { _, _, _ -> closing }
        assertTrue(
            h.store.startReconciliation(StartReconciliationIntent("sh-1", 1_500_000L)) is ShiftOutcome.Approved,
        )
        assertNull(h.detail.state.value.shiftId)

        // Seed a cached detail while CLOSING, then close: close success clears it.
        h.detail.refresh("sh-1")
        assertEquals("sh-1", h.detail.state.value.shiftId)
        val detail = ClosedShiftDetail(id = "sh-1")
        h.api.onCloseShift = { _, _, _, _, _, _, _ -> detail }
        assertTrue(
            h.store.closeShift(CloseShiftIntent("sh-1", "cc-1", "qr-1", emptyList())) is ShiftOutcome.Approved,
        )
        assertNull(h.detail.state.value.shiftId)

        // reset() clears the detail store too.
        h.detail.refresh("sh-reset")
        assertEquals("sh-reset", h.detail.state.value.shiftId)
        h.store.reset()
        assertNull(h.detail.state.value.shiftId)
        assertNull(h.detail.state.value.detail)
    }

    @Test
    fun resetClearsPendingShiftRequestIds() = runTest {
        val h = ShiftHarness(scope = backgroundScope)
        val ids = mutableListOf<String>()
        var attempts = 0
        h.api.onOpenShift = { _, reqId ->
            ids += reqId
            attempts += 1
            if (attempts == 1) {
                throw PosApiException(null, "NETWORK_ERROR", "timeout")
            }
            SalesShiftOpened(id = "sh-1", state = "OPEN")
        }

        assertTrue(h.store.openShift(OpenShiftIntent(500_000L)) is ShiftOutcome.Failure)
        h.store.reset()
        assertTrue(h.store.openShift(OpenShiftIntent(500_000L)) is ShiftOutcome.Approved)
        assertEquals(2, ids.size)
        assertNotEquals(ids[0], ids[1])
    }

    @Test
    fun deferredRefreshAfterResetIsDroppedWhenOldCommandFinishes() = runTest {
        val h = ShiftHarness(scope = backgroundScope)

        val cmdStarted = CompletableDeferred<Unit>()
        val releaseCmd = CompletableDeferred<Unit>()
        h.api.onOpenShift = { _, _ ->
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

        val oldCmdJob = async { h.store.openShift(OpenShiftIntent(500_000L)) }
        cmdStarted.await()
        assertTrue(h.store.state.value.busy)

        // Reset advances epoch and clears pre-reset state while the old command is still unwinding.
        h.store.reset()
        assertEquals(ShiftState(), h.store.state.value)

        // Post-reset refresh arrives before the old command finishes -> gets deferred.
        val postResetShift = openShiftModel("sh-new-epoch")
        var refreshCalls = 0
        h.api.onCurrentShift = {
            refreshCalls += 1
            postResetShift
        }
        h.store.refresh()
        assertEquals(0, refreshCalls)

        // Once the old command finishes, its stale result and deferred refresh are discarded:
        // the reset epoch guard prevents repopulating state after sign-out.
        releaseCmd.complete(Unit)
        assertTrue(oldCmdJob.await() is ShiftOutcome.Approved)
        assertFalse(h.store.state.value.busy)
        assertEquals(0, refreshCalls)
        assertEquals(ShiftState(), h.store.state.value)
        assertTrue(h.observed.isEmpty())
    }
}
