package com.laffy.openpos.feature.shift

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.command.CommandSlot
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.features.StoreFeaturesStore
import com.laffy.openpos.core.network.CashCountAttempt
import com.laffy.openpos.core.network.CashCountResult
import com.laffy.openpos.core.network.CashMovementResult
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.QrObservationAttempt
import com.laffy.openpos.core.network.QrObservationResult
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ShiftApi
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.core.state.CommandGate
import com.laffy.openpos.core.state.readCatching
import com.laffy.openpos.feature.shift.rules.CashCountIntent
import com.laffy.openpos.feature.shift.rules.CashMovementIntent
import com.laffy.openpos.feature.shift.rules.CloseShiftIntent
import com.laffy.openpos.feature.shift.rules.OpenShiftIntent
import com.laffy.openpos.feature.shift.rules.QrObservationIntent
import com.laffy.openpos.feature.shift.rules.StartReconciliationIntent
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlin.coroutines.coroutineContext

private object ShiftSlots {
    val openShift = CommandSlot<OpenShiftIntent>("shift.open", sessionScoped = false)
    val cashMovement = CommandSlot<CashMovementIntent>("shift.cash_movement", sessionScoped = false)
    val startReconciliation =
        CommandSlot<StartReconciliationIntent>("shift.start_reconciliation", sessionScoped = false)
    val cashCount = CommandSlot<CashCountIntent>("shift.cash_count", sessionScoped = false)
    val qrObservation = CommandSlot<QrObservationIntent>("shift.qr_observation", sessionScoped = false)
    val closeShift = CommandSlot<CloseShiftIntent>("shift.close", sessionScoped = false)
}

data class ShiftState(
    val shift: CurrentShift? = null,
    val loaded: Boolean = false,
    @StringRes val loadError: Int? = null,
    val busy: Boolean = false,
    @StringRes val notice: Int? = null,
    val lastClosedShift: ClosedShiftDetail? = null,
    val closedBannerVisible: Boolean = false,
)

/**
 * Single owner of the current Sales Shift workflow: the authoritative shift
 * projection, serialized app-scope shift commands with intent-keyed retry ids,
 * Manager Approval retry classification, shift reconciliation snapshot
 * staleness checks, and coordination of [ShiftDetailStore] with the
 * fail-closed `blind_shift_count` switch from [StoreFeaturesStore].
 *
 * Enforces the blind-count boundary (never storing Opening Float, Expected Cash,
 * or Cash Movement totals while the shift is `OPEN`), never persists or logs
 * Manager PINs (they are transient suspend arguments only), and pushes every
 * shift projection update to [onShiftChanged].
 */
class ShiftStore(
    private val api: () -> ShiftApi,
    private val commands: AppCommands,
    private val detailStore: ShiftDetailStore,
    private val features: StoreFeaturesStore,
    private val onShiftChanged: (CurrentShift?) -> Unit = {},
) {
    private val _state = MutableStateFlow(ShiftState())
    val state: StateFlow<ShiftState> = _state.asStateFlow()

    private val gate = CommandGate<Unit> { _, _ -> }

    suspend fun refresh() {
        val ticket = gate.beginRefresh()
        while (true) {
            coroutineContext.ensureActive()
            if (!gate.isLatestRefresh(ticket)) return
            if (gate.isCommandInFlight()) {
                gate.deferRefresh(Unit)
                return
            }

            val epochAtStart = ticket.epoch
            val versionAtStart = gate.commandVersion()
            val result = readCatching { api().currentShift() }

            if (!gate.isEpochCurrent(epochAtStart)) return
            if (!gate.isRefreshCurrent(ticket)) return
            if (!gate.isCommandVersionCurrent(versionAtStart)) {
                if (gate.isCommandInFlight()) {
                    gate.deferRefresh(Unit)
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
                syncDetailWithProjection(fetched)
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

    suspend fun openShift(intent: OpenShiftIntent): ShiftOutcome<CurrentShift> =
        runSlottedCommand(
            slot = ShiftSlots.openShift,
            intent = intent,
        ) { client, epochAtStart, requestId ->
            val opened = client.openShift(intent.openingFloatVnd, requestId)
            val redacted = CurrentShift(
                id = opened.id,
                state = opened.state,
                openedAt = opened.openedAt,
                opener = opened.opener,
                reconciliation = null,
            )
            if (gate.isEpochCurrent(epochAtStart)) {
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
                detailStore.clear()
            }
            redacted
        }

    suspend fun recordCashMovement(
        intent: CashMovementIntent,
        managerPin: String,
    ): ShiftOutcome<CashMovementResult> =
        runSlottedCommand(
            slot = ShiftSlots.cashMovement,
            intent = intent,
        ) { client, epochAtStart, requestId ->
            val result = client.recordCashMovement(
                shiftId = intent.shiftId,
                method = intent.method.name,
                amountVnd = intent.amountVnd,
                reason = intent.reason.name,
                note = intent.note,
                approverLoginCode = intent.approverLoginCode,
                managerPin = managerPin,
                requestId = requestId,
            )
            if (gate.isEpochCurrent(epochAtStart)) {
                val resolvedMethod = result.movement.method.ifBlank { intent.method.name }
                val noticeRes = if (resolvedMethod == WireValues.MOVEMENT_METHOD_PAY_OUT) {
                    R.string.shift_pay_out_recorded
                } else {
                    R.string.shift_pay_in_recorded
                }
                _state.update { current -> current.copy(notice = noticeRes) }
                refreshDetailAfterWrite(intent.shiftId)
            }
            result
        }

    suspend fun startReconciliation(intent: StartReconciliationIntent): ShiftOutcome<CurrentShift> =
        runSlottedCommand(
            slot = ShiftSlots.startReconciliation,
            intent = intent,
        ) { client, epochAtStart, requestId ->
            val closingShift = client.startReconciliation(
                intent.shiftId,
                intent.countedCashVnd,
                requestId,
            )
            if (gate.isEpochCurrent(epochAtStart)) {
                _state.update { current ->
                    current.copy(
                        shift = closingShift,
                        loaded = true,
                        loadError = null,
                        notice = null,
                    )
                }
                onShiftChanged(closingShift)
                detailStore.clear()
            }
            closingShift
        }

    suspend fun recordCashCount(intent: CashCountIntent): ShiftOutcome<CashCountResult> =
        runSlottedCommand(
            slot = ShiftSlots.cashCount,
            intent = intent,
        ) { client, epochAtStart, requestId ->
            val result = client.recordCashCount(intent.shiftId, intent.countedCashVnd, requestId)
            if (gate.isEpochCurrent(epochAtStart)) {
                val currentShift = _state.value.shift
                val reconciliation = currentShift?.reconciliation
                if (currentShift != null && currentShift.id == intent.shiftId && reconciliation != null) {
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
                    syncDetailWithProjection(updatedShift)
                } else {
                    refreshCurrentShiftLocked(epochAtStart)
                }
            }
            result
        }

    suspend fun recordQrObservation(intent: QrObservationIntent): ShiftOutcome<QrObservationResult> =
        runSlottedCommand(
            slot = ShiftSlots.qrObservation,
            intent = intent,
        ) { client, epochAtStart, requestId ->
            val result = client.recordQrObservation(
                shiftId = intent.shiftId,
                observedReceivedVnd = intent.observedReceivedVnd,
                observedRefundedVnd = intent.observedRefundedVnd,
                requestId = requestId,
            )
            if (gate.isEpochCurrent(epochAtStart)) {
                val currentShift = _state.value.shift
                val reconciliation = currentShift?.reconciliation
                if (currentShift != null && currentShift.id == intent.shiftId && reconciliation != null) {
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
                    syncDetailWithProjection(updatedShift)
                } else {
                    refreshCurrentShiftLocked(epochAtStart)
                }
            }
            result
        }

    suspend fun closeShift(
        intent: CloseShiftIntent,
        approverLoginCode: String? = null,
        managerPin: String? = null,
    ): ShiftOutcome<ClosedShiftDetail> =
        runSlottedCommand(
            slot = ShiftSlots.closeShift,
            intent = intent,
            precheck = {
                if (isCloseSnapshotCurrent(intent)) {
                    null
                } else {
                    ShiftOutcome.Rejected(R.string.error_shift_reconciliation_stale)
                }
            },
            onFailure = { error, epochAtStart ->
                if (
                    error is PosApiException &&
                    (error.code == ServerErrorCodes.SHIFT_RECONCILIATION_STALE ||
                        error.code == ServerErrorCodes.SALES_SHIFT_ALREADY_CLOSED)
                ) {
                    refreshCurrentShiftLocked(epochAtStart)
                }
            },
        ) { client, epochAtStart, requestId ->
            val detail = client.closeShift(
                shiftId = intent.shiftId,
                finalCashCountId = intent.finalCashCountId,
                finalQrObservationId = intent.finalQrObservationId,
                discrepancies = intent.discrepancies,
                approverLoginCode = approverLoginCode,
                managerPin = managerPin,
                requestId = requestId,
            )
            if (gate.isEpochCurrent(epochAtStart)) {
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
                detailStore.clear()
            }
            detail
        }

    /**
     * Refreshes the live shift detail projection only while the blind-count
     * feature is off and [shiftId] is the current `OPEN` shift; otherwise
     * clears any cached detail.
     */
    suspend fun refreshDetail(shiftId: String) {
        val shift = _state.value.shift
        if (
            features.state.value.blindShiftCountEnabled ||
            shift == null ||
            shift.id != shiftId ||
            shift.state != WireStates.OPEN
        ) {
            detailStore.clear()
            return
        }
        commands.run { detailStore.refresh(shiftId) }
    }

    fun dismissNotice() {
        _state.update { it.copy(notice = null) }
    }

    fun dismissClosedBanner() {
        _state.update { it.copy(closedBannerVisible = false) }
    }

    fun reset() {
        gate.reset()
        commands.clear(ShiftSlots.openShift)
        commands.clear(ShiftSlots.cashMovement)
        commands.clear(ShiftSlots.startReconciliation)
        commands.clear(ShiftSlots.cashCount)
        commands.clear(ShiftSlots.qrObservation)
        commands.clear(ShiftSlots.closeShift)
        _state.value = ShiftState()
        detailStore.clear()
    }

    private fun isCloseSnapshotCurrent(intent: CloseShiftIntent): Boolean {
        val currentShift = _state.value.shift ?: return false
        if (currentShift.id != intent.shiftId) return false
        val reconciliation = currentShift.reconciliation ?: return false
        return reconciliation.cashCounts.lastOrNull()?.id == intent.finalCashCountId &&
            reconciliation.qrObservations.lastOrNull()?.id == intent.finalQrObservationId
    }

    private fun syncDetailWithProjection(shift: CurrentShift?) {
        val detailShiftId = detailStore.state.value.shiftId
        if (
            shift == null ||
            shift.state != WireStates.OPEN ||
            features.state.value.blindShiftCountEnabled ||
            (detailShiftId != null && detailShiftId != shift.id)
        ) {
            detailStore.clear()
        }
    }

    private fun refreshDetailAfterWrite(shiftId: String) {
        val current = _state.value.shift
        val allowed = !features.state.value.blindShiftCountEnabled &&
            current != null &&
            current.id == shiftId &&
            current.state == WireStates.OPEN
        if (allowed) {
            commands.scope.launch { detailStore.refresh(shiftId) }
        } else {
            detailStore.clear()
        }
    }

    private suspend fun <K : Any, T> runSlottedCommand(
        slot: CommandSlot<K>,
        intent: K,
        precheck: () -> ShiftOutcome.Failure? = { null },
        onFailure: suspend (Throwable, Long) -> Unit = { _, _ -> },
        block: suspend (ShiftApi, Long, String) -> T,
    ): ShiftOutcome<T> = runSerializedCommand(precheck, onFailure) { client, epochAtStart ->
        val ticket = commands.request(slot, intent)
        try {
            block(client, epochAtStart, ticket.requestId).also { commands.succeed(ticket) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            if (!isManagerApprovalRetryable(e)) {
                commands.fail(ticket, e)
            }
            throw e
        }
    }

    private suspend fun <T> runSerializedCommand(
        precheck: () -> ShiftOutcome.Failure?,
        onFailure: suspend (Throwable, Long) -> Unit,
        block: suspend (ShiftApi, Long) -> T,
    ): ShiftOutcome<T> = commands.run {
        val run = gate.runCommand(
            onAcquired = { _state.update { it.copy(busy = true) } },
            onReleased = { _state.update { it.copy(busy = false) } },
            block = { epochAtStart ->
                val precondition = precheck()
                if (precondition != null) {
                    precondition
                } else {
                    try {
                        ShiftOutcome.Approved(block(api(), epochAtStart))
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Throwable) {
                        if (gate.isEpochCurrent(epochAtStart)) {
                            onFailure(e, epochAtStart)
                        }
                        classifyShiftFailure(e)
                    }
                }
            },
            onDeferred = { refresh() },
        ) ?: return@run ShiftOutcome.Rejected(R.string.error_conflict)
        run.value
    }

    private fun classifyShiftFailure(error: Throwable): ShiftOutcome.Failure = when {
        error is PosApiException && error.code == ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE ->
            ShiftOutcome.RetryApproval(messageRes(error))
        error is PosApiException && error.isOutcomeUnknown ->
            ShiftOutcome.OutcomeUnknown(R.string.shift_unknown_outcome)
        else ->
            ShiftOutcome.Rejected(messageRes(error))
    }

    private fun isManagerApprovalRetryable(error: Throwable): Boolean =
        error is PosApiException && error.code == ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE

    private suspend fun refreshCurrentShiftLocked(epochAtStart: Long) {
        val refreshed = readCatching { api().currentShift() }
        if (!gate.isEpochCurrent(epochAtStart)) return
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
            syncDetailWithProjection(fetched)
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
}
