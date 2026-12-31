package com.laffy.openpos.feature.discount

import androidx.annotation.StringRes
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.command.CommandFailureKind
import com.laffy.openpos.core.command.CommandSlot
import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.command.classifyCommandFailure
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.SalesApi
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.rules.ManualDiscountScope
import com.laffy.openpos.feature.sales.rules.findCheckById
import com.laffy.openpos.feature.sales.rules.zeroConfirmCheckForItem
import com.laffy.openpos.feature.sales.rules.zeroConfirmDiscountAmountVnd
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.util.concurrent.atomic.AtomicBoolean

sealed interface ManualDiscountTarget {
    val sessionId: String
    val scope: ManualDiscountScope

    data class DraftItem(override val sessionId: String, val itemId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.ITEM
    }

    data class DraftBill(override val sessionId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.BILL
    }

    data class CommittedItem(override val sessionId: String, val committedItemId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.ITEM
    }

    data class CheckBill(override val sessionId: String, val checkId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.BILL
    }
}

data class PendingZeroDiscountConfirm(
    val target: ManualDiscountTarget,
    val kind: ManualDiscountKind,
    val value: Long,
    val reason: String,
    val discountAmountVnd: Long,
)

data class ManualDiscountUiState(
    val mutating: Boolean = false,
    val pendingZeroConfirm: PendingZeroDiscountConfirm? = null,
    @StringRes val zeroConfirmErrorRes: Int? = null,
)

sealed interface ManualDiscountOutcome {
    data object Applied : ManualDiscountOutcome
    data class NeedsZeroConfirm(val discountAmountVnd: Long) : ManualDiscountOutcome
    data class Failed(@StringRes val errorRes: Int) : ManualDiscountOutcome
}

private data class DiscountApplyIntent(
    val target: ManualDiscountTarget,
    val kind: String,
    val value: Long,
    val reason: String,
    val confirmZero: Boolean,
)

private object DiscountSlots {
    val apply = CommandSlot<DiscountApplyIntent>("discount.apply")
    val remove = CommandSlot<ManualDiscountTarget>("discount.remove")
}

/**
 * Coordinates manual line/bill discount mutations across draft and committed targets on the
 * app-level command scope, including `409 DISCOUNT_ZERO_UNCONFIRMED` handling with fresh
 * retry-safe confirmation request IDs.
 */
class ManualDiscountController(
    private val store: SaleStore,
) {
    private val commands: AppCommands = store.commands
    private val scope: CoroutineScope get() = commands.scope

    private val _state = MutableStateFlow(ManualDiscountUiState())
    val state: StateFlow<ManualDiscountUiState> = _state.asStateFlow()

    private val inFlight = AtomicBoolean(false)
    private val stateLock = Any()

    private var lastSessionId: String? = store.state.value.session?.id

    init {
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            store.state.collect(::onSaleStateChanged)
        }
    }

    suspend fun applyDiscount(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ): ManualDiscountOutcome {
        if (!inFlight.compareAndSet(false, true)) {
            return ManualDiscountOutcome.Failed(messageRes(busyException()))
        }

        val intent = DiscountApplyIntent(target, kind.wireValue, value, reason, confirmZero = false)
        return commands.run {
            _state.update { it.copy(mutating = true) }
            try {
                var ticket: CommandTicket<DiscountApplyIntent>? = null
                val result = store.command { api ->
                    val currentTicket = commands.request(DiscountSlots.apply, intent)
                    ticket = currentTicket
                    executeApply(api, target, kind, value, reason, currentTicket.requestId, confirmZero = false)
                }
                if (result == null) {
                    ManualDiscountOutcome.Failed(messageRes(busyException()))
                } else {
                    result.fold(
                        onSuccess = { updated ->
                            ticket?.let { commands.succeed(it) }
                            if (isCurrentSession(target.sessionId)) {
                                commands.clear(DiscountSlots.remove)
                                store.applySession(updated)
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
                                    _state.update {
                                        it.copy(
                                            pendingZeroConfirm = PendingZeroDiscountConfirm(
                                                target = target,
                                                kind = kind,
                                                value = value,
                                                reason = reason,
                                                discountAmountVnd = discountAmountVnd,
                                            ),
                                            zeroConfirmErrorRes = null,
                                        )
                                    }
                                }
                                ManualDiscountOutcome.NeedsZeroConfirm(discountAmountVnd)
                            } else {
                                ManualDiscountOutcome.Failed(messageRes(error))
                            }
                        },
                    )
                }
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
    }

    suspend fun confirmZeroDiscount() {
        val pending = _state.value.pendingZeroConfirm ?: return
        if (!inFlight.compareAndSet(false, true)) return

        val intent = DiscountApplyIntent(
            target = pending.target,
            kind = pending.kind.wireValue,
            value = pending.value,
            reason = pending.reason,
            confirmZero = true,
        )
        commands.run {
            val prevError = _state.value.zeroConfirmErrorRes
            _state.update { it.copy(mutating = true, zeroConfirmErrorRes = null) }
            try {
                var ticket: CommandTicket<DiscountApplyIntent>? = null
                val result = store.command { api ->
                    val currentTicket = commands.request(DiscountSlots.apply, intent)
                    ticket = currentTicket
                    executeApply(
                        api = api,
                        target = pending.target,
                        kind = pending.kind,
                        value = pending.value,
                        reason = pending.reason,
                        requestId = currentTicket.requestId,
                        confirmZero = true,
                    )
                }
                if (result == null) {
                    if (isCurrentSession(pending.target.sessionId)) {
                        _state.update { it.copy(zeroConfirmErrorRes = prevError) }
                    }
                } else {
                    result.fold(
                        onSuccess = { updated ->
                            ticket?.let { commands.succeed(it) }
                            if (isCurrentSession(pending.target.sessionId)) {
                                commands.clear(DiscountSlots.remove)
                                _state.update { it.copy(pendingZeroConfirm = null, zeroConfirmErrorRes = null) }
                                store.applySession(updated)
                                if (isCurrentSession(pending.target.sessionId)) {
                                    store.dismissNotice()
                                }
                            }
                        },
                        onFailure = { error ->
                            ticket?.let { commands.fail(it, error) }
                            if (classifyCommandFailure(error) == CommandFailureKind.Retryable) {
                                if (isCurrentSession(pending.target.sessionId)) {
                                    _state.update { it.copy(zeroConfirmErrorRes = messageRes(error)) }
                                }
                            } else {
                                if (isCurrentSession(pending.target.sessionId)) {
                                    _state.update {
                                        it.copy(pendingZeroConfirm = null, zeroConfirmErrorRes = null)
                                    }
                                    store.showNotice(messageRes(error))
                                }
                            }
                        },
                    )
                }
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
    }

    fun dismissZeroConfirm() {
        commands.clear(DiscountSlots.apply)
        _state.update { it.copy(pendingZeroConfirm = null, zeroConfirmErrorRes = null) }
    }

    suspend fun removeDiscount(target: ManualDiscountTarget): Result<ServiceSession> {
        if (!inFlight.compareAndSet(false, true)) {
            return Result.failure(busyException())
        }

        return commands.run {
            _state.update { it.copy(mutating = true) }
            try {
                var ticket: CommandTicket<ManualDiscountTarget>? = null
                val result = store.command { api ->
                    val currentTicket = commands.request(DiscountSlots.remove, target)
                    ticket = currentTicket
                    when (target) {
                        is ManualDiscountTarget.DraftItem ->
                            api.removeDraftItemDiscount(target.sessionId, target.itemId, currentTicket.requestId)
                        is ManualDiscountTarget.DraftBill ->
                            api.removeDraftBillDiscount(target.sessionId, currentTicket.requestId)
                        is ManualDiscountTarget.CommittedItem ->
                            api.removeCommittedItemDiscount(
                                target.sessionId,
                                target.committedItemId,
                                currentTicket.requestId,
                            )
                        is ManualDiscountTarget.CheckBill ->
                            api.removeCheckDiscount(target.checkId, currentTicket.requestId)
                    }
                }
                if (result == null) {
                    Result.failure(busyException())
                } else {
                    result.fold(
                        onSuccess = { updated ->
                            ticket?.let { commands.succeed(it) }
                            if (isCurrentSession(target.sessionId)) {
                                commands.clear(DiscountSlots.apply)
                                store.applySession(updated)
                            }
                            Result.success(updated)
                        },
                        onFailure = { error ->
                            ticket?.let { commands.fail(it, error) }
                            Result.failure(error)
                        },
                    )
                }
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
    }

    fun reset() {
        synchronized(stateLock) {
            lastSessionId = store.state.value.session?.id
        }
        commands.clear(DiscountSlots.apply)
        commands.clear(DiscountSlots.remove)
        _state.value = ManualDiscountUiState()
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
            _state.update { it.copy(pendingZeroConfirm = null, zeroConfirmErrorRes = null) }
        }
    }

    private fun isCurrentSession(sessionId: String): Boolean =
        store.state.value.session?.id == sessionId &&
            synchronized(stateLock) { lastSessionId == sessionId }

    private fun busyException(): IllegalStateException =
        IllegalStateException("Another command is already running")
}
