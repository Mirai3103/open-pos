package com.laffy.openpos.feature.sales

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.NewDraftItem
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.StoreProfile
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.FollowNoticeData
import com.laffy.openpos.feature.sales.rules.LineChange
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PendingFollow
import com.laffy.openpos.feature.sales.rules.PendingOrder
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.TableSnapshot
import com.laffy.openpos.feature.sales.rules.canSwitchMode
import com.laffy.openpos.feature.sales.rules.derivePosPhase
import com.laffy.openpos.feature.sales.rules.extendFollow
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.lineChanges
import com.laffy.openpos.feature.sales.rules.matchesDraftItem
import com.laffy.openpos.feature.sales.rules.mergedSurvivorId
import com.laffy.openpos.feature.sales.rules.needsNewRound
import com.laffy.openpos.feature.sales.rules.normalizeNote
import com.laffy.openpos.feature.sales.rules.resolveFollowNotice
import com.laffy.openpos.feature.sales.rules.tableSnapshot
import com.laffy.openpos.feature.sales.rules.toPendingOrders
import com.laffy.openpos.feature.tables.rules.FloorTable
import com.laffy.openpos.feature.tables.rules.UnassignedOrder
import com.laffy.openpos.feature.tables.rules.toFloorTables
import com.laffy.openpos.feature.tables.rules.unassignedOrders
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

private const val SHIFT_OPEN = "OPEN"
private const val SHIFT_CLOSING = "CLOSING"

data class SaleState(
    val menu: List<MenuCategory>? = null,
    val shiftOpen: Boolean? = null,
    val shiftState: String? = null,
    val session: ServiceSession? = null,
    val pending: List<PendingOrder> = emptyList(),
    val connected: Boolean = false,
    val busy: Boolean = false,
    @StringRes val notice: Int? = null,
    val tables: List<FloorTable> = emptyList(),
    val tablesLoaded: Boolean = false,
    val storeProfile: StoreProfile? = null,
    val sessions: List<ServiceSession> = emptyList(),
    val unassigned: List<UnassignedOrder> = emptyList(),
    val preferredMode: ServiceMode = ServiceMode.TAKEAWAY,
    val preferredPaymentMethod: PaymentMethod = PaymentMethod.CASH,
    val followNotice: FollowNoticeData? = null,
) {
    val phase: PosPhase get() = derivePosPhase(session)
    val shiftClosing: Boolean get() = shiftState == SHIFT_CLOSING
    val canSell: Boolean get() = connected && !busy && shiftOpen == true
    val activeMode: ServiceMode
        get() = if (session != null) {
            if (isDineIn(session)) ServiceMode.DINE_IN else ServiceMode.TAKEAWAY
        } else {
            preferredMode
        }
}

/**
 * Single source of truth for server-projected sales state, floor tables,
 * serialized commands, stale-refetch protection, and the active Service Session pointer.
 */
class SaleStore(
    private val api: () -> PosApi,
    private val prefs: AppPrefs,
    private val scope: CoroutineScope,
    private val newId: () -> String,
    private val nowMs: () -> Long = System::currentTimeMillis,
) {
    private val _state = MutableStateFlow(SaleState())
    val state: StateFlow<SaleState> = _state.asStateFlow()

    private val commandInFlight = AtomicBoolean(false)
    private val commandVersion = AtomicLong(0L)
    private val epoch = AtomicLong(0L)
    private val refreshGeneration = AtomicLong(0L)

    private val deferredLock = Any()
    private val deferredTopics = LinkedHashSet<String>()
    private var deferredIncludeShift = false
    private var deferredActiveRefresh = false

    private val followLock = Any()
    private var lastActiveSnapshot: TableSnapshot? = null
    private var lastActiveSnapshotSessionId: String? = null
    private var pendingFollow: PendingFollow? = null

    @Volatile
    private var pendingStartRequestId: String? = null

    @Volatile
    private var pendingAbandonSessionId: String? = null

    @Volatile
    private var pendingAbandonRequestId: String? = null

    @Volatile
    private var pendingAbandonReason: String? = null

    @Volatile
    private var pendingCloseSessionId: String? = null

    @Volatile
    private var pendingCloseRequestId: String? = null

    @Volatile
    private var pendingOrderNoteSessionId: String? = null

    @Volatile
    private var pendingOrderNoteValue: String? = null

    @Volatile
    private var pendingOrderNoteRequestId: String? = null

    @Volatile
    private var selfClosedSessionId: String? = null

    fun applyShift(shift: CurrentShift?) {
        _state.update { current ->
            current.copy(
                shiftOpen = shift?.state == SHIFT_OPEN,
                shiftState = shift?.state,
            )
        }
    }

    /** Clears the active session cleanly when closed from another workspace tab (e.g. Pending Orders). */
    fun markSessionClosed(sessionId: String) {
        selfClosedSessionId = sessionId
        if (currentActiveSessionId() == sessionId) {
            dropActivePointer(showGoneNotice = false, clearNotice = true)
        }
    }

    suspend fun refresh(topics: Set<String> = ALL_TOPICS, includeShift: Boolean = true) {
        val readSessions = TOPIC_SALES in topics || TOPIC_PREPARATION in topics
        val readShift = includeShift && TOPIC_SHIFT in topics
        val readMenu = TOPIC_CATALOG in topics
        val readTables = TOPIC_TABLES in topics || TOPIC_SALES in topics
        val readProfile = topics == ALL_TOPICS
        val readActive = readSessions || readMenu
        if (!readSessions && !readShift && !readMenu && !readTables && !readProfile) return

        executeRefresh(
            topics = topics,
            includeShift = includeShift,
            readSessions = readSessions,
            readShift = readShift,
            readMenu = readMenu,
            readTables = readTables,
            readProfile = readProfile,
            readActive = readActive,
            activeOnly = false,
        )
    }

    suspend fun refreshTablesAndSessions() {
        refresh(setOf(TOPIC_TABLES, TOPIC_SALES))
    }

    suspend fun ensureStoreProfile() {
        if (_state.value.storeProfile != null) return
        refreshStoreProfile()
    }

    /**
     * Fetches the latest Store Profile (including VietQR beneficiary) from the server.
     * Preserves any existing cached profile if the network request fails.
     */
    suspend fun refreshStoreProfile() {
        val epochAtStart = epoch.get()
        val profile = readCatching { api().storeProfile() }.getOrNull() ?: return
        if (epoch.get() != epochAtStart) return
        _state.update { current ->
            if (current.storeProfile == profile) current else current.copy(storeProfile = profile)
        }
    }

    private suspend fun refreshActiveSession() {
        executeRefresh(
            topics = emptySet(),
            includeShift = false,
            readSessions = false,
            readShift = false,
            readMenu = false,
            readTables = false,
            readProfile = false,
            readActive = true,
            activeOnly = true,
        )
    }

    private suspend fun executeRefresh(
        topics: Set<String>,
        includeShift: Boolean,
        readSessions: Boolean,
        readShift: Boolean,
        readMenu: Boolean,
        readTables: Boolean,
        readProfile: Boolean,
        readActive: Boolean,
        activeOnly: Boolean,
    ) {
        val generation = refreshGeneration.incrementAndGet()
        while (true) {
            coroutineContext.ensureActive()
            if (refreshGeneration.get() != generation) return
            if (commandInFlight.get()) {
                recordDeferred(topics, includeShift, activeOnly)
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
                val tablesDeferred = if (readTables) {
                    async { readCatching { client.tablesOverview() } }
                } else {
                    null
                }
                val profileDeferred = if (readProfile) {
                    async { readCatching { client.storeProfile() } }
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
                    tables = tablesDeferred?.await(),
                    profile = profileDeferred?.await(),
                    sessions = sessionsDeferred?.await(),
                    active = activeDeferred?.await(),
                )
            }

            if (epoch.get() != epochAtStart) return
            if (refreshGeneration.get() != generation) return
            if (commandVersion.get() != versionAtStart) {
                if (commandInFlight.get()) {
                    recordDeferred(topics, includeShift, activeOnly)
                    return
                }
                continue
            }

            val failed =
                results.menu?.isFailure == true ||
                    results.shift?.isFailure == true ||
                    results.tables?.isFailure == true ||
                    results.sessions?.isFailure == true ||
                    (results.active?.isFailure == true && !isNotFoundError(results.active.exceptionOrNull()))

            var dropActive = false
            var showGoneNotice = false
            var followOutcome: FollowOutcome? = null
            var resolvedFollowNotice: FollowNoticeData? = null
            val activeResult = results.active
            if (activeId != null && activeResult != null && currentActiveSessionId() == activeId) {
                if (activeResult.isSuccess) {
                    val fetched = activeResult.getOrThrow()
                    if (mergedSurvivorId(fetched) != null) {
                        followOutcome = followMergedSession(fetched, epochAtStart, generation)
                        if (followOutcome == FollowOutcome.Superseded) return
                    } else if (isSessionGone(fetched)) {
                        dropActive = true
                        showGoneNotice = selfClosedSessionId != activeId
                    } else {
                        resolvedFollowNotice = resolvePendingFollowIfMatches(fetched)
                        recordActiveSnapshot(fetched)
                    }
                } else if (isNotFoundError(activeResult.exceptionOrNull())) {
                    dropActive = true
                    showGoneNotice = selfClosedSessionId != activeId
                }
            }

            if (dropActive) {
                prefs.activeSessionId = null
                clearPendingOrderIdsFor(activeId)
                clearFollowState()
            }
            if (refreshGeneration.get() != generation) return

            val fetchedAtMs = nowMs()
            _state.update { current ->
                val nextMenu = results.menu?.getOrNull() ?: current.menu
                val shiftResult = results.shift
                val nextShiftState = if (shiftResult != null && shiftResult.isSuccess) {
                    shiftResult.getOrNull()?.state
                } else {
                    current.shiftState
                }
                val nextShiftOpen = if (shiftResult != null && shiftResult.isSuccess) {
                    shiftResult.getOrNull()?.state == SHIFT_OPEN
                } else {
                    current.shiftOpen
                }
                val nextTables = results.tables?.getOrNull()?.let(::toFloorTables) ?: current.tables
                val nextTablesLoaded = current.tablesLoaded || results.tables?.isSuccess == true
                val nextStoreProfile = results.profile?.getOrNull() ?: current.storeProfile
                val nextSessions = results.sessions?.getOrNull() ?: current.sessions
                val nextPending = results.sessions?.getOrNull()?.let(::toPendingOrders) ?: current.pending
                val nextUnassigned = results.sessions?.getOrNull()?.let { unassignedOrders(it, fetchedAtMs) }
                    ?: current.unassigned
                val nextSession = when {
                    followOutcome is FollowOutcome.Followed -> followOutcome.session
                    followOutcome == FollowOutcome.Dropped -> null
                    followOutcome == FollowOutcome.Failed -> null
                    activeId == null || (currentActiveSessionId() != activeId && !dropActive) -> current.session
                    dropActive -> null
                    activeResult?.isSuccess == true -> activeResult.getOrThrow()
                    else -> current.session
                }
                val nextNotice = if (dropActive && showGoneNotice) R.string.sale_order_gone else current.notice
                val nextFollowNotice = when {
                    followOutcome is FollowOutcome.Followed -> followOutcome.notice ?: current.followNotice
                    followOutcome == FollowOutcome.Dropped || dropActive -> null
                    resolvedFollowNotice != null -> resolvedFollowNotice
                    else -> current.followNotice
                }
                val nextConnected = when (followOutcome) {
                    FollowOutcome.Failed -> false
                    else -> !failed
                }
                current.copy(
                    menu = nextMenu,
                    shiftOpen = nextShiftOpen,
                    shiftState = nextShiftState,
                    tables = nextTables,
                    tablesLoaded = nextTablesLoaded,
                    storeProfile = nextStoreProfile,
                    sessions = nextSessions,
                    pending = nextPending,
                    unassigned = nextUnassigned,
                    session = nextSession,
                    connected = nextConnected,
                    notice = nextNotice,
                    followNotice = nextFollowNotice,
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
        skipRereadIf: (Throwable) -> Boolean = { false },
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
                if (
                    epoch.get() == epochAtStart &&
                    error != null &&
                    !skipRereadIf(error) &&
                    shouldRereadAfterError(error)
                ) {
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
                val deferred = drainDeferred()
                if (deferred.topics.isNotEmpty()) {
                    refresh(deferred.topics, includeShift = deferred.includeShift)
                } else if (deferred.activeOnly) {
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
        val intoId = mergedSurvivorId(session)
        if (intoId != null) {
            advanceFollowPointer(session, intoId)
            _state.update { it.copy(session = null) }
            scope.launch { refreshActiveSession() }
        } else if (isSessionGone(session)) {
            dropActivePointer(showGoneNotice = selfClosedSessionId != activeId)
        } else {
            val resolvedFollow = resolvePendingFollowIfMatches(session)
            recordActiveSnapshot(session)
            _state.update { current ->
                current.copy(
                    session = session,
                    followNotice = resolvedFollow ?: current.followNotice,
                )
            }
        }
    }

    fun openMergedSurvivor(survivor: ServiceSession) {
        val changed = currentActiveSessionId() != survivor.id
        prefs.activeSessionId = survivor.id
        if (changed) {
            clearPendingOrderIds()
            selfClosedSessionId = null
        } else {
            pendingStartRequestId = null
        }
        clearFollowState()
        if (survivor.state == SESSION_ACTIVE) {
            recordActiveSnapshot(survivor)
        }
        _state.update { current ->
            current.copy(
                session = survivor,
                notice = null,
                followNotice = null,
            )
        }
    }

    fun setPreferredPaymentMethod(method: PaymentMethod) {
        _state.update { it.copy(preferredPaymentMethod = method) }
    }

    suspend fun switchMode(mode: ServiceMode): Boolean {
        val activeId = currentActiveSessionId()
        if (activeId == null) {
            if (_state.value.preferredMode != mode) {
                pendingStartRequestId = null
            }
            _state.update { it.copy(preferredMode = mode) }
            return true
        }
        val current = _state.value.session?.takeIf { it.id == activeId }
        if (current != null) {
            val currentMode = if (isDineIn(current)) ServiceMode.DINE_IN else ServiceMode.TAKEAWAY
            if (currentMode == mode) {
                _state.update { it.copy(preferredMode = mode) }
                return true
            }
            if (!canSwitchMode(current)) {
                _state.update { it.copy(notice = R.string.error_service_mode_locked) }
                return false
            }
        }
        val modeValue = if (mode == ServiceMode.DINE_IN) SERVICE_MODE_DINE_IN else SERVICE_MODE_TAKEAWAY
        return runSessionMutation(activeId) { client, epochAtStart ->
            val updated = client.setServiceMode(activeId, modeValue, newId())
            applyActiveIfMatches(activeId, updated, epochAtStart)
            if (epoch.get() == epochAtStart && currentActiveSessionId() == activeId && updated.state == SESSION_ACTIVE) {
                _state.update { it.copy(preferredMode = mode) }
            }
        }
    }

    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean {
        val normalized = config.copy(
            sizeId = config.sizeId?.takeIf { it.isNotEmpty() },
            note = normalizeNote(config.note),
        )
        var hadActiveSession = currentActiveSessionId() != null
        var alreadyRereadError: Throwable? = null
        val outcome = runCommandWithEpoch(
            skipRereadIf = { it === alreadyRereadError },
        ) { client, epochAtStart ->
            val sessionId = currentActiveSessionId() ?: run {
                val reqId = pendingStartRequestId ?: newId().also { pendingStartRequestId = it }
                val started = if (_state.value.preferredMode == ServiceMode.DINE_IN) {
                    client.startDineIn(emptyList(), reqId)
                } else {
                    client.startTakeaway(reqId)
                }
                if (epoch.get() != epochAtStart) return@runCommandWithEpoch false
                pendingStartRequestId = null
                prefs.activeSessionId = started.id
                hadActiveSession = true
                recordActiveSnapshot(started)
                _state.update { it.copy(session = started, notice = null, followNotice = null) }
                started.id
            }
            addItemToSession(
                client = client,
                sessionId = sessionId,
                item = item,
                normalized = normalized,
                epochAtStart = epochAtStart,
                allowMergeRetry = true,
                onRereadDone = { alreadyRereadError = it },
            )
        } ?: return false
        val (result, epochAtStart) = outcome
        if (epoch.get() != epochAtStart) return false

        return if (result.isSuccess) {
            val added = result.getOrDefault(false)
            if (added && currentActiveSessionId() != null) {
                _state.update { it.copy(notice = null) }
            }
            added
        } else {
            reportCommandError(result.exceptionOrNull()!!, hadActiveSessionBefore = hadActiveSession)
            false
        }
    }

    private suspend fun addItemToSession(
        client: PosApi,
        sessionId: String,
        item: MenuItem,
        normalized: PickerConfig,
        epochAtStart: Long,
        allowMergeRetry: Boolean,
        onRereadDone: (Throwable) -> Unit,
    ): Boolean {
        val addedSession = try {
            if (!ensureEditableDraft(client, sessionId, epochAtStart, onRereadDone)) {
                val survivorId = currentActiveSessionId()
                return if (allowMergeRetry && survivorId != null && survivorId != sessionId) {
                    addItemToSession(
                        client = client,
                        sessionId = survivorId,
                        item = item,
                        normalized = normalized,
                        epochAtStart = epochAtStart,
                        allowMergeRetry = false,
                        onRereadDone = onRereadDone,
                    )
                } else {
                    false
                }
            }
            if (epoch.get() != epochAtStart || currentActiveSessionId() != sessionId) return false

            val prevItem = _state.value.session
                ?.takeIf { it.id == sessionId }
                ?.draft?.items
                ?.firstOrNull { line -> matchesDraftItem(line, item.id, normalized) }

            val updated = client.addItem(
                sessionId = sessionId,
                item = NewDraftItem(
                    menuItemId = item.id,
                    sizeId = normalized.sizeId,
                    optionIds = normalized.optionIds,
                    note = normalized.note,
                ),
                requestId = newId(),
            )
            applyActiveIfMatches(sessionId, updated, epochAtStart)
            if (currentActiveSessionId() != sessionId) return false
            prevItem to updated
        } catch (e: PosApiException) {
            if (e.statusCode == HTTP_CONFLICT && allowMergeRetry && e.code != ERROR_NEW_ORDER_DRAFT_NOT_AVAILABLE) {
                onRereadDone(e)
                rereadActiveSessionAfterError(sessionId, epochAtStart)
                val survivorId = currentActiveSessionId()
                if (survivorId != null && survivorId != sessionId) {
                    return addItemToSession(
                        client = client,
                        sessionId = survivorId,
                        item = item,
                        normalized = normalized,
                        epochAtStart = epochAtStart,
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
                val updated = client.setQuantity(
                    sessionId = sessionId,
                    itemId = targetItem.id,
                    quantity = targetQty,
                    requestId = newId(),
                )
                applyActiveIfMatches(sessionId, updated, epochAtStart)
            }
        }
        return currentActiveSessionId() == sessionId
    }

    private suspend fun ensureEditableDraft(
        client: PosApi,
        sessionId: String,
        epochAtStart: Long,
        onRereadDone: (Throwable) -> Unit,
    ): Boolean {
        val currentSession = _state.value.session?.takeIf { it.id == sessionId }
        if (!needsNewRound(currentSession)) return true
        return try {
            val drafted = client.startNewDraft(sessionId, newId())
            applyActiveIfMatches(sessionId, drafted, epochAtStart)
            epoch.get() == epochAtStart && currentActiveSessionId() == sessionId
        } catch (e: PosApiException) {
            if (e.code != ERROR_NEW_ORDER_DRAFT_NOT_AVAILABLE) throw e
            onRereadDone(e)
            val fresh = rereadActiveSessionReturning(sessionId, epochAtStart) ?: throw e
            if (currentActiveSessionId() != sessionId) return false
            if (fresh.draft?.state != DRAFT_EDITABLE) throw e
            true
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

    suspend fun setOrderNote(note: String): Result<ServiceSession> {
        val sessionId = currentActiveSessionId()
            ?: return Result.failure(IllegalStateException("No active session"))
        val trimmed = note.trim()
        val outcome = runCommandWithEpoch { client, epochAtStart ->
            val reqId = pendingOrderNoteRequestId?.takeIf {
                pendingOrderNoteSessionId == sessionId && pendingOrderNoteValue == trimmed
            } ?: newId().also {
                pendingOrderNoteSessionId = sessionId
                pendingOrderNoteValue = trimmed
                pendingOrderNoteRequestId = it
            }
            val updated = client.setOrderNote(sessionId, trimmed, reqId)
            if (epoch.get() == epochAtStart) {
                pendingOrderNoteSessionId = null
                pendingOrderNoteValue = null
                pendingOrderNoteRequestId = null
                applyActiveIfMatches(sessionId, updated, epochAtStart)
            }
            updated
        } ?: return Result.failure(IllegalStateException("Another command is already running"))
        val (result, epochAtStart) = outcome
        if (epoch.get() != epochAtStart) {
            return Result.failure(CancellationException("Session reset"))
        }
        return result
    }

    fun hold() {
        prefs.activeSessionId = null
        clearPendingOrderIds()
        clearFollowState()
        selfClosedSessionId = null
        _state.update { it.copy(session = null, notice = null, followNotice = null) }
    }

    fun open(sessionId: String) {
        val changed = currentActiveSessionId() != sessionId
        prefs.activeSessionId = sessionId
        if (changed) {
            clearPendingOrderIds()
            clearFollowState()
            selfClosedSessionId = null
        } else {
            pendingStartRequestId = null
        }
        _state.update { current ->
            current.copy(
                session = if (current.session?.id == sessionId) current.session else null,
                notice = null,
                followNotice = null,
            )
        }
        scope.launch { refreshActiveSession() }
    }

    suspend fun abandon(reason: String = DEFAULT_ABANDON_REASON): Boolean {
        val sessionId = currentActiveSessionId() ?: return false
        val outcome = runCommandWithEpoch(selfClosingSessionId = sessionId) { client, _ ->
            val reqId = pendingAbandonRequestId?.takeIf {
                pendingAbandonSessionId == sessionId && pendingAbandonReason == reason
            } ?: newId().also {
                pendingAbandonSessionId = sessionId
                pendingAbandonRequestId = it
                pendingAbandonReason = reason
            }
            client.abandon(sessionId, reqId, reason)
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

    fun dismissFollowNotice() {
        _state.update { it.copy(followNotice = null) }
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
            deferredIncludeShift = false
            deferredActiveRefresh = false
        }
        clearPendingOrderIds()
        clearFollowState()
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

    private suspend fun applyActiveIfMatches(
        sessionId: String,
        session: ServiceSession,
        epochAtStart: Long,
    ) {
        if (epoch.get() != epochAtStart) return
        if (currentActiveSessionId() != sessionId) return
        if (mergedSurvivorId(session) != null) {
            val outcome = followMergedSession(session, epochAtStart)
            if (outcome is FollowOutcome.Followed) {
                _state.update { current ->
                    current.copy(
                        session = outcome.session,
                        followNotice = outcome.notice ?: current.followNotice,
                        connected = true,
                    )
                }
            }
        } else if (isSessionGone(session)) {
            dropActivePointer(showGoneNotice = selfClosedSessionId != sessionId)
        } else {
            val resolvedFollow = resolvePendingFollowIfMatches(session)
            recordActiveSnapshot(session)
            _state.update { current ->
                current.copy(
                    session = session,
                    followNotice = resolvedFollow ?: current.followNotice,
                    connected = true,
                )
            }
        }
    }

    private suspend fun rereadActiveSessionAfterError(activeId: String, epochAtStart: Long) {
        rereadActiveSessionReturning(activeId, epochAtStart)
    }

    private suspend fun rereadActiveSessionReturning(
        activeId: String,
        epochAtStart: Long,
    ): ServiceSession? {
        return try {
            val fresh = api().session(activeId)
            if (epoch.get() != epochAtStart) return null
            if (currentActiveSessionId() != activeId) return null
            if (mergedSurvivorId(fresh) != null) {
                when (val outcome = followMergedSession(fresh, epochAtStart)) {
                    is FollowOutcome.Followed -> {
                        _state.update { current ->
                            current.copy(
                                session = outcome.session,
                                followNotice = outcome.notice ?: current.followNotice,
                                connected = true,
                            )
                        }
                        outcome.session
                    }
                    else -> null
                }
            } else if (isSessionGone(fresh)) {
                dropActivePointer(showGoneNotice = selfClosedSessionId != activeId)
                null
            } else {
                val resolvedFollow = resolvePendingFollowIfMatches(fresh)
                recordActiveSnapshot(fresh)
                _state.update { current ->
                    current.copy(
                        session = fresh,
                        followNotice = resolvedFollow ?: current.followNotice,
                        connected = true,
                    )
                }
                fresh
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            if (epoch.get() != epochAtStart) return null
            if (currentActiveSessionId() != activeId) return null
            if (e.statusCode == HTTP_NOT_FOUND) {
                dropActivePointer(showGoneNotice = selfClosedSessionId != activeId)
            } else {
                _state.update { it.copy(connected = false) }
            }
            null
        } catch (_: IOException) {
            if (epoch.get() != epochAtStart) return null
            _state.update { it.copy(connected = false) }
            null
        }
    }

    private suspend fun followMergedSession(
        mergedSession: ServiceSession,
        epochAtStart: Long,
        generation: Long? = null,
    ): FollowOutcome {
        val visited = linkedSetOf(mergedSession.id)
        var current = mergedSession
        var hops = 0
        while (hops < MAX_MERGE_FOLLOW_HOPS) {
            val intoId = mergedSurvivorId(current) ?: break
            if (!visited.add(intoId)) {
                dropActivePointer(showGoneNotice = selfClosedSessionId != current.id)
                return FollowOutcome.Dropped
            }
            val follow = advanceFollowPointer(current, intoId)
            val nextResult = readCatching { api().session(intoId) }
            if (epoch.get() != epochAtStart) return FollowOutcome.Superseded
            if (generation != null && refreshGeneration.get() != generation) return FollowOutcome.Superseded
            if (currentActiveSessionId() != intoId) return FollowOutcome.Superseded

            if (nextResult.isFailure) {
                return if (isNotFoundError(nextResult.exceptionOrNull())) {
                    dropActivePointer(showGoneNotice = selfClosedSessionId != intoId)
                    FollowOutcome.Dropped
                } else {
                    _state.update { it.copy(session = null, connected = false) }
                    FollowOutcome.Failed
                }
            }

            val fetched = nextResult.getOrThrow()
            if (mergedSurvivorId(fetched) != null) {
                current = fetched
                hops += 1
                continue
            }
            if (fetched.state != SESSION_ACTIVE) {
                dropActivePointer(showGoneNotice = selfClosedSessionId != intoId)
                return FollowOutcome.Dropped
            }

            val notice = resolveFollowNotice(follow.fromLabel, fetched, follow.absorbedTableIds)
            synchronized(followLock) {
                if (pendingFollow?.intoSessionId == fetched.id) {
                    pendingFollow = null
                }
                lastActiveSnapshot = tableSnapshot(fetched)
                lastActiveSnapshotSessionId = fetched.id
            }
            return FollowOutcome.Followed(session = fetched, notice = notice)
        }
        _state.update { it.copy(session = null, connected = false) }
        return FollowOutcome.Failed
    }

    private fun advanceFollowPointer(mergedSession: ServiceSession, intoId: String): PendingFollow {
        val follow = synchronized(followLock) {
            val absorbed = if (mergedSession.id == lastActiveSnapshotSessionId) {
                lastActiveSnapshot
            } else {
                tableSnapshot(mergedSession)
            }
            val extended = extendFollow(pendingFollow, absorbed, intoId)
            pendingFollow = extended
            lastActiveSnapshot = null
            lastActiveSnapshotSessionId = null
            extended
        }
        prefs.activeSessionId = intoId
        clearPendingOrderIdsFor(mergedSession.id)
        return follow
    }

    private fun recordActiveSnapshot(session: ServiceSession) {
        if (session.state != SESSION_ACTIVE) return
        synchronized(followLock) {
            lastActiveSnapshot = tableSnapshot(session)
            lastActiveSnapshotSessionId = session.id
        }
    }

    private fun resolvePendingFollowIfMatches(session: ServiceSession): FollowNoticeData? {
        if (session.state != SESSION_ACTIVE) return null
        val pending = synchronized(followLock) {
            pendingFollow?.takeIf { it.intoSessionId == session.id }?.also {
                pendingFollow = null
            }
        } ?: return null
        return resolveFollowNotice(pending.fromLabel, session, pending.absorbedTableIds)
    }

    private fun clearFollowState() {
        synchronized(followLock) {
            lastActiveSnapshot = null
            lastActiveSnapshotSessionId = null
            pendingFollow = null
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
        clearFollowState()
        _state.update { current ->
            current.copy(
                session = null,
                notice = when {
                    showGoneNotice -> R.string.sale_order_gone
                    clearNotice -> null
                    else -> current.notice
                },
                followNotice = null,
            )
        }
    }

    private fun currentActiveSessionId(): String? = prefs.activeSessionId?.takeIf { it.isNotBlank() }

    private fun isSessionGone(session: ServiceSession): Boolean =
        session.state != SESSION_ACTIVE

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

    private fun recordDeferred(topics: Set<String>, includeShift: Boolean, activeOnly: Boolean) {
        synchronized(deferredLock) {
            if (topics.isNotEmpty()) {
                deferredTopics.addAll(topics)
                if (includeShift && TOPIC_SHIFT in topics) {
                    deferredIncludeShift = true
                }
            } else if (activeOnly) {
                deferredActiveRefresh = true
            }
        }
    }

    private fun drainDeferred(): DeferredRefresh = synchronized(deferredLock) {
        val topics = deferredTopics.toSet()
        val includeShift = deferredIncludeShift
        val activeOnly = deferredActiveRefresh
        deferredTopics.clear()
        deferredIncludeShift = false
        deferredActiveRefresh = false
        DeferredRefresh(topics = topics, includeShift = includeShift, activeOnly = activeOnly)
    }

    private fun clearPendingOrderIds() {
        pendingStartRequestId = null
        pendingAbandonSessionId = null
        pendingAbandonRequestId = null
        pendingAbandonReason = null
        pendingCloseSessionId = null
        pendingCloseRequestId = null
        pendingOrderNoteSessionId = null
        pendingOrderNoteValue = null
        pendingOrderNoteRequestId = null
    }

    private fun clearPendingOrderIdsFor(sessionId: String?) {
        if (sessionId == null) return
        if (pendingAbandonSessionId == sessionId) {
            pendingAbandonSessionId = null
            pendingAbandonRequestId = null
            pendingAbandonReason = null
        }
        if (pendingCloseSessionId == sessionId) {
            pendingCloseSessionId = null
            pendingCloseRequestId = null
        }
        if (pendingOrderNoteSessionId == sessionId) {
            pendingOrderNoteSessionId = null
            pendingOrderNoteValue = null
            pendingOrderNoteRequestId = null
        }
    }

    private suspend fun <T> readCatching(block: suspend () -> T): Result<T> = try {
        Result.success(block())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Throwable) {
        Result.failure(e)
    }

    private sealed interface FollowOutcome {
        data class Followed(val session: ServiceSession, val notice: FollowNoticeData?) : FollowOutcome
        data object Dropped : FollowOutcome
        data object Failed : FollowOutcome
        data object Superseded : FollowOutcome
    }

    private data class DeferredRefresh(
        val topics: Set<String>,
        val includeShift: Boolean,
        val activeOnly: Boolean,
    )

    private data class RefreshResults(
        val menu: Result<List<MenuCategory>>?,
        val shift: Result<CurrentShift?>?,
        val tables: Result<List<com.laffy.openpos.core.network.TableOverviewRow>>?,
        val profile: Result<StoreProfile>?,
        val sessions: Result<List<ServiceSession>>?,
        val active: Result<ServiceSession>?,
    )

    companion object {
        const val TOPIC_SHIFT = "shift"
        const val TOPIC_FEATURES = "features"
        private const val TOPIC_SALES = "sales"
        private const val TOPIC_PREPARATION = "preparation"
        private const val TOPIC_TABLES = "tables"
        private const val TOPIC_CATALOG = "catalog"
        private const val SESSION_ACTIVE = "ACTIVE"
        private const val DRAFT_EDITABLE = "EDITABLE"
        private const val SERVICE_MODE_TAKEAWAY = "TAKEAWAY"
        private const val SERVICE_MODE_DINE_IN = "DINE_IN"
        private const val DEFAULT_ABANDON_REASON = "CUSTOMER_REQUEST"
        private const val MAX_MERGE_FOLLOW_HOPS = 10
        private const val HTTP_NOT_FOUND = 404
        private const val HTTP_CONFLICT = 409
        private const val ERROR_SERVICE_SESSION_NOT_FOUND = "SERVICE_SESSION_NOT_FOUND"
        private const val ERROR_NEW_ORDER_DRAFT_NOT_AVAILABLE = "NEW_ORDER_DRAFT_NOT_AVAILABLE"
    }
}
