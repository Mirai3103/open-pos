package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.deriveDineInStatus
import com.laffy.openpos.feature.sales.rules.planSendToBar
import com.laffy.openpos.feature.sales.rules.zeroConfirmDiscountAmountVnd
import kotlinx.coroutines.launch

private enum class SendFailureKind { DRAFT, DONE, RETRY }

private class SessionSwitchedException : RuntimeException()

/** Dine-in round, table, merge, withdraw, cancel, and send-to-bar commands. */
internal class DineInSessionCommands(
    private val runtime: SessionRuntime,
    private val ui: SessionUiController,
    private val draft: DraftSessionCommands,
) {
    private val store: SaleStore get() = runtime.store
    private val commands get() = store.commands

    suspend fun sendToBar(): Boolean = executeSendToBar(confirmZero = false)

    private suspend fun confirmZeroSend(): Boolean {
        if (ui.pendingZero()?.kind != ZeroConfirmKind.DINE_IN_SEND) return false
        return executeSendToBar(confirmZero = true)
    }

    private suspend fun executeSendToBar(confirmZero: Boolean): Boolean {
        val initial = store.state.value.session
        if (initial == null) {
            if (confirmZero) ui.clearZero(ZeroConfirmKind.DINE_IN_SEND)
            return false
        }
        val sessionId = initial.id
        val plan = planSendToBar(deriveDineInStatus(initial))
        if (!plan.submit) {
            if (confirmZero) ui.clearZero(ZeroConfirmKind.DINE_IN_SEND)
            return false
        }

        var sent = false
        val run = runtime.appCommand {
            if (!isCurrentSession(sessionId)) return@appCommand false
            ui.setSendError(null)
            if (confirmZero) ui.clearZero(ZeroConfirmKind.DINE_IN_SEND)

            if (plan.commit) {
                if (confirmZero) {
                    commands.clear(SessionSlots.sendCommit)
                    commands.clear(SessionSlots.sendSubmit)
                }
                if (!isCurrentSession(sessionId)) return@appCommand false
                val commitIntent = SendCommitIntent(sessionId, confirmZero)
                var commitTicket: CommandTicket<SendCommitIntent>? = null
                val commitResult = call { client ->
                    if (!isCurrentSession(sessionId)) throw SessionSwitchedException()
                    val ticket = commands.request(SessionSlots.sendCommit, commitIntent)
                    commitTicket = ticket
                    client.commit(sessionId, ticket.requestId, confirmZero)
                }
                val committed = commitResult.getOrElse { error ->
                    if (error is SessionSwitchedException) return@appCommand false
                    if (SessionErrors.isZeroUnconfirmed(error, confirmZero)) {
                        commitTicket?.let { commands.fail(it, error) }
                        commands.clear(SessionSlots.sendCommit)
                        commands.clear(SessionSlots.sendSubmit)
                        if (isCurrentSession(sessionId)) {
                            val freshSession = store.state.value.session ?: initial
                            showDineInZeroPrompt(sessionId, zeroConfirmDiscountAmountVnd(freshSession))
                        }
                        return@appCommand false
                    }
                    handleSendFailure(sessionId, error, commitTicket, allowAlreadyDone = false)
                    return@appCommand false
                }
                commitTicket?.let { commands.succeed(it) }
                commands.clear(SessionSlots.sendSubmit)
                applySession(committed)
                if (!isCurrentSession(sessionId)) return@appCommand false
            }

            if (!isCurrentSession(sessionId)) return@appCommand false
            val submitIntent = SendSubmitIntent(sessionId)
            var submitTicket: CommandTicket<SendSubmitIntent>? = null
            val submitResult = call { client ->
                if (!isCurrentSession(sessionId)) throw SessionSwitchedException()
                val ticket = commands.request(SessionSlots.sendSubmit, submitIntent)
                submitTicket = ticket
                client.submit(sessionId, ticket.requestId)
            }
            submitResult.fold(
                onSuccess = { submitted ->
                    submitTicket?.let { commands.succeed(it) }
                    commands.clear(SessionSlots.sendCommit)
                    applySession(submitted)
                    if (isCurrentSession(sessionId)) {
                        store.dismissNotice()
                        ui.setSendError(null)
                    }
                    sent = true
                },
                onFailure = { error ->
                    if (error is SessionSwitchedException) return@appCommand false
                    sent = handleSendFailure(sessionId, error, submitTicket, allowAlreadyDone = true)
                },
            )
            sent
        }
        return run?.value ?: false
    }

    private fun showDineInZeroPrompt(sessionId: String, amountVnd: Long) {
        ui.showZero(
            PendingZero(
                kind = ZeroConfirmKind.DINE_IN_SEND,
                sessionId = sessionId,
                amountVnd = amountVnd,
                confirm = { confirmZeroSend() },
                dismiss = { ui.clearZero(ZeroConfirmKind.DINE_IN_SEND) },
            ),
        )
    }

    private fun <K : Any> SessionCommandScope.handleSendFailure(
        sessionId: String,
        error: Throwable,
        ticket: CommandTicket<K>?,
        allowAlreadyDone: Boolean,
    ): Boolean {
        val kind = classifySendFailure(error)
        if (allowAlreadyDone && kind == SendFailureKind.DONE) {
            commands.clear(SessionSlots.sendSubmit)
            commands.clear(SessionSlots.sendCommit)
            if (isCurrentSession(sessionId)) {
                store.dismissNotice()
                ui.setSendError(null)
            }
            return true
        }
        ticket?.let { commands.fail(it, error) }
        if (isCurrentSession(sessionId)) {
            if (kind == SendFailureKind.DRAFT) {
                store.showNotice(messageRes(error))
            } else {
                ui.setSendError(messageRes(error))
            }
        }
        return false
    }

    suspend fun openTable(tableIds: List<String>): Result<ServiceSession> {
        val intent = OpenTableIntent(tableIds.sorted())
        val run = runtime.appCommand {
            var ticket: CommandTicket<OpenTableIntent>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.openTable, intent)
                ticket = currentTicket
                client.startDineIn(tableIds, currentTicket.requestId)
            }
            if (result.isSuccess) {
                ticket?.let { commands.succeed(it) }
                launchRefresh()
            } else {
                val error = result.exceptionOrNull()!!
                ticket?.let { commands.fail(it, error) }
                if (isConflict(error)) launchRefresh()
            }
            result
        } ?: return busyFailure()
        return run.value
    }

    suspend fun setTables(
        sessionId: String,
        tableIds: List<String>,
    ): Result<ServiceSession> {
        val intent = SetTablesIntent(sessionId, tableIds.sorted())
        val run = runtime.appCommand {
            var ticket: CommandTicket<SetTablesIntent>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.setTables, intent)
                ticket = currentTicket
                client.setSessionTables(sessionId, tableIds, currentTicket.requestId)
            }
            if (result.isSuccess) {
                ticket?.let { commands.succeed(it) }
                applySession(result.getOrThrow())
                launchRefresh()
            } else {
                val error = result.exceptionOrNull()!!
                ticket?.let { commands.fail(it, error) }
                if (isConflict(error)) launchRefresh()
            }
            result
        } ?: return busyFailure()
        return run.value
    }

    suspend fun clearDraft(): Boolean {
        val sessionId = store.state.value.session?.id ?: return false
        val run = runtime.appCommand {
            var ticket: CommandTicket<String>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.clearDraft, sessionId)
                ticket = currentTicket
                client.clearDraft(sessionId, currentTicket.requestId)
            }
            result.fold(
                onSuccess = { updated ->
                    ticket?.let { commands.succeed(it) }
                    applySession(updated)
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
        return run?.value ?: false
    }

    suspend fun abandonTable(): Boolean {
        if (store.state.value.session == null) return false
        val sessionId = store.currentSessionId()
        val run = runtime.appCommand(suppressGoneFor = sessionId) {
            draft.abandonInScope(this, WireValues.ABANDON_REASON_CUSTOMER_REQUEST)
        }
        val abandoned = run?.value ?: false
        if (abandoned) {
            runtime.scope.launch { store.refreshTablesAndSessions() }
        }
        return abandoned
    }

    suspend fun mergeInto(intoSessionId: String): Result<ServiceSession> {
        val absorbedSessionId = store.state.value.session?.id ?: return noSessionFailure()
        val intent = MergeIntent(absorbedSessionId, intoSessionId)
        val run = runtime.appCommand {
            var ticket: CommandTicket<MergeIntent>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.merge, intent)
                ticket = currentTicket
                client.mergeSessions(absorbedSessionId, intoSessionId, currentTicket.requestId)
            }
            if (result.isSuccess) {
                ticket?.let { commands.succeed(it) }
                commands.clear(SessionSlots.start)
                store.adoptMergedSurvivor(result.getOrThrow())
                launchRefresh()
            } else {
                ticket?.let { commands.fail(it, result.exceptionOrNull()!!) }
            }
            result
        } ?: return busyFailure()
        return run.value
    }

    suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession> {
        val sessionId = store.state.value.session?.id ?: return noSessionFailure()
        val intent = WithdrawIntent(sessionId, reason, note)
        val run = runtime.appCommand {
            var ticket: CommandTicket<WithdrawIntent>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.withdraw, intent)
                ticket = currentTicket
                client.withdrawRound(sessionId, reason, note, currentTicket.requestId)
            }
            if (result.isSuccess) {
                ticket?.let { commands.succeed(it) }
                commands.clear(SessionSlots.sendCommit)
                commands.clear(SessionSlots.sendSubmit)
                applySession(result.getOrThrow())
                if (isCurrentSession(sessionId)) {
                    ui.setSendError(null)
                }
            } else {
                ticket?.let { commands.fail(it, result.exceptionOrNull()!!) }
            }
            result
        } ?: return busyFailure()
        return run.value
    }

    suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit> {
        val sessionId = store.state.value.session?.id ?: return noSessionFailure()
        val trimmedNote = note?.trim()?.takeIf { it.isNotEmpty() }
        val intent = CancelUnitIntent(sessionId, unitId, reason, trimmedNote)
        val run = runtime.appCommand {
            var ticket: CommandTicket<CancelUnitIntent>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.cancelUnit, intent)
                ticket = currentTicket
                client.cancelPreparationUnit(unitId, reason, trimmedNote, currentTicket.requestId)
            }
            if (result.isSuccess) {
                ticket?.let { commands.succeed(it) }
                launchRefresh()
            } else {
                ticket?.let { commands.fail(it, result.exceptionOrNull()!!) }
            }
            result
        } ?: return busyFailure()
        return run.value
    }

    private fun SessionCommandScope.launchRefresh() {
        runtime.scope.launch { store.refreshTablesAndSessions() }
    }

    private fun classifySendFailure(error: Throwable): SendFailureKind = when {
        error is PosApiException && error.code in SessionErrors.COMMIT_FAILURE_CODES ->
            SendFailureKind.DRAFT

        error is PosApiException && error.code in SessionErrors.SUBMIT_ALREADY_DONE_CODES ->
            SendFailureKind.DONE

        else ->
            SendFailureKind.RETRY
    }

    private fun isConflict(error: Throwable): Boolean =
        error is PosApiException && error.statusCode == HTTP_CONFLICT

    private fun <T> busyFailure(): Result<T> =
        Result.failure(IllegalStateException("Another command is already running"))

    private fun <T> noSessionFailure(): Result<T> =
        Result.failure(IllegalStateException("No active session"))

    fun clearSlots() {
        commands.clear(SessionSlots.sendCommit)
        commands.clear(SessionSlots.sendSubmit)
        commands.clear(SessionSlots.clearDraft)
        commands.clear(SessionSlots.merge)
        commands.clear(SessionSlots.withdraw)
        commands.clear(SessionSlots.cancelUnit)
        commands.clear(SessionSlots.openTable)
        commands.clear(SessionSlots.setTables)
    }

    private companion object {
        const val HTTP_CONFLICT = 409
    }
}
