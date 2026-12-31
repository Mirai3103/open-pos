package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.rules.PaymentMethod

internal sealed interface SubmitOutcome {
    data class Submitted(val session: ServiceSession) : SubmitOutcome
    data object AlreadyDone : SubmitOutcome
    data class Failed(val error: Throwable) : SubmitOutcome
}

/** Checkout commit/pay/submit command positions and API steps (no dialog state). */
internal class CheckoutSessionCommands {
    suspend fun commit(
        scope: SessionCommandScope,
        sessionId: String,
        confirmZero: Boolean,
    ): Result<ServiceSession> {
        val intent = CommitIntent(sessionId, confirmZero)
        var ticket: CommandTicket<CommitIntent>? = null
        val result = scope.call { api ->
            val currentTicket = scope.commands.request(SessionSlots.commit, intent)
            ticket = currentTicket
            api.commit(sessionId, currentTicket.requestId, confirmZero)
        }
        val error = result.exceptionOrNull()
        if (error == null) {
            ticket?.let { scope.commands.succeed(it) }
        } else {
            ticket?.let { scope.commands.fail(it, error) }
        }
        return result
    }

    suspend fun pay(
        scope: SessionCommandScope,
        payload: PayPayload,
    ): Result<ServiceSession> {
        var ticket: CommandTicket<PayPayload>? = null
        val result = scope.call { api ->
            val currentTicket = scope.commands.request(SessionSlots.pay, payload)
            ticket = currentTicket
            when (payload.method) {
                PaymentMethod.CASH -> api.payCash(
                    checkId = payload.checkId,
                    appliedVnd = payload.appliedVnd,
                    tenderedVnd = payload.tenderedVnd,
                    requestId = currentTicket.requestId,
                )

                PaymentMethod.MANUAL_QR -> api.payManualQr(
                    checkId = payload.checkId,
                    appliedVnd = payload.appliedVnd,
                    requestId = currentTicket.requestId,
                )
            }
        }
        val error = result.exceptionOrNull()
        if (error == null) {
            ticket?.let { scope.commands.succeed(it) }
        } else {
            ticket?.let { scope.commands.fail(it, error) }
        }
        return result
    }

    suspend fun submit(
        scope: SessionCommandScope,
        sessionId: String,
    ): SubmitOutcome {
        val intent = SubmitIntent(sessionId)
        var ticket: CommandTicket<SubmitIntent>? = null
        val result = scope.call { api ->
            val currentTicket = scope.commands.request(SessionSlots.submit, intent)
            ticket = currentTicket
            api.submit(sessionId, currentTicket.requestId)
        }
        val error = result.exceptionOrNull()
        if (error == null) {
            ticket?.let { scope.commands.succeed(it) }
            return SubmitOutcome.Submitted(result.getOrThrow())
        }
        if (error is PosApiException && error.code == ServerErrorCodes.NOTHING_TO_SUBMIT) {
            ticket?.let { scope.commands.succeed(it) }
            return SubmitOutcome.AlreadyDone
        }
        ticket?.let { scope.commands.fail(it, error) }
        return SubmitOutcome.Failed(error)
    }

    fun clearAll(commands: AppCommands) {
        commands.clear(SessionSlots.commit)
        commands.clear(SessionSlots.submit)
        commands.clear(SessionSlots.pay)
    }

    fun clearPaymentSlots(commands: AppCommands) {
        commands.clear(SessionSlots.pay)
        commands.clear(SessionSlots.commit)
    }
}
