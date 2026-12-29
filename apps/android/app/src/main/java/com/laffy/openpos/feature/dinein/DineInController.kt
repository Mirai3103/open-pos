package com.laffy.openpos.feature.dinein

import androidx.annotation.StringRes
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.discount.ManualDiscountController
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.DineInIds
import com.laffy.openpos.feature.sales.rules.EMPTY_DINE_IN_IDS
import com.laffy.openpos.feature.sales.rules.SendFailureKind
import com.laffy.openpos.feature.sales.rules.commitDone
import com.laffy.openpos.feature.sales.rules.commitId
import com.laffy.openpos.feature.sales.rules.deriveDineInStatus
import com.laffy.openpos.feature.sales.rules.planSendToBar
import com.laffy.openpos.feature.sales.rules.sendFailed
import com.laffy.openpos.feature.sales.rules.sessionChanged
import com.laffy.openpos.feature.sales.rules.submitDone
import com.laffy.openpos.feature.sales.rules.submitId
import com.laffy.openpos.feature.sales.rules.zeroConfirmDiscountAmountVnd
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.util.concurrent.atomic.AtomicBoolean

data class DineInUiState(
    val sending: Boolean = false,
    @StringRes val sendError: Int? = null,
    val mutating: Boolean = false,
    val pendingZeroConfirmVnd: Long? = null,
)

/**
 * Coordinates multi-step dine-in commands (send to bar, table assignment, merge,
 * draft clear, abandon, round withdrawal, and queued-unit cancellation) on the
 * app-level [scope] so configuration changes cannot interrupt in-flight requests.
 */
class DineInController(
    private val store: SaleStore,
    private val newId: () -> String,
    private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow(DineInUiState())
    val state: StateFlow<DineInUiState> = _state.asStateFlow()

    private val inFlight = AtomicBoolean(false)
    private val stateLock = Any()

    private var lastSessionId: String? = store.state.value.session?.id
    private var ids: DineInIds = EMPTY_DINE_IN_IDS
    private val clearDraftIds = RetryableRequestId(newId)
    private val withdrawIds = RetryableRequestId(newId)
    private val mergeIds = RetryableRequestId(newId)
    private val cancelUnitIds = RetryableRequestId(newId)

    init {
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            store.state.collect(::onSaleStateChanged)
        }
    }

    suspend fun sendToBar(): Boolean = executeSendToBar(confirmZero = false)

    suspend fun confirmZeroSend(): Boolean {
        if (_state.value.pendingZeroConfirmVnd == null) return false
        return executeSendToBar(confirmZero = true)
    }

    fun dismissZeroSend() {
        _state.update { it.copy(pendingZeroConfirmVnd = null) }
    }

    private suspend fun executeSendToBar(confirmZero: Boolean): Boolean {
        val session = store.state.value.session
        if (session == null) {
            if (confirmZero) _state.update { it.copy(pendingZeroConfirmVnd = null) }
            return false
        }
        val sessionId = session.id
        val plan = planSendToBar(deriveDineInStatus(session))
        if (!plan.submit) {
            if (confirmZero) _state.update { it.copy(pendingZeroConfirmVnd = null) }
            return false
        }
        if (!inFlight.compareAndSet(false, true)) return false

        var sent = false
        val job = scope.launch {
            val prevSendError = _state.value.sendError
            try {
                if (!isCurrentSession(sessionId)) return@launch
                _state.update {
                    it.copy(
                        sending = true,
                        sendError = null,
                        pendingZeroConfirmVnd = if (confirmZero) null else it.pendingZeroConfirmVnd,
                    )
                }
                if (plan.commit) {
                    if (confirmZero) {
                        synchronized(stateLock) {
                            if (lastSessionId == sessionId) {
                                ids = commitDone(ids)
                            }
                        }
                    }
                    if (!isCurrentSession(sessionId)) return@launch
                    val commitResult = store.command { api ->
                        val reqId = obtainCommitId(sessionId, confirmZero)
                        api.commit(sessionId, reqId, confirmZero)
                    }
                    if (commitResult == null) {
                        if (isCurrentSession(sessionId)) {
                            _state.update { it.copy(sendError = prevSendError) }
                        }
                        return@launch
                    }
                    val committed = commitResult.getOrElse { error ->
                        if (error is SessionSwitchedException) return@launch
                        if (
                            error is PosApiException &&
                            error.code == ManualDiscountController.CODE_DISCOUNT_ZERO_UNCONFIRMED &&
                            !confirmZero
                        ) {
                            synchronized(stateLock) {
                                if (lastSessionId == sessionId) {
                                    ids = commitDone(ids)
                                }
                            }
                            if (isCurrentSession(sessionId)) {
                                val freshSession = store.state.value.session ?: session
                                _state.update {
                                    it.copy(pendingZeroConfirmVnd = zeroConfirmDiscountAmountVnd(freshSession))
                                }
                            }
                            return@launch
                        }
                        handleSendFailure(sessionId, error, allowAlreadyDone = false)
                        return@launch
                    }
                    store.applySession(committed)
                    synchronized(stateLock) {
                        if (lastSessionId == sessionId) {
                            ids = commitDone(ids)
                        }
                    }
                    if (!isCurrentSession(sessionId)) {
                        return@launch
                    }
                }

                if (!isCurrentSession(sessionId)) return@launch
                val submitResult = store.command { api ->
                    val reqId = obtainSubmitId(sessionId)
                    api.submit(sessionId, reqId)
                }
                if (submitResult == null) {
                    if (!plan.commit && isCurrentSession(sessionId)) {
                        _state.update { it.copy(sendError = prevSendError) }
                    }
                    return@launch
                }
                submitResult.fold(
                    onSuccess = { submitted ->
                        store.applySession(submitted)
                        synchronized(stateLock) {
                            if (lastSessionId == sessionId) {
                                ids = submitDone(ids)
                            }
                        }
                        if (isCurrentSession(sessionId)) {
                            store.dismissNotice()
                            _state.update { it.copy(sendError = null) }
                        }
                        sent = true
                    },
                    onFailure = { error ->
                        if (error is SessionSwitchedException) return@launch
                        sent = handleSendFailure(sessionId, error, allowAlreadyDone = true)
                    },
                )
            } finally {
                inFlight.set(false)
                _state.update { it.copy(sending = false) }
            }
        }
        job.join()
        return sent
    }

    fun clearSendError() {
        _state.update { it.copy(sendError = null) }
    }

    suspend fun openTable(tableIds: List<String>, requestId: String): Result<ServiceSession> =
        runMutatingResult {
            val result = store.command { api ->
                api.startDineIn(tableIds, requestId)
            } ?: return@runMutatingResult busyFailure()
            result
                .onSuccess { launchTablesAndSessionsRefresh() }
                .onFailure { error ->
                    if (isConflict(error)) launchTablesAndSessionsRefresh()
                }
        }

    suspend fun setTables(
        sessionId: String,
        tableIds: List<String>,
        requestId: String,
    ): Result<ServiceSession> = runMutatingResult {
        val result = store.command { api ->
            api.setSessionTables(sessionId, tableIds, requestId)
        } ?: return@runMutatingResult busyFailure()
        result
            .onSuccess { updated ->
                store.applySession(updated)
                launchTablesAndSessionsRefresh()
            }
            .onFailure { error ->
                if (isConflict(error)) launchTablesAndSessionsRefresh()
            }
    }

    suspend fun clearDraft(): Boolean {
        val sessionId = store.state.value.session?.id ?: return false
        if (!inFlight.compareAndSet(false, true)) return false

        var cleared = false
        val job = scope.launch {
            _state.update { it.copy(mutating = true) }
            try {
                val result = store.command { api ->
                    val reqId = synchronized(stateLock) { clearDraftIds.forCommand(sessionId) }
                    api.clearDraft(sessionId, reqId)
                } ?: return@launch
                result.fold(
                    onSuccess = { updated ->
                        synchronized(stateLock) {
                            if (lastSessionId == sessionId) {
                                clearDraftIds.clear()
                            }
                        }
                        store.applySession(updated)
                        if (isCurrentSession(sessionId)) {
                            store.dismissNotice()
                        }
                        cleared = true
                    },
                    onFailure = { error ->
                        if (isCurrentSession(sessionId)) {
                            store.showNotice(messageRes(error))
                        }
                    },
                )
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
        job.join()
        return cleared
    }

    suspend fun abandonTable(): Boolean {
        if (store.state.value.session == null) return false
        if (!inFlight.compareAndSet(false, true)) return false

        var abandoned = false
        val job = scope.launch {
            _state.update { it.copy(mutating = true) }
            try {
                abandoned = store.abandon()
                if (abandoned) {
                    launchTablesAndSessionsRefresh()
                }
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
        job.join()
        return abandoned
    }

    suspend fun mergeInto(intoSessionId: String): Result<ServiceSession> {
        val absorbedSessionId = store.state.value.session?.id ?: return noSessionFailure()
        val fingerprint = "$absorbedSessionId|$intoSessionId"
        return runMutatingResult {
            val result = store.command { api ->
                val reqId = synchronized(stateLock) { mergeIds.forCommand(fingerprint) }
                api.mergeSessions(absorbedSessionId, intoSessionId, reqId)
            } ?: return@runMutatingResult busyFailure()
            result.onSuccess { survivor ->
                synchronized(stateLock) {
                    if (lastSessionId == absorbedSessionId) {
                        mergeIds.clear()
                    }
                }
                store.openMergedSurvivor(survivor)
                launchTablesAndSessionsRefresh()
            }
        }
    }

    suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession> {
        val sessionId = store.state.value.session?.id ?: return noSessionFailure()
        val fingerprint = "$sessionId|$reason|${note.orEmpty()}"
        return runMutatingResult {
            val result = store.command { api ->
                val reqId = synchronized(stateLock) { withdrawIds.forCommand(fingerprint) }
                api.withdrawRound(sessionId, reason, note, reqId)
            } ?: return@runMutatingResult busyFailure()
            result.onSuccess { updated ->
                synchronized(stateLock) {
                    if (lastSessionId == sessionId) {
                        withdrawIds.clear()
                        ids = submitDone(ids)
                    }
                }
                store.applySession(updated)
                if (isCurrentSession(sessionId)) {
                    _state.update { it.copy(sendError = null) }
                }
            }
        }
    }

    suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit> {
        val sessionId = store.state.value.session?.id ?: return noSessionFailure()
        val trimmedNote = note?.trim()?.takeIf { it.isNotEmpty() }
        val fingerprint = "$sessionId|$unitId|$reason|${trimmedNote.orEmpty()}"
        return runMutatingResult {
            val result = store.command { api ->
                val reqId = synchronized(stateLock) { cancelUnitIds.forCommand(fingerprint) }
                api.cancelPreparationUnit(unitId, reason, trimmedNote, reqId)
            } ?: return@runMutatingResult busyFailure()
            result.onSuccess {
                synchronized(stateLock) {
                    if (lastSessionId == sessionId) {
                        cancelUnitIds.clear()
                    }
                }
                launchTablesAndSessionsRefresh()
            }
        }
    }

    fun reset() {
        synchronized(stateLock) {
            lastSessionId = store.state.value.session?.id
            ids = sessionChanged()
            clearRetryableIds()
        }
        _state.value = DineInUiState()
    }

    private suspend fun <T> runMutatingResult(block: suspend () -> Result<T>): Result<T> {
        if (!inFlight.compareAndSet(false, true)) return busyFailure()
        var outcome: Result<T>? = null
        val job = scope.launch {
            _state.update { it.copy(mutating = true) }
            try {
                outcome = block()
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
        job.join()
        return outcome ?: busyFailure()
    }

    private fun handleSendFailure(
        sessionId: String,
        error: Throwable,
        allowAlreadyDone: Boolean,
    ): Boolean {
        val kind = classifySendFailure(error)
        if (allowAlreadyDone && kind == SendFailureKind.DONE) {
            synchronized(stateLock) {
                if (lastSessionId == sessionId) {
                    ids = submitDone(ids)
                }
            }
            if (isCurrentSession(sessionId)) {
                store.dismissNotice()
                _state.update { it.copy(sendError = null) }
            }
            return true
        }
        synchronized(stateLock) {
            if (lastSessionId == sessionId) {
                ids = sendFailed(ids, kind)
            }
        }
        if (isCurrentSession(sessionId)) {
            if (kind == SendFailureKind.DRAFT) {
                store.showNotice(messageRes(error))
            } else {
                _state.update { it.copy(sendError = messageRes(error)) }
            }
        }
        return false
    }

    private fun obtainCommitId(sessionId: String, confirmZero: Boolean = false): String = synchronized(stateLock) {
        if (lastSessionId != sessionId || store.state.value.session?.id != sessionId) {
            throw SessionSwitchedException()
        }
        val next = commitId(ids, newId, confirmZero)
        ids = next.ids
        next.id
    }

    private fun obtainSubmitId(sessionId: String): String = synchronized(stateLock) {
        if (lastSessionId != sessionId || store.state.value.session?.id != sessionId) {
            throw SessionSwitchedException()
        }
        val next = submitId(ids, newId)
        ids = next.ids
        next.id
    }

    private fun onSaleStateChanged(sale: SaleState) {
        val currentSessionId = sale.session?.id
        val changed = synchronized(stateLock) {
            if (currentSessionId == lastSessionId) {
                false
            } else {
                lastSessionId = currentSessionId
                ids = sessionChanged()
                clearRetryableIds()
                true
            }
        }
        if (changed) {
            _state.update { it.copy(sendError = null, pendingZeroConfirmVnd = null) }
        }
    }

    private fun isCurrentSession(sessionId: String): Boolean =
        store.state.value.session?.id == sessionId &&
            synchronized(stateLock) { lastSessionId == sessionId }

    private fun clearRetryableIds() {
        clearDraftIds.clear()
        withdrawIds.clear()
        mergeIds.clear()
        cancelUnitIds.clear()
    }

    private fun launchTablesAndSessionsRefresh() {
        scope.launch { store.refreshTablesAndSessions() }
    }

    private fun isConflict(error: Throwable): Boolean =
        error is PosApiException && error.statusCode == HTTP_CONFLICT

    private fun classifySendFailure(error: Throwable): SendFailureKind = when {
        error is PosApiException && error.code in CheckoutController.COMMIT_FAILURE_CODES ->
            SendFailureKind.DRAFT
        error is PosApiException && error.code in CheckoutController.SUBMIT_ALREADY_DONE_CODES ->
            SendFailureKind.DONE
        else ->
            SendFailureKind.RETRY
    }

    private fun <T> busyFailure(): Result<T> =
        Result.failure(IllegalStateException("Another command is already running"))

    private fun <T> noSessionFailure(): Result<T> =
        Result.failure(IllegalStateException("No active session"))

    companion object {
        private const val HTTP_CONFLICT = 409
    }
}

private class SessionSwitchedException : RuntimeException()

private class RetryableRequestId(
    private val newId: () -> String,
) {
    private var fingerprint: String? = null
    private var id: String? = null

    fun forCommand(fingerprint: String): String {
        val currentId = id
        if (this.fingerprint == fingerprint && !currentId.isNullOrEmpty()) {
            return currentId
        }
        return newId().also { minted ->
            this.fingerprint = fingerprint
            this.id = minted
        }
    }

    fun clear() {
        fingerprint = null
        id = null
    }
}
