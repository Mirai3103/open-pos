package com.laffy.openpos.feature.sales.session

import androidx.annotation.StringRes
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

enum class ZeroConfirmKind { MANUAL_DISCOUNT, DINE_IN_SEND, CHECKOUT }

data class ZeroConfirmPrompt(val kind: ZeroConfirmKind, val amountVnd: Long)

/**
 * Unified UI state for Service Session commands. Busy lives once in [SaleState.busy];
 * this state holds the shared `DISCOUNT_ZERO_UNCONFIRMED` prompt and the dine-in
 * send-to-bar error exposed by the existing panels.
 */
data class SessionUiState(
    @StringRes val sendError: Int? = null,
    val zeroConfirm: ZeroConfirmPrompt? = null,
    @StringRes val zeroConfirmErrorRes: Int? = null,
)

internal class PendingZero(
    val kind: ZeroConfirmKind,
    val sessionId: String,
    val amountVnd: Long,
    val confirm: suspend () -> Boolean,
    val dismiss: () -> Unit,
)

/**
 * One gate for `409 DISCOUNT_ZERO_UNCONFIRMED`: every surface registers its pending
 * action here, and the UI renders/confirms/dismisses the single prompt.
 */
internal class SessionUiController {
    private val zeroLock = Any()
    private var pendingZero: PendingZero? = null

    private val _state = MutableStateFlow(SessionUiState())
    val state: StateFlow<SessionUiState> = _state.asStateFlow()

    fun pendingZero(): PendingZero? = synchronized(zeroLock) { pendingZero }

    fun showZero(pending: PendingZero) {
        synchronized(zeroLock) {
            pendingZero = pending
            _state.update {
                it.copy(
                    zeroConfirm = ZeroConfirmPrompt(pending.kind, pending.amountVnd),
                    zeroConfirmErrorRes = null,
                )
            }
        }
    }

    fun clearZero(kind: ZeroConfirmKind? = null): Boolean {
        synchronized(zeroLock) {
            val current = pendingZero ?: return false
            if (kind != null && current.kind != kind) return false
            pendingZero = null
            _state.update { it.copy(zeroConfirm = null, zeroConfirmErrorRes = null) }
            return true
        }
    }

    fun setZeroError(@StringRes errorRes: Int?) {
        _state.update { it.copy(zeroConfirmErrorRes = errorRes) }
    }

    fun setSendError(@StringRes errorRes: Int?) {
        _state.update { it.copy(sendError = errorRes) }
    }

    /** Session switch clears prompt, confirm error, and dine-in send error. */
    fun clearOnSessionSwitch() {
        synchronized(zeroLock) {
            pendingZero = null
        }
        _state.value = SessionUiState()
    }

    suspend fun confirmZero(): Boolean {
        val pending = pendingZero() ?: return false
        return pending.confirm()
    }

    fun dismissZero() {
        val pending = pendingZero() ?: return
        pending.dismiss()
    }

    fun reset() {
        clearOnSessionSwitch()
    }
}
