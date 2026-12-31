package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.feature.sales.SaleStore

/**
 * One serialized close path for both the sales panel and `Đơn chờ`.
 * Own-close reread suppression is per-command (`suppressGoneFor`), not shared state.
 */
internal class SessionCloser(
    private val runtime: SessionRuntime,
) {
    private val store: SaleStore get() = runtime.store
    private val commands get() = store.commands

    suspend fun close(): CompletedSale? {
        val sessionId = store.currentSessionId() ?: return null
        val run = closeInternal(sessionId) ?: return null
        if (!store.isEpochCurrent(run.epoch)) return null
        val sale = run.value.getOrNull()
        if (sale == null) {
            val error = run.value.exceptionOrNull()!!
            if (error is PosApiException && error.code == ServerErrorCodes.SERVICE_SESSION_ALREADY_CLOSED) {
                store.showNotice(messageRes(error))
            } else {
                store.reportCommandError(
                    error,
                    hadActiveSessionBefore = true,
                    isSelfClose = true,
                )
            }
        }
        return sale
    }

    suspend fun closeSession(sessionId: String): Result<CompletedSale>? {
        val run = closeInternal(sessionId) ?: return null
        if (!store.isEpochCurrent(run.epoch)) return null
        return run.value
    }

    private suspend fun closeInternal(sessionId: String): SessionCommandRun<Result<CompletedSale>>? =
        runtime.appCommand(suppressGoneFor = sessionId) {
            var ticket: CommandTicket<String>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.close, sessionId)
                ticket = currentTicket
                client.close(sessionId, currentTicket.requestId)
            }
            if (!isEpochCurrent()) return@appCommand result
            if (result.isSuccess) {
                ticket?.let { commands.succeed(it) }
                if (store.currentSessionId() == sessionId) {
                    store.dropActivePointer(showGoneNotice = false, clearNotice = true)
                }
            } else {
                val error = result.exceptionOrNull()!!
                ticket?.let { commands.fail(it, error) }
                val alreadyClosed = error is PosApiException &&
                    error.code == ServerErrorCodes.SERVICE_SESSION_ALREADY_CLOSED
                if (
                    (alreadyClosed || store.isSessionNotFoundError(error)) &&
                    store.currentSessionId() == sessionId
                ) {
                    store.dropActivePointer(showGoneNotice = false, clearNotice = alreadyClosed)
                }
            }
            result
        }

    fun clearSlots() {
        commands.clear(SessionSlots.close)
    }
}
