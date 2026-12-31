package com.laffy.openpos.feature.checkout

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.command.CommandSlot
import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.VietQrBeneficiary
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.amountDue
import com.laffy.openpos.feature.sales.rules.canCollect
import com.laffy.openpos.feature.sales.rules.deriveDineInStatus
import com.laffy.openpos.feature.sales.rules.derivePosPhase
import com.laffy.openpos.feature.sales.rules.findCheckById
import com.laffy.openpos.feature.sales.rules.hasMultipleOpenChecks
import com.laffy.openpos.feature.sales.rules.hasUnsubmittedWork
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.latestPayment
import com.laffy.openpos.feature.sales.rules.paymentTableLabel
import com.laffy.openpos.feature.sales.rules.selectOpenCheck
import com.laffy.openpos.feature.sales.rules.zeroConfirmDiscountAmountVnd
import com.laffy.openpos.feature.vietqr.PaymentQr
import com.laffy.openpos.feature.vietqr.buildPaymentQr
import com.laffy.openpos.feature.vietqr.withSnapshotAmount
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import java.io.IOException
import java.util.concurrent.atomic.AtomicBoolean

data class PayPayload(
    val method: PaymentMethod = PaymentMethod.CASH,
    val checkId: String,
    val appliedVnd: Long,
    val tenderedVnd: Long = 0L,
)

private data class CommitIntent(val sessionId: String, val confirmZero: Boolean)

private data class SubmitIntent(val sessionId: String)

private object CheckoutSlots {
    val commit = CommandSlot<CommitIntent>("checkout.commit")
    val submit = CommandSlot<SubmitIntent>("checkout.submit")
    val pay = CommandSlot<PayPayload>("checkout.pay", sessionScoped = false)
}

enum class SubmitStatus { SENDING, SENT, FAILED }

data class PaymentSnapshot(val checkId: String, val balanceVnd: Long)

fun isPaymentSnapshotStale(captured: PaymentSnapshot?, current: Check?): Boolean {
    if (captured == null) return false
    return current == null || current.id != captured.checkId || current.balanceVnd != captured.balanceVnd
}

sealed interface CheckoutState {
    data object Closed : CheckoutState

    data class Collecting(
        val isDineIn: Boolean,
        val serviceNumber: String?,
        val tableLabel: String?,
        val method: PaymentMethod,
        val isCommitted: Boolean,
        val totalVnd: Long,
        val tenderedVnd: Long,
        val qr: PaymentQr,
        val working: Boolean,
        val outcomeUnknown: Boolean,
        @StringRes val message: Int?,
        val pendingZeroConfirmVnd: Long? = null,
    ) : CheckoutState

    data class Paid(
        val isDineIn: Boolean,
        val method: PaymentMethod,
        val appliedVnd: Long,
        val changeVnd: Long,
        val submit: SubmitStatus?, // null for dine-in
        @StringRes val submitError: Int?,
    ) : CheckoutState
}

/**
 * Orchestrates takeaway and dine-in checkout (cash and offline VietQR) on the
 * app-level [scope] so rotation or leaving the screen mid-payment cannot cancel
 * an in-flight command. All API calls go through [SaleStore.command].
 */
class CheckoutController(
    private val store: SaleStore,
) {
    private val commands: AppCommands = store.commands
    private val scope: CoroutineScope get() = commands.scope
    private val _state = MutableStateFlow<CheckoutState>(CheckoutState.Closed)
    val state: StateFlow<CheckoutState> = _state.asStateFlow()

    private val inFlight = AtomicBoolean(false)

    @Volatile
    private var dineInSnapshot: PaymentSnapshot? = null

    @Volatile
    private var lastBeneficiary: VietQrBeneficiary? = null

    @Volatile
    private var lastPayPayload: PayPayload? = null

    @Volatile
    private var paidSessionId: String? = null

    @Volatile
    private var lastSessionId: String? = store.state.value.session?.id

    private sealed interface PendingZeroMode {
        data class Cash(val tenderedVnd: Long) : PendingZeroMode
        data object PrepareQr : PendingZeroMode
    }

    @Volatile
    private var pendingZeroMode: PendingZeroMode? = null

    init {
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            store.state.collect(::onSaleStateChanged)
        }
    }

    fun open(initialMethod: PaymentMethod = store.state.value.preferredPaymentMethod) {
        if (_state.value !is CheckoutState.Closed) return
        val sale = store.state.value
        val session = sale.session ?: return
        val beneficiary = sale.storeProfile?.vietqr

        if (isDineIn(session)) {
            val status = deriveDineInStatus(session)
            if (!canCollect(status)) return
            val openCheck = status.openCheck ?: return

            dineInSnapshot = PaymentSnapshot(checkId = openCheck.id, balanceVnd = openCheck.balanceVnd)
            lastBeneficiary = beneficiary
            lastPayPayload = null
            paidSessionId = null
            lastSessionId = session.id

            val qr = buildPaymentQr(
                beneficiary = beneficiary,
                check = withSnapshotAmount(openCheck, openCheck.balanceVnd),
                isCommitted = true,
            )
            _state.value = CheckoutState.Collecting(
                isDineIn = true,
                serviceNumber = session.serviceNumber,
                tableLabel = paymentTableLabel(session),
                method = initialMethod,
                isCommitted = true,
                totalVnd = openCheck.balanceVnd,
                tenderedVnd = 0L,
                qr = qr,
                working = false,
                outcomeUnknown = false,
                message = null,
            )
        } else {
            val phase = derivePosPhase(session)
            if (phase != PosPhase.DRAFTING && phase != PosPhase.AWAITING_PAYMENT) return
            if (phase == PosPhase.DRAFTING && (sale.shiftOpen != true || session.draft?.items.isNullOrEmpty())) return
            if (phase == PosPhase.AWAITING_PAYMENT && hasMultipleOpenChecks(session)) return

            dineInSnapshot = null
            lastBeneficiary = beneficiary
            lastPayPayload = null
            paidSessionId = null
            lastSessionId = session.id

            val committed = phase == PosPhase.AWAITING_PAYMENT
            val openCheck = if (committed) selectOpenCheck(session) else null
            val totalVnd = if (committed) openCheck?.balanceVnd ?: amountDue(session) else amountDue(session)
            val qr = buildPaymentQr(
                beneficiary = beneficiary,
                check = openCheck,
                isCommitted = committed,
            )
            _state.value = CheckoutState.Collecting(
                isDineIn = false,
                serviceNumber = session.serviceNumber,
                tableLabel = null,
                method = initialMethod,
                isCommitted = committed,
                totalVnd = totalVnd,
                tenderedVnd = 0L,
                qr = qr,
                working = false,
                outcomeUnknown = false,
                message = null,
            )
        }

        if (sale.storeProfile?.vietqr == null) {
            scope.launch { store.refreshStoreProfile() }
        }
    }

    fun selectMethod(method: PaymentMethod) {
        val current = _state.value as? CheckoutState.Collecting ?: return
        if (current.working || current.outcomeUnknown || current.pendingZeroConfirmVnd != null) return
        if (current.method == method) return
        store.setPreferredPaymentMethod(method)
        _state.value = current.copy(
            method = method,
            message = null,
        )
        if (method == PaymentMethod.MANUAL_QR && store.state.value.storeProfile?.vietqr == null) {
            scope.launch { store.refreshStoreProfile() }
        }
    }

    fun setTender(vnd: Long) {
        val current = _state.value as? CheckoutState.Collecting ?: return
        if (current.working || current.outcomeUnknown || current.pendingZeroConfirmVnd != null) return
        _state.value = current.copy(
            tenderedVnd = vnd.coerceAtLeast(0L),
            message = null,
        )
    }

    /** Commits a drafting takeaway order to obtain a frozen Check and VietQR transfer reference. */
    suspend fun prepareQr() {
        val initial = _state.value as? CheckoutState.Collecting ?: return
        if (
            initial.working ||
            initial.outcomeUnknown ||
            initial.pendingZeroConfirmVnd != null ||
            initial.isDineIn ||
            initial.isCommitted
        ) {
            return
        }
        if (!inFlight.compareAndSet(false, true)) return

        commands.run {
            try {
                executePrepareQr(initial)
            } finally {
                inFlight.set(false)
            }
        }
    }

    suspend fun confirm() {
        val initial = _state.value as? CheckoutState.Collecting ?: return
        if (initial.working || initial.pendingZeroConfirmVnd != null) return
        if (!inFlight.compareAndSet(false, true)) return

        commands.run {
            try {
                executeConfirm(initial)
            } finally {
                inFlight.set(false)
            }
        }
    }

    suspend fun confirmZeroCommit() {
        val current = _state.value as? CheckoutState.Collecting ?: return
        if (current.working || current.pendingZeroConfirmVnd == null || pendingZeroMode == null) return
        if (!inFlight.compareAndSet(false, true)) return

        commands.run work@{
            try {
                val active = _state.value as? CheckoutState.Collecting ?: return@work
                val mode = pendingZeroMode ?: return@work
                if (active.pendingZeroConfirmVnd == null) return@work
                pendingZeroMode = null
                val cleared = active.copy(pendingZeroConfirmVnd = null)
                _state.value = cleared
                when (mode) {
                    is PendingZeroMode.Cash -> {
                        val session = store.state.value.session
                        if (session == null) {
                            clearTransientState()
                            _state.value = CheckoutState.Closed
                            return@work
                        }
                        executeConfirmCash(
                            initial = cleared.copy(tenderedVnd = mode.tenderedVnd),
                            session = session,
                            confirmZero = true,
                        )
                    }

                    PendingZeroMode.PrepareQr -> {
                        executePrepareQr(cleared, confirmZero = true)
                    }
                }
            } finally {
                inFlight.set(false)
            }
        }
    }

    fun dismissZeroCommit() {
        if (inFlight.get()) return
        val current = _state.value as? CheckoutState.Collecting ?: return
        pendingZeroMode = null
        _state.value = current.copy(pendingZeroConfirmVnd = null)
    }

    suspend fun resubmit() {
        val current = _state.value as? CheckoutState.Paid ?: return
        if (current.submit == null || current.submit == SubmitStatus.SENDING) return
        val targetSessionId = paidSessionId ?: return
        if (store.state.value.session?.id != targetSessionId) return
        if (!inFlight.compareAndSet(false, true)) return

        commands.run {
            try {
                _state.value = current.copy(submit = SubmitStatus.SENDING, submitError = null)
                runSubmit(targetSessionId)
            } finally {
                inFlight.set(false)
            }
        }
    }

    /** Submits an already-paid `AWAITING_SUBMIT` order directly from the order panel. */
    suspend fun submitActiveOrder() {
        val session = store.state.value.session ?: return
        if (derivePosPhase(session) != PosPhase.AWAITING_SUBMIT) return
        if (!inFlight.compareAndSet(false, true)) return

        commands.run work@{
            try {
                val intent = SubmitIntent(session.id)
                var ticket: CommandTicket<SubmitIntent>? = null
                val result = store.command { api ->
                    val currentTicket = commands.request(CheckoutSlots.submit, intent)
                    ticket = currentTicket
                    api.submit(session.id, currentTicket.requestId)
                } ?: return@work
                result.fold(
                    onSuccess = { submitted ->
                        ticket?.let { commands.succeed(it) }
                        store.applySession(submitted)
                        store.dismissNotice()
                    },
                    onFailure = { error ->
                        ticket?.let { commands.fail(it, error) }
                        if (error is PosApiException && error.code in SUBMIT_ALREADY_DONE_CODES) {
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
    }

    fun close() {
        val current = _state.value
        when (current) {
            CheckoutState.Closed -> return
            is CheckoutState.Collecting ->
                if (current.working || current.outcomeUnknown || current.pendingZeroConfirmVnd != null) return
            is CheckoutState.Paid -> if (current.submit == SubmitStatus.SENDING) return
        }
        if (inFlight.get()) return
        clearTransientState()
        _state.value = CheckoutState.Closed
    }

    fun nextCustomer() {
        val current = _state.value
        if (
            current is CheckoutState.Collecting &&
            (current.working || current.outcomeUnknown || current.pendingZeroConfirmVnd != null)
        ) {
            return
        }
        if (current is CheckoutState.Paid && current.submit == SubmitStatus.SENDING) return
        if (inFlight.get()) return
        clearTransientState()
        lastSessionId = null
        clearCheckoutSlots()
        _state.value = CheckoutState.Closed
        store.hold()
    }

    /** Clears checkout state, retry payload, and request ids (e.g. on sign-out). */
    fun reset() {
        clearTransientState()
        lastSessionId = store.state.value.session?.id
        clearCheckoutSlots()
        _state.value = CheckoutState.Closed
    }

    private fun clearCheckoutSlots() {
        commands.clear(CheckoutSlots.commit)
        commands.clear(CheckoutSlots.submit)
        commands.clear(CheckoutSlots.pay)
    }

    private fun clearPaymentSlots() {
        commands.clear(CheckoutSlots.pay)
        commands.clear(CheckoutSlots.commit)
    }

    private fun clearTransientState() {
        dineInSnapshot = null
        lastBeneficiary = null
        lastPayPayload = null
        paidSessionId = null
        pendingZeroMode = null
    }

    private fun onSaleStateChanged(sale: SaleState) {
        val currentSessionId = sale.session?.id
        if (currentSessionId != lastSessionId) {
            val current = _state.value
            val isWorkingCollecting = current is CheckoutState.Collecting && current.working
            val isUnknownCollecting = current is CheckoutState.Collecting && current.outcomeUnknown
            val isSendingPaid = current is CheckoutState.Paid && current.submit == SubmitStatus.SENDING
            if (inFlight.get() || isWorkingCollecting || isUnknownCollecting || isSendingPaid) {
                return
            }
            lastSessionId = currentSessionId
            clearCheckoutSlots()
            if (current !is CheckoutState.Closed) {
                clearTransientState()
                _state.value = CheckoutState.Closed
            }
            return
        }

        val current = _state.value as? CheckoutState.Collecting ?: return
        if (current.working || inFlight.get()) return

        if (current.outcomeUnknown) {
            val session = sale.session ?: return
            val targetCheckId = lastPayPayload?.checkId
            if (isTargetCheckSettled(session, targetCheckId) && inFlight.compareAndSet(false, true)) {
                scope.launch {
                    try {
                        recoverSettledPayment(session, targetCheckId, lastPayPayload?.method)
                    } finally {
                        inFlight.set(false)
                    }
                }
            }
            return
        }

        val session = sale.session
        if (session == null) {
            clearTransientState()
            _state.value = CheckoutState.Closed
            return
        }

        val beneficiary = sale.storeProfile?.vietqr
        val beneficiaryChanged = beneficiary != lastBeneficiary

        if (current.isDineIn) {
            if (hasMultipleOpenChecks(session)) {
                clearTransientState()
                _state.value = CheckoutState.Closed
                return
            }
            val openCheck = selectOpenCheck(session)
            if (openCheck == null) {
                clearTransientState()
                _state.value = CheckoutState.Closed
                return
            }
            if (beneficiaryChanged) {
                lastBeneficiary = beneficiary
                val snapshot = dineInSnapshot
                val targetCheck = snapshot?.let { findCheckById(session, it.checkId) } ?: openCheck
                val qrCheck = if (snapshot != null) {
                    withSnapshotAmount(targetCheck, snapshot.balanceVnd)
                } else {
                    targetCheck
                }
                _state.value = current.copy(
                    qr = buildPaymentQr(beneficiary, qrCheck, isCommitted = true),
                )
            }
            return
        }

        val phase = derivePosPhase(session)
        if (phase != PosPhase.DRAFTING && phase != PosPhase.AWAITING_PAYMENT) {
            clearTransientState()
            _state.value = CheckoutState.Closed
            return
        }

        val committed = phase == PosPhase.AWAITING_PAYMENT
        val openCheck = if (committed) selectOpenCheck(session) else null
        val newTotal = amountDue(session)
        val totalChanged = newTotal != current.totalVnd
        if (totalChanged || beneficiaryChanged || committed != current.isCommitted) {
            lastBeneficiary = beneficiary
            val newQr = buildPaymentQr(beneficiary, openCheck, isCommitted = committed)
            _state.value = if (totalChanged) {
                pendingZeroMode = null
                current.copy(
                    isCommitted = committed,
                    totalVnd = newTotal,
                    tenderedVnd = 0L,
                    qr = newQr,
                    message = R.string.checkout_total_changed,
                    pendingZeroConfirmVnd = null,
                )
            } else {
                current.copy(
                    isCommitted = committed,
                    qr = newQr,
                )
            }
        }
    }

    private suspend fun executePrepareQr(
        initial: CheckoutState.Collecting,
        confirmZero: Boolean = false,
    ) {
        val sale = store.state.value
        val session = sale.session
        if (session == null) {
            clearTransientState()
            _state.value = CheckoutState.Closed
            return
        }
        if (isDineIn(session)) return

        val phase = derivePosPhase(session)
        if (phase != PosPhase.DRAFTING) {
            if (phase == PosPhase.AWAITING_PAYMENT) {
                val openCheck = selectOpenCheck(session)
                val beneficiary = sale.storeProfile?.vietqr
                lastBeneficiary = beneficiary
                val totalVnd = openCheck?.balanceVnd ?: amountDue(session)
                val changed = totalVnd != initial.totalVnd
                _state.value = initial.copy(
                    isCommitted = true,
                    totalVnd = totalVnd,
                    tenderedVnd = if (changed) 0L else initial.tenderedVnd,
                    qr = buildPaymentQr(beneficiary, openCheck, isCommitted = true),
                    working = false,
                    outcomeUnknown = false,
                    message = if (changed) R.string.checkout_total_changed else null,
                )
            } else if (isSettledWithPayment(session)) {
                recoverSettledPayment(session, fallbackMethod = initial.method)
            } else {
                clearTransientState()
                _state.value = CheckoutState.Closed
            }
            return
        }

        _state.value = initial.copy(working = true, message = null)
        val commitIntent = CommitIntent(session.id, confirmZero)
        var commitTicket: CommandTicket<CommitIntent>? = null
        val commitResult = store.command { api ->
            val ticket = commands.request(CheckoutSlots.commit, commitIntent)
            commitTicket = ticket
            api.commit(session.id, ticket.requestId, confirmZero)
        }
        if (commitResult == null) {
            _state.value = initial.copy(working = false, message = R.string.error_generic)
            return
        }
        val committed = commitResult.getOrElse { error ->
            commitTicket?.let { commands.fail(it, error) }
            if (isZeroUnconfirmed(error, confirmZero)) {
                handleZeroUnconfirmed(session.id, initial, PendingZeroMode.PrepareQr)
                return
            }
            handleCommitError(error, initial)
            return
        }
        commitTicket?.let { commands.succeed(it) }
        store.applySession(committed)

        val openCheck = selectOpenCheck(committed)
        if (openCheck == null) {
            if (hasUnsubmittedWork(committed)) {
                completeZeroBillTakeaway(committed.id, initial.method)
                return
            }
            if (isSettledWithPayment(committed)) {
                recoverSettledPayment(committed, fallbackMethod = initial.method)
                return
            }
            _state.value = initial.copy(working = false, message = R.string.error_check_not_found)
            return
        }

        val beneficiary = store.state.value.storeProfile?.vietqr
        lastBeneficiary = beneficiary
        val committedBalanceVnd = openCheck.balanceVnd
        val changed = committedBalanceVnd != initial.totalVnd
        _state.value = initial.copy(
            isCommitted = true,
            totalVnd = committedBalanceVnd,
            tenderedVnd = if (changed) 0L else initial.tenderedVnd,
            qr = buildPaymentQr(beneficiary, openCheck, isCommitted = true),
            working = false,
            outcomeUnknown = false,
            message = if (changed) R.string.checkout_total_changed else null,
        )
    }

    private suspend fun executeConfirm(initial: CheckoutState.Collecting) {
        val session = store.state.value.session
        val retryPayload = lastPayPayload
        if (initial.outcomeUnknown && retryPayload != null) {
            if (session != null && isTargetCheckSettled(session, retryPayload.checkId)) {
                recoverSettledPayment(session, retryPayload.checkId, retryPayload.method)
            } else {
                executePay(
                    payload = retryPayload,
                    shownTotalVnd = initial.totalVnd,
                    currentState = initial,
                    wasOutcomeUnknown = true,
                )
            }
            return
        }

        if (session == null) {
            clearTransientState()
            _state.value = CheckoutState.Closed
            return
        }

        if (initial.method == PaymentMethod.MANUAL_QR) {
            executeConfirmManualQr(initial, session)
        } else {
            executeConfirmCash(initial, session)
        }
    }

    private suspend fun executeConfirmManualQr(initial: CheckoutState.Collecting, session: ServiceSession) {
        if (!initial.isCommitted && !initial.isDineIn) {
            executePrepareQr(initial)
            return
        }

        if (initial.isDineIn) {
            if (hasMultipleOpenChecks(session)) {
                clearTransientState()
                _state.value = CheckoutState.Closed
                return
            }
            val openCheck = selectOpenCheck(session)
            if (openCheck == null) {
                if (isTargetCheckSettled(session, dineInSnapshot?.checkId)) {
                    recoverSettledPayment(session, dineInSnapshot?.checkId, PaymentMethod.MANUAL_QR)
                } else {
                    _state.value = initial.copy(working = false, message = R.string.error_check_not_found)
                }
                return
            }
            if (rejectIfDineInSnapshotStale(initial, openCheck)) return
            val payload = PayPayload(
                method = PaymentMethod.MANUAL_QR,
                checkId = openCheck.id,
                appliedVnd = openCheck.balanceVnd,
                tenderedVnd = 0L,
            )
            executePay(payload, shownTotalVnd = openCheck.balanceVnd, currentState = initial)
            return
        }

        val phase = derivePosPhase(session)
        if (phase != PosPhase.DRAFTING && phase != PosPhase.AWAITING_PAYMENT) {
            if (isSettledWithPayment(session)) {
                recoverSettledPayment(session, fallbackMethod = PaymentMethod.MANUAL_QR)
            } else {
                clearTransientState()
                _state.value = CheckoutState.Closed
            }
            return
        }
        if (phase == PosPhase.DRAFTING) {
            executePrepareQr(initial)
            return
        }

        val openCheck = selectOpenCheck(session)
        if (openCheck == null) {
            if (isSettledWithPayment(session)) {
                recoverSettledPayment(session, fallbackMethod = PaymentMethod.MANUAL_QR)
            } else {
                _state.value = initial.copy(working = false, message = R.string.error_check_not_found)
            }
            return
        }

        val beneficiary = store.state.value.storeProfile?.vietqr
        lastBeneficiary = beneficiary
        val updatedQr = buildPaymentQr(beneficiary, openCheck, isCommitted = true)
        val balanceVnd = openCheck.balanceVnd
        if (balanceVnd != initial.totalVnd) {
            lastPayPayload = null
            _state.value = initial.copy(
                isCommitted = true,
                totalVnd = balanceVnd,
                tenderedVnd = 0L,
                qr = updatedQr,
                working = false,
                outcomeUnknown = false,
                message = R.string.checkout_total_changed,
            )
            return
        }

        val payload = PayPayload(
            method = PaymentMethod.MANUAL_QR,
            checkId = openCheck.id,
            appliedVnd = balanceVnd,
            tenderedVnd = 0L,
        )
        executePay(
            payload = payload,
            shownTotalVnd = balanceVnd,
            currentState = initial.copy(isCommitted = true, totalVnd = balanceVnd, qr = updatedQr),
        )
    }

    private suspend fun executeConfirmCash(
        initial: CheckoutState.Collecting,
        session: ServiceSession,
        confirmZero: Boolean = false,
    ) {
        if (initial.totalVnd > 0L && initial.tenderedVnd < initial.totalVnd) {
            return
        }

        if (initial.isDineIn) {
            if (hasMultipleOpenChecks(session)) {
                clearTransientState()
                _state.value = CheckoutState.Closed
                return
            }
            val openCheck = selectOpenCheck(session)
            if (openCheck == null) {
                if (isTargetCheckSettled(session, dineInSnapshot?.checkId)) {
                    recoverSettledPayment(session, dineInSnapshot?.checkId, PaymentMethod.CASH)
                } else {
                    _state.value = initial.copy(working = false, message = R.string.error_check_not_found)
                }
                return
            }
            if (rejectIfDineInSnapshotStale(initial, openCheck)) return
            val payload = PayPayload(
                method = PaymentMethod.CASH,
                checkId = openCheck.id,
                appliedVnd = openCheck.balanceVnd,
                tenderedVnd = initial.tenderedVnd,
            )
            executePay(payload, shownTotalVnd = openCheck.balanceVnd, currentState = initial)
            return
        }

        val phase = derivePosPhase(session)
        if (phase != PosPhase.DRAFTING && phase != PosPhase.AWAITING_PAYMENT) {
            if (isSettledWithPayment(session)) {
                recoverSettledPayment(session, fallbackMethod = PaymentMethod.CASH)
            } else {
                clearTransientState()
                _state.value = CheckoutState.Closed
            }
            return
        }

        _state.value = initial.copy(working = true, message = null)

        var projection = session
        val didCommit = phase == PosPhase.DRAFTING
        if (didCommit) {
            val commitIntent = CommitIntent(session.id, confirmZero)
            var commitTicket: CommandTicket<CommitIntent>? = null
            val commitResult = store.command { api ->
                val ticket = commands.request(CheckoutSlots.commit, commitIntent)
                commitTicket = ticket
                api.commit(session.id, ticket.requestId, confirmZero)
            }
            if (commitResult == null) {
                _state.value = initial.copy(working = false, message = R.string.error_generic)
                return
            }
            val committed = commitResult.getOrElse { error ->
                commitTicket?.let { commands.fail(it, error) }
                if (isZeroUnconfirmed(error, confirmZero)) {
                    handleZeroUnconfirmed(session.id, initial, PendingZeroMode.Cash(initial.tenderedVnd))
                    return
                }
                handleCommitError(error, initial)
                return
            }
            commitTicket?.let { commands.succeed(it) }
            store.applySession(committed)
            projection = committed
        }

        val openCheck = selectOpenCheck(projection)
        if (openCheck == null) {
            if (didCommit && hasUnsubmittedWork(projection)) {
                completeZeroBillTakeaway(projection.id, PaymentMethod.CASH)
                return
            }
            if (isSettledWithPayment(projection)) {
                recoverSettledPayment(projection, fallbackMethod = PaymentMethod.CASH)
                return
            }
            _state.value = initial.copy(working = false, message = R.string.error_check_not_found)
            return
        }

        val beneficiary = store.state.value.storeProfile?.vietqr
        lastBeneficiary = beneficiary
        val updatedQr = buildPaymentQr(beneficiary, openCheck, isCommitted = true)
        val committedBalanceVnd = openCheck.balanceVnd
        if (committedBalanceVnd != initial.totalVnd) {
            lastPayPayload = null
            _state.value = initial.copy(
                isCommitted = true,
                totalVnd = committedBalanceVnd,
                tenderedVnd = 0L,
                qr = updatedQr,
                working = false,
                outcomeUnknown = false,
                message = R.string.checkout_total_changed,
            )
            return
        }

        val payload = PayPayload(
            method = PaymentMethod.CASH,
            checkId = openCheck.id,
            appliedVnd = committedBalanceVnd,
            tenderedVnd = initial.tenderedVnd,
        )
        executePay(
            payload = payload,
            shownTotalVnd = committedBalanceVnd,
            currentState = initial.copy(isCommitted = true, totalVnd = committedBalanceVnd, qr = updatedQr),
        )
    }

    private fun rejectIfDineInSnapshotStale(
        initial: CheckoutState.Collecting,
        openCheck: Check,
    ): Boolean {
        if (!isPaymentSnapshotStale(dineInSnapshot, openCheck)) return false
        val beneficiary = store.state.value.storeProfile?.vietqr
        dineInSnapshot = PaymentSnapshot(checkId = openCheck.id, balanceVnd = openCheck.balanceVnd)
        lastBeneficiary = beneficiary
        lastPayPayload = null
        _state.value = initial.copy(
            totalVnd = openCheck.balanceVnd,
            tenderedVnd = 0L,
            qr = buildPaymentQr(beneficiary, openCheck, isCommitted = true),
            working = false,
            outcomeUnknown = false,
            message = R.string.checkout_dine_in_total_changed,
        )
        return true
    }

    private suspend fun completeZeroBillTakeaway(sessionId: String, method: PaymentMethod) {
        clearTransientState()
        clearPaymentSlots()
        paidSessionId = sessionId
        _state.value = CheckoutState.Paid(
            isDineIn = false,
            method = method,
            appliedVnd = 0L,
            changeVnd = 0L,
            submit = SubmitStatus.SENDING,
            submitError = null,
        )
        runSubmit(sessionId)
    }

    private fun isZeroUnconfirmed(error: Throwable, confirmZero: Boolean): Boolean =
        error is PosApiException &&
            error.code == ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED &&
            !confirmZero

    private fun handleZeroUnconfirmed(
        sessionId: String,
        initial: CheckoutState.Collecting,
        mode: PendingZeroMode,
    ) {
        val currentSession = store.state.value.session
        if (currentSession?.id != sessionId) {
            clearTransientState()
            _state.value = CheckoutState.Closed
            return
        }
        pendingZeroMode = mode
        _state.value = initial.copy(
            working = false,
            pendingZeroConfirmVnd = zeroConfirmDiscountAmountVnd(currentSession),
            message = null,
        )
    }

    private fun handleCommitError(error: Throwable, initial: CheckoutState.Collecting) {
        if (error is PosApiException && error.code in COMMIT_FAILURE_CODES) {
            clearTransientState()
            _state.value = CheckoutState.Closed
            store.showNotice(messageRes(error))
            return
        }

        val fresh = store.state.value.session
        val openCheck = fresh?.let(::selectOpenCheck)
        if (fresh != null && openCheck != null) {
            val freshTotal = amountDue(fresh)
            if (freshTotal != initial.totalVnd) {
                val beneficiary = store.state.value.storeProfile?.vietqr
                lastBeneficiary = beneficiary
                _state.value = initial.copy(
                    isCommitted = true,
                    totalVnd = freshTotal,
                    tenderedVnd = 0L,
                    qr = buildPaymentQr(beneficiary, openCheck, isCommitted = true),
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
        currentState: CheckoutState.Collecting,
        wasOutcomeUnknown: Boolean = false,
    ) {
        lastPayPayload = payload
        _state.value = currentState.copy(
            method = payload.method,
            isCommitted = true,
            totalVnd = shownTotalVnd,
            tenderedVnd = payload.tenderedVnd,
            working = true,
            outcomeUnknown = false,
            message = null,
        )

        var payTicket: CommandTicket<PayPayload>? = null
        val payResult = store.command { api ->
            val ticket = commands.request(CheckoutSlots.pay, payload)
            payTicket = ticket
            when (payload.method) {
                PaymentMethod.CASH -> api.payCash(
                    checkId = payload.checkId,
                    appliedVnd = payload.appliedVnd,
                    tenderedVnd = payload.tenderedVnd,
                    requestId = ticket.requestId,
                )

                PaymentMethod.MANUAL_QR -> api.payManualQr(
                    checkId = payload.checkId,
                    appliedVnd = payload.appliedVnd,
                    requestId = ticket.requestId,
                )
            }
        }
        if (payResult == null) {
            if (wasOutcomeUnknown) {
                _state.value = currentState.copy(
                    method = payload.method,
                    isCommitted = true,
                    totalVnd = shownTotalVnd,
                    tenderedVnd = payload.tenderedVnd,
                    working = false,
                    outcomeUnknown = true,
                    message = R.string.checkout_unknown_outcome,
                )
            } else {
                lastPayPayload = null
                _state.value = currentState.copy(
                    method = payload.method,
                    isCommitted = true,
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
            payTicket?.let { commands.fail(it, error) }
            if (isUnknownError(error)) {
                val fresh = store.state.value.session
                if (fresh != null && isTargetCheckSettled(fresh, payload.checkId)) {
                    recoverSettledPayment(fresh, payload.checkId, payload.method)
                } else {
                    _state.value = currentState.copy(
                        method = payload.method,
                        isCommitted = true,
                        totalVnd = shownTotalVnd,
                        tenderedVnd = payload.tenderedVnd,
                        working = false,
                        outcomeUnknown = true,
                        message = R.string.checkout_unknown_outcome,
                    )
                }
            } else {
                lastPayPayload = null
                if (currentState.isDineIn) {
                    val freshSession = store.state.value.session
                    val openCheck = freshSession?.let(::selectOpenCheck)
                    when {
                        freshSession == null || hasMultipleOpenChecks(freshSession) -> {
                            clearTransientState()
                            _state.value = CheckoutState.Closed
                        }

                        openCheck == null -> {
                            if (isTargetCheckSettled(freshSession, payload.checkId)) {
                                recoverSettledPayment(freshSession, payload.checkId, payload.method)
                            } else {
                                clearTransientState()
                                _state.value = CheckoutState.Closed
                            }
                        }

                        isPaymentSnapshotStale(dineInSnapshot, openCheck) -> {
                            rejectIfDineInSnapshotStale(currentState, openCheck)
                        }

                        else -> {
                            _state.value = currentState.copy(
                                method = payload.method,
                                isCommitted = true,
                                totalVnd = shownTotalVnd,
                                tenderedVnd = payload.tenderedVnd,
                                working = false,
                                outcomeUnknown = false,
                                message = messageRes(error),
                            )
                        }
                    }
                } else {
                    val freshSession = store.state.value.session
                    val openCheck = freshSession?.let(::selectOpenCheck)
                    val beneficiary = store.state.value.storeProfile?.vietqr
                    lastBeneficiary = beneficiary
                    val freshTotal = freshSession?.let(::amountDue)?.takeIf { it > 0L } ?: shownTotalVnd
                    val drifted = freshTotal != shownTotalVnd
                    val updatedQr = buildPaymentQr(beneficiary, openCheck, isCommitted = true)
                    _state.value = currentState.copy(
                        method = payload.method,
                        isCommitted = true,
                        totalVnd = freshTotal,
                        tenderedVnd = if (drifted) 0L else payload.tenderedVnd,
                        qr = updatedQr,
                        working = false,
                        outcomeUnknown = false,
                        message = if (drifted) R.string.checkout_total_changed else messageRes(error),
                    )
                }
            }
            return
        }

        payTicket?.let { commands.succeed(it) }
        store.applySession(paidSession)
        val updatedCheck = findCheckById(paidSession, payload.checkId)
        if (updatedCheck != null && (updatedCheck.state != WireStates.SETTLED || updatedCheck.balanceVnd > 0L)) {
            lastPayPayload = null
            clearPaymentSlots()
            if (store.state.value.session?.id != paidSession.id) {
                clearTransientState()
                _state.value = CheckoutState.Closed
                return
            }
            val beneficiary = store.state.value.storeProfile?.vietqr
            lastBeneficiary = beneficiary
            if (currentState.isDineIn) {
                dineInSnapshot = PaymentSnapshot(
                    checkId = updatedCheck.id,
                    balanceVnd = updatedCheck.balanceVnd,
                )
            }
            val qrCheck = if (currentState.isDineIn) {
                withSnapshotAmount(updatedCheck, updatedCheck.balanceVnd)
            } else {
                updatedCheck
            }
            _state.value = currentState.copy(
                method = payload.method,
                isCommitted = true,
                totalVnd = updatedCheck.balanceVnd,
                tenderedVnd = 0L,
                qr = buildPaymentQr(beneficiary, qrCheck, isCommitted = true),
                working = false,
                outcomeUnknown = false,
                message = if (currentState.isDineIn) {
                    R.string.checkout_dine_in_total_changed
                } else {
                    R.string.checkout_total_changed
                },
            )
            return
        }

        lastPayPayload = null
        dineInSnapshot = null
        lastBeneficiary = null
        paidSessionId = paidSession.id
        clearPaymentSlots()

        val serverPayment = latestPaymentForCheck(paidSession, payload.checkId)
            ?: latestPayment(paidSession)
        val appliedVnd = serverPayment?.appliedAmountVnd ?: payload.appliedVnd
        val changeVnd = if (payload.method == PaymentMethod.MANUAL_QR) {
            0L
        } else {
            serverPayment?.changeDueVnd ?: 0L
        }

        if (currentState.isDineIn) {
            _state.value = CheckoutState.Paid(
                isDineIn = true,
                method = payload.method,
                appliedVnd = appliedVnd,
                changeVnd = changeVnd,
                submit = null,
                submitError = null,
            )
        } else {
            _state.value = CheckoutState.Paid(
                isDineIn = false,
                method = payload.method,
                appliedVnd = appliedVnd,
                changeVnd = changeVnd,
                submit = SubmitStatus.SENDING,
                submitError = null,
            )
            runSubmit(paidSession.id)
        }
    }

    private suspend fun recoverSettledPayment(
        session: ServiceSession,
        checkId: String? = null,
        fallbackMethod: PaymentMethod? = null,
    ) {
        val currentCollecting = _state.value as? CheckoutState.Collecting
        val dineIn = currentCollecting?.isDineIn ?: isDineIn(session)
        val payment = checkId?.let { latestPaymentForCheck(session, it) } ?: latestPayment(session)
        val method = parsePaymentMethod(payment?.method)
            ?: fallbackMethod
            ?: currentCollecting?.method
            ?: PaymentMethod.CASH
        val changeVnd = if (method == PaymentMethod.MANUAL_QR) 0L else payment?.changeDueVnd ?: 0L

        clearTransientState()
        paidSessionId = session.id
        clearPaymentSlots()

        if (dineIn) {
            _state.value = CheckoutState.Paid(
                isDineIn = true,
                method = method,
                appliedVnd = payment?.appliedAmountVnd ?: 0L,
                changeVnd = changeVnd,
                submit = null,
                submitError = null,
            )
        } else {
            _state.value = CheckoutState.Paid(
                isDineIn = false,
                method = method,
                appliedVnd = payment?.appliedAmountVnd ?: 0L,
                changeVnd = changeVnd,
                submit = SubmitStatus.SENDING,
                submitError = null,
            )
            runSubmit(session.id)
        }
    }

    private suspend fun runSubmit(sessionId: String) {
        val intent = SubmitIntent(sessionId)
        var ticket: CommandTicket<SubmitIntent>? = null
        val result = store.command { api ->
            val currentTicket = commands.request(CheckoutSlots.submit, intent)
            ticket = currentTicket
            api.submit(sessionId, currentTicket.requestId)
        }
        if (result == null) {
            updatePaidSubmit(SubmitStatus.FAILED, R.string.error_generic)
            return
        }
        result.fold(
            onSuccess = { submitted ->
                ticket?.let { commands.succeed(it) }
                store.applySession(submitted)
                updatePaidSubmit(SubmitStatus.SENT, null)
            },
            onFailure = { error ->
                if (error is PosApiException && error.code in SUBMIT_ALREADY_DONE_CODES) {
                    ticket?.let { commands.succeed(it) }
                    updatePaidSubmit(SubmitStatus.SENT, null)
                } else {
                    ticket?.let { commands.fail(it, error) }
                    updatePaidSubmit(SubmitStatus.FAILED, messageRes(error))
                }
            },
        )
    }

    private fun updatePaidSubmit(status: SubmitStatus, @StringRes errorRes: Int?) {
        val current = _state.value as? CheckoutState.Paid ?: return
        _state.value = current.copy(submit = status, submitError = errorRes)
    }

    private fun latestPaymentForCheck(session: ServiceSession, checkId: String) =
        findCheckById(session, checkId)?.let { check ->
            latestPayment(session.copy(checks = listOf(check)))
        }

    private fun isTargetCheckSettled(session: ServiceSession, checkId: String?): Boolean {
        if (selectOpenCheck(session) != null) return false
        return if (checkId != null) {
            latestPaymentForCheck(session, checkId) != null
        } else {
            latestPayment(session) != null
        }
    }

    private fun isSettledWithPayment(session: ServiceSession): Boolean =
        selectOpenCheck(session) == null && latestPayment(session) != null

    private fun parsePaymentMethod(raw: String?): PaymentMethod? = when (raw) {
        WireValues.PAYMENT_METHOD_CASH -> PaymentMethod.CASH
        WireValues.PAYMENT_METHOD_MANUAL_QR -> PaymentMethod.MANUAL_QR
        else -> null
    }

    private fun isUnknownError(error: Throwable): Boolean = when (error) {
        is PosApiException -> error.isOutcomeUnknown
        is IOException -> true
        else -> false
    }

    companion object {
        val COMMIT_FAILURE_CODES: Set<String> = setOf(
            ServerErrorCodes.EMPTY_DRAFT,
            ServerErrorCodes.COMMIT_MENU_ITEM_UNAVAILABLE,
            ServerErrorCodes.COMMIT_MENU_ITEM_RETIRED,
            ServerErrorCodes.COMMIT_SIZE_REQUIRED,
            ServerErrorCodes.COMMIT_SIZE_INVALID,
            ServerErrorCodes.COMMIT_SIZE_UNAVAILABLE,
            ServerErrorCodes.COMMIT_SIZE_RETIRED,
            ServerErrorCodes.COMMIT_MODIFIER_OPTION_INVALID,
            ServerErrorCodes.COMMIT_MODIFIER_OPTION_UNAVAILABLE,
            ServerErrorCodes.COMMIT_MODIFIER_OPTION_RETIRED,
            ServerErrorCodes.COMMIT_MODIFIER_GROUP_INVALID,
            ServerErrorCodes.COMMIT_MODIFIER_GROUP_RETIRED,
            ServerErrorCodes.DRAFT_DISCOUNT_CONFLICT,
        )

        val SUBMIT_ALREADY_DONE_CODES: Set<String> = setOf(ServerErrorCodes.NOTHING_TO_SUBMIT)
    }
}
