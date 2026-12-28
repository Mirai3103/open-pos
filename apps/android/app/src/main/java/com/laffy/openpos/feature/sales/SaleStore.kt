package com.laffy.openpos.feature.sales

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.NewDraftItem
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.LineChange
import com.laffy.openpos.feature.sales.rules.PendingOrder
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.derivePosPhase
import com.laffy.openpos.feature.sales.rules.lineChanges
import com.laffy.openpos.feature.sales.rules.matchesDraftItem
import com.laffy.openpos.feature.sales.rules.normalizeNote
import com.laffy.openpos.feature.sales.rules.toPendingOrders
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.IOException
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import kotlin.coroutines.coroutineContext

data class SaleState(
    val menu: List<MenuCategory>? = null,
    val shiftOpen: Boolean? = null,
    val session: ServiceSession? = null,
    val pending: List<PendingOrder> = emptyList(),
    val connected: Boolean = false,
    val busy: Boolean = false,
    @StringRes val notice: Int? = null,
) {
    val phase: PosPhase get() = derivePosPhase(session)
    val canSell: Boolean get() = connected && !busy && shiftOpen == true
}

/**
 * Single source of truth for server-projected sales state, serialized commands,
 * stale-refetch protection, and the active takeaway Service Session pointer.
 */
class SaleStore(
    private val api: () -> PosApi,
    private val prefs: AppPrefs,
    private val scope: CoroutineScope,
    private val newId: () -> String,
) {
    private val _state = MutableStateFlow(SaleState())
    val state: StateFlow<SaleState> = _state.asStateFlow()

    private val commandInFlight = AtomicBoolean(false)
    private val commandVersion = AtomicLong(0L)
    private val epoch = AtomicLong(0L)
    private val refreshGeneration = AtomicLong(0L)

    private val deferredLock = Any()
    private val deferredTopics = LinkedHashSet<String>()
    private var deferredActiveRefresh = false

    @Volatile
    private var pendingStartRequestId: String? = null

    @Volatile
    private var pendingAbandonSessionId: String? = null

    @Volatile
    private var pendingAbandonRequestId: String? = null

    @Volatile
    private var pendingCloseSessionId: String? = null

    @Volatile
    private var pendingCloseRequestId: String? = null

    @Volatile
    private var selfClosedSessionId: String? = null

    suspend fun refresh(topics: Set<String> = ALL_TOPICS) {
        val readSessions = TOPIC_SALES in topics || TOPIC_PREPARATION in topics
        val readShift = TOPIC_SHIFT in topics
        val readMenu = TOPIC_CATALOG in topics
        val readActive = readSessions || readMenu
        if (!readSessions && !readShift && !readMenu) return

        executeRefresh(
            topics = topics,
            readSessions = readSessions,
            readShift = readShift,
            readMenu = readMenu,
            readActive = readActive,
            activeOnly = false,
        )
    }

    private suspend fun refreshActiveSession() {
        executeRefresh(
            topics = emptySet(),
            readSessions = false,
            readShift = false,
            readMenu = false,
            readActive = true,
            activeOnly = true,
        )
    }

    private suspend fun executeRefresh(
        topics: Set<String>,
        readSessions: Boolean,
        readShift: Boolean,
        readMenu: Boolean,
        readActive: Boolean,
        activeOnly: Boolean,
    ) {
        val generation = refreshGeneration.incrementAndGet()
        while (true) {
            coroutineContext.ensureActive()
            if (refreshGeneration.get() != generation) return
            if (commandInFlight.get()) {
                recordDeferred(topics, activeOnly)
                return
            }

            val epochAtStart = epoch.get()
            val versionAtStart = commandVersion.get()
            val activeId = if (readActive) currentActiveSessionId() else null
            val client = api()

            val results = coroutineScope {
                val menuDeferred = if (readMenu) {
                    async { readCatching { client.sellableMenu() } }
                } else {
                    null
                }
                val shiftDeferred = if (readShift) {
                    async { readCatching { client.currentShift() } }
                } else {
                    null
                }
                val sessionsDeferred = if (readSessions) {
                    async { readCatching { client.sessions() } }
                } else {
                    null
                }
                val activeDeferred = if (activeId != null) {
                    async { readCatching { client.session(activeId) } }
                } else {
                    null
                }
                RefreshResults(
                    menu = menuDeferred?.await(),
                    shift = shiftDeferred?.await(),
                    sessions = sessionsDeferred?.await(),
                    active = activeDeferred?.await(),
                )
            }

            if (epoch.get() != epochAtStart) return
            if (refreshGeneration.get() != generation) return
            if (commandVersion.get() != versionAtStart) {
                if (commandInFlight.get()) {
                    recordDeferred(topics, activeOnly)
                    return
                }
                continue
            }

            val failed =
                results.menu?.isFailure == true ||
                    results.shift?.isFailure == true ||
                    results.sessions?.isFailure == true ||
                    (results.active?.isFailure == true && !isNotFoundError(results.active.exceptionOrNull()))

            var dropActive = false
            var showGoneNotice = false
            val activeResult = results.active
            if (activeId != null && activeResult != null && currentActiveSessionId() == activeId) {
                if (activeResult.isSuccess) {
                    val fetched = activeResult.getOrThrow()
                    if (isSessionGone(fetched)) {
                        dropActive = true
                        showGoneNotice = selfClosedSessionId != activeId
                    }
                } else if (isNotFoundError(activeResult.exceptionOrNull())) {
                    dropActive = true
                    showGoneNotice = selfClosedSessionId != activeId
                }
            }

            if (dropActive) {
                prefs.activeSessionId = null
                clearPendingOrderIdsFor(activeId)
            }
            if (refreshGeneration.get() != generation) return

            _state.update { current ->
                val nextMenu = results.menu?.getOrNull() ?: current.menu
                val nextShiftOpen = results.shift?.let { r ->
                    if (r.isSuccess) r.getOrNull()?.state == SHIFT_OPEN else current.shiftOpen
                } ?: current.shiftOpen
                val nextPending = results.sessions?.getOrNull()?.let(::toPendingOrders) ?: current.pending
                val nextSession = when {
                    activeId == null || currentActiveSessionId() != activeId && !dropActive -> current.session
                    dropActive -> null
                    activeResult?.isSuccess == true -> activeResult.getOrThrow()
                    else -> current.session
                }
                val nextNotice = if (dropActive && showGoneNotice) R.string.sale_order_gone else current.notice
                current.copy(
                    menu = nextMenu,
                    shiftOpen = nextShiftOpen,
                    pending = nextPending,
                    session = nextSession,
                    connected = !failed,
                    notice = nextNotice,
                )
            }
            return
        }
    }

    /**
     * Runs one command at a time. Returns `null` immediately when another command
     * is already running so impatient double taps never send duplicate commands.
     */
    suspend fun <T> command(block: suspend (PosApi) -> T): Result<T>? =
        runCommandWithEpoch { client, _ -> block(client) }?.first

    private suspend fun <T> runCommandWithEpoch(
        selfClosingSessionId: String? = null,
        block: suspend (PosApi, Long) -> T,
    ): Pair<Result<T>, Long>? {
        if (!commandInFlight.compareAndSet(false, true)) {
            return null
        }
        val epochAtStart = epoch.get()
        commandVersion.incrementAndGet()
        if (selfClosingSessionId != null) {
            selfClosedSessionId = selfClosingSessionId
        }
        _state.update { it.copy(busy = true) }

        val result: Result<T>
        try {
            try {
                result = try {
                    Result.success(block(api(), epochAtStart))
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Throwable) {
                    Result.failure(e)
                }

                val error = result.exceptionOrNull()
                if (epoch.get() == epochAtStart && error != null && shouldRereadAfterError(error)) {
                    val activeId = currentActiveSessionId()
                    if (activeId != null) {
                        rereadActiveSessionAfterError(activeId, epochAtStart)
                    } else if (isOutcomeUnknown(error)) {
                        _state.update { it.copy(connected = false) }
                    }
                }
            } finally {
                commandVersion.incrementAndGet()
                commandInFlight.set(false)
                _state.update { it.copy(busy = false) }
            }

            if (epoch.get() == epochAtStart) {
                val (toRepeat, repeatActiveOnly) = drainDeferred()
                if (toRepeat.isNotEmpty()) {
                    refresh(toRepeat)
                } else if (repeatActiveOnly) {
                    refreshActiveSession()
                }
            }
            return result to epochAtStart
        } finally {
            if (selfClosingSessionId != null && selfClosedSessionId == selfClosingSessionId) {
                selfClosedSessionId = null
            }
        }
    }

    fun applySession(session: ServiceSession) {
        val activeId = currentActiveSessionId() ?: return
        if (session.id != activeId) return
        if (isSessionGone(session)) {
            dropActivePointer(showGoneNotice = selfClosedSessionId != activeId)
        } else {
            _state.update { it.copy(session = session) }
        }
    }

    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean {
        val normalized = config.copy(
            sizeId = config.sizeId?.takeIf { it.isNotEmpty() },
            note = normalizeNote(config.note),
        )
        val prevItem = _state.value.session?.draft?.items?.firstOrNull { line ->
            matchesDraftItem(line, item.id, normalized)
        }
        var hadActiveSession = currentActiveSessionId() != null
        val outcome = runCommandWithEpoch { client, epochAtStart ->
            val sessionId = currentActiveSessionId() ?: run {
                val reqId = pendingStartRequestId ?: newId().also { pendingStartRequestId = it }
                val started = client.startTakeaway(reqId)
                if (epoch.get() != epochAtStart) return@runCommandWithEpoch
                pendingStartRequestId = null
                prefs.activeSessionId = started.id
                hadActiveSession = true
                _state.update { it.copy(session = started, notice = null) }
                started.id
            }
            val addedSession = client.addItem(
                sessionId = sessionId,
                item = NewDraftItem(
                    menuItemId = item.id,
                    sizeId = normalized.sizeId,
                    optionIds = normalized.optionIds,
                    note = normalized.note,
                ),
                requestId = newId(),
            )
            applyActiveIfMatches(sessionId, addedSession, epochAtStart)

            if (normalized.quantity > 1) {
                val draftItems = addedSession.draft?.items.orEmpty()
                val targetItem = draftItems.lastOrNull { line ->
                    matchesDraftItem(line, item.id, normalized)
                } ?: draftItems.lastOrNull()
                if (targetItem != null) {
                    val prevQty = prevItem?.quantity ?: 0
                    val targetQty = prevQty + normalized.quantity
                    val updated = client.setQuantity(
                        sessionId = sessionId,
                        itemId = targetItem.id,
                        quantity = targetQty,
                        requestId = newId(),
                    )
                    applyActiveIfMatches(sessionId, updated, epochAtStart)
                }
            }
        } ?: return false
        val (result, epochAtStart) = outcome
        if (epoch.get() != epochAtStart) return false

        return if (result.isSuccess) {
            if (currentActiveSessionId() != null) {
                _state.update { it.copy(notice = null) }
            }
            true
        } else {
            reportCommandError(result.exceptionOrNull()!!, hadActiveSessionBefore = hadActiveSession)
            false
        }
    }

    suspend fun editLine(line: DraftItem, edit: DraftLineEdit, config: PickerConfig): Boolean {
        val sessionId = currentActiveSessionId() ?: return false
        val normalized = config.copy(
            sizeId = config.sizeId?.takeIf { it.isNotEmpty() },
            note = normalizeNote(config.note),
        )
        val changes = lineChanges(edit.stored, normalized)
        if (changes.isEmpty()) return true

        return runSessionMutation(sessionId) { client, epochAtStart ->
            for (change in changes) {
                val updated = when (change) {
                    is LineChange.Quantity -> client.setQuantity(sessionId, line.id, change.value, newId())
                    is LineChange.Modifiers -> client.setModifiers(sessionId, line.id, change.ids, newId())
                    is LineChange.Note -> client.setNote(sessionId, line.id, change.text, newId())
                    is LineChange.Size -> client.setSize(sessionId, line.id, change.id, newId())
                }
                applyActiveIfMatches(sessionId, updated, epochAtStart)
            }
        }
    }

    suspend fun setQuantity(line: DraftItem, quantity: Int): Boolean {
        val sessionId = currentActiveSessionId() ?: return false
        return runSessionMutation(sessionId) { client, epochAtStart ->
            val updated = if (quantity <= 0) {
                client.removeItem(sessionId, line.id, newId())
            } else {
                client.setQuantity(sessionId, line.id, quantity, newId())
            }
            applyActiveIfMatches(sessionId, updated, epochAtStart)
        }
    }

    suspend fun removeLine(line: DraftItem): Boolean {
        val sessionId = currentActiveSessionId() ?: return false
        return runSessionMutation(sessionId) { client, epochAtStart ->
            val updated = client.removeItem(sessionId, line.id, newId())
            applyActiveIfMatches(sessionId, updated, epochAtStart)
        }
    }

    fun hold() {
        prefs.activeSessionId = null
        clearPendingOrderIds()
        selfClosedSessionId = null
        _state.update { it.copy(session = null, notice = null) }
    }

    fun open(sessionId: String) {
        val changed = currentActiveSessionId() != sessionId
        prefs.activeSessionId = sessionId
        if (changed) {
            clearPendingOrderIds()
            selfClosedSessionId = null
        } else {
            pendingStartRequestId = null
        }
        _state.update { current ->
            current.copy(
                session = if (current.session?.id == sessionId) current.session else null,
                notice = null,
            )
        }
        scope.launch { refreshActiveSession() }
    }

    suspend fun abandon(): Boolean {
        val sessionId = currentActiveSessionId() ?: return false
        val outcome = runCommandWithEpoch(selfClosingSessionId = sessionId) { client, _ ->
            val reqId = pendingAbandonRequestId?.takeIf { pendingAbandonSessionId == sessionId }
                ?: newId().also {
                    pendingAbandonSessionId = sessionId
                    pendingAbandonRequestId = it
                }
            client.abandon(sessionId, reqId)
        } ?: return false
        val (result, epochAtStart) = outcome
        if (epoch.get() != epochAtStart) return false

        return if (result.isSuccess) {
            clearPendingOrderIdsFor(sessionId)
            if (currentActiveSessionId() == sessionId) {
                dropActivePointer(showGoneNotice = false, clearNotice = true)
            }
            true
        } else {
            reportCommandError(
                result.exceptionOrNull()!!,
                hadActiveSessionBefore = true,
                isSelfClose = true,
            )
            false
        }
    }

    suspend fun close(): CompletedSale? {
        val sessionId = currentActiveSessionId() ?: return null
        val outcome = runCommandWithEpoch(selfClosingSessionId = sessionId) { client, _ ->
            val reqId = pendingCloseRequestId?.takeIf { pendingCloseSessionId == sessionId }
                ?: newId().also {
                    pendingCloseSessionId = sessionId
                    pendingCloseRequestId = it
                }
            client.close(sessionId, reqId)
        } ?: return null
        val (result, epochAtStart) = outcome
        if (epoch.get() != epochAtStart) return null

        val sale = result.getOrNull()
        if (sale != null) {
            clearPendingOrderIdsFor(sessionId)
            if (currentActiveSessionId() == sessionId) {
                dropActivePointer(showGoneNotice = false, clearNotice = true)
            }
        } else {
            reportCommandError(
                result.exceptionOrNull()!!,
                hadActiveSessionBefore = true,
                isSelfClose = true,
            )
        }
        return sale
    }

    fun dismissNotice() {
        _state.update { it.copy(notice = null) }
    }

    fun showNotice(@StringRes res: Int) {
        _state.update { it.copy(notice = res) }
    }

    fun setConnected(connected: Boolean) {
        _state.update { it.copy(connected = connected) }
    }

    /** Clears in-memory sale projections on sign-out without touching `prefs.activeSessionId`. */
    fun clearInMemoryState() {
        epoch.incrementAndGet()
        refreshGeneration.incrementAndGet()
        synchronized(deferredLock) {
            deferredTopics.clear()
            deferredActiveRefresh = false
        }
        clearPendingOrderIds()
        selfClosedSessionId = null
        _state.value = SaleState()
    }

    private suspend fun runSessionMutation(
        sessionId: String,
        block: suspend (PosApi, Long) -> Unit,
    ): Boolean {
        val (result, epochAtStart) = runCommandWithEpoch(block = block) ?: return false
        if (epoch.get() != epochAtStart) return false
        return if (result.isSuccess) {
            if (currentActiveSessionId() == sessionId) {
                _state.update { it.copy(notice = null) }
            }
            true
        } else {
            reportCommandError(result.exceptionOrNull()!!, hadActiveSessionBefore = true)
            false
        }
    }

    private fun applyActiveIfMatches(sessionId: String, session: ServiceSession, epochAtStart: Long) {
        if (epoch.get() != epochAtStart) return
        if (currentActiveSessionId() != sessionId) return
        if (isSessionGone(session)) {
            dropActivePointer(showGoneNotice = selfClosedSessionId != sessionId)
        } else {
            _state.update { it.copy(session = session, connected = true) }
        }
    }

    private suspend fun rereadActiveSessionAfterError(activeId: String, epochAtStart: Long) {
        try {
            val fresh = api().session(activeId)
            if (epoch.get() != epochAtStart) return
            if (currentActiveSessionId() != activeId) return
            if (isSessionGone(fresh)) {
                dropActivePointer(showGoneNotice = selfClosedSessionId != activeId)
            } else {
                _state.update { it.copy(session = fresh, connected = true) }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            if (epoch.get() != epochAtStart) return
            if (currentActiveSessionId() != activeId) return
            if (e.statusCode == HTTP_NOT_FOUND) {
                dropActivePointer(showGoneNotice = selfClosedSessionId != activeId)
            } else {
                _state.update { it.copy(connected = false) }
            }
        } catch (_: IOException) {
            if (epoch.get() != epochAtStart) return
            _state.update { it.copy(connected = false) }
        }
    }

    private fun reportCommandError(
        error: Throwable,
        hadActiveSessionBefore: Boolean,
        isSelfClose: Boolean = false,
    ) {
        if (isSessionNotFoundError(error) && hadActiveSessionBefore) {
            val activeId = currentActiveSessionId()
            if (activeId != null) {
                dropActivePointer(showGoneNotice = !isSelfClose && selfClosedSessionId != activeId)
            }
            return
        }
        if (hadActiveSessionBefore && currentActiveSessionId() == null) {
            return
        }
        _state.update { it.copy(notice = messageRes(error)) }
    }

    private fun dropActivePointer(showGoneNotice: Boolean, clearNotice: Boolean = false) {
        val activeId = currentActiveSessionId()
        prefs.activeSessionId = null
        clearPendingOrderIdsFor(activeId)
        _state.update { current ->
            current.copy(
                session = null,
                notice = when {
                    showGoneNotice -> R.string.sale_order_gone
                    clearNotice -> null
                    else -> current.notice
                },
            )
        }
    }

    private fun currentActiveSessionId(): String? = prefs.activeSessionId?.takeIf { it.isNotBlank() }

    private fun isSessionGone(session: ServiceSession): Boolean =
        session.state != SESSION_ACTIVE || session.serviceMode != SERVICE_MODE_TAKEAWAY

    private fun shouldRereadAfterError(error: Throwable): Boolean = when (error) {
        is PosApiException -> error.statusCode == HTTP_CONFLICT || error.isOutcomeUnknown
        is IOException -> true
        else -> false
    }

    private fun isOutcomeUnknown(error: Throwable): Boolean = when (error) {
        is PosApiException -> error.isOutcomeUnknown
        is IOException -> true
        else -> false
    }

    private fun isNotFoundError(error: Throwable?): Boolean =
        error is PosApiException && error.statusCode == HTTP_NOT_FOUND

    private fun isSessionNotFoundError(error: Throwable?): Boolean =
        error is PosApiException &&
            error.statusCode == HTTP_NOT_FOUND &&
            error.code == ERROR_SERVICE_SESSION_NOT_FOUND

    private fun recordDeferred(topics: Set<String>, activeOnly: Boolean) {
        synchronized(deferredLock) {
            if (topics.isNotEmpty()) {
                deferredTopics.addAll(topics)
            } else if (activeOnly) {
                deferredActiveRefresh = true
            }
        }
    }

    private fun drainDeferred(): Pair<Set<String>, Boolean> = synchronized(deferredLock) {
        val topics = deferredTopics.toSet()
        val activeOnly = deferredActiveRefresh
        deferredTopics.clear()
        deferredActiveRefresh = false
        topics to activeOnly
    }

    private fun clearPendingOrderIds() {
        pendingStartRequestId = null
        pendingAbandonSessionId = null
        pendingAbandonRequestId = null
        pendingCloseSessionId = null
        pendingCloseRequestId = null
    }

    private fun clearPendingOrderIdsFor(sessionId: String?) {
        if (sessionId == null) return
        if (pendingAbandonSessionId == sessionId) {
            pendingAbandonSessionId = null
            pendingAbandonRequestId = null
        }
        if (pendingCloseSessionId == sessionId) {
            pendingCloseSessionId = null
            pendingCloseRequestId = null
        }
    }

    private suspend fun <T> readCatching(block: suspend () -> T): Result<T> = try {
        Result.success(block())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Throwable) {
        Result.failure(e)
    }

    private data class RefreshResults(
        val menu: Result<List<MenuCategory>>?,
        val shift: Result<com.laffy.openpos.core.network.CurrentShift?>?,
        val sessions: Result<List<ServiceSession>>?,
        val active: Result<ServiceSession>?,
    )

    companion object {
        private const val TOPIC_SALES = "sales"
        private const val TOPIC_PREPARATION = "preparation"
        private const val TOPIC_SHIFT = "shift"
        private const val TOPIC_CATALOG = "catalog"
        private const val SHIFT_OPEN = "OPEN"
        private const val SESSION_ACTIVE = "ACTIVE"
        private const val SERVICE_MODE_TAKEAWAY = "TAKEAWAY"
        private const val HTTP_NOT_FOUND = 404
        private const val HTTP_CONFLICT = 409
        private const val ERROR_SERVICE_SESSION_NOT_FOUND = "SERVICE_SESSION_NOT_FOUND"
    }
}
