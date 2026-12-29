package com.laffy.openpos.feature.pending

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class PendingOrdersNotice(
    val tone: PosNoticeTone,
    @StringRes val messageRes: Int,
    val args: List<Any> = emptyList(),
)

data class PendingOrdersUiState(
    val pendingUnitIds: Set<String> = emptySet(),
    val closingSessionId: String? = null,
    val notice: PendingOrdersNotice? = null,
)

/**
 * Coordinates direct counter fulfillment (`POST /preparation/units/fulfill`) and
 * direct session closure (`POST /sales/service-sessions/{id}/close`) on the
 * app-level [scope] so tab switches or configuration changes cannot cancel an
 * in-flight command.
 */
class PendingOrdersController(
    private val api: () -> PosApi,
    private val onRefreshFeatures: suspend () -> Unit,
    private val onRefreshSessions: suspend () -> Unit,
    private val onSessionClosed: (String) -> Unit,
    private val newId: () -> String,
    private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow(PendingOrdersUiState())
    val state: StateFlow<PendingOrdersUiState> = _state.asStateFlow()

    private val lock = Any()
    private var epoch: Long = 0L
    private var nextCloseToken: Long = 0L
    private val inFlightCounts = LinkedHashMap<String, Int>()
    private val closeRequestIds = LinkedHashMap<String, String>()
    private var activeCloseSessionId: String? = null
    private var activeCloseToken: Long? = null

    suspend fun fulfillUnits(unitIds: List<String>) {
        val uniqueIds = unitIds.asSequence().filter { it.isNotBlank() }.distinct().toList()
        if (uniqueIds.isEmpty()) return

        val epochAtStart = synchronized(lock) { epoch }
        val job = scope.launch {
            addInFlightUnits(uniqueIds, epochAtStart)
            try {
                val outcomes = ArrayList<FulfillUnitOutcome>(uniqueIds.size)
                for (batch in uniqueIds.chunked(FULFILL_BATCH_SIZE)) {
                    val result = api().fulfillPreparationUnits(
                        unitIds = batch,
                        requestId = newId(),
                    )
                    outcomes += result.outcomes
                }

                if (!isCurrentEpoch(epochAtStart)) return@launch
                val fulfilledCount = outcomes.count { it.status == STATUS_FULFILLED }
                val failedCount = outcomes.count { it.status == STATUS_FAILED }
                val invalidTransitionCount = outcomes.count {
                    it.status == STATUS_FAILED && it.code == CODE_INVALID_TRANSITION
                }
                val alreadyHandled = fulfilledCount == 0 &&
                    outcomes.isNotEmpty() &&
                    invalidTransitionCount == outcomes.size

                when {
                    alreadyHandled -> Unit
                    failedCount > 0 && fulfilledCount == 0 -> setNotice(
                        epochAtStart,
                        PendingOrdersNotice(
                            tone = PosNoticeTone.Error,
                            messageRes = R.string.pending_fulfill_failed,
                        ),
                    )
                    failedCount > 0 -> setNotice(
                        epochAtStart,
                        PendingOrdersNotice(
                            tone = PosNoticeTone.Info,
                            messageRes = R.string.pending_fulfill_partial,
                            args = listOf(fulfilledCount, failedCount),
                        ),
                    )
                    else -> clearErrorNotice(epochAtStart)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Throwable) {
                if (isCurrentEpoch(epochAtStart)) {
                    val kdsActive = e is PosApiException &&
                        e.statusCode == HTTP_CONFLICT &&
                        e.code == CODE_KDS_MODE_ACTIVE
                    if (kdsActive) {
                        try {
                            onRefreshFeatures()
                        } catch (refreshError: CancellationException) {
                            throw refreshError
                        } catch (_: Throwable) {
                            // Keep surfacing the KDS notice and running finally even if refresh fails.
                        }
                    }
                    setNotice(
                        epochAtStart,
                        PendingOrdersNotice(
                            tone = if (kdsActive) PosNoticeTone.Info else PosNoticeTone.Error,
                            messageRes = messageRes(e),
                        ),
                    )
                }
            } finally {
                removeInFlightUnits(uniqueIds, epochAtStart)
                if (isCurrentEpoch(epochAtStart)) {
                    refreshSessionsSafely()
                }
            }
        }
        job.join()
    }

    suspend fun closeSession(sessionId: String, serviceNumber: String) {
        if (sessionId.isBlank()) return
        val epochAtStart: Long
        val closeToken: Long
        val requestId: String
        synchronized(lock) {
            if (activeCloseSessionId != null) return
            epochAtStart = epoch
            requestId = closeRequestIds.getOrPut(sessionId) { newId() }
            closeToken = ++nextCloseToken
            activeCloseSessionId = sessionId
            activeCloseToken = closeToken
            _state.update { it.copy(closingSessionId = sessionId) }
        }

        val job = try {
            scope.launch {
                try {
                    api().close(sessionId, requestId)
                    val stillCurrent = synchronized(lock) {
                        if (epoch != epochAtStart) return@synchronized false
                        closeRequestIds.remove(sessionId)
                        true
                    }
                    if (!stillCurrent) return@launch
                    onSessionClosed(sessionId)
                    val trimmedNumber = serviceNumber.trim()
                    val notice = if (trimmedNumber.isNotEmpty()) {
                        PendingOrdersNotice(
                            tone = PosNoticeTone.Success,
                            messageRes = R.string.pending_close_success,
                            args = listOf(trimmedNumber),
                        )
                    } else {
                        PendingOrdersNotice(
                            tone = PosNoticeTone.Success,
                            messageRes = R.string.pending_close_success_plain,
                        )
                    }
                    setNotice(epochAtStart, notice)
                    refreshSessionsSafely()
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Throwable) {
                    if (isCurrentEpoch(epochAtStart)) {
                        if (e is PosApiException && e.statusCode == HTTP_CONFLICT) {
                            if (e.code == CODE_SESSION_ALREADY_CLOSED) {
                                val stillCurrent = synchronized(lock) {
                                    if (epoch != epochAtStart) return@synchronized false
                                    closeRequestIds.remove(sessionId)
                                    true
                                }
                                if (stillCurrent) {
                                    onSessionClosed(sessionId)
                                }
                            }
                            if (isCurrentEpoch(epochAtStart)) {
                                refreshSessionsSafely()
                            }
                        }
                        setNotice(
                            epochAtStart,
                            PendingOrdersNotice(
                                tone = PosNoticeTone.Error,
                                messageRes = messageRes(e),
                            ),
                        )
                    }
                } finally {
                    releaseCloseSession(sessionId, epochAtStart, closeToken)
                }
            }
        } catch (e: Throwable) {
            releaseCloseSession(sessionId, epochAtStart, closeToken)
            throw e
        }
        job.invokeOnCompletion { releaseCloseSession(sessionId, epochAtStart, closeToken) }
        job.join()
    }

    fun dismissNotice() {
        synchronized(lock) {
            _state.update { it.copy(notice = null) }
        }
    }

    fun reset() {
        synchronized(lock) {
            epoch += 1L
            inFlightCounts.clear()
            closeRequestIds.clear()
            activeCloseSessionId = null
            activeCloseToken = null
            _state.value = PendingOrdersUiState()
        }
    }

    private suspend fun refreshSessionsSafely() {
        try {
            onRefreshSessions()
        } catch (refreshError: CancellationException) {
            throw refreshError
        } catch (_: Throwable) {
            // Keep surfacing the command outcome and releasing state even if refresh fails.
        }
    }

    private fun isCurrentEpoch(epochAtStart: Long): Boolean = synchronized(lock) {
        epoch == epochAtStart
    }

    private fun releaseCloseSession(sessionId: String, epochAtStart: Long, closeToken: Long) {
        synchronized(lock) {
            if (epoch != epochAtStart || activeCloseToken != closeToken) return
            activeCloseToken = null
            if (activeCloseSessionId == sessionId) {
                activeCloseSessionId = null
            }
            _state.update { current ->
                if (current.closingSessionId == sessionId) {
                    current.copy(closingSessionId = null)
                } else {
                    current
                }
            }
        }
    }

    private fun addInFlightUnits(unitIds: List<String>, epochAtStart: Long) {
        synchronized(lock) {
            if (epoch != epochAtStart) return
            for (id in unitIds) {
                inFlightCounts[id] = (inFlightCounts[id] ?: 0) + 1
            }
            val snapshot = inFlightCounts.keys.toSet()
            _state.update { it.copy(pendingUnitIds = snapshot) }
        }
    }

    private fun removeInFlightUnits(unitIds: List<String>, epochAtStart: Long) {
        synchronized(lock) {
            if (epoch != epochAtStart) return
            for (id in unitIds) {
                val next = (inFlightCounts[id] ?: 0) - 1
                if (next <= 0) {
                    inFlightCounts.remove(id)
                } else {
                    inFlightCounts[id] = next
                }
            }
            val snapshot = inFlightCounts.keys.toSet()
            _state.update { it.copy(pendingUnitIds = snapshot) }
        }
    }

    private fun setNotice(epochAtStart: Long, notice: PendingOrdersNotice) {
        synchronized(lock) {
            if (epoch != epochAtStart) return
            _state.update { it.copy(notice = notice) }
        }
    }

    private fun clearErrorNotice(epochAtStart: Long) {
        synchronized(lock) {
            if (epoch != epochAtStart) return
            _state.update { current ->
                if (current.notice?.tone == PosNoticeTone.Error) current.copy(notice = null) else current
            }
        }
    }

    companion object {
        const val FULFILL_BATCH_SIZE = 50
        private const val STATUS_FULFILLED = "FULFILLED"
        private const val STATUS_FAILED = "FAILED"
        private const val CODE_INVALID_TRANSITION = "INVALID_TRANSITION"
        private const val CODE_KDS_MODE_ACTIVE = "KDS_MODE_ACTIVE"
        private const val CODE_SESSION_ALREADY_CLOSED = "SERVICE_SESSION_ALREADY_CLOSED"
        private const val HTTP_CONFLICT = 409
    }
}
