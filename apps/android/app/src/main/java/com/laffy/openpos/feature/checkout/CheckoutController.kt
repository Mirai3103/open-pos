package com.laffy.openpos.feature.checkout

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.VietQrBeneficiary
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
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
import com.laffy.openpos.feature.sales.session.PayPayload
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.feature.sales.session.SessionCommandScope
import com.laffy.openpos.feature.sales.session.SessionErrors
import com.laffy.openpos.feature.sales.session.SubmitOutcome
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
        val outcomeUnknown: Boolean,
        @StringRes val message: Int?,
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
 * Payment dialog state over the shared Service Session module: cash tender,
 * offline VietQR snapshot, recovery, `Collecting` -> `Paid`. Command serialization,
 * busy state, commit/pay/submit request ids, and the zero-bill gate live in
 * [ServiceSessionCommands].
 */
class CheckoutController(
    private val store: SaleStore,
    private val sessionCommands: ServiceSessionCommands,
) {
    private val scope: CoroutineScope get() = store.commands.scope
    private val _state = MutableStateFlow<CheckoutState>(CheckoutState.Closed)
    val state: StateFlow<CheckoutState> = _state.asStateFlow()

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
        if (sessionCommands.isBusy() || current.outcomeUnknown || sessionCommands.checkoutZeroPending()) return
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
        if (sessionCommands.isBusy() || current.outcomeUnknown || sessionCommands.checkoutZeroPending()) return
        _state.value = current.copy(
            tenderedVnd = vnd.coerceAtLeast(0L),
            message = null,
        )
    }

    /** Commits a drafting takeaway order to obtain a frozen Check and VietQR transfer reference. */
    suspend fun prepareQr() {
        val initial = _state.value as? CheckoutState.Collecting ?: return
        if (
            initial.outcomeUnknown ||
            sessionCommands.checkoutZeroPending() ||
            initial.isDineIn ||
            initial.isCommitted
        ) {
            return
        }
        if (sessionCommands.isBusy()) return
        sessionCommands.checkoutFlow { executePrepareQr(initial) }
    }

    suspend fun confirm() {
        val initial = _state.value as? CheckoutState.Collecting ?: return
        if (sessionCommands.isBusy() || sessionCommands.checkoutZeroPending()) return
        sessionCommands.checkoutFlow { executeConfirm(initial) }
    }

    suspend fun resubmit() {
        val current = _state.value as? CheckoutState.Paid ?: return
        if (current.submit == null || current.submit == SubmitStatus.SENDING) return
        val targetSessionId = paidSessionId ?: return
        if (store.state.value.session?.id != targetSessionId) return
        if (sessionCommands.isBusy()) return
        sessionCommands.checkoutFlow {
            val active = _state.value as? CheckoutState.Paid ?: return@checkoutFlow
            _state.value = active.copy(submit = SubmitStatus.SENDING, submitError = null)
            runSubmit(targetSessionId)
        }
    }

    /** Submits an already-paid `AWAITING_SUBMIT` order directly from the order panel. */
    suspend fun submitActiveOrder() {
        val session = store.state.value.session ?: return
        if (derivePosPhase(session) != PosPhase.AWAITING_SUBMIT) return
        if (sessionCommands.isBusy()) return
        sessionCommands.checkoutFlow {
            when (val outcome = sessionCommands.checkout.submit(this, session.id)) {
                is SubmitOutcome.Submitted -> {
                    applySession(outcome.session)
                    store.dismissNotice()
                }

                SubmitOutcome.AlreadyDone -> store.dismissNotice()

                is SubmitOutcome.Failed -> store.showNotice(messageRes(outcome.error))
            }
        }
    }

    fun close() {
        val current = _state.value
        when (current) {
            CheckoutState.Closed -> return
            is CheckoutState.Collecting ->
                if (sessionCommands.isBusy() || current.outcomeUnknown || sessionCommands.checkoutZeroPending()) {
                    return
                }

            is CheckoutState.Paid -> if (current.submit == SubmitStatus.SENDING) return
        }
        if (sessionCommands.isBusy()) return
        clearTransientState()
        _state.value = CheckoutState.Closed
    }

    fun nextCustomer() {
        val current = _state.value
        if (
            current is CheckoutState.Collecting &&
            (sessionCommands.isBusy() || current.outcomeUnknown || sessionCommands.checkoutZeroPending())
        ) {
            return
        }
        if (current is CheckoutState.Paid && current.submit == SubmitStatus.SENDING) return
        if (sessionCommands.isBusy()) return
        clearTransientState()
        lastSessionId = null
        sessionCommands.clearCheckoutSlots()
        _state.value = CheckoutState.Closed
        sessionCommands.hold()
    }

    /** Clears checkout state, retry payload, and request ids (e.g. on sign-out). */
    fun reset() {
        clearTransientState()
        lastSessionId = store.state.value.session?.id
        sessionCommands.clearCheckoutSlots()
        sessionCommands.clearCheckoutZero()
        _state.value = CheckoutState.Closed
    }

    private fun clearPaymentSlots() {
        sessionCommands.checkout.clearPaymentSlots(store.commands)
    }

    private fun clearTransientState() {
        dineInSnapshot = null
        lastBeneficiary = null
        lastPayPayload = null
        paidSessionId = null
        pendingZeroMode = null
    }

    private fun confirmZeroCommit(): suspend () -> Boolean = confirmZero@{
        if (sessionCommands.isBusy()) return@confirmZero false
        if (_state.value !is CheckoutState.Collecting) return@confirmZero false
        if (!sessionCommands.checkoutZeroPending() || pendingZeroMode == null) return@confirmZero false
        var confirmed = false
        sessionCommands.checkoutFlow {
            val active = _state.value as? CheckoutState.Collecting ?: return@checkoutFlow
            val activeMode = pendingZeroMode ?: return@checkoutFlow
            if (!sessionCommands.checkoutZeroPending()) return@checkoutFlow
            pendingZeroMode = null
            sessionCommands.clearCheckoutZero()
            confirmed = true
            when (activeMode) {
                is PendingZeroMode.Cash -> {
                    val saleSession = store.state.value.session
                    if (saleSession == null) {
                        clearTransientState()
                        _state.value = CheckoutState.Closed
                        return@checkoutFlow
                    }
                    executeConfirmCash(
                        initial = active.copy(tenderedVnd = activeMode.tenderedVnd),
                        session = saleSession,
                        confirmZero = true,
                    )
                }

                PendingZeroMode.PrepareQr -> {
                    executePrepareQr(active, confirmZero = true)
                }
            }
        }
        confirmed
    }

    private fun dismissZeroCommit() {
        if (sessionCommands.isBusy()) return
        if (_state.value !is CheckoutState.Collecting) return
        pendingZeroMode = null
        sessionCommands.clearCheckoutZero()
    }

    private fun onSaleStateChanged(sale: com.laffy.openpos.feature.sales.SaleState) {
        val currentSessionId = sale.session?.id
        if (currentSessionId != lastSessionId) {
            val current = _state.value
            val isUnknownCollecting = current is CheckoutState.Collecting && current.outcomeUnknown
            val isSendingPaid = current is CheckoutState.Paid && current.submit == SubmitStatus.SENDING
            if (sessionCommands.isBusy() || isUnknownCollecting || isSendingPaid) {
                return
            }
            lastSessionId = currentSessionId
            sessionCommands.clearCheckoutSlots()
            if (current !is CheckoutState.Closed) {
                clearTransientState()
                _state.value = CheckoutState.Closed
            }
            return
        }

        val current = _state.value as? CheckoutState.Collecting ?: return
        if (sessionCommands.isBusy()) return

        if (current.outcomeUnknown) {
            val session = sale.session ?: return
            val targetCheckId = lastPayPayload?.checkId
            val fallbackMethod = lastPayPayload?.method
            if (isTargetCheckSettled(session, targetCheckId)) {
                scope.launch {
                    sessionCommands.checkoutFlow {
                        val active = _state.value as? CheckoutState.Collecting ?: return@checkoutFlow
                        if (!active.outcomeUnknown) return@checkoutFlow
                        val fresh = store.state.value.session ?: return@checkoutFlow
                        if (!isTargetCheckSettled(fresh, targetCheckId)) return@checkoutFlow
                        recoverSettledPayment(fresh, targetCheckId, fallbackMethod)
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
                sessionCommands.clearCheckoutZero()
                current.copy(
                    isCommitted = committed,
                    totalVnd = newTotal,
                    tenderedVnd = 0L,
                    qr = newQr,
                    message = R.string.checkout_total_changed,
                )
            } else {
                current.copy(
                    isCommitted = committed,
                    qr = newQr,
                )
            }
        }
    }

    private suspend fun SessionCommandScope.executePrepareQr(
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

        _state.value = initial.copy(message = null)
        val commitResult = sessionCommands.checkout.commit(this, session.id, confirmZero)
        val committed = commitResult.getOrElse { error ->
            if (SessionErrors.isZeroUnconfirmed(error, confirmZero)) {
                handleZeroUnconfirmed(session.id, initial, PendingZeroMode.PrepareQr)
                return
            }
            handleCommitError(error, initial)
            return
        }
        applySession(committed)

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
            _state.value = initial.copy(message = R.string.error_check_not_found)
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
            outcomeUnknown = false,
            message = if (changed) R.string.checkout_total_changed else null,
        )
    }

    private suspend fun SessionCommandScope.executeConfirm(initial: CheckoutState.Collecting) {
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

    private suspend fun SessionCommandScope.executeConfirmManualQr(
        initial: CheckoutState.Collecting,
        session: ServiceSession,
    ) {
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
                    _state.value = initial.copy(message = R.string.error_check_not_found)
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
                _state.value = initial.copy(message = R.string.error_check_not_found)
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

    private suspend fun SessionCommandScope.executeConfirmCash(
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
                    _state.value = initial.copy(message = R.string.error_check_not_found)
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

        _state.value = initial.copy(message = null)

        var projection = session
        val didCommit = phase == PosPhase.DRAFTING
        if (didCommit) {
            val commitResult = sessionCommands.checkout.commit(this, session.id, confirmZero)
            val committed = commitResult.getOrElse { error ->
                if (SessionErrors.isZeroUnconfirmed(error, confirmZero)) {
                    handleZeroUnconfirmed(session.id, initial, PendingZeroMode.Cash(initial.tenderedVnd))
                    return
                }
                handleCommitError(error, initial)
                return
            }
            applySession(committed)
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
            _state.value = initial.copy(message = R.string.error_check_not_found)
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
            outcomeUnknown = false,
            message = R.string.checkout_dine_in_total_changed,
        )
        return true
    }

    private suspend fun SessionCommandScope.completeZeroBillTakeaway(
        sessionId: String,
        method: PaymentMethod,
    ) {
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
        _state.value = initial.copy(message = null)
        val amountVnd = zeroConfirmDiscountAmountVnd(currentSession)
        sessionCommands.promptCheckoutZero(
            sessionId = sessionId,
            amountVnd = amountVnd,
            confirm = confirmZeroCommit(),
            dismiss = ::dismissZeroCommit,
        )
    }

    private fun handleCommitError(error: Throwable, initial: CheckoutState.Collecting) {
        if (error is PosApiException && error.code in SessionErrors.COMMIT_FAILURE_CODES) {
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
                    outcomeUnknown = false,
                    message = R.string.checkout_total_changed,
                )
                return
            }
        }

        _state.value = initial.copy(
            outcomeUnknown = false,
            message = messageRes(error),
        )
    }

    private suspend fun SessionCommandScope.executePay(
        payload: PayPayload,
        shownTotalVnd: Long,
        currentState: CheckoutState.Collecting,
    ) {
        lastPayPayload = payload
        _state.value = currentState.copy(
            method = payload.method,
            isCommitted = true,
            totalVnd = shownTotalVnd,
            tenderedVnd = payload.tenderedVnd,
            outcomeUnknown = false,
            message = null,
        )

        val payResult = sessionCommands.checkout.pay(this, payload)
        val paidSession = payResult.getOrElse { error ->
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
                        outcomeUnknown = false,
                        message = if (drifted) R.string.checkout_total_changed else messageRes(error),
                    )
                }
            }
            return
        }

        applySession(paidSession)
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

    private suspend fun SessionCommandScope.recoverSettledPayment(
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

    private suspend fun SessionCommandScope.runSubmit(sessionId: String) {
        when (val outcome = sessionCommands.checkout.submit(this, sessionId)) {
            is SubmitOutcome.Submitted -> {
                applySession(outcome.session)
                updatePaidSubmit(SubmitStatus.SENT, null)
            }

            SubmitOutcome.AlreadyDone -> updatePaidSubmit(SubmitStatus.SENT, null)

            is SubmitOutcome.Failed -> updatePaidSubmit(SubmitStatus.FAILED, messageRes(outcome.error))
        }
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
}
