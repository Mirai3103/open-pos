package com.laffy.openpos.feature.pending

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.SalesApi
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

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
 * Preparation Unit counter-fulfillment collaborator plus a thin adapter that
 * delegates Service Session closure to the shared serialized command path.
 */
class PendingOrdersController(
    private val api: () -> SalesApi,
    private val sessionCommands: ServiceSessionCommands,
    private val onRefreshFeatures: suspend () -> Unit,
    private val onRefreshSessions: suspend () -> Unit,
    private val newId: () -> String,
    private val scope: CoroutineScope,
) {
    private val commands = AppCommands(scope, newId)
    private val _state = MutableStateFlow(PendingOrdersUiState())
    val state: StateFlow<PendingOrdersUiState> = _state.asStateFlow()

    private val lock = Any()
    private var epoch: Long = 0L
    private var nextCloseToken: Long = 0L
    private val inFlightCounts = LinkedHashMap<String, Int>()
    private var activeCloseSessionId: String? = null
    private var activeCloseToken: Long? = null

    suspend fun fulfillUnits(unitIds: List<String>) {
        val uniqueIds = unitIds.asSequence().filter { it.isNotBlank() }.distinct().toList()
        if (uniqueIds.isEmpty()) return

        val epochAtStart = synchronized(lock) { epoch }
        commands.run {
            addInFlightUnits(uniqueIds, epochAtStart)
            try {
                val outcomes = ArrayList<FulfillUnitOutcome>(uniqueIds.size)
                for (batch in uniqueIds.chunked(FULFILL_BATCH_SIZE)) {
                    val result = api().fulfillPreparationUnits(
                        unitIds = batch,
                        requestId = commands.freshId(),
                    )
                    outcomes += result.outcomes
                }

                if (!isCurrentEpoch(epochAtStart)) return@run
                val fulfilledCount = outcomes.count { it.status == WireStates.FULFILLED }
                val failedCount = outcomes.count { it.status == WireStates.FAILED }
                val invalidTransitionCount = outcomes.count {
                    it.status == WireStates.FAILED && it.code == ServerErrorCodes.INVALID_TRANSITION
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
                        e.code == ServerErrorCodes.KDS_MODE_ACTIVE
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
    }

    suspend fun closeSession(sessionId: String, serviceNumber: String) {
        if (sessionId.isBlank()) return
        val epochAtStart: Long
        val closeToken: Long
        synchronized(lock) {
            if (activeCloseSessionId != null) return
            epochAtStart = epoch
            closeToken = ++nextCloseToken
            activeCloseSessionId = sessionId
            activeCloseToken = closeToken
            _state.update { it.copy(closingSessionId = sessionId) }
        }

        try {
            commands.run {
                try {
                    val result = sessionCommands.closeSession(sessionId)
                    if (result == null) {
                        if (isCurrentEpoch(epochAtStart)) {
                            setNotice(
                                epochAtStart,
                                PendingOrdersNotice(
                                    tone = PosNoticeTone.Error,
                                    messageRes = messageRes(busyException()),
                                ),
                            )
                        }
                        return@run
                    }
                    if (!isCurrentEpoch(epochAtStart)) return@run
                    result.fold(
                        onSuccess = {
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
                        },
                        onFailure = { error ->
                            if (error is PosApiException && error.statusCode == HTTP_CONFLICT) {
                                if (isCurrentEpoch(epochAtStart)) {
                                    refreshSessionsSafely()
                                }
                            }
                            setNotice(
                                epochAtStart,
                                PendingOrdersNotice(
                                    tone = PosNoticeTone.Error,
                                    messageRes = messageRes(error),
                                ),
                            )
                        },
                    )
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Throwable) {
                    if (isCurrentEpoch(epochAtStart)) {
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
        } finally {
            releaseCloseSession(sessionId, epochAtStart, closeToken)
        }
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

    private fun busyException(): IllegalStateException =
        IllegalStateException("Another command is already running")

    companion object {
        const val FULFILL_BATCH_SIZE = 50

        private const val HTTP_CONFLICT = 409
    }
}
