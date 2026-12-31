package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.command.CommandFailureKind
import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.command.classifyCommandFailure
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.SalesApi
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.discount.ManualDiscountOutcome
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.rules.findCheckById
import com.laffy.openpos.feature.sales.rules.zeroConfirmCheckForItem
import com.laffy.openpos.feature.sales.rules.zeroConfirmDiscountAmountVnd

/** Manual line/bill discount commands and the confirmed-zero retry transitions. */
internal class ManualDiscountCommands(
    private val runtime: SessionRuntime,
    private val ui: SessionUiController,
) {
    private val store: SaleStore get() = runtime.store
    private val commands get() = store.commands

    suspend fun applyDiscount(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ): ManualDiscountOutcome {
        val run = runtime.appCommand {
            val intent = DiscountApplyIntent(target, kind.wireValue, value, reason, confirmZero = false)
            var ticket: CommandTicket<DiscountApplyIntent>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.discountApply, intent)
                ticket = currentTicket
                executeApply(
                    api = client,
                    target = target,
                    kind = kind,
                    value = value,
                    reason = reason,
                    requestId = currentTicket.requestId,
                    confirmZero = false,
                )
            }
            result.fold(
                onSuccess = { updated ->
                    ticket?.let { commands.succeed(it) }
                    if (isCurrentSession(target.sessionId)) {
                        commands.clear(SessionSlots.discountRemove)
                        applySession(updated)
                        if (isCurrentSession(target.sessionId)) {
                            store.dismissNotice()
                        }
                    }
                    ManualDiscountOutcome.Applied
                },
                onFailure = { error ->
                    ticket?.let { commands.fail(it, error) }
                    val isZeroUnconfirmed =
                        error is PosApiException &&
                            error.code == ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED &&
                            (
                                target is ManualDiscountTarget.CheckBill ||
                                    target is ManualDiscountTarget.CommittedItem
                                )
                    if (isZeroUnconfirmed) {
                        val session = store.state.value.session?.takeIf { it.id == target.sessionId }
                        val targetCheck = when (target) {
                            is ManualDiscountTarget.CheckBill -> findCheckById(session, target.checkId)
                            is ManualDiscountTarget.CommittedItem ->
                                zeroConfirmCheckForItem(session, target.committedItemId)
                            is ManualDiscountTarget.DraftBill,
                            is ManualDiscountTarget.DraftItem,
                            -> null
                        }
                        val discountAmountVnd = zeroConfirmDiscountAmountVnd(session, targetCheck)
                        if (isCurrentSession(target.sessionId)) {
                            showManualZeroPrompt(
                                target = target,
                                kind = kind,
                                value = value,
                                reason = reason,
                                amountVnd = discountAmountVnd,
                            )
                        }
                        ManualDiscountOutcome.NeedsZeroConfirm(discountAmountVnd)
                    } else {
                        ManualDiscountOutcome.Failed(messageRes(error))
                    }
                },
            )
        } ?: return ManualDiscountOutcome.Failed(messageRes(busyException()))
        return run.value
    }

    private fun showManualZeroPrompt(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
        amountVnd: Long,
    ) {
        ui.showZero(
            PendingZero(
                kind = ZeroConfirmKind.MANUAL_DISCOUNT,
                sessionId = target.sessionId,
                amountVnd = amountVnd,
                confirm = { confirmZeroDiscount(target, kind, value, reason) },
                dismiss = {
                    commands.clear(SessionSlots.discountApply)
                    ui.clearZero(ZeroConfirmKind.MANUAL_DISCOUNT)
                },
            ),
        )
    }

    private suspend fun confirmZeroDiscount(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ): Boolean {
        val run = runtime.appCommand {
            val intent = DiscountApplyIntent(target, kind.wireValue, value, reason, confirmZero = true)
            var ticket: CommandTicket<DiscountApplyIntent>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.discountApply, intent)
                ticket = currentTicket
                executeApply(
                    api = client,
                    target = target,
                    kind = kind,
                    value = value,
                    reason = reason,
                    requestId = currentTicket.requestId,
                    confirmZero = true,
                )
            }
            result.fold(
                onSuccess = { updated ->
                    ticket?.let { commands.succeed(it) }
                    if (isCurrentSession(target.sessionId)) {
                        commands.clear(SessionSlots.discountRemove)
                        ui.clearZero(ZeroConfirmKind.MANUAL_DISCOUNT)
                        applySession(updated)
                        if (isCurrentSession(target.sessionId)) {
                            store.dismissNotice()
                        }
                    }
                    true
                },
                onFailure = { error ->
                    ticket?.let { commands.fail(it, error) }
                    if (classifyCommandFailure(error) == CommandFailureKind.Retryable) {
                        if (isCurrentSession(target.sessionId)) {
                            ui.setZeroError(messageRes(error))
                        }
                        false
                    } else {
                        if (isCurrentSession(target.sessionId)) {
                            ui.clearZero(ZeroConfirmKind.MANUAL_DISCOUNT)
                            store.showNotice(messageRes(error))
                        }
                        false
                    }
                },
            )
        }
        return run?.value ?: false
    }

    suspend fun removeDiscount(target: ManualDiscountTarget): Result<ServiceSession> {
        val run = runtime.appCommand {
            var ticket: CommandTicket<ManualDiscountTarget>? = null
            val result = call { client ->
                val currentTicket = commands.request(SessionSlots.discountRemove, target)
                ticket = currentTicket
                when (target) {
                    is ManualDiscountTarget.DraftItem ->
                        client.removeDraftItemDiscount(target.sessionId, target.itemId, currentTicket.requestId)

                    is ManualDiscountTarget.DraftBill ->
                        client.removeDraftBillDiscount(target.sessionId, currentTicket.requestId)

                    is ManualDiscountTarget.CommittedItem ->
                        client.removeCommittedItemDiscount(
                            target.sessionId,
                            target.committedItemId,
                            currentTicket.requestId,
                        )

                    is ManualDiscountTarget.CheckBill ->
                        client.removeCheckDiscount(target.checkId, currentTicket.requestId)
                }
            }
            result.fold(
                onSuccess = { updated ->
                    ticket?.let { commands.succeed(it) }
                    if (isCurrentSession(target.sessionId)) {
                        commands.clear(SessionSlots.discountApply)
                        applySession(updated)
                    }
                    Result.success(updated)
                },
                onFailure = { error ->
                    ticket?.let { commands.fail(it, error) }
                    Result.failure(error)
                },
            )
        } ?: return Result.failure(busyException())
        return run.value
    }

    private suspend fun executeApply(
        api: SalesApi,
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession = when (target) {
        is ManualDiscountTarget.DraftItem ->
            api.setDraftItemDiscount(target.sessionId, target.itemId, kind.wireValue, value, reason, requestId)

        is ManualDiscountTarget.DraftBill ->
            api.setDraftBillDiscount(target.sessionId, kind.wireValue, value, reason, requestId)

        is ManualDiscountTarget.CommittedItem ->
            api.setCommittedItemDiscount(
                sessionId = target.sessionId,
                committedItemId = target.committedItemId,
                kind = kind.wireValue,
                value = value,
                reason = reason,
                requestId = requestId,
                confirmZero = confirmZero,
            )

        is ManualDiscountTarget.CheckBill ->
            api.setCheckDiscount(
                checkId = target.checkId,
                kind = kind.wireValue,
                value = value,
                reason = reason,
                requestId = requestId,
                confirmZero = confirmZero,
            )
    }

    private fun busyException(): IllegalStateException =
        IllegalStateException("Another command is already running")

    fun clearSlots() {
        commands.clear(SessionSlots.discountApply)
        commands.clear(SessionSlots.discountRemove)
    }
}
