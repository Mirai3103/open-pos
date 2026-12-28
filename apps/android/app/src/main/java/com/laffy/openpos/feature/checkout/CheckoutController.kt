package com.laffy.openpos.feature.checkout

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.CheckoutIds
import com.laffy.openpos.feature.sales.rules.PayPayload
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.amountDue
import com.laffy.openpos.feature.sales.rules.derivePosPhase
import com.laffy.openpos.feature.sales.rules.findCheckById
import com.laffy.openpos.feature.sales.rules.hasUnsubmittedWork
import com.laffy.openpos.feature.sales.rules.latestPayment
import com.laffy.openpos.feature.sales.rules.listLiveChecks
import com.laffy.openpos.feature.sales.rules.selectOpenCheck
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import java.io.IOException
import java.util.concurrent.atomic.AtomicBoolean

enum class SubmitStatus { SENDING, SENT, FAILED }

sealed interface CheckoutState {
    data object Closed : CheckoutState

    data class Collecting(
        val totalVnd: Long,
        val tenderedVnd: Long,
        val working: Boolean,
        val outcomeUnknown: Boolean,
        @StringRes val message: Int?,
    ) : CheckoutState

    data class Paid(
        val appliedVnd: Long,
        val changeVnd: Long,
        val submit: SubmitStatus,
        @StringRes val submitError: Int?,
    ) : CheckoutState
}

/**
 * Orchestrates takeaway cash checkout (commit -> payCash -> submit) on the
 * app-level [scope] so rotation or leaving the screen mid-payment cannot cancel
 * an in-flight command. All API calls go through [SaleStore.command].
 */
class CheckoutController(
    private val store: SaleStore,
    private val ids: CheckoutIds,
    private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow<CheckoutState>(CheckoutState.Closed)
    val state: StateFlow<CheckoutState> = _state.asStateFlow()

    private val inFlight = AtomicBoolean(false)

    @Volatile
    private var lastPayPayload: PayPayload? = null

    @Volatile
    private var paidSessionId: String? = null

    @Volatile
    private var lastSessionId: String? = store.state.value.session?.id

    init {
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            store.state.collect(::onSaleStateChanged)
        }
    }

    fun open() {
        if (_state.value !is CheckoutState.Closed) return
        val sale = store.state.value
        val session = sale.session ?: return
        val phase = derivePosPhase(session)
        if (phase != PosPhase.DRAFTING && phase != PosPhase.AWAITING_PAYMENT) return
        if (phase == PosPhase.DRAFTING && (sale.shiftOpen != true || session.draft?.items.isNullOrEmpty())) return
        if (phase == PosPhase.AWAITING_PAYMENT && hasMultipleOpenChecks(session)) return

        lastPayPayload = null
        paidSessionId = null
        lastSessionId = session.id
        _state.value = CheckoutState.Collecting(
            totalVnd = amountDue(session),
            tenderedVnd = 0L,
            working = false,
            outcomeUnknown = false,
            message = null,
        )
    }

    fun setTender(vnd: Long) {
        val current = _state.value as? CheckoutState.Collecting ?: return
        if (current.working || current.outcomeUnknown) return
        _state.value = current.copy(
            tenderedVnd = vnd.coerceAtLeast(0L),
            message = null,
        )
    }

    suspend fun confirm() {
        val initial = _state.value as? CheckoutState.Collecting ?: return
        if (initial.working) return
        if (!inFlight.compareAndSet(false, true)) return

        val job = scope.launch {
            try {
                executeConfirm(initial)
            } finally {
                inFlight.set(false)
            }
        }
        job.join()
    }

    suspend fun resubmit() {
        val current = _state.value as? CheckoutState.Paid ?: return
        if (current.submit == SubmitStatus.SENDING) return
        val targetSessionId = paidSessionId ?: return
        if (store.state.value.session?.id != targetSessionId) return
        if (!inFlight.compareAndSet(false, true)) return

        val job = scope.launch {
            try {
                _state.value = current.copy(submit = SubmitStatus.SENDING, submitError = null)
                runSubmit(targetSessionId)
            } finally {
                inFlight.set(false)
            }
        }
        job.join()
    }

    /** Submits an already-paid `AWAITING_SUBMIT` order directly from the order panel. */
    suspend fun submitActiveOrder() {
        val session = store.state.value.session ?: return
        if (derivePosPhase(session) != PosPhase.AWAITING_SUBMIT) return
        if (!inFlight.compareAndSet(false, true)) return

        val job = scope.launch {
            try {
                val submitReqId = ids.submitId()
                val result = store.command { api -> api.submit(session.id, submitReqId) } ?: return@launch
                result.fold(
                    onSuccess = { submitted ->
                        store.applySession(submitted)
                        ids.submitDone()
                        store.dismissNotice()
                    },
                    onFailure = { error ->
                        if (error is PosApiException && error.code in SUBMIT_ALREADY_DONE_CODES) {
                            ids.submitDone()
                            store.dismissNotice()
                        } else {
                            store.showNotice(messageRes(error))
                        }
                    },
                )
            } finally {
                inFlight.set(false)
            }
        }
        job.join()
    }

    fun close() {
        val current = _state.value
        when (current) {
            CheckoutState.Closed -> return
            is CheckoutState.Collecting -> if (current.working || current.outcomeUnknown) return
            is CheckoutState.Paid -> if (current.submit == SubmitStatus.SENDING) return
        }
        if (inFlight.get()) return
        lastPayPayload = null
        paidSessionId = null
        _state.value = CheckoutState.Closed
    }

    fun nextCustomer() {
        val current = _state.value
        if (current is CheckoutState.Collecting && (current.working || current.outcomeUnknown)) return
        if (current is CheckoutState.Paid && current.submit == SubmitStatus.SENDING) return
        if (inFlight.get()) return
        lastPayPayload = null
        paidSessionId = null
        ids.reset()
        _state.value = CheckoutState.Closed
        store.hold()
    }

    /** Clears checkout state, retry payload, and request ids (e.g. on sign-out). */
    fun reset() {
        lastPayPayload = null
        paidSessionId = null
        lastSessionId = store.state.value.session?.id
        ids.reset()
        _state.value = CheckoutState.Closed
    }

    private fun onSaleStateChanged(sale: SaleState) {
        val currentSessionId = sale.session?.id
        if (currentSessionId != lastSessionId) {
            lastSessionId = currentSessionId
            ids.reset()
            if (!inFlight.get()) {
                val current = _state.value
                val isWorkingCollecting = current is CheckoutState.Collecting && current.working
                val isSendingPaid = current is CheckoutState.Paid && current.submit == SubmitStatus.SENDING
                if (current !is CheckoutState.Closed && !isWorkingCollecting && !isSendingPaid) {
                    lastPayPayload = null
                    paidSessionId = null
                    _state.value = CheckoutState.Closed
                }
            }
            return
        }

        val current = _state.value as? CheckoutState.Collecting ?: return
        if (current.working || inFlight.get()) return

        if (current.outcomeUnknown) {
            val session = sale.session ?: return
            if (isSettledWithPayment(session) && inFlight.compareAndSet(false, true)) {
                scope.launch {
                    try {
                        recoverSettledPayment(session)
                    } finally {
                        inFlight.set(false)
                    }
                }
            }
            return
        }

        val session = sale.session
        if (session == null) {
            lastPayPayload = null
            paidSessionId = null
            _state.value = CheckoutState.Closed
            return
        }

        val phase = derivePosPhase(session)
        if (phase != PosPhase.DRAFTING && phase != PosPhase.AWAITING_PAYMENT) {
            lastPayPayload = null
            paidSessionId = null
            _state.value = CheckoutState.Closed
            return
        }

        val newTotal = amountDue(session)
        if (newTotal != current.totalVnd) {
            _state.value = current.copy(
                totalVnd = newTotal,
                tenderedVnd = 0L,
                message = R.string.checkout_total_changed,
            )
        }
    }

    private suspend fun executeConfirm(initial: CheckoutState.Collecting) {
        val session = store.state.value.session
        val retryPayload = lastPayPayload
        if (initial.outcomeUnknown && retryPayload != null) {
            if (session != null && isSettledWithPayment(session)) {
                recoverSettledPayment(session)
            } else {
                executePay(retryPayload, shownTotalVnd = initial.totalVnd, wasOutcomeUnknown = true)
            }
            return
        }

        if (session == null) {
            _state.value = CheckoutState.Closed
            return
        }
        if (initial.totalVnd > 0L && initial.tenderedVnd < initial.totalVnd) {
            return
        }

        val phase = derivePosPhase(session)
        if (phase != PosPhase.DRAFTING && phase != PosPhase.AWAITING_PAYMENT) {
            if (isSettledWithPayment(session)) {
                recoverSettledPayment(session)
            } else {
                _state.value = CheckoutState.Closed
            }
            return
        }

        _state.value = initial.copy(working = true, message = null)

        var projection = session
        val didCommit = phase == PosPhase.DRAFTING
        if (didCommit) {
            val sessionId = session.id
            val commitReqId = ids.commitId()
            val commitResult = store.command { api -> api.commit(sessionId, commitReqId) }
            if (commitResult == null) {
                _state.value = initial.copy(working = false, message = R.string.error_generic)
                return
            }
            val committed = commitResult.getOrElse { error ->
                handleCommitError(error, initial)
                return
            }
            store.applySession(committed)
            projection = committed
        }

        val openCheck = selectOpenCheck(projection)
        if (openCheck == null) {
            if (didCommit && hasUnsubmittedWork(projection)) {
                ids.paymentDone()
                paidSessionId = projection.id
                _state.value = CheckoutState.Paid(
                    appliedVnd = 0L,
                    changeVnd = 0L,
                    submit = SubmitStatus.SENDING,
                    submitError = null,
                )
                runSubmit(projection.id)
                return
            }
            if (isSettledWithPayment(projection)) {
                recoverSettledPayment(projection)
                return
            }
            _state.value = initial.copy(working = false, message = R.string.error_check_not_found)
            return
        }

        val committedBalanceVnd = openCheck.balanceVnd
        if (committedBalanceVnd != initial.totalVnd) {
            lastPayPayload = null
            _state.value = CheckoutState.Collecting(
                totalVnd = committedBalanceVnd,
                tenderedVnd = 0L,
                working = false,
                outcomeUnknown = false,
                message = R.string.checkout_total_changed,
            )
            return
        }

        val payload = PayPayload(
            checkId = openCheck.id,
            appliedVnd = committedBalanceVnd,
            tenderedVnd = initial.tenderedVnd,
        )
        executePay(payload, shownTotalVnd = committedBalanceVnd)
    }

    private fun handleCommitError(error: Throwable, initial: CheckoutState.Collecting) {
        if (error is PosApiException && error.code in COMMIT_FAILURE_CODES) {
            lastPayPayload = null
            _state.value = CheckoutState.Closed
            store.showNotice(messageRes(error))
            return
        }

        val fresh = store.state.value.session
        if (fresh != null && selectOpenCheck(fresh) != null) {
            val freshTotal = amountDue(fresh)
            if (freshTotal != initial.totalVnd) {
                _state.value = initial.copy(
                    totalVnd = freshTotal,
                    tenderedVnd = 0L,
                    working = false,
                    outcomeUnknown = false,
                    message = R.string.checkout_total_changed,
                )
                return
            }
        }

        _state.value = initial.copy(
            working = false,
            outcomeUnknown = false,
            message = messageRes(error),
        )
    }

    private suspend fun executePay(
        payload: PayPayload,
        shownTotalVnd: Long,
        wasOutcomeUnknown: Boolean = false,
    ) {
        lastPayPayload = payload
        val payReqId = ids.payId(payload)
        _state.value = CheckoutState.Collecting(
            totalVnd = shownTotalVnd,
            tenderedVnd = payload.tenderedVnd,
            working = true,
            outcomeUnknown = false,
            message = null,
        )

        val payResult = store.command { api ->
            api.payCash(
                checkId = payload.checkId,
                appliedVnd = payload.appliedVnd,
                tenderedVnd = payload.tenderedVnd,
                requestId = payReqId,
            )
        }
        if (payResult == null) {
            if (wasOutcomeUnknown) {
                _state.value = CheckoutState.Collecting(
                    totalVnd = shownTotalVnd,
                    tenderedVnd = payload.tenderedVnd,
                    working = false,
                    outcomeUnknown = true,
                    message = R.string.checkout_unknown_outcome,
                )
            } else {
                lastPayPayload = null
                _state.value = CheckoutState.Collecting(
                    totalVnd = shownTotalVnd,
                    tenderedVnd = payload.tenderedVnd,
                    working = false,
                    outcomeUnknown = false,
                    message = R.string.error_generic,
                )
            }
            return
        }

        val paidSession = payResult.getOrElse { error ->
            if (isUnknownError(error)) {
                val fresh = store.state.value.session
                if (fresh != null && isSettledWithPayment(fresh)) {
                    recoverSettledPayment(fresh)
                } else {
                    _state.value = CheckoutState.Collecting(
                        totalVnd = shownTotalVnd,
                        tenderedVnd = payload.tenderedVnd,
                        working = false,
                        outcomeUnknown = true,
                        message = R.string.checkout_unknown_outcome,
                    )
                }
            } else {
                lastPayPayload = null
                val freshTotal = store.state.value.session?.let(::amountDue) ?: shownTotalVnd
                _state.value = CheckoutState.Collecting(
                    totalVnd = if (freshTotal > 0L) freshTotal else shownTotalVnd,
                    tenderedVnd = payload.tenderedVnd,
                    working = false,
                    outcomeUnknown = false,
                    message = messageRes(error),
                )
            }
            return
        }

        store.applySession(paidSession)
        lastPayPayload = null
        paidSessionId = paidSession.id
        ids.paymentDone()

        val serverPayment = findCheckById(paidSession, payload.checkId)
            ?.let { check -> latestPayment(paidSession.copy(checks = listOf(check))) }
            ?: latestPayment(paidSession)
        val appliedVnd = serverPayment?.appliedAmountVnd ?: payload.appliedVnd
        val changeVnd = serverPayment?.changeDueVnd ?: 0L

        _state.value = CheckoutState.Paid(
            appliedVnd = appliedVnd,
            changeVnd = changeVnd,
            submit = SubmitStatus.SENDING,
            submitError = null,
        )
        runSubmit(paidSession.id)
    }

    private suspend fun recoverSettledPayment(session: ServiceSession) {
        lastPayPayload = null
        paidSessionId = session.id
        ids.paymentDone()
        val payment = latestPayment(session)
        _state.value = CheckoutState.Paid(
            appliedVnd = payment?.appliedAmountVnd ?: 0L,
            changeVnd = payment?.changeDueVnd ?: 0L,
            submit = SubmitStatus.SENDING,
            submitError = null,
        )
        runSubmit(session.id)
    }

    private suspend fun runSubmit(sessionId: String) {
        val submitReqId = ids.submitId()
        val result = store.command { api -> api.submit(sessionId, submitReqId) }
        if (result == null) {
            updatePaidSubmit(SubmitStatus.FAILED, R.string.error_generic)
            return
        }
        result.fold(
            onSuccess = { submitted ->
                store.applySession(submitted)
                ids.submitDone()
                updatePaidSubmit(SubmitStatus.SENT, null)
            },
            onFailure = { error ->
                if (error is PosApiException && error.code in SUBMIT_ALREADY_DONE_CODES) {
                    ids.submitDone()
                    updatePaidSubmit(SubmitStatus.SENT, null)
                } else {
                    updatePaidSubmit(SubmitStatus.FAILED, messageRes(error))
                }
            },
        )
    }

    private fun updatePaidSubmit(status: SubmitStatus, @StringRes errorRes: Int?) {
        val current = _state.value as? CheckoutState.Paid ?: return
        _state.value = current.copy(submit = status, submitError = errorRes)
    }

    private fun isSettledWithPayment(session: ServiceSession): Boolean =
        selectOpenCheck(session) == null && latestPayment(session) != null

    private fun hasMultipleOpenChecks(session: ServiceSession): Boolean =
        listLiveChecks(session).count { it.state == CHECK_OPEN } > 1

    private fun isUnknownError(error: Throwable): Boolean = when (error) {
        is PosApiException -> error.isOutcomeUnknown
        is IOException -> true
        else -> false
    }

    companion object {
        private const val CHECK_OPEN = "OPEN"

        val COMMIT_FAILURE_CODES: Set<String> = setOf(
            "EMPTY_DRAFT",
            "COMMIT_MENU_ITEM_UNAVAILABLE",
            "COMMIT_MENU_ITEM_RETIRED",
            "COMMIT_SIZE_REQUIRED",
            "COMMIT_SIZE_INVALID",
            "COMMIT_SIZE_UNAVAILABLE",
            "COMMIT_SIZE_RETIRED",
            "COMMIT_MODIFIER_OPTION_INVALID",
            "COMMIT_MODIFIER_OPTION_UNAVAILABLE",
            "COMMIT_MODIFIER_OPTION_RETIRED",
            "COMMIT_MODIFIER_GROUP_INVALID",
            "COMMIT_MODIFIER_GROUP_RETIRED",
        )

        val SUBMIT_ALREADY_DONE_CODES: Set<String> = setOf("NOTHING_TO_SUBMIT")
    }
}
