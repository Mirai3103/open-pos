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
import com.laffy.openpos.core.network.StoreProfile
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.core.network.VietQrBeneficiary
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.CheckoutIds
import com.laffy.openpos.feature.sales.rules.PayPayload
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.vietqr.PaymentQr
import com.laffy.openpos.feature.vietqr.buildVietQrPayload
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
import java.io.IOException

private class FakeCheckoutPrefs(
    override var serverUrl: String? = "http://192.168.1.10:8080",
    override var token: String? = "tok-1",
    override var lastLoginCode: String? = "TH01",
    override var activeSessionId: String? = "s-1",
) : AppPrefs

private val testBeneficiary = VietQrBeneficiary(
    bankBin = "970436",
    bankShortName = "VCB",
    accountNumber = "0123456789",
    accountName = "QUAN CA PHE",
)

private val testStoreProfile = StoreProfile(
    storeName = "Quán Cà Phê",
    vietqr = testBeneficiary,
)

private fun draftingSession(
    id: String = "s-1",
    totalVnd: Long = 166_000L,
    draftSubtotalVnd: Long = totalVnd,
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
                priceVnd = draftSubtotalVnd,
                quantity = 1,
            ),
        ),
        estimate = Estimate(draftSubtotalVnd = draftSubtotalVnd, addedChargeVnd = totalVnd),
    ),
)

private fun awaitingPaymentSession(
    id: String = "s-1",
    checkId: String = "c-1",
    balanceVnd: Long = 166_000L,
    serviceMode: String = "TAKEAWAY",
    transferReference: String? = "CF01",
    tables: List<SessionTable> = emptyList(),
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = serviceMode,
    state = "ACTIVE",
    tables = tables,
    draft = Draft(id = "d-1", state = "COMMITTED"),
    checks = listOf(
        Check(
            id = checkId,
            state = "OPEN",
            balanceVnd = balanceVnd,
            chargeVnd = balanceVnd,
            transferReference = transferReference,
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
    method: String = "CASH",
    serviceMode: String = "TAKEAWAY",
    tables: List<SessionTable> = emptyList(),
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = serviceMode,
    state = "ACTIVE",
    tables = tables,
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
                        method = method,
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
    method: String = "CASH",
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
                        method = method,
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
        storeProfile: StoreProfile? = testStoreProfile,
    ): Triple<FakePosApi, SaleStore, CheckoutController> {
        api.onCurrentShift = { com.laffy.openpos.core.network.CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }
        api.onSessions = { listOfNotNull(initialSession) }
        api.onStoreProfile = {
            storeProfile ?: throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "profile unavailable")
        }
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
            CheckoutState.Collecting(
                isDineIn = false,
                serviceNumber = "M01",
                tableLabel = null,
                method = PaymentMethod.CASH,
                isCommitted = false,
                totalVnd = 166_000L,
                tenderedVnd = 0L,
                qr = PaymentQr.NeedsCommit,
                working = false,
                outcomeUnknown = false,
                message = null,
            ),
            controller.state.value,
        )
        controller.setTender(200_000L)
        controller.confirm()

        assertEquals(
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 0L, changeVnd = 0L, submit = SubmitStatus.SENT, submitError = null),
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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

        val oldPayId = ids.payId(PayPayload(PaymentMethod.CASH, "c-1", 166_000L, 200_000L))
        prefs.activeSessionId = "s-2"
        store.applySession(s2)
        runCurrent()

        val newPayId = ids.payId(PayPayload(PaymentMethod.CASH, "c-1", 166_000L, 200_000L))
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
            CheckoutState.Paid(isDineIn = false, method = PaymentMethod.CASH, appliedVnd = 166_000L, changeVnd = 34_000L, submit = SubmitStatus.SENT, submitError = null),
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

    @Test
    fun paymentSnapshotStaleChecksIdAndBalance() {
        val snapshot = PaymentSnapshot(checkId = "c-1", balanceVnd = 45_000L)
        val same = Check(id = "c-1", state = "OPEN", balanceVnd = 45_000L)
        val changedBalance = Check(id = "c-1", state = "OPEN", balanceVnd = 60_000L)
        val changedId = Check(id = "c-2", state = "OPEN", balanceVnd = 45_000L)

        assertFalse(isPaymentSnapshotStale(null, null))
        assertFalse(isPaymentSnapshotStale(null, changedBalance))
        assertFalse(isPaymentSnapshotStale(snapshot, same))
        assertTrue(isPaymentSnapshotStale(snapshot, changedBalance))
        assertTrue(isPaymentSnapshotStale(snapshot, changedId))
        assertTrue(isPaymentSnapshotStale(snapshot, null))
    }

    @Test
    fun takeawayVietQrPreparesThenPaysAndSubmits() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 45_000L))
        api.onCommit = { _, _ ->
            awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45")
        }
        api.onPayManualQr = { _, applied, _ ->
            settledAwaitingSubmitSession(
                appliedVnd = applied,
                tenderedVnd = null,
                changeDueVnd = null,
                method = "MANUAL_QR",
            )
        }
        api.onSubmit = { _, _ ->
            submittedSession(
                appliedVnd = 45_000L,
                tenderedVnd = null,
                changeDueVnd = null,
                method = "MANUAL_QR",
            )
        }

        controller.open(PaymentMethod.MANUAL_QR)
        val opened = controller.state.value as CheckoutState.Collecting
        assertFalse(opened.isDineIn)
        assertFalse(opened.isCommitted)
        assertEquals(PaymentMethod.MANUAL_QR, opened.method)
        assertEquals(PaymentQr.NeedsCommit, opened.qr)

        controller.prepareQr()
        assertEquals(1, api.calls.size)
        assertTrue(api.calls[0].startsWith("commit s-1 "))
        val prepared = controller.state.value as CheckoutState.Collecting
        assertTrue(prepared.isCommitted)
        assertEquals(45_000L, prepared.totalVnd)
        val ready = prepared.qr as PaymentQr.Ready
        assertEquals("CF45", ready.reference)
        assertEquals(45_000L, ready.amountVnd)
        assertEquals(
            buildVietQrPayload(
                bin = testBeneficiary.bankBin,
                accountNumber = testBeneficiary.accountNumber,
                amountVnd = 45_000L,
                reference = "CF45",
            ),
            ready.payload,
        )

        controller.confirm()
        assertEquals(3, api.calls.size)
        assertEquals(1, api.calls.count { it.startsWith("commit ") })
        assertTrue(api.calls[1].startsWith("payManualQr c-1 45000 "))
        assertTrue(api.calls[2].startsWith("submit s-1 "))
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 45_000L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun takeawayVietQrPrepareZeroBillSkipsQrAndSubmits() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, draftingSession(totalVnd = 0L))
        api.onCommit = { _, _ ->
            settledAwaitingSubmitSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false)
        }
        api.onSubmit = { _, _ ->
            submittedSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false)
        }

        controller.open(PaymentMethod.MANUAL_QR)
        controller.prepareQr()

        assertEquals(2, api.calls.size)
        assertTrue(api.calls[0].startsWith("commit s-1 "))
        assertTrue(api.calls[1].startsWith("submit s-1 "))
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 0L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun takeawayVietQrUnknownOutcomeRetriesSameId() = runTest {
        val (api, _, controller) = setupReadyStore(
            backgroundScope,
            awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45"),
        )
        val qrIds = mutableListOf<String>()
        api.onSession = { awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45") }
        api.onPayManualQr = { _, applied, reqId ->
            qrIds += reqId
            if (qrIds.size == 1) {
                throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
            }
            settledAwaitingSubmitSession(
                appliedVnd = applied,
                tenderedVnd = null,
                changeDueVnd = null,
                method = "MANUAL_QR",
            )
        }
        api.onSubmit = { _, _ ->
            submittedSession(appliedVnd = 45_000L, tenderedVnd = null, changeDueVnd = null, method = "MANUAL_QR")
        }

        controller.open(PaymentMethod.MANUAL_QR)
        controller.confirm()

        val unknown = controller.state.value as CheckoutState.Collecting
        assertTrue(unknown.outcomeUnknown)
        assertEquals(R.string.checkout_unknown_outcome, unknown.message)
        controller.selectMethod(PaymentMethod.CASH)
        assertEquals(PaymentMethod.MANUAL_QR, (controller.state.value as CheckoutState.Collecting).method)

        controller.confirm()

        assertEquals(2, qrIds.size)
        assertEquals(qrIds[0], qrIds[1])
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 45_000L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun takeawayVietQrUnknownOutcomeRecoversOnBackgroundRefresh() = runTest {
        val (api, store, controller) = setupReadyStore(
            backgroundScope,
            awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45"),
        )
        api.onSession = { awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45") }
        api.onPayManualQr = { _, _, _ ->
            throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
        }
        api.onSubmit = { _, _ ->
            submittedSession(appliedVnd = 45_000L, tenderedVnd = null, changeDueVnd = null, method = "MANUAL_QR")
        }

        controller.open(PaymentMethod.MANUAL_QR)
        controller.confirm()
        assertTrue((controller.state.value as CheckoutState.Collecting).outcomeUnknown)

        store.applySession(
            settledAwaitingSubmitSession(
                appliedVnd = 45_000L,
                tenderedVnd = null,
                changeDueVnd = null,
                method = "MANUAL_QR",
            ),
        )
        runCurrent()

        assertEquals(1, api.calls.count { it.startsWith("payManualQr ") })
        assertEquals(1, api.calls.count { it.startsWith("submit ") })
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 45_000L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun switchingMethodOnCommittedCheckMintsFreshPayRequestId() = runTest {
        val (api, store, controller) = setupReadyStore(
            backgroundScope,
            awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45"),
        )
        val payIds = mutableListOf<String>()
        api.onSession = { awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45") }
        api.onPayCash = { _, _, _, reqId ->
            payIds += reqId
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "refused")
        }
        api.onPayManualQr = { _, applied, reqId ->
            payIds += reqId
            settledAwaitingSubmitSession(
                appliedVnd = applied,
                tenderedVnd = null,
                changeDueVnd = null,
                method = "MANUAL_QR",
            )
        }
        api.onSubmit = { _, _ ->
            submittedSession(appliedVnd = 45_000L, tenderedVnd = null, changeDueVnd = null, method = "MANUAL_QR")
        }

        controller.open(PaymentMethod.CASH)
        controller.setTender(50_000L)
        controller.confirm()
        assertFalse((controller.state.value as CheckoutState.Collecting).outcomeUnknown)

        controller.selectMethod(PaymentMethod.MANUAL_QR)
        assertEquals(PaymentMethod.MANUAL_QR, store.state.value.preferredPaymentMethod)
        controller.confirm()

        assertEquals(2, payIds.size)
        assertNotEquals(payIds[0], payIds[1])
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 45_000L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun dineInCashPaysWithoutCommitOrSubmit() = runTest {
        val tables = listOf(SessionTable(id = "t-1", name = "Bàn 3"))
        val session = awaitingPaymentSession(
            balanceVnd = 75_000L,
            serviceMode = "DINE_IN",
            transferReference = "B03",
            tables = tables,
        )
        val (api, _, controller) = setupReadyStore(backgroundScope, session)
        api.onPayCash = { _, applied, tendered, _ ->
            settledAwaitingSubmitSession(
                appliedVnd = applied,
                tenderedVnd = tendered,
                changeDueVnd = 25_000L,
                serviceMode = "DINE_IN",
                tables = tables,
            )
        }

        controller.open(PaymentMethod.CASH)
        val opened = controller.state.value as CheckoutState.Collecting
        assertTrue(opened.isDineIn)
        assertEquals("Bàn 3", opened.tableLabel)
        assertTrue(opened.isCommitted)
        assertEquals(75_000L, opened.totalVnd)

        controller.setTender(100_000L)
        controller.confirm()

        assertEquals(1, api.calls.size)
        assertTrue(api.calls[0].startsWith("payCash c-1 75000 100000 "))
        assertEquals(
            CheckoutState.Paid(
                isDineIn = true,
                method = PaymentMethod.CASH,
                appliedVnd = 75_000L,
                changeVnd = 25_000L,
                submit = null,
                submitError = null,
            ),
            controller.state.value,
        )
        controller.resubmit()
        assertEquals(0, api.calls.count { it.startsWith("submit ") })
    }

    @Test
    fun dineInVietQrStartsReadyAndPaysWithoutCommitOrSubmit() = runTest {
        val tables = listOf(SessionTable(id = "t-2", name = "Bàn 5"))
        val session = awaitingPaymentSession(
            balanceVnd = 88_000L,
            serviceMode = "DINE_IN",
            transferReference = "B05",
            tables = tables,
        )
        val (api, _, controller) = setupReadyStore(backgroundScope, session)
        api.onPayManualQr = { _, applied, _ ->
            settledAwaitingSubmitSession(
                appliedVnd = applied,
                tenderedVnd = null,
                changeDueVnd = null,
                method = "MANUAL_QR",
                serviceMode = "DINE_IN",
                tables = tables,
            )
        }

        controller.open(PaymentMethod.MANUAL_QR)
        val opened = controller.state.value as CheckoutState.Collecting
        assertTrue(opened.isDineIn)
        assertTrue(opened.isCommitted)
        val ready = opened.qr as PaymentQr.Ready
        assertEquals(88_000L, ready.amountVnd)
        assertEquals("B05", ready.reference)
        assertEquals(
            buildVietQrPayload(
                bin = testBeneficiary.bankBin,
                accountNumber = testBeneficiary.accountNumber,
                amountVnd = 88_000L,
                reference = "B05",
            ),
            ready.payload,
        )

        controller.confirm()

        assertEquals(1, api.calls.size)
        assertTrue(api.calls[0].startsWith("payManualQr c-1 88000 "))
        assertEquals(
            CheckoutState.Paid(
                isDineIn = true,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 88_000L,
                changeVnd = 0L,
                submit = null,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun dineInStaleSnapshotFreezesDuringRefreshThenRefusesOnConfirm() = runTest {
        val tables = listOf(SessionTable(id = "t-1", name = "Bàn 1"))
        val initial = awaitingPaymentSession(
            balanceVnd = 50_000L,
            serviceMode = "DINE_IN",
            transferReference = "B01",
            tables = tables,
        )
        val (api, store, controller) = setupReadyStore(backgroundScope, initial)
        api.onPayManualQr = { _, applied, _ ->
            settledAwaitingSubmitSession(
                appliedVnd = applied,
                tenderedVnd = null,
                changeDueVnd = null,
                method = "MANUAL_QR",
                serviceMode = "DINE_IN",
                tables = tables,
            )
        }

        controller.open(PaymentMethod.MANUAL_QR)
        controller.setTender(50_000L)
        val qrBefore = (controller.state.value as CheckoutState.Collecting).qr as PaymentQr.Ready
        assertEquals(50_000L, qrBefore.amountVnd)

        // Another terminal adds a round raising balance to 90_000
        store.applySession(
            awaitingPaymentSession(
                balanceVnd = 90_000L,
                serviceMode = "DINE_IN",
                transferReference = "B01",
                tables = tables,
            ),
        )
        runCurrent()

        // Routine refresh must NOT redraw totalVnd or qr while customer may be scanning
        val frozen = controller.state.value as CheckoutState.Collecting
        assertEquals(50_000L, frozen.totalVnd)
        assertEquals(50_000L, (frozen.qr as PaymentQr.Ready).amountVnd)
        assertNull(frozen.message)

        // Cashier taps confirm -> refused, tender cleared, totalVnd/qr updated to 90_000
        controller.confirm()
        assertEquals(0, api.calls.count { it.startsWith("payManualQr ") })
        val refreshed = controller.state.value as CheckoutState.Collecting
        assertEquals(90_000L, refreshed.totalVnd)
        assertEquals(0L, refreshed.tenderedVnd)
        assertEquals(90_000L, (refreshed.qr as PaymentQr.Ready).amountVnd)
        assertEquals(R.string.checkout_dine_in_total_changed, refreshed.message)
    }

    @Test
    fun openTriggersLazyStoreProfileFetchAndUpdatesQr() = runTest {
        val session = awaitingPaymentSession(
            balanceVnd = 60_000L,
            serviceMode = "DINE_IN",
            transferReference = "B06",
            tables = listOf(SessionTable(id = "t-6", name = "Bàn 6")),
        )
        val (api, store, controller) = setupReadyStore(
            scope = backgroundScope,
            initialSession = session,
            storeProfile = null,
        )
        assertNull(store.state.value.storeProfile)
        api.onStoreProfile = { testStoreProfile }

        controller.open(PaymentMethod.MANUAL_QR)
        assertEquals(PaymentQr.Unconfigured, (controller.state.value as CheckoutState.Collecting).qr)

        runCurrent()

        assertEquals(1, api.calls.count { it == "storeProfile" })
        assertNotNull(store.state.value.storeProfile)
        val ready = (controller.state.value as CheckoutState.Collecting).qr as PaymentQr.Ready
        assertEquals(60_000L, ready.amountVnd)
        assertEquals("B06", ready.reference)
    }

    @Test
    fun openRefreshesCachedUnconfiguredStoreProfileWhenVietQrAddedExternally() = runTest {
        val session = awaitingPaymentSession(
            balanceVnd = 39_000L,
            serviceMode = "TAKEAWAY",
            transferReference = "MAY01",
        )
        val unconfiguredProfile = StoreProfile(storeName = "The MAY Coffee", vietqr = null)
        val (api, store, controller) = setupReadyStore(
            scope = backgroundScope,
            initialSession = session,
            storeProfile = unconfiguredProfile,
        )
        assertEquals(unconfiguredProfile, store.state.value.storeProfile)
        api.calls.clear()
        api.onStoreProfile = { testStoreProfile }

        controller.open(PaymentMethod.MANUAL_QR)
        assertEquals(PaymentQr.Unconfigured, (controller.state.value as CheckoutState.Collecting).qr)

        runCurrent()

        assertEquals(1, api.calls.count { it == "storeProfile" })
        assertEquals(testStoreProfile, store.state.value.storeProfile)
        val ready = (controller.state.value as CheckoutState.Collecting).qr as PaymentQr.Ready
        assertEquals(39_000L, ready.amountVnd)
        assertEquals("MAY01", ready.reference)
    }

    @Test
    fun definiteTakeawayQrFailureAfterBalanceDriftSyncsQrTotalAndMessage() = runTest {
        val (api, _, controller) = setupReadyStore(
            backgroundScope,
            awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45"),
        )
        api.onPayManualQr = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "changed")
        }
        api.onSession = {
            awaitingPaymentSession(balanceVnd = 50_000L, transferReference = "CF45")
        }

        controller.open(PaymentMethod.MANUAL_QR)
        assertEquals(45_000L, ((controller.state.value as CheckoutState.Collecting).qr as PaymentQr.Ready).amountVnd)

        controller.confirm()

        val state = controller.state.value as CheckoutState.Collecting
        assertFalse(state.working)
        assertFalse(state.outcomeUnknown)
        assertEquals(50_000L, state.totalVnd)
        assertEquals(0L, state.tenderedVnd)
        val ready = state.qr as PaymentQr.Ready
        assertEquals(50_000L, ready.amountVnd)
        assertEquals(
            buildVietQrPayload(
                bin = testBeneficiary.bankBin,
                accountNumber = testBeneficiary.accountNumber,
                amountVnd = 50_000L,
                reference = "CF45",
            ),
            ready.payload,
        )
        assertEquals(R.string.checkout_total_changed, state.message)
    }

    @Test
    fun definiteTakeawayCashFailureAfterBalanceDriftClearsTenderAndSyncsQr() = runTest {
        val (api, _, controller) = setupReadyStore(
            backgroundScope,
            awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45"),
        )
        api.onPayCash = { _, _, _, _ ->
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "changed")
        }
        api.onSession = {
            awaitingPaymentSession(balanceVnd = 60_000L, transferReference = "CF45")
        }

        controller.open(PaymentMethod.CASH)
        controller.setTender(50_000L)
        controller.confirm()

        val state = controller.state.value as CheckoutState.Collecting
        assertFalse(state.working)
        assertFalse(state.outcomeUnknown)
        assertEquals(60_000L, state.totalVnd)
        assertEquals(0L, state.tenderedVnd)
        assertEquals(60_000L, (state.qr as PaymentQr.Ready).amountVnd)
        assertEquals(R.string.checkout_total_changed, state.message)
    }

    @Test
    fun definiteTakeawayFailureRefreshesQrWhenStoreProfileArrivedMidFlight() = runTest {
        val (api, store, controller) = setupReadyStore(
            scope = backgroundScope,
            initialSession = awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45"),
            storeProfile = null,
        )
        assertNull(store.state.value.storeProfile)
        api.onStoreProfile = { testStoreProfile }
        api.onSession = { awaitingPaymentSession(balanceVnd = 45_000L, transferReference = "CF45") }
        val profileGate = CompletableDeferred<Unit>()
        api.onPayManualQr = { _, _, _ ->
            profileGate.await()
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "refused")
        }

        controller.open(PaymentMethod.MANUAL_QR)
        // Ensure initial lazy fetch finishes or runs during pay; reset storeProfile before confirm
        // so we can load it specifically while executePay holds inFlight = true.
        api.onStoreProfile = { throw PosApiException(statusCode = 500, code = "INTERNAL_ERROR", message = "down") }
        runCurrent()
        assertEquals(PaymentQr.Unconfigured, (controller.state.value as CheckoutState.Collecting).qr)

        val confirmJob = async { controller.confirm() }
        runCurrent()
        assertEquals(1, api.calls.count { it.startsWith("payManualQr ") })
        api.onStoreProfile = { testStoreProfile }
        store.ensureStoreProfile()
        assertNotNull(store.state.value.storeProfile)
        profileGate.complete(Unit)
        confirmJob.await()

        val state = controller.state.value as CheckoutState.Collecting
        assertEquals(45_000L, state.totalVnd)
        assertEquals(45_000L, (state.qr as PaymentQr.Ready).amountVnd)
        assertEquals(R.string.error_conflict, state.message)
    }

    @Test
    fun payRequestIdIsPreservedAcrossRetryWhenSessionChangesToNullOrMergedWhileOutcomeUnknown() = runTest {
        // Case 1: session drops to null during unknown outcome (e.g. reread 404/CLOSED)
        val prefs1 = FakeCheckoutPrefs(activeSessionId = "s-1")
        val (api1, store1, controller1) = setupReadyStore(
            scope = backgroundScope,
            initialSession = awaitingPaymentSession(id = "s-1", balanceVnd = 50_000L, transferReference = "CF50"),
            prefs = prefs1,
        )
        val payIds1 = mutableListOf<String>()
        api1.onSession = { throw PosApiException(statusCode = 404, code = "SERVICE_SESSION_NOT_FOUND", message = "gone") }
        api1.onPayManualQr = { _, applied, reqId ->
            payIds1 += reqId
            if (payIds1.size == 1) {
                throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
            }
            settledAwaitingSubmitSession(id = "s-1", appliedVnd = applied, tenderedVnd = null, changeDueVnd = null, method = "MANUAL_QR")
        }
        api1.onSubmit = { _, _ ->
            submittedSession(id = "s-1", appliedVnd = 50_000L, tenderedVnd = null, changeDueVnd = null, method = "MANUAL_QR")
        }

        controller1.open(PaymentMethod.MANUAL_QR)
        controller1.confirm()
        assertNull(store1.state.value.session)
        assertTrue((controller1.state.value as CheckoutState.Collecting).outcomeUnknown)

        controller1.confirm()
        assertEquals(2, payIds1.size)
        assertEquals(payIds1[0], payIds1[1])
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 50_000L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller1.state.value,
        )

        // Case 2: session moves to merged survivor s-2 while pay is inFlight and then fails with network error
        val prefs2 = FakeCheckoutPrefs(activeSessionId = "s-1")
        val (api2, store2, controller2) = setupReadyStore(
            scope = backgroundScope,
            initialSession = awaitingPaymentSession(id = "s-1", balanceVnd = 75_000L, serviceMode = "DINE_IN", transferReference = "B01"),
            prefs = prefs2,
        )
        val payIds2 = mutableListOf<String>()
        val payGate = CompletableDeferred<Unit>()
        api2.onPayCash = { _, applied, tendered, reqId ->
            payIds2 += reqId
            if (payIds2.size == 1) {
                payGate.await()
                throw PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "timeout")
            }
            settledAwaitingSubmitSession(id = "s-1", appliedVnd = applied, tenderedVnd = tendered, changeDueVnd = 25_000L, serviceMode = "DINE_IN")
        }
        api2.onSession = { id ->
            if (id == "s-1") {
                awaitingPaymentSession(id = "s-1", balanceVnd = 75_000L, serviceMode = "DINE_IN").copy(state = "MERGED", mergedInto = "s-2")
            } else {
                awaitingPaymentSession(id = "s-2", checkId = "c-2", balanceVnd = 120_000L, serviceMode = "DINE_IN")
            }
        }

        controller2.open(PaymentMethod.CASH)
        controller2.setTender(100_000L)
        val firstConfirm = async { controller2.confirm() }
        runCurrent()
        // Simulate external merge switching store.state.session to s-2 while payCash is in flight
        prefs2.activeSessionId = "s-2"
        store2.applySession(awaitingPaymentSession(id = "s-2", checkId = "c-2", balanceVnd = 120_000L, serviceMode = "DINE_IN"))
        runCurrent()
        payGate.complete(Unit)
        firstConfirm.await()

        assertTrue((controller2.state.value as CheckoutState.Collecting).outcomeUnknown)
        controller2.confirm()
        assertEquals(2, payIds2.size)
        assertEquals(payIds2[0], payIds2[1])
        assertEquals(
            CheckoutState.Paid(
                isDineIn = true,
                method = PaymentMethod.CASH,
                appliedVnd = 75_000L,
                changeVnd = 25_000L,
                submit = null,
                submitError = null,
            ),
            controller2.state.value,
        )
    }

    @Test
    fun definiteDineInPayFailureWithBalanceDriftRecapturesSnapshotUpdatesQrAndClearsTender() = runTest {
        val tables = listOf(SessionTable(id = "t-1", name = "Bàn 1"))
        val initial = awaitingPaymentSession(
            balanceVnd = 50_000L,
            serviceMode = "DINE_IN",
            transferReference = "B01",
            tables = tables,
        )
        val (api, _, controller) = setupReadyStore(backgroundScope, initial)
        api.onPayCash = { _, _, _, _ ->
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "balance changed")
        }
        api.onSession = {
            awaitingPaymentSession(
                balanceVnd = 90_000L,
                serviceMode = "DINE_IN",
                transferReference = "B01",
                tables = tables,
            )
        }

        controller.open(PaymentMethod.CASH)
        controller.setTender(50_000L)
        controller.confirm()

        val state = controller.state.value as CheckoutState.Collecting
        assertFalse(state.working)
        assertFalse(state.outcomeUnknown)
        assertEquals(90_000L, state.totalVnd)
        assertEquals(0L, state.tenderedVnd)
        assertEquals(90_000L, (state.qr as PaymentQr.Ready).amountVnd)
        assertEquals(R.string.checkout_dine_in_total_changed, state.message)
    }

    @Test
    fun definiteDineInPayFailureClosesWhenSessionGoneOrHasMultipleOpenChecks() = runTest {
        val tables = listOf(SessionTable(id = "t-1", name = "Bàn 1"))
        val initial = awaitingPaymentSession(
            balanceVnd = 50_000L,
            serviceMode = "DINE_IN",
            transferReference = "B01",
            tables = tables,
        )

        // Session becomes null on reread
        val (api1, _, controller1) = setupReadyStore(backgroundScope, initial)
        api1.onPayManualQr = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "closed")
        }
        api1.onSession = { throw PosApiException(statusCode = 404, code = "SERVICE_SESSION_NOT_FOUND", message = "gone") }
        controller1.open(PaymentMethod.MANUAL_QR)
        controller1.confirm()
        assertEquals(CheckoutState.Closed, controller1.state.value)

        // Reread returns split checks (multiple open checks)
        val splitSession = initial.copy(
            checks = listOf(
                Check(id = "c-1", state = "OPEN", balanceVnd = 25_000L, chargeVnd = 25_000L),
                Check(id = "c-2", state = "OPEN", balanceVnd = 25_000L, chargeVnd = 25_000L),
            ),
        )
        val (api2, _, controller2) = setupReadyStore(backgroundScope, initial)
        api2.onPayManualQr = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "CONFLICT", message = "split")
        }
        api2.onSession = { splitSession }
        controller2.open(PaymentMethod.MANUAL_QR)
        controller2.confirm()
        assertEquals(CheckoutState.Closed, controller2.state.value)
    }

    @Test
    fun midDialogMultipleOpenChecksClosesDineInDialogAndBlocksPayment() = runTest {
        val tables = listOf(SessionTable(id = "t-1", name = "Bàn 1"))
        val initial = awaitingPaymentSession(
            balanceVnd = 50_000L,
            serviceMode = "DINE_IN",
            transferReference = "B01",
            tables = tables,
        )
        val splitSession = initial.copy(
            checks = listOf(
                Check(id = "c-1", state = "OPEN", balanceVnd = 25_000L, chargeVnd = 25_000L),
                Check(id = "c-2", state = "OPEN", balanceVnd = 25_000L, chargeVnd = 25_000L),
            ),
        )
        val (api, store, controller) = setupReadyStore(backgroundScope, initial)

        controller.open(PaymentMethod.MANUAL_QR)
        assertTrue(controller.state.value is CheckoutState.Collecting)

        store.applySession(splitSession)
        runCurrent()

        assertEquals(CheckoutState.Closed, controller.state.value)
        controller.confirm()
        assertEquals(0, api.calls.count { it.startsWith("payManualQr ") || it.startsWith("payCash ") })
    }

    @Test
    fun takeawayCashZeroUnconfirmedPromptsThenConfirmsWithFreshCommitIdAndSubmits() = runTest {
        val zeroDraft = draftingSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val (api, _, controller) = setupReadyStore(backgroundScope, zeroDraft)
        val commitCalls = mutableListOf<Pair<String, Boolean>>()
        api.onCommitWithConfirmZero = { _, reqId, confirmZero ->
            commitCalls += reqId to confirmZero
            if (!confirmZero) {
                throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
            }
            settledAwaitingSubmitSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false)
        }
        api.onSubmit = { _, _ ->
            submittedSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false)
        }

        controller.open(PaymentMethod.CASH)
        controller.confirm()

        val pending = controller.state.value as CheckoutState.Collecting
        assertEquals(70_000L, pending.pendingZeroConfirmVnd)
        assertFalse(pending.working)
        assertNull(pending.message)
        assertEquals(1, commitCalls.size)
        assertFalse(commitCalls[0].second)
        assertEquals(0, api.calls.count { it.startsWith("submit ") })

        controller.confirmZeroCommit()

        assertEquals(2, commitCalls.size)
        assertNotEquals(commitCalls[0].first, commitCalls[1].first)
        assertTrue(commitCalls[1].second)
        assertEquals(1, api.calls.count { it.startsWith("submit ") })
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.CASH,
                appliedVnd = 0L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun takeawayPrepareQrZeroUnconfirmedPromptsThenConfirmsAndSubmitsWithoutQrScan() = runTest {
        val zeroDraft = draftingSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val (api, _, controller) = setupReadyStore(backgroundScope, zeroDraft)
        val commitCalls = mutableListOf<Pair<String, Boolean>>()
        api.onCommitWithConfirmZero = { _, reqId, confirmZero ->
            commitCalls += reqId to confirmZero
            if (!confirmZero) {
                throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
            }
            settledAwaitingSubmitSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false)
        }
        api.onSubmit = { _, _ ->
            submittedSession(appliedVnd = 0L, tenderedVnd = null, changeDueVnd = null, withPayment = false)
        }

        controller.open(PaymentMethod.MANUAL_QR)
        controller.prepareQr()

        val pending = controller.state.value as CheckoutState.Collecting
        assertEquals(70_000L, pending.pendingZeroConfirmVnd)
        assertFalse(pending.working)
        assertNull(pending.message)
        assertEquals(1, commitCalls.size)
        assertFalse(commitCalls[0].second)

        controller.confirmZeroCommit()

        assertEquals(2, commitCalls.size)
        assertNotEquals(commitCalls[0].first, commitCalls[1].first)
        assertTrue(commitCalls[1].second)
        assertEquals(0, api.calls.count { it.startsWith("payManualQr ") })
        assertEquals(1, api.calls.count { it.startsWith("submit ") })
        assertEquals(
            CheckoutState.Paid(
                isDineIn = false,
                method = PaymentMethod.MANUAL_QR,
                appliedVnd = 0L,
                changeVnd = 0L,
                submit = SubmitStatus.SENT,
                submitError = null,
            ),
            controller.state.value,
        )
    }

    @Test
    fun dismissZeroCommitClearsPromptAndInteractionsAreBlockedWhilePending() = runTest {
        val zeroDraft = draftingSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val (api, store, controller) = setupReadyStore(backgroundScope, zeroDraft)
        api.onCommitWithConfirmZero = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
        }

        controller.open(PaymentMethod.CASH)
        controller.confirm()
        val beforeInteractions = api.calls.size

        controller.selectMethod(PaymentMethod.MANUAL_QR)
        controller.setTender(100_000L)
        controller.close()
        controller.nextCustomer()
        controller.prepareQr()
        controller.confirm()

        val stillPending = controller.state.value as CheckoutState.Collecting
        assertEquals(70_000L, stillPending.pendingZeroConfirmVnd)
        assertEquals(PaymentMethod.CASH, stillPending.method)
        assertEquals(0L, stillPending.tenderedVnd)
        assertEquals(beforeInteractions, api.calls.size)
        assertNotNull(store.state.value.session)

        controller.dismissZeroCommit()
        assertNull((controller.state.value as CheckoutState.Collecting).pendingZeroConfirmVnd)

        controller.close()
        assertEquals(CheckoutState.Closed, controller.state.value)
    }

    @Test
    fun draftDiscountConflictDuringCashConfirmOrPrepareQrClosesDialogAndShowsNotice() = runTest {
        val draft = draftingSession(totalVnd = 70_000L)

        // Cash confirm
        val (api1, store1, controller1) = setupReadyStore(backgroundScope, draft)
        api1.onCommitWithConfirmZero = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "DRAFT_DISCOUNT_CONFLICT", message = "conflict")
        }
        controller1.open(PaymentMethod.CASH)
        controller1.setTender(70_000L)
        controller1.confirm()
        assertEquals(CheckoutState.Closed, controller1.state.value)
        assertEquals(R.string.error_draft_discount_conflict, store1.state.value.notice)

        // Prepare QR
        val (api2, store2, controller2) = setupReadyStore(backgroundScope, draft)
        api2.onCommitWithConfirmZero = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "DRAFT_DISCOUNT_CONFLICT", message = "conflict")
        }
        controller2.open(PaymentMethod.MANUAL_QR)
        controller2.prepareQr()
        assertEquals(CheckoutState.Closed, controller2.state.value)
        assertEquals(R.string.error_draft_discount_conflict, store2.state.value.notice)
    }

    @Test
    fun totalChangeWhileZeroConfirmPendingClearsPrompt() = runTest {
        val zeroDraft = draftingSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)
        val (api, store, controller) = setupReadyStore(backgroundScope, zeroDraft)
        api.onCommitWithConfirmZero = { _, _, _ ->
            throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
        }

        controller.open(PaymentMethod.CASH)
        controller.confirm()
        assertEquals(70_000L, (controller.state.value as CheckoutState.Collecting).pendingZeroConfirmVnd)

        store.applySession(draftingSession(totalVnd = 35_000L, draftSubtotalVnd = 70_000L))
        runCurrent()

        val updated = controller.state.value as CheckoutState.Collecting
        assertNull(updated.pendingZeroConfirmVnd)
        assertEquals(35_000L, updated.totalVnd)
        assertEquals(R.string.checkout_total_changed, updated.message)
    }

    @Test
    fun confirmZeroCommitTransientIoExceptionThenRetryMintsFreshCommitId() = runTest {
        val zeroDraft = draftingSession(totalVnd = 0L, draftSubtotalVnd = 70_000L)

        // Cash path: confirm() -> 409 zero unconfirmed -> confirmZeroCommit() throws IOException -> confirm()
        val (cashApi, _, cashController) = setupReadyStore(backgroundScope, zeroDraft)
        val cashCommitCalls = mutableListOf<Pair<String, Boolean>>()
        cashApi.onSession = { zeroDraft }
        cashApi.onCommitWithConfirmZero = { _, reqId, confirmZero ->
            cashCommitCalls += reqId to confirmZero
            when (cashCommitCalls.size) {
                1 -> throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
                2 -> throw IOException("network drop")
                else -> throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
            }
        }

        cashController.open(PaymentMethod.CASH)
        cashController.confirm()
        assertEquals(70_000L, (cashController.state.value as CheckoutState.Collecting).pendingZeroConfirmVnd)

        cashController.confirmZeroCommit()
        val afterCashIo = cashController.state.value as CheckoutState.Collecting
        assertNull(afterCashIo.pendingZeroConfirmVnd)
        assertFalse(afterCashIo.working)

        cashController.confirm()
        assertEquals(3, cashCommitCalls.size)
        assertEquals(false, cashCommitCalls[0].second)
        assertEquals(true, cashCommitCalls[1].second)
        assertEquals(false, cashCommitCalls[2].second)
        assertNotEquals(cashCommitCalls[1].first, cashCommitCalls[2].first)
        assertNotEquals(cashCommitCalls[0].first, cashCommitCalls[1].first)

        // Prepare QR path: prepareQr() -> 409 zero unconfirmed -> confirmZeroCommit() throws IOException -> prepareQr()
        val (qrApi, _, qrController) = setupReadyStore(backgroundScope, zeroDraft)
        val qrCommitCalls = mutableListOf<Pair<String, Boolean>>()
        qrApi.onSession = { zeroDraft }
        qrApi.onCommitWithConfirmZero = { _, reqId, confirmZero ->
            qrCommitCalls += reqId to confirmZero
            when (qrCommitCalls.size) {
                1 -> throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
                2 -> throw IOException("network drop")
                else -> throw PosApiException(statusCode = 409, code = "DISCOUNT_ZERO_UNCONFIRMED", message = "confirm zero")
            }
        }

        qrController.open(PaymentMethod.MANUAL_QR)
        qrController.prepareQr()
        assertEquals(70_000L, (qrController.state.value as CheckoutState.Collecting).pendingZeroConfirmVnd)

        qrController.confirmZeroCommit()
        val afterQrIo = qrController.state.value as CheckoutState.Collecting
        assertNull(afterQrIo.pendingZeroConfirmVnd)
        assertFalse(afterQrIo.working)

        qrController.prepareQr()
        assertEquals(3, qrCommitCalls.size)
        assertEquals(false, qrCommitCalls[0].second)
        assertEquals(true, qrCommitCalls[1].second)
        assertEquals(false, qrCommitCalls[2].second)
        assertNotEquals(qrCommitCalls[1].first, qrCommitCalls[2].first)
        assertNotEquals(qrCommitCalls[0].first, qrCommitCalls[1].first)
    }

    @Test
    fun partialPaymentOnTakeawayStaysCollectingWithNewBalanceAndFreshPayIdWithoutSubmitting() = runTest {
        val (api, _, controller) = setupReadyStore(backgroundScope, awaitingPaymentSession(balanceVnd = 50_000L))
        val payIds = mutableListOf<String>()
        var submitCalled = false
        api.onPayCash = { checkId, applied, tendered, reqId ->
            payIds += reqId
            if (payIds.size == 1) {
                // Server had a higher balance (80_000) so 50_000 only partially settled the check (30_000 left).
                awaitingPaymentSession(checkId = checkId, balanceVnd = 30_000L)
            } else {
                settledAwaitingSubmitSession(
                    checkId = checkId,
                    appliedVnd = applied,
                    tenderedVnd = tendered,
                    changeDueVnd = tendered - applied,
                )
            }
        }
        api.onSubmit = { _, _ ->
            submitCalled = true
            submittedSession(appliedVnd = 30_000L, tenderedVnd = 50_000L, changeDueVnd = 20_000L)
        }

        controller.open(PaymentMethod.CASH)
        controller.setTender(50_000L)
        controller.confirm()

        assertFalse(submitCalled)
        val partialState = controller.state.value as CheckoutState.Collecting
        assertEquals(30_000L, partialState.totalVnd)
        assertEquals(0L, partialState.tenderedVnd)
        assertFalse(partialState.working)
        assertFalse(partialState.outcomeUnknown)
        assertEquals(R.string.checkout_total_changed, partialState.message)

        // Collecting the remaining balance mints a fresh pay id and settles + submits.
        controller.setTender(50_000L)
        controller.confirm()

        assertTrue(submitCalled)
        assertEquals(2, payIds.size)
        assertNotEquals(payIds[0], payIds[1])
        val paid = controller.state.value as CheckoutState.Paid
        assertEquals(30_000L, paid.appliedVnd)
        assertEquals(20_000L, paid.changeVnd)
        assertEquals(SubmitStatus.SENT, paid.submit)
    }

    @Test
    fun partialPaymentOnDineInStaysCollectingWithUpdatedSnapshotAndQr() = runTest {
        val initial = awaitingPaymentSession(
            checkId = "c-1",
            balanceVnd = 50_000L,
            serviceMode = "DINE_IN",
            tables = listOf(SessionTable(id = "t-1", name = "Bàn 1")),
        )
        val (api, _, controller) = setupReadyStore(backgroundScope, initial)
        val payIds = mutableListOf<String>()
        api.onPayManualQr = { checkId, applied, reqId ->
            payIds += reqId
            if (payIds.size == 1) {
                awaitingPaymentSession(
                    checkId = checkId,
                    balanceVnd = 25_000L,
                    serviceMode = "DINE_IN",
                    tables = listOf(SessionTable(id = "t-1", name = "Bàn 1")),
                )
            } else {
                settledAwaitingSubmitSession(
                    checkId = checkId,
                    appliedVnd = applied,
                    tenderedVnd = null,
                    changeDueVnd = 0L,
                    method = "MANUAL_QR",
                    serviceMode = "DINE_IN",
                    tables = listOf(SessionTable(id = "t-1", name = "Bàn 1")),
                )
            }
        }

        controller.open(PaymentMethod.MANUAL_QR)
        controller.confirm()

        val partialState = controller.state.value as CheckoutState.Collecting
        assertTrue(partialState.isDineIn)
        assertEquals(25_000L, partialState.totalVnd)
        assertEquals(0L, partialState.tenderedVnd)
        assertEquals(R.string.checkout_dine_in_total_changed, partialState.message)
        val expectedQrPayload = buildVietQrPayload(
            bin = testBeneficiary.bankBin,
            accountNumber = testBeneficiary.accountNumber,
            amountVnd = 25_000L,
            reference = "CF01",
        )
        assertEquals(expectedQrPayload, (partialState.qr as PaymentQr.Ready).payload)

        // Second confirm accepts the updated snapshot and settles with a fresh pay id
        controller.confirm()
        assertEquals(2, payIds.size)
        assertNotEquals(payIds[0], payIds[1])
        val paid = controller.state.value as CheckoutState.Paid
        assertTrue(paid.isDineIn)
        assertEquals(25_000L, paid.appliedVnd)
        assertEquals(PaymentMethod.MANUAL_QR, paid.method)
        assertNull(paid.submit)
    }
}
