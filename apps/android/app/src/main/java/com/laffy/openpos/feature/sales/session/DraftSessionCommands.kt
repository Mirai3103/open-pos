package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.command.CommandTicket
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.NewDraftItem
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.LineChange
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.canSwitchMode
import com.laffy.openpos.feature.sales.rules.lineChanges
import com.laffy.openpos.feature.sales.rules.matchesDraftItem
import com.laffy.openpos.feature.sales.rules.needsNewRound
import com.laffy.openpos.feature.sales.rules.normalizeNote
import kotlinx.coroutines.CancellationException

/** Draft editing, order note, mode switch, and abandon commands. */
internal class DraftSessionCommands(
    private val runtime: SessionRuntime,
    private val ui: SessionUiController,
) {
    private val store: SaleStore get() = runtime.store
    private val commands get() = store.commands

    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean {
        val normalized = config.copy(
            sizeId = config.sizeId?.takeIf { it.isNotEmpty() },
            note = normalizeNote(config.note),
        )
        var hadActiveSession = store.currentSessionId() != null
        var alreadyRereadError: Throwable? = null
        var stale = false
        var failure: Throwable? = null
        var added = false

        val run = runtime.command {
            val existing = store.currentSessionId()
            val sessionId: String? = if (existing != null) {
                existing
            } else {
                val mode = store.state.value.preferredMode
                val ticket = commands.request(SessionSlots.start, StartSessionIntent(mode))
                val startedResult = call { client ->
                    if (mode == ServiceMode.DINE_IN) {
                        client.startDineIn(emptyList(), ticket.requestId)
                    } else {
                        client.startTakeaway(ticket.requestId)
                    }
                }
                val started = startedResult.getOrElse { error ->
                    commands.fail(ticket, error)
                    failure = error
                    null
                }
                if (started == null) {
                    null
                } else if (!isEpochCurrent()) {
                    stale = true
                    null
                } else {
                    commands.succeed(ticket)
                    store.activateStartedSession(started)
                    hadActiveSession = true
                    started.id
                }
            }
            if (sessionId == null) return@command
            try {
                added = addItemToSession(
                    sessionId = sessionId,
                    item = item,
                    normalized = normalized,
                    allowMergeRetry = true,
                    onRereadDone = { alreadyRereadError = it },
                )
            } catch (e: CancellationException) {
                throw e
            } catch (e: Throwable) {
                if (
                    e !== alreadyRereadError &&
                    isEpochCurrent() &&
                    store.shouldRereadAfterError(e)
                ) {
                    store.rereadActiveSessionAfterError(e, epochAtStart, suppressGoneFor)
                }
                failure = e
            }
        } ?: return false
        if (stale || !store.isEpochCurrent(run.epoch)) return false

        val error = failure
        return if (error == null) {
            if (added && store.currentSessionId() != null) {
                store.updateState { it.copy(notice = null) }
            }
            added
        } else {
            store.reportCommandError(error, hadActiveSessionBefore = hadActiveSession)
            false
        }
    }

    private suspend fun SessionCommandScope.addItemToSession(
        sessionId: String,
        item: MenuItem,
        normalized: PickerConfig,
        allowMergeRetry: Boolean,
        onRereadDone: (Throwable) -> Unit,
    ): Boolean {
        val addedSession = try {
            if (!ensureEditableDraft(sessionId, onRereadDone)) {
                val survivorId = store.currentSessionId()
                return if (allowMergeRetry && survivorId != null && survivorId != sessionId) {
                    addItemToSession(
                        sessionId = survivorId,
                        item = item,
                        normalized = normalized,
                        allowMergeRetry = false,
                        onRereadDone = onRereadDone,
                    )
                } else {
                    false
                }
            }
            if (!isEpochCurrent() || store.currentSessionId() != sessionId) return false

            val prevItem = store.state.value.session
                ?.takeIf { it.id == sessionId }
                ?.draft?.items
                ?.firstOrNull { line -> matchesDraftItem(line, item.id, normalized) }

            val updated = api.addItem(
                sessionId = sessionId,
                item = NewDraftItem(
                    menuItemId = item.id,
                    sizeId = normalized.sizeId,
                    optionIds = normalized.optionIds,
                    note = normalized.note,
                ),
                requestId = commands.freshId(),
            )
            applyActive(sessionId, updated)
            if (store.currentSessionId() != sessionId) return false
            prevItem to updated
        } catch (e: PosApiException) {
            if (
                e.statusCode == HTTP_CONFLICT &&
                allowMergeRetry &&
                e.code != ServerErrorCodes.NEW_ORDER_DRAFT_NOT_AVAILABLE
            ) {
                onRereadDone(e)
                reread(sessionId)
                val survivorId = store.currentSessionId()
                if (survivorId != null && survivorId != sessionId) {
                    return addItemToSession(
                        sessionId = survivorId,
                        item = item,
                        normalized = normalized,
                        allowMergeRetry = false,
                        onRereadDone = onRereadDone,
                    )
                }
            }
            throw e
        }

        val (prevItem, sessionAfterAdd) = addedSession
        if (normalized.quantity > 1) {
            val draftItems = sessionAfterAdd.draft?.items.orEmpty()
            val targetItem = draftItems.lastOrNull { line ->
                matchesDraftItem(line, item.id, normalized)
            } ?: draftItems.lastOrNull()
            if (targetItem != null) {
                val prevQty = prevItem?.quantity ?: 0
                val targetQty = prevQty + normalized.quantity
                val updated = api.setQuantity(
                    sessionId = sessionId,
                    itemId = targetItem.id,
                    quantity = targetQty,
                    requestId = commands.freshId(),
                )
                applyActive(sessionId, updated)
            }
        }
        return store.currentSessionId() == sessionId
    }

    private suspend fun SessionCommandScope.ensureEditableDraft(
        sessionId: String,
        onRereadDone: (Throwable) -> Unit,
    ): Boolean {
        val currentSession = store.state.value.session?.takeIf { it.id == sessionId }
        if (!needsNewRound(currentSession)) return true
        return try {
            val drafted = api.startNewDraft(sessionId, commands.freshId())
            applyActive(sessionId, drafted)
            isEpochCurrent() && store.currentSessionId() == sessionId
        } catch (e: PosApiException) {
            if (e.code != ServerErrorCodes.NEW_ORDER_DRAFT_NOT_AVAILABLE) throw e
            onRereadDone(e)
            val fresh = reread(sessionId) ?: throw e
            if (store.currentSessionId() != sessionId) return false
            if (fresh.draft?.state != WireStates.EDITABLE) throw e
            true
        }
    }

    suspend fun editLine(line: DraftItem, edit: DraftLineEdit, config: PickerConfig): Boolean {
        val sessionId = store.currentSessionId() ?: return false
        val normalized = config.copy(
            sizeId = config.sizeId?.takeIf { it.isNotEmpty() },
            note = normalizeNote(config.note),
        )
        val changes = lineChanges(edit.stored, normalized)
        if (changes.isEmpty()) return true

        return runMutation(sessionId) {
            for (change in changes) {
                val updated = when (change) {
                    is LineChange.Quantity ->
                        api.setQuantity(sessionId, line.id, change.value, commands.freshId())

                    is LineChange.Modifiers ->
                        api.setModifiers(sessionId, line.id, change.ids, commands.freshId())

                    is LineChange.Note ->
                        api.setNote(sessionId, line.id, change.text, commands.freshId())

                    is LineChange.Size ->
                        api.setSize(sessionId, line.id, change.id, commands.freshId())
                }
                applyActive(sessionId, updated)
            }
        }
    }

    suspend fun setQuantity(line: DraftItem, quantity: Int): Boolean {
        val sessionId = store.currentSessionId() ?: return false
        return runMutation(sessionId) {
            val updated = if (quantity <= 0) {
                api.removeItem(sessionId, line.id, commands.freshId())
            } else {
                api.setQuantity(sessionId, line.id, quantity, commands.freshId())
            }
            applyActive(sessionId, updated)
        }
    }

    suspend fun removeLine(line: DraftItem): Boolean {
        val sessionId = store.currentSessionId() ?: return false
        return runMutation(sessionId) {
            val updated = api.removeItem(sessionId, line.id, commands.freshId())
            applyActive(sessionId, updated)
        }
    }

    suspend fun setOrderNote(note: String): Result<ServiceSession> {
        val sessionId = store.currentSessionId()
            ?: return Result.failure(IllegalStateException("No active session"))
        val trimmed = note.trim()
        val intent = OrderNoteIntent(sessionId, trimmed)
        var ticket: CommandTicket<OrderNoteIntent>? = null
        var updatedSession: ServiceSession? = null
        var failure: Throwable? = null

        val run = runtime.command {
            val currentTicket = commands.request(SessionSlots.orderNote, intent)
            ticket = currentTicket
            val result = call { client ->
                client.setOrderNote(sessionId, trimmed, currentTicket.requestId)
            }
            result.fold(
                onSuccess = { updated ->
                    commands.succeed(currentTicket)
                    if (isEpochCurrent()) applyActive(sessionId, updated)
                    updatedSession = updated
                },
                onFailure = { error -> failure = error },
            )
        } ?: return Result.failure(IllegalStateException("Another command is already running"))
        if (!store.isEpochCurrent(run.epoch)) {
            return Result.failure(CancellationException("Session reset"))
        }
        val error = failure
        if (error == null) {
            return Result.success(updatedSession!!)
        }
        ticket?.let { commands.fail(it, error) }
        return Result.failure(error)
    }

    suspend fun switchMode(mode: ServiceMode): Boolean {
        val activeId = store.currentSessionId()
        if (activeId == null) {
            if (store.state.value.preferredMode != mode) {
                commands.clear(SessionSlots.start)
            }
            store.updateState { it.copy(preferredMode = mode) }
            return true
        }
        val current = store.state.value.session?.takeIf { it.id == activeId }
        if (current != null) {
            val currentMode = if (current.serviceMode == WireValues.SERVICE_MODE_DINE_IN) {
                ServiceMode.DINE_IN
            } else {
                ServiceMode.TAKEAWAY
            }
            if (currentMode == mode) {
                store.updateState { it.copy(preferredMode = mode) }
                return true
            }
            if (!canSwitchMode(current)) {
                store.updateState { it.copy(notice = com.laffy.openpos.R.string.error_service_mode_locked) }
                return false
            }
        }
        val modeValue = if (mode == ServiceMode.DINE_IN) {
            WireValues.SERVICE_MODE_DINE_IN
        } else {
            WireValues.SERVICE_MODE_TAKEAWAY
        }
        return runMutation(activeId) {
            val updated = api.setServiceMode(activeId, modeValue, commands.freshId())
            applyActive(activeId, updated)
            if (
                isEpochCurrent() &&
                store.currentSessionId() == activeId &&
                updated.state == WireStates.ACTIVE
            ) {
                store.updateState { it.copy(preferredMode = mode) }
            }
        }
    }

    suspend fun abandon(
        reason: String = WireValues.ABANDON_REASON_CUSTOMER_REQUEST,
    ): Boolean {
        val sessionId = store.currentSessionId() ?: return false
        return runtime.command(suppressGoneFor = sessionId) {
            abandonInScope(this, reason)
        }?.value ?: false
    }

    internal suspend fun abandonInScope(scope: SessionCommandScope, reason: String): Boolean {
        val sessionId = scope.store.currentSessionId() ?: return false
        val intent = AbandonIntent(sessionId, reason)
        var ticket: CommandTicket<AbandonIntent>? = null
        val result = scope.call { client ->
            val currentTicket = scope.commands.request(SessionSlots.abandon, intent)
            ticket = currentTicket
            client.abandon(sessionId, currentTicket.requestId, reason)
        }
        if (!scope.isEpochCurrent()) return false
        return if (result.isSuccess) {
            ticket?.let { scope.commands.succeed(it) }
            if (scope.store.currentSessionId() == sessionId) {
                scope.store.dropActivePointer(showGoneNotice = false, clearNotice = true)
            }
            true
        } else {
            val error = result.exceptionOrNull()!!
            ticket?.let { scope.commands.fail(it, error) }
            scope.store.reportCommandError(
                error,
                hadActiveSessionBefore = true,
                isSelfClose = true,
            )
            false
        }
    }

    private suspend fun runMutation(
        sessionId: String,
        block: suspend SessionCommandScope.() -> Unit,
    ): Boolean {
        var failure: Throwable? = null
        val run = runtime.command {
            try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Throwable) {
                if (isEpochCurrent() && store.shouldRereadAfterError(e)) {
                    store.rereadActiveSessionAfterError(e, epochAtStart, suppressGoneFor)
                }
                failure = e
            }
        } ?: return false
        if (!store.isEpochCurrent(run.epoch)) return false
        val error = failure
        return if (error == null) {
            if (store.currentSessionId() == sessionId) {
                store.dismissNotice()
            }
            true
        } else {
            store.reportCommandError(error, hadActiveSessionBefore = true)
            false
        }
    }

    fun clearSendError() {
        ui.setSendError(null)
    }

    fun clearSlots() {
        commands.clear(SessionSlots.start)
        commands.clear(SessionSlots.orderNote)
        commands.clear(SessionSlots.abandon)
    }

    private companion object {
        const val HTTP_CONFLICT = 409
    }
}
