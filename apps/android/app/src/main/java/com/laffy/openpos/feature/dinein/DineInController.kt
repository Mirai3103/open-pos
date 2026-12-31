package com.laffy.openpos.feature.dinein

import androidx.annotation.StringRes
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.command.CommandSlot
import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.deriveDineInStatus
import com.laffy.openpos.feature.sales.rules.planSendToBar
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

private enum class SendFailureKind { DRAFT, DONE, RETRY }

private data class SendCommitIntent(val sessionId: String, val confirmZero: Boolean)

private data class SendSubmitIntent(val sessionId: String)

private data class MergeIntent(val absorbedSessionId: String, val intoSessionId: String)

private data class WithdrawIntent(val sessionId: String, val reason: String, val note: String?)

private data class CancelUnitIntent(
    val sessionId: String,
    val unitId: String,
    val reason: String,
    val note: String?,
)

private data class OpenTableIntent(val tableIds: List<String>)

private data class SetTablesIntent(val sessionId: String, val tableIds: List<String>)

private object DineInSlots {
    val sendCommit = CommandSlot<SendCommitIntent>("dinein.send_commit")
    val sendSubmit = CommandSlot<SendSubmitIntent>("dinein.send_submit")
    val clearDraft = CommandSlot<String>("dinein.clear_draft")
    val merge = CommandSlot<MergeIntent>("dinein.merge")
    val withdraw = CommandSlot<WithdrawIntent>("dinein.withdraw")
    val cancelUnit = CommandSlot<CancelUnitIntent>("dinein.cancel_unit")
    val openTable = CommandSlot<OpenTableIntent>("dinein.open_table")
    val setTables = CommandSlot<SetTablesIntent>("dinein.set_tables")
}

/**
 * Coordinates multi-step dine-in commands (send to bar, table assignment, merge,
 * draft clear, abandon, round withdrawal, and queued-unit cancellation) on the
 * app-level command scope so configuration changes cannot interrupt in-flight requests.
 */
class DineInController(
    private val store: SaleStore,
) {
    private val commands: AppCommands = store.commands
    private val scope: CoroutineScope get() = commands.scope

    private val _state = MutableStateFlow(DineInUiState())
    val state: StateFlow<DineInUiState> = _state.asStateFlow()

    private val inFlight = AtomicBoolean(false)
    private val stateLock = Any()

    private var lastSessionId: String? = store.state.value.session?.id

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

        return commands.run {
            var sent = false
            val prevSendError = _state.value.sendError
            try {
                if (!isCurrentSession(sessionId)) return@run false
                _state.update {
                    it.copy(
                        sending = true,
                        sendError = null,
                        pendingZeroConfirmVnd = if (confirmZero) null else it.pendingZeroConfirmVnd,
                    )
                }
                if (plan.commit) {
                    if (confirmZero) {
                        commands.clear(DineInSlots.sendCommit)
                        commands.clear(DineInSlots.sendSubmit)
                    }
                    if (!isCurrentSession(sessionId)) return@run false
                    val commitIntent = SendCommitIntent(sessionId, confirmZero)
                    var commitTicket: CommandTicket<SendCommitIntent>? = null
                    val commitResult = store.command { api ->
                        val ticket = obtainCommitTicket(sessionId, commitIntent)
                        commitTicket = ticket
                        api.commit(sessionId, ticket.requestId, confirmZero)
                    }
                    if (commitResult == null) {
                        if (isCurrentSession(sessionId)) {
                            _state.update { it.copy(sendError = prevSendError) }
                        }
                        return@run false
                    }
                    val committed = commitResult.getOrElse { error ->
                        if (error is SessionSwitchedException) return@run false
                        if (
                            error is PosApiException &&
                            error.code == ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED &&
                            !confirmZero
                        ) {
                            commitTicket?.let { commands.fail(it, error) }
                            commands.clear(DineInSlots.sendCommit)
                            commands.clear(DineInSlots.sendSubmit)
                            if (isCurrentSession(sessionId)) {
                                val freshSession = store.state.value.session ?: session
                                _state.update {
                                    it.copy(pendingZeroConfirmVnd = zeroConfirmDiscountAmountVnd(freshSession))
                                }
                            }
                            return@run false
                        }
                        handleSendFailure(sessionId, error, commitTicket, allowAlreadyDone = false)
                        return@run false
                    }
                    commitTicket?.let { commands.succeed(it) }
                    commands.clear(DineInSlots.sendSubmit)
                    store.applySession(committed)
                    if (!isCurrentSession(sessionId)) {
                        return@run false
                    }
                }

                if (!isCurrentSession(sessionId)) return@run false
                val submitIntent = SendSubmitIntent(sessionId)
                var submitTicket: CommandTicket<SendSubmitIntent>? = null
                val submitResult = store.command { api ->
                    val ticket = obtainSubmitTicket(sessionId, submitIntent)
                    submitTicket = ticket
                    api.submit(sessionId, ticket.requestId)
                }
                if (submitResult == null) {
                    if (!plan.commit && isCurrentSession(sessionId)) {
                        _state.update { it.copy(sendError = prevSendError) }
                    }
                    return@run false
                }
                submitResult.fold(
                    onSuccess = { submitted ->
                        submitTicket?.let { commands.succeed(it) }
                        commands.clear(DineInSlots.sendCommit)
                        store.applySession(submitted)
                        if (isCurrentSession(sessionId)) {
                            store.dismissNotice()
                            _state.update { it.copy(sendError = null) }
                        }
                        sent = true
                    },
                    onFailure = { error ->
                        if (error is SessionSwitchedException) return@run false
                        sent = handleSendFailure(sessionId, error, submitTicket, allowAlreadyDone = true)
                    },
                )
            } finally {
                inFlight.set(false)
                _state.update { it.copy(sending = false) }
            }
            sent
        }
    }

    fun clearSendError() {
        _state.update { it.copy(sendError = null) }
    }

    suspend fun openTable(tableIds: List<String>): Result<ServiceSession> =
        runMutatingResult {
            val intent = OpenTableIntent(tableIds.sorted())
            var ticket: CommandTicket<OpenTableIntent>? = null
            val result = store.command { api ->
                val currentTicket = commands.request(DineInSlots.openTable, intent)
                ticket = currentTicket
                api.startDineIn(tableIds, currentTicket.requestId)
            } ?: return@runMutatingResult busyFailure()
            result
                .onSuccess {
                    ticket?.let { commands.succeed(it) }
                    launchTablesAndSessionsRefresh()
                }
                .onFailure { error ->
                    ticket?.let { commands.fail(it, error) }
                    if (isConflict(error)) launchTablesAndSessionsRefresh()
                }
        }

    suspend fun setTables(
        sessionId: String,
        tableIds: List<String>,
    ): Result<ServiceSession> = runMutatingResult {
        val intent = SetTablesIntent(sessionId, tableIds.sorted())
        var ticket: CommandTicket<SetTablesIntent>? = null
        val result = store.command { api ->
            val currentTicket = commands.request(DineInSlots.setTables, intent)
            ticket = currentTicket
            api.setSessionTables(sessionId, tableIds, currentTicket.requestId)
        } ?: return@runMutatingResult busyFailure()
        result
            .onSuccess { updated ->
                ticket?.let { commands.succeed(it) }
                store.applySession(updated)
                launchTablesAndSessionsRefresh()
            }
            .onFailure { error ->
                ticket?.let { commands.fail(it, error) }
                if (isConflict(error)) launchTablesAndSessionsRefresh()
            }
    }

    suspend fun clearDraft(): Boolean {
        val sessionId = store.state.value.session?.id ?: return false
        if (!inFlight.compareAndSet(false, true)) return false

        return commands.run {
            _state.update { it.copy(mutating = true) }
            try {
                var ticket: CommandTicket<String>? = null
                val result = store.command { api ->
                    val currentTicket = commands.request(DineInSlots.clearDraft, sessionId)
                    ticket = currentTicket
                    api.clearDraft(sessionId, currentTicket.requestId)
                }
                if (result == null) {
                    false
                } else {
                    result.fold(
                        onSuccess = { updated ->
                            ticket?.let { commands.succeed(it) }
                            store.applySession(updated)
                            if (isCurrentSession(sessionId)) {
                                store.dismissNotice()
                            }
                            true
                        },
                        onFailure = { error ->
                            ticket?.let { commands.fail(it, error) }
                            if (isCurrentSession(sessionId)) {
                                store.showNotice(messageRes(error))
                            }
                            false
                        },
                    )
                }
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
    }

    suspend fun abandonTable(): Boolean {
        if (store.state.value.session == null) return false
        if (!inFlight.compareAndSet(false, true)) return false

        return commands.run {
            _state.update { it.copy(mutating = true) }
            try {
                val abandoned = store.abandon()
                if (abandoned) {
                    launchTablesAndSessionsRefresh()
                }
                abandoned
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
    }

    suspend fun mergeInto(intoSessionId: String): Result<ServiceSession> {
        val absorbedSessionId = store.state.value.session?.id ?: return noSessionFailure()
        val intent = MergeIntent(absorbedSessionId, intoSessionId)
        return runMutatingResult {
            var ticket: CommandTicket<MergeIntent>? = null
            val result = store.command { api ->
                val currentTicket = commands.request(DineInSlots.merge, intent)
                ticket = currentTicket
                api.mergeSessions(absorbedSessionId, intoSessionId, currentTicket.requestId)
            } ?: return@runMutatingResult busyFailure()
            result
                .onSuccess { survivor ->
                    ticket?.let { commands.succeed(it) }
                    store.openMergedSurvivor(survivor)
                    launchTablesAndSessionsRefresh()
                }
                .onFailure { error ->
                    ticket?.let { commands.fail(it, error) }
                }
        }
    }

    suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession> {
        val sessionId = store.state.value.session?.id ?: return noSessionFailure()
        val intent = WithdrawIntent(sessionId, reason, note)
        return runMutatingResult {
            var ticket: CommandTicket<WithdrawIntent>? = null
            val result = store.command { api ->
                val currentTicket = commands.request(DineInSlots.withdraw, intent)
                ticket = currentTicket
                api.withdrawRound(sessionId, reason, note, currentTicket.requestId)
            } ?: return@runMutatingResult busyFailure()
            result
                .onSuccess { updated ->
                    ticket?.let { commands.succeed(it) }
                    commands.clear(DineInSlots.sendCommit)
                    commands.clear(DineInSlots.sendSubmit)
                    store.applySession(updated)
                    if (isCurrentSession(sessionId)) {
                        _state.update { it.copy(sendError = null) }
                    }
                }
                .onFailure { error ->
                    ticket?.let { commands.fail(it, error) }
                }
        }
    }

    suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit> {
        val sessionId = store.state.value.session?.id ?: return noSessionFailure()
        val trimmedNote = note?.trim()?.takeIf { it.isNotEmpty() }
        val intent = CancelUnitIntent(sessionId, unitId, reason, trimmedNote)
        return runMutatingResult {
            var ticket: CommandTicket<CancelUnitIntent>? = null
            val result = store.command { api ->
                val currentTicket = commands.request(DineInSlots.cancelUnit, intent)
                ticket = currentTicket
                api.cancelPreparationUnit(unitId, reason, trimmedNote, currentTicket.requestId)
            } ?: return@runMutatingResult busyFailure()
            result
                .onSuccess {
                    ticket?.let { commands.succeed(it) }
                    launchTablesAndSessionsRefresh()
                }
                .onFailure { error ->
                    ticket?.let { commands.fail(it, error) }
                }
        }
    }

    fun reset() {
        synchronized(stateLock) {
            lastSessionId = store.state.value.session?.id
        }
        commands.clear(DineInSlots.sendCommit)
        commands.clear(DineInSlots.sendSubmit)
        commands.clear(DineInSlots.clearDraft)
        commands.clear(DineInSlots.merge)
        commands.clear(DineInSlots.withdraw)
        commands.clear(DineInSlots.cancelUnit)
        commands.clear(DineInSlots.openTable)
        commands.clear(DineInSlots.setTables)
        _state.value = DineInUiState()
    }

    private suspend fun <T> runMutatingResult(block: suspend () -> Result<T>): Result<T> {
        if (!inFlight.compareAndSet(false, true)) return busyFailure()
        return commands.run {
            _state.update { it.copy(mutating = true) }
            try {
                block()
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
    }

    private fun <K : Any> handleSendFailure(
        sessionId: String,
        error: Throwable,
        ticket: CommandTicket<K>?,
        allowAlreadyDone: Boolean,
    ): Boolean {
        val kind = classifySendFailure(error)
        if (allowAlreadyDone && kind == SendFailureKind.DONE) {
            commands.clear(DineInSlots.sendSubmit)
            commands.clear(DineInSlots.sendCommit)
            if (isCurrentSession(sessionId)) {
                store.dismissNotice()
                _state.update { it.copy(sendError = null) }
            }
            return true
        }
        ticket?.let { commands.fail(it, error) }
        if (isCurrentSession(sessionId)) {
            if (kind == SendFailureKind.DRAFT) {
                store.showNotice(messageRes(error))
            } else {
                _state.update { it.copy(sendError = messageRes(error)) }
            }
        }
        return false
    }

    private fun obtainCommitTicket(
        sessionId: String,
        intent: SendCommitIntent,
    ): CommandTicket<SendCommitIntent> = synchronized(stateLock) {
        if (lastSessionId != sessionId || store.state.value.session?.id != sessionId) {
            throw SessionSwitchedException()
        }
        commands.request(DineInSlots.sendCommit, intent)
    }

    private fun obtainSubmitTicket(
        sessionId: String,
        intent: SendSubmitIntent,
    ): CommandTicket<SendSubmitIntent> = synchronized(stateLock) {
        if (lastSessionId != sessionId || store.state.value.session?.id != sessionId) {
            throw SessionSwitchedException()
        }
        commands.request(DineInSlots.sendSubmit, intent)
    }

    private fun onSaleStateChanged(sale: SaleState) {
        val currentSessionId = sale.session?.id
        val changed = synchronized(stateLock) {
            if (currentSessionId == lastSessionId) {
                false
            } else {
                lastSessionId = currentSessionId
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
