package com.laffy.openpos.feature.checkout

import com.laffy.openpos.R
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.Payment
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.CheckoutIds
import com.laffy.openpos.feature.sales.rules.PayPayload
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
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

private class FakeCheckoutPrefs(
    override var serverUrl: String? = "http://192.168.1.10:8080",
    override var token: String? = "tok-1",
    override var lastLoginCode: String? = "TH01",
    override var activeSessionId: String? = "s-1",
) : AppPrefs

private fun draftingSession(
    id: String = "s-1",
    totalVnd: Long = 166_000L,
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = "TAKEAWAY",
    state = "ACTIVE",
    draft = Draft(
        id = "d-1",
        state = "EDITABLE",
        items = listOf(
            DraftItem(
                id = "line-1",
                menuItemId = "item-1",
                name = "Cà phê sữa đá",
                priceVnd = totalVnd,
                quantity = 1,
            ),
        ),
        estimate = Estimate(draftSubtotalVnd = totalVnd, addedChargeVnd = totalVnd),
    ),
)

private fun awaitingPaymentSession(
    id: String = "s-1",
    checkId: String = "c-1",
    balanceVnd: Long = 166_000L,
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = "TAKEAWAY",
    state = "ACTIVE",
    draft = Draft(id = "d-1", state = "COMMITTED"),
    checks = listOf(
        Check(
            id = checkId,
            state = "OPEN",
            balanceVnd = balanceVnd,
            chargeVnd = balanceVnd,
            allocations = listOf(Allocation(id = "a-1", name = "Cà phê sữa đá", allocatedQuantity = 1, submitted = false)),
        ),
    ),
)

private fun settledAwaitingSubmitSession(
    id: String = "s-1",
    checkId: String = "c-1",
    appliedVnd: Long = 166_000L,
    tenderedVnd: Long? = 200_000L,
    changeDueVnd: Long? = 34_000L,
    withPayment: Boolean = true,
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = "TAKEAWAY",
    state = "ACTIVE",
    draft = Draft(id = "d-1", state = "COMMITTED"),
    checks = listOf(
        Check(
            id = checkId,
            state = "SETTLED",
            balanceVnd = 0L,
            chargeVnd = appliedVnd,
            effectiveReceivedVnd = appliedVnd,
            allocations = listOf(Allocation(id = "a-1", name = "Cà phê sữa đá", allocatedQuantity = 1, submitted = false)),
            payments = if (withPayment) {
                listOf(
                    Payment(
                        id = "p-1",
                        method = "CASH",
                        receivedAt = "2026-12-28T07:00:00Z",
                        appliedAmountVnd = appliedVnd,
                        cashTenderedVnd = tenderedVnd,
                        changeDueVnd = changeDueVnd,
                    ),
                )
            } else {
                emptyList()
            },
        ),
    ),
)

private fun submittedSession(
    id: String = "s-1",
    checkId: String = "c-1",
    appliedVnd: Long = 166_000L,
    tenderedVnd: Long? = 200_000L,
    changeDueVnd: Long? = 34_000L,
    withPayment: Boolean = true,
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = "TAKEAWAY",
    state = "ACTIVE",
    draft = Draft(id = "d-1", state = "COMMITTED"),
    checks = listOf(
        Check(
            id = checkId,
            state = "SETTLED",
            balanceVnd = 0L,
            chargeVnd = appliedVnd,
            effectiveReceivedVnd = appliedVnd,
            allocations = listOf(Allocation(id = "a-1", name = "Cà phê sữa đá", allocatedQuantity = 1, submitted = true)),
            payments = if (withPayment) {
                listOf(
                    Payment(
                        id = "p-1",
                        method = "CASH",
                        receivedAt = "2026-12-28T07:00:00Z",
                        appliedAmountVnd = appliedVnd,
                        cashTenderedVnd = tenderedVnd,
                        changeDueVnd = changeDueVnd,
                    ),
                )
            } else {
                emptyList()
            },
        ),
    ),
)

@OptIn(ExperimentalCoroutinesApi::class)
class CheckoutControllerTest {
    private fun idSequence(): () -> String {
        var n = 0
        return { "id-${++n}" }
    }

    private suspend fun setupReadyStore(
        scope: kotlinx.coroutines.CoroutineScope,
        initialSession: ServiceSession?,
        api: FakePosApi = FakePosApi(),
        prefs: FakeCheckoutPrefs = FakeCheckoutPrefs(activeSessionId = initialSession?.id),
    ): Triple<FakePosApi, SaleStore, CheckoutController> {
        api.onCurrentShift = { com.laffy.openpos.core.network.CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }
        api.onSessions = { listOfNotNull(initialSession) }
        if (initialSession != null) {
            api.onSession = { initialSession }
        }
        val mint = idSequence()
        val store = SaleStore(api = { api }, prefs = prefs, scope = scope, newId = mint)
        store.refresh()
        api.calls.clear()
        val ids = CheckoutIds(mint)
        val controller = CheckoutController(store = store, ids = ids, scope = scope)
        return Triple(api, store, controller)
    }

    @Test
    fun paysAndSubmits() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 166_000L))
        api.onCommit = { _, _ -> awaitingPaymentSession(balanceVnd = 166_000L) }
        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        assertEquals(
            CheckoutState.Collecting(166_000L, 0L, working = false, outcomeUnknown = false, message = null),
            controller.state.value,
        )
        controller.setTender(200_000L)
        controller.confirm()

        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
        assertEquals(3, api.calls.size)
        assertTrue(api.calls[0].startsWith("commit s-1 "))
        assertTrue(api.calls[1].startsWith("payCash c-1 166000 200000 "))
        assertTrue(api.calls[2].startsWith("submit s-1 "))
    }

    @Test
    fun changeComesFromTheServer() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        api.onPayCash = { _, _, _, _ ->
            // Server says change is 34_000 even though tender 250_000 - 166_000 = 84_000 locally
            settledAwaitingSubmitSession(appliedVnd = 166_000L, tenderedVnd = 250_000L, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession(appliedVnd = 166_000L, tenderedVnd = 250_000L, changeDueVnd = 34_000L) }

        controller.open()
        controller.setTender(250_000L)
        controller.confirm()

        val paid = controller.state.value as CheckoutState.Paid
        assertEquals(34_000L, paid.changeVnd)
        assertEquals(SubmitStatus.SENT, paid.submit)
    }

    @Test
    fun changedBalanceStopsBeforePaying() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 166_000L))
        api.onCommit = { _, _ -> awaitingPaymentSession(balanceVnd = 170_000L) }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        assertEquals(1, api.calls.size)
        assertTrue(api.calls[0].startsWith("commit s-1 "))
        val state = controller.state.value as CheckoutState.Collecting
        assertEquals(170_000L, state.totalVnd)
        assertEquals(0L, state.tenderedVnd)
        assertFalse(state.working)
        assertFalse(state.outcomeUnknown)
        assertEquals(R.string.checkout_total_changed, state.message)
    }

    @Test
    fun zeroBillSkipsPayment() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 0L))
        api.onCommit = { _, _ -> settledAwaitingSubmitSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false) }
        api.onSubmit = { _, _ -> submittedSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false) }

        controller.open()
        controller.confirm()

        assertEquals(2, api.calls.size)
        assertTrue(api.calls[0].startsWith("commit s-1 "))
        assertTrue(api.calls[1].startsWith("submit s-1 "))
        assertEquals(
            CheckoutState.Paid(appliedVnd = 0L, changeVnd = 0L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun awaitingPaymentSkipsCommit() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        assertEquals(2, api.calls.size)
        assertTrue(api.calls[0].startsWith("payCash c-1 166000 200000 "))
        assertTrue(api.calls[1].startsWith("submit s-1 "))
    }

    @Test
    fun lostPayAnswerRetriesWithTheSameId() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 166_000L))
        val payIds = mutableListOf<String>()
        api.onCommit = { _, _ -> awaitingPaymentSession(balanceVnd = 166_000L) }
        api.onSession = { awaitingPaymentSession(balanceVnd = 166_000L) }
        api.onPayCash = { _, applied, tendered, reqId ->
            payIds += reqId
            if (payIds.size == 1) {
                throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
            }
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        val unknown = controller.state.value as CheckoutState.Collecting
        assertTrue(unknown.outcomeUnknown)
        assertFalse(unknown.working)
        assertEquals(R.string.checkout_unknown_outcome, unknown.message)

        controller.confirm()

        assertEquals(2, payIds.size)
        assertEquals(payIds[0], payIds[1])
        assertEquals(1, api.calls.count { it.startsWith("commit ") })
        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun lostPayAnswerThenPaidReadShowsResult() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        api.onPayCash = { _, _, _, _ ->
            throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
        }
        api.onSession = {
            settledAwaitingSubmitSession(appliedVnd = 166_000L, tenderedVnd = 200_000L, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        assertEquals(1, api.calls.count { it.startsWith("payCash ") })
        assertEquals(1, api.calls.count { it.startsWith("submit ") })
        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun unknownOutcomeFreezesTenderAndClose() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        api.onPayCash = { _, _, _, _ ->
            throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
        }
        api.onSession = { awaitingPaymentSession(balanceVnd = 166_000L) }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        controller.setTender(500_000L)
        controller.close()
        controller.nextCustomer()

        val state = controller.state.value as CheckoutState.Collecting
        assertTrue(state.outcomeUnknown)
        assertEquals(200_000L, state.tenderedVnd)
    }

    @Test
    fun refusedPayAllowsANewTender() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        val payIds = mutableListOf<String>()
        api.onSession = { awaitingPaymentSession(balanceVnd = 166_000L) }
        api.onPayCash = { _, applied, tendered, reqId ->
            payIds += reqId
            if (payIds.size == 1) {
                throw PosApiException(statusCode = 409, code = "INSUFFICIENT_CASH_TENDERED", message = "short")
            }
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(166_000L)
        controller.confirm()

        val refused = controller.state.value as CheckoutState.Collecting
        assertFalse(refused.working)
        assertFalse(refused.outcomeUnknown)
        assertEquals(R.string.error_insufficient_cash_tendered, refused.message)

        controller.setTender(200_000L)
        assertNull((controller.state.value as CheckoutState.Collecting).message)
        controller.confirm()

        assertEquals(2, payIds.size)
        assertNotEquals(payIds[0], payIds[1])
        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun doubleConfirmPaysOnce() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        val gate = CompletableDeferred<Unit>()
        api.onPayCash = { _, applied, tendered, _ ->
            gate.await()
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)

        val first = async { controller.confirm() }
        val second = async { controller.confirm() }
        runCurrent()
        gate.complete(Unit)
        awaitAll(first, second)

        assertEquals(1, api.calls.count { it.startsWith("payCash ") })
        assertEquals(1, api.calls.count { it.startsWith("submit ") })
    }

    @Test
    fun failedSubmitIsNotAFailedPayment() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        val submitIds = mutableListOf<String>()
        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, reqId ->
            submitIds += reqId
            if (submitIds.size == 1) {
                throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
            }
            submittedSession()
        }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        val failed = controller.state.value as CheckoutState.Paid
        assertEquals(166_000L, failed.appliedVnd)
        assertEquals(34_000L, failed.changeVnd)
        assertEquals(SubmitStatus.FAILED, failed.submit)
        assertEquals(R.string.error_internal_error, failed.submitError)

        controller.resubmit()

        assertEquals(2, submitIds.size)
        assertEquals(submitIds[0], submitIds[1])
        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun nothingToSubmitCountsAsSent() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ ->
            throw PosApiException(statusCode = 409, code = "NOTHING_TO_SUBMIT", message = "already submitted")
        }
        api.onSession = { submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun commitRefusalReturnsToTheOrder() = runTest {
        val (api, store, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 166_000L))
        api.onCommit = { _, _ ->
            throw PosApiException(statusCode = 409, code = "COMMIT_SIZE_UNAVAILABLE", message = "size gone")
        }
        api.onSession = { draftingSession(totalVnd = 166_000L) }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()

        assertEquals(CheckoutState.Closed, controller.state.value)
        assertEquals(R.string.error_commit_size_unavailable, store.state.value.notice)
        assertEquals(0, api.calls.count { it.startsWith("payCash ") })
    }

    @Test
    fun nextCustomerClearsPanelAndIds() = runTest {
        val api = FakePosApi()
        val prefs = FakeCheckoutPrefs(activeSessionId = "s-1")
        val initial = awaitingPaymentSession(balanceVnd = 166_000L)
        api.onCurrentShift = { com.laffy.openpos.core.network.CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSessions = { listOf(initial) }
        api.onSession = { initial }
        val mint = idSequence()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = mint)
        store.refresh()
        val ids = CheckoutIds(mint)
        val controller = CheckoutController(store = store, ids = ids, scope = backgroundScope)

        val oldCommit = ids.commitId()
        val oldSubmit = ids.submitId()

        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()
        assertTrue(controller.state.value is CheckoutState.Paid)

        controller.nextCustomer()

        assertEquals(CheckoutState.Closed, controller.state.value)
        assertNull(store.state.value.session)
        assertNull(prefs.activeSessionId)
        assertNotEquals(oldCommit, ids.commitId())
        assertNotEquals(oldSubmit, ids.submitId())
    }

    @Test
    fun laterRefreshShowingPaidRecoversFromUnknownOutcome() = runTest {
        val (api, store, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        api.onPayCash = { _, _, _, _ ->
            throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
        }
        api.onSession = { awaitingPaymentSession(balanceVnd = 166_000L) }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()
        assertTrue((controller.state.value as CheckoutState.Collecting).outcomeUnknown)

        // Later refresh sees the payment recorded
        store.applySession(settledAwaitingSubmitSession(appliedVnd = 166_000L, tenderedVnd = 200_000L, changeDueVnd = 34_000L))
        runCurrent()

        assertEquals(1, api.calls.count { it.startsWith("payCash ") })
        assertEquals(1, api.calls.count { it.startsWith("submit ") })
        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun amountDueChangeWhileCollectingUpdatesTotalAndClearsTender() = runTest {
        val (api, store, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 166_000L))

        controller.open()
        controller.setTender(200_000L)
        store.applySession(draftingSession(totalVnd = 180_000L))
        runCurrent()

        val state = controller.state.value as CheckoutState.Collecting
        assertEquals(180_000L, state.totalVnd)
        assertEquals(0L, state.tenderedVnd)
        assertEquals(R.string.checkout_total_changed, state.message)
    }

    @Test
    fun sessionChangeResetsIds() = runTest {
        val api = FakePosApi()
        val prefs = FakeCheckoutPrefs(activeSessionId = "s-1")
        val mint = idSequence()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = mint)
        val ids = CheckoutIds(mint)
        val s1 = draftingSession(id = "s-1", totalVnd = 166_000L)
        val s2 = draftingSession(id = "s-2", totalVnd = 50_000L)
        store.applySession(s1)
        val controller = CheckoutController(store = store, ids = ids, scope = backgroundScope)
        runCurrent()

        val oldPayId = ids.payId(PayPayload("c-1", 166_000L, 200_000L))
        prefs.activeSessionId = "s-2"
        store.applySession(s2)
        runCurrent()

        val newPayId = ids.payId(PayPayload("c-1", 166_000L, 200_000L))
        assertNotEquals(oldPayId, newPayId)
    }

    @Test
    fun resetClosesPaidAndClearsIds() = runTest {
        val (api, store, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()
        assertTrue(controller.state.value is CheckoutState.Paid)

        store.clearInMemoryState()
        controller.reset()

        assertEquals(CheckoutState.Closed, controller.state.value)
        controller.resubmit()
        assertEquals(1, api.calls.count { it.startsWith("submit ") })
    }

    @Test
    fun sessionChangeClosesPaidAndBlocksResubmitForOtherSession() = runTest {
        val api = FakePosApi()
        val prefs = FakeCheckoutPrefs(activeSessionId = "s-1")
        val initial = awaitingPaymentSession(id = "s-1", balanceVnd = 166_000L)
        api.onCurrentShift = { com.laffy.openpos.core.network.CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSessions = { listOf(initial) }
        api.onSession = { initial }
        val mint = idSequence()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = mint)
        store.refresh()
        api.calls.clear()
        val ids = CheckoutIds(mint)
        val controller = CheckoutController(store = store, ids = ids, scope = backgroundScope)

        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(id = "s-1", appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ ->
            throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "boom")
        }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()
        assertEquals(SubmitStatus.FAILED, (controller.state.value as CheckoutState.Paid).submit)

        // Switching active session closes the Paid dialog and must not allow resubmit on s-2
        val s2 = settledAwaitingSubmitSession(id = "s-2", appliedVnd = 50_000L, tenderedVnd = 50_000L, changeDueVnd = 0L)
        prefs.activeSessionId = "s-2"
        store.applySession(s2)
        runCurrent()

        assertEquals(CheckoutState.Closed, controller.state.value)
        controller.resubmit()
        assertEquals(0, api.calls.count { it.startsWith("submit s-2") })
    }

    @Test
    fun unknownOutcomeRetryWhenStoreBusyPreservesUnknownAndPayId() = runTest {
        val (api, store, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))
        val payIds = mutableListOf<String>()
        val busyGate = CompletableDeferred<Unit>()
        api.onSession = { awaitingPaymentSession(balanceVnd = 166_000L) }
        api.onPayCash = { _, applied, tendered, reqId ->
            payIds += reqId
            if (payIds.size == 1) {
                throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
            }
            settledAwaitingSubmitSession(appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 34_000L)
        }
        api.onSubmit = { _, _ -> submittedSession() }

        controller.open()
        controller.setTender(200_000L)
        controller.confirm()
        assertTrue((controller.state.value as CheckoutState.Collecting).outcomeUnknown)

        // Occupy SaleStore.command so retry's store.command returns null
        val blocker = async { store.command { busyGate.await() } }
        runCurrent()

        controller.confirm()
        val stillUnknown = controller.state.value as CheckoutState.Collecting
        assertTrue(stillUnknown.outcomeUnknown)
        assertFalse(stillUnknown.working)
        assertEquals(200_000L, stillUnknown.tenderedVnd)
        assertEquals(R.string.checkout_unknown_outcome, stillUnknown.message)

        // Tender editing and close remain frozen
        controller.setTender(500_000L)
        controller.close()
        assertEquals(200_000L, (controller.state.value as CheckoutState.Collecting).tenderedVnd)

        // Release blocker and retry -> sends the exact same payId
        busyGate.complete(Unit)
        blocker.await()
        controller.confirm()

        assertEquals(2, payIds.size)
        assertEquals(payIds[0], payIds[1])
        assertEquals(
            CheckoutState.Paid(appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
            controller.state.value,
        )
    }

    @Test
    fun externallySettledSessionWhileCollectingClosesDialog() = runTest {
        val (_, store, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 166_000L))

        controller.open()
        controller.setTender(200_000L)
        assertTrue(controller.state.value is CheckoutState.Collecting)

        // Another terminal settles the Check
        store.applySession(settledAwaitingSubmitSession(appliedVnd = 166_000L, tenderedVnd = 200_000L, changeDueVnd = 34_000L))
        runCurrent()

        assertEquals(CheckoutState.Closed, controller.state.value)
    }
}
