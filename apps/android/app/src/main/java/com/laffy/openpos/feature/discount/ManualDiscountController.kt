package com.laffy.openpos.feature.discount

import androidx.annotation.StringRes
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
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
import java.io.IOException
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

/**
 * Coordinates manual line/bill discount mutations across draft and committed targets on the
 * app-level [scope], including `409 DISCOUNT_ZERO_UNCONFIRMED` handling with fresh retry-safe
 * confirmation request IDs.
 */
class ManualDiscountController(
    private val store: SaleStore,
    private val newId: () -> String,
    private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow(ManualDiscountUiState())
    val state: StateFlow<ManualDiscountUiState> = _state.asStateFlow()

    private val inFlight = AtomicBoolean(false)
    private val stateLock = Any()

    private var lastSessionId: String? = store.state.value.session?.id
    private val applyIds = RetryableRequestId(newId)
    private val removeIds = RetryableRequestId(newId)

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

        val fingerprint = "$target|${kind.wireValue}|$value|$reason|false"
        var outcome: ManualDiscountOutcome = ManualDiscountOutcome.Failed(messageRes(busyException()))
        val job = scope.launch {
            _state.update { it.copy(mutating = true) }
            try {
                val result = store.command { api ->
                    val reqId = synchronized(stateLock) { applyIds.forCommand(fingerprint) }
                    executeApply(api, target, kind, value, reason, reqId, confirmZero = false)
                }
                if (result == null) {
                    outcome = ManualDiscountOutcome.Failed(messageRes(busyException()))
                    return@launch
                }
                outcome = result.fold(
                    onSuccess = { updated ->
                        if (isCurrentSession(target.sessionId)) {
                            synchronized(stateLock) {
                                if (lastSessionId == target.sessionId) {
                                    clearRetryableIds()
                                }
                            }
                            store.applySession(updated)
                            if (isCurrentSession(target.sessionId)) {
                                store.dismissNotice()
                            }
                        }
                        ManualDiscountOutcome.Applied
                    },
                    onFailure = { error ->
                        if (
                            error is PosApiException &&
                            error.code == CODE_DISCOUNT_ZERO_UNCONFIRMED &&
                            (target is ManualDiscountTarget.CheckBill || target is ManualDiscountTarget.CommittedItem)
                        ) {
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
                            synchronized(stateLock) {
                                if (lastSessionId == target.sessionId) {
                                    applyIds.clear()
                                }
                            }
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
                            if (!isTransientError(error)) {
                                synchronized(stateLock) {
                                    if (lastSessionId == target.sessionId) {
                                        applyIds.clear()
                                    }
                                }
                            }
                            ManualDiscountOutcome.Failed(messageRes(error))
                        }
                    },
                )
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
        job.join()
        return outcome
    }

    suspend fun confirmZeroDiscount() {
        val pending = _state.value.pendingZeroConfirm ?: return
        if (!inFlight.compareAndSet(false, true)) return

        val fingerprint =
            "${pending.target}|${pending.kind.wireValue}|${pending.value}|${pending.reason}|true"
        val job = scope.launch {
            val prevError = _state.value.zeroConfirmErrorRes
            _state.update { it.copy(mutating = true, zeroConfirmErrorRes = null) }
            try {
                val result = store.command { api ->
                    val reqId = synchronized(stateLock) { applyIds.forCommand(fingerprint) }
                    executeApply(
                        api = api,
                        target = pending.target,
                        kind = pending.kind,
                        value = pending.value,
                        reason = pending.reason,
                        requestId = reqId,
                        confirmZero = true,
                    )
                }
                if (result == null) {
                    if (isCurrentSession(pending.target.sessionId)) {
                        _state.update { it.copy(zeroConfirmErrorRes = prevError) }
                    }
                    return@launch
                }
                result.fold(
                    onSuccess = { updated ->
                        if (isCurrentSession(pending.target.sessionId)) {
                            synchronized(stateLock) {
                                if (lastSessionId == pending.target.sessionId) {
                                    clearRetryableIds()
                                }
                            }
                            _state.update { it.copy(pendingZeroConfirm = null, zeroConfirmErrorRes = null) }
                            store.applySession(updated)
                            if (isCurrentSession(pending.target.sessionId)) {
                                store.dismissNotice()
                            }
                        }
                    },
                    onFailure = { error ->
                        if (isTransientError(error)) {
                            if (isCurrentSession(pending.target.sessionId)) {
                                _state.update { it.copy(zeroConfirmErrorRes = messageRes(error)) }
                            }
                        } else {
                            synchronized(stateLock) {
                                if (lastSessionId == pending.target.sessionId) {
                                    applyIds.clear()
                                }
                            }
                            if (isCurrentSession(pending.target.sessionId)) {
                                _state.update {
                                    it.copy(pendingZeroConfirm = null, zeroConfirmErrorRes = null)
                                }
                                store.showNotice(messageRes(error))
                            }
                        }
                    },
                )
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
        job.join()
    }

    fun dismissZeroConfirm() {
        synchronized(stateLock) {
            applyIds.clear()
        }
        _state.update { it.copy(pendingZeroConfirm = null, zeroConfirmErrorRes = null) }
    }

    suspend fun removeDiscount(target: ManualDiscountTarget): Result<ServiceSession> {
        if (!inFlight.compareAndSet(false, true)) {
            return Result.failure(busyException())
        }

        val fingerprint = target.toString()
        var outcome: Result<ServiceSession> = Result.failure(busyException())
        val job = scope.launch {
            _state.update { it.copy(mutating = true) }
            try {
                val result = store.command { api ->
                    val reqId = synchronized(stateLock) { removeIds.forCommand(fingerprint) }
                    when (target) {
                        is ManualDiscountTarget.DraftItem ->
                            api.removeDraftItemDiscount(target.sessionId, target.itemId, reqId)
                        is ManualDiscountTarget.DraftBill ->
                            api.removeDraftBillDiscount(target.sessionId, reqId)
                        is ManualDiscountTarget.CommittedItem ->
                            api.removeCommittedItemDiscount(target.sessionId, target.committedItemId, reqId)
                        is ManualDiscountTarget.CheckBill ->
                            api.removeCheckDiscount(target.checkId, reqId)
                    }
                }
                if (result == null) {
                    outcome = Result.failure(busyException())
                    return@launch
                }
                result.fold(
                    onSuccess = { updated ->
                        if (isCurrentSession(target.sessionId)) {
                            synchronized(stateLock) {
                                if (lastSessionId == target.sessionId) {
                                    clearRetryableIds()
                                }
                            }
                            store.applySession(updated)
                        }
                        outcome = Result.success(updated)
                    },
                    onFailure = { error ->
                        if (!isTransientError(error)) {
                            synchronized(stateLock) {
                                if (lastSessionId == target.sessionId) {
                                    removeIds.clear()
                                }
                            }
                        }
                        outcome = Result.failure(error)
                    },
                )
            } finally {
                inFlight.set(false)
                _state.update { it.copy(mutating = false) }
            }
        }
        job.join()
        return outcome
    }

    fun reset() {
        synchronized(stateLock) {
            lastSessionId = store.state.value.session?.id
            clearRetryableIds()
        }
        _state.value = ManualDiscountUiState()
    }

    private suspend fun executeApply(
        api: PosApi,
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
                clearRetryableIds()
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

    private fun clearRetryableIds() {
        applyIds.clear()
        removeIds.clear()
    }

    private fun isTransientError(error: Throwable): Boolean = when (error) {
        is PosApiException -> error.isOutcomeUnknown
        is IOException -> true
        else -> false
    }

    private fun busyException(): IllegalStateException =
        IllegalStateException("Another command is already running")

    companion object {
        const val CODE_DISCOUNT_ZERO_UNCONFIRMED = "DISCOUNT_ZERO_UNCONFIRMED"
    }
}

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
