package com.laffy.openpos.feature.shift

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.CashCountAttempt
import com.laffy.openpos.core.network.CashCountResult
import com.laffy.openpos.core.network.CashMovementResult
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.QrObservationAttempt
import com.laffy.openpos.core.network.QrObservationResult
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import kotlin.coroutines.coroutineContext

data class ShiftState(
    val shift: CurrentShift? = null,
    val loaded: Boolean = false,
    @StringRes val loadError: Int? = null,
    val busy: Boolean = false,
    @StringRes val notice: Int? = null,
    val lastClosedShift: ClosedShiftDetail? = null,
    val closedBannerVisible: Boolean = false,
)

sealed interface ShiftCommandResult<out T> {
    data class Success<out T>(val data: T) : ShiftCommandResult<T>
    data class Failure(
        val error: PosApiException?,
        @StringRes val messageRes: Int,
    ) : ShiftCommandResult<Nothing>
}

/**
 * Single owner of the current Sales Shift projection and serialized shift commands.
 *
 * Enforces the blind-count boundary (never storing Opening Float, Expected Cash, or
 * Cash Movement totals while the shift is `OPEN`), never persists or logs Manager PINs,
 * and pushes every shift projection update to [onShiftChanged].
 */
class ShiftStore(
    private val api: () -> PosApi,
    private val onShiftChanged: (CurrentShift?) -> Unit = {},
) {
    private val _state = MutableStateFlow(ShiftState())
    val state: StateFlow<ShiftState> = _state.asStateFlow()

    private val commandInFlight = AtomicBoolean(false)
    private val commandVersion = AtomicLong(0L)
    private val epoch = AtomicLong(0L)
    private val refreshGeneration = AtomicLong(0L)
    private val deferredRefresh = AtomicBoolean(false)

    suspend fun refresh() {
        val generation = refreshGeneration.incrementAndGet()
        while (true) {
            coroutineContext.ensureActive()
            if (refreshGeneration.get() != generation) return
            if (commandInFlight.get()) {
                deferredRefresh.set(true)
                return
            }

            val epochAtStart = epoch.get()
            val versionAtStart = commandVersion.get()
            val result = readCatching { api().currentShift() }

            if (epoch.get() != epochAtStart) return
            if (refreshGeneration.get() != generation) return
            if (commandVersion.get() != versionAtStart) {
                if (commandInFlight.get()) {
                    deferredRefresh.set(true)
                    return
                }
                continue
            }

            if (result.isSuccess) {
                val fetched = result.getOrNull()
                _state.update { current ->
                    current.copy(
                        shift = fetched,
                        loaded = true,
                        loadError = null,
                        closedBannerVisible = if (fetched != null) false else current.closedBannerVisible,
                    )
                }
                onShiftChanged(fetched)
            } else {
                val error = result.exceptionOrNull()!!
                _state.update { current ->
                    if (!current.loaded) {
                        current.copy(loadError = messageRes(error))
                    } else {
                        current
                    }
                }
            }
            return
        }
    }

    suspend fun openShift(
        openingFloatVnd: Long,
        requestId: String,
    ): ShiftCommandResult<CurrentShift> = runSerializedCommand { client, epochAtStart ->
        val opened = client.openShift(openingFloatVnd, requestId)
        val redacted = CurrentShift(
            id = opened.id,
            state = opened.state,
            openedAt = opened.openedAt,
            opener = opened.opener,
            reconciliation = null,
        )
        if (epoch.get() == epochAtStart) {
            _state.update { current ->
                current.copy(
                    shift = redacted,
                    loaded = true,
                    loadError = null,
                    notice = null,
                    lastClosedShift = null,
                    closedBannerVisible = false,
                )
            }
            onShiftChanged(redacted)
        }
        redacted
    }

    suspend fun recordCashMovement(
        shiftId: String,
        method: String,
        amountVnd: Long,
        reason: String,
        note: String?,
        approverLoginCode: String,
        managerPin: String,
        requestId: String,
    ): ShiftCommandResult<CashMovementResult> = runSerializedCommand { client, epochAtStart ->
        val result = client.recordCashMovement(
            shiftId = shiftId,
            method = method,
            amountVnd = amountVnd,
            reason = reason,
            note = note,
            approverLoginCode = approverLoginCode,
            managerPin = managerPin,
            requestId = requestId,
        )
        if (epoch.get() == epochAtStart) {
            val resolvedMethod = result.movement.method.ifBlank { method }
            val noticeRes = if (resolvedMethod == METHOD_PAY_OUT) {
                R.string.shift_pay_out_recorded
            } else {
                R.string.shift_pay_in_recorded
            }
            _state.update { current -> current.copy(notice = noticeRes) }
        }
        result
    }

    suspend fun startReconciliation(
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ): ShiftCommandResult<CurrentShift> = runSerializedCommand { client, epochAtStart ->
        val closingShift = client.startReconciliation(shiftId, countedCashVnd, requestId)
        if (epoch.get() == epochAtStart) {
            _state.update { current ->
                current.copy(
                    shift = closingShift,
                    loaded = true,
                    loadError = null,
                    notice = null,
                )
            }
            onShiftChanged(closingShift)
        }
        closingShift
    }

    suspend fun recordCashCount(
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ): ShiftCommandResult<CashCountResult> = runSerializedCommand { client, epochAtStart ->
        val result = client.recordCashCount(shiftId, countedCashVnd, requestId)
        if (epoch.get() == epochAtStart) {
            val currentShift = _state.value.shift
            val reconciliation = currentShift?.reconciliation
            if (currentShift != null && currentShift.id == shiftId && reconciliation != null) {
                val updatedShift = currentShift.copy(
                    reconciliation = reconciliation.copy(
                        cashCounts = mergeCashCount(reconciliation.cashCounts, result.cashCount),
                        preview = result.preview,
                    ),
                )
                _state.update { current ->
                    current.copy(
                        shift = updatedShift,
                        notice = null,
                    )
                }
                onShiftChanged(updatedShift)
            } else {
                refreshCurrentShiftLocked(epochAtStart)
            }
        }
        result
    }

    suspend fun recordQrObservation(
        shiftId: String,
        observedReceivedVnd: Long,
        observedRefundedVnd: Long,
        requestId: String,
    ): ShiftCommandResult<QrObservationResult> = runSerializedCommand { client, epochAtStart ->
        val result = client.recordQrObservation(
            shiftId = shiftId,
            observedReceivedVnd = observedReceivedVnd,
            observedRefundedVnd = observedRefundedVnd,
            requestId = requestId,
        )
        if (epoch.get() == epochAtStart) {
            val currentShift = _state.value.shift
            val reconciliation = currentShift?.reconciliation
            if (currentShift != null && currentShift.id == shiftId && reconciliation != null) {
                val updatedShift = currentShift.copy(
                    reconciliation = reconciliation.copy(
                        qrObservations = mergeQrObservation(
                            reconciliation.qrObservations,
                            result.qrObservation,
                        ),
                        preview = result.preview,
                    ),
                )
                _state.update { current ->
                    current.copy(
                        shift = updatedShift,
                        notice = null,
                    )
                }
                onShiftChanged(updatedShift)
            } else {
                refreshCurrentShiftLocked(epochAtStart)
            }
        }
        result
    }

    suspend fun closeShift(
        shiftId: String,
        finalCashCountId: String,
        finalQrObservationId: String,
        discrepancies: List<ShiftDiscrepancyInput>,
        approverLoginCode: String?,
        managerPin: String?,
        requestId: String,
    ): ShiftCommandResult<ClosedShiftDetail> = runSerializedCommand(
        onFailure = { error, epochAtStart ->
            if (
                error is PosApiException &&
                (error.code == ERROR_SHIFT_RECONCILIATION_STALE ||
                    error.code == ERROR_SALES_SHIFT_ALREADY_CLOSED)
            ) {
                refreshCurrentShiftLocked(epochAtStart)
            }
        },
    ) { client, epochAtStart ->
        val detail = client.closeShift(
            shiftId = shiftId,
            finalCashCountId = finalCashCountId,
            finalQrObservationId = finalQrObservationId,
            discrepancies = discrepancies,
            approverLoginCode = approverLoginCode,
            managerPin = managerPin,
            requestId = requestId,
        )
        if (epoch.get() == epochAtStart) {
            _state.update { current ->
                current.copy(
                    shift = null,
                    loaded = true,
                    loadError = null,
                    notice = null,
                    lastClosedShift = detail,
                    closedBannerVisible = true,
                )
            }
            onShiftChanged(null)
        }
        detail
    }

    fun dismissNotice() {
        _state.update { it.copy(notice = null) }
    }

    fun dismissClosedBanner() {
        _state.update { it.copy(closedBannerVisible = false) }
    }

    fun reset() {
        epoch.incrementAndGet()
        refreshGeneration.incrementAndGet()
        deferredRefresh.set(false)
        _state.value = ShiftState()
    }

    private suspend fun <T> runSerializedCommand(
        onFailure: suspend (Throwable, Long) -> Unit = { _, _ -> },
        block: suspend (PosApi, Long) -> T,
    ): ShiftCommandResult<T> {
        if (!commandInFlight.compareAndSet(false, true)) {
            return ShiftCommandResult.Failure(
                error = null,
                messageRes = R.string.error_conflict,
            )
        }

        val epochAtStart = epoch.get()
        commandVersion.incrementAndGet()
        _state.update { it.copy(busy = true) }

        val outcome: ShiftCommandResult<T>
        try {
            outcome = try {
                ShiftCommandResult.Success(block(api(), epochAtStart))
            } catch (e: CancellationException) {
                throw e
            } catch (e: Throwable) {
                if (epoch.get() == epochAtStart) {
                    onFailure(e, epochAtStart)
                }
                ShiftCommandResult.Failure(
                    error = e as? PosApiException,
                    messageRes = messageRes(e),
                )
            }
        } finally {
            commandVersion.incrementAndGet()
            commandInFlight.set(false)
            _state.update { it.copy(busy = false) }
        }

        if (deferredRefresh.getAndSet(false)) {
            refresh()
        }
        return outcome
    }

    private suspend fun refreshCurrentShiftLocked(epochAtStart: Long) {
        val refreshed = readCatching { api().currentShift() }
        if (epoch.get() != epochAtStart) return
        if (refreshed.isSuccess) {
            val fetched = refreshed.getOrNull()
            _state.update { current ->
                current.copy(
                    shift = fetched,
                    loaded = true,
                    loadError = null,
                    closedBannerVisible = if (fetched != null) false else current.closedBannerVisible,
                )
            }
            onShiftChanged(fetched)
        }
    }

    private fun mergeCashCount(
        existing: List<CashCountAttempt>,
        incoming: CashCountAttempt,
    ): List<CashCountAttempt> {
        val index = existing.indexOfFirst { it.id == incoming.id }
        return if (index >= 0) {
            existing.toMutableList().apply { set(index, incoming) }
        } else {
            existing + incoming
        }
    }

    private fun mergeQrObservation(
        existing: List<QrObservationAttempt>,
        incoming: QrObservationAttempt,
    ): List<QrObservationAttempt> {
        val index = existing.indexOfFirst { it.id == incoming.id }
        return if (index >= 0) {
            existing.toMutableList().apply { set(index, incoming) }
        } else {
            existing + incoming
        }
    }

    private suspend fun <T> readCatching(block: suspend () -> T): Result<T> = try {
        Result.success(block())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Throwable) {
        Result.failure(e)
    }

    companion object {
        private const val METHOD_PAY_OUT = "PAY_OUT"
        private const val ERROR_SHIFT_RECONCILIATION_STALE = "SHIFT_RECONCILIATION_STALE"
        private const val ERROR_SALES_SHIFT_ALREADY_CLOSED = "SALES_SHIFT_ALREADY_CLOSED"
    }
}
