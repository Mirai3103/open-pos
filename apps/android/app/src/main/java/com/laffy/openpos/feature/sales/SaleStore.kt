package com.laffy.openpos.feature.sales

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.StoreProfile
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.state.CommandGate
import com.laffy.openpos.core.state.RefreshTicket
import com.laffy.openpos.core.state.readCatching
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.sales.rules.FollowNoticeData
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PendingFollow
import com.laffy.openpos.feature.sales.rules.PendingOrder
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.TableSnapshot
import com.laffy.openpos.feature.sales.rules.derivePosPhase
import com.laffy.openpos.feature.sales.rules.extendFollow
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.mergedSurvivorId
import com.laffy.openpos.feature.sales.rules.resolveFollowNotice
import com.laffy.openpos.feature.sales.rules.tableSnapshot
import com.laffy.openpos.feature.sales.rules.toPendingOrders
import com.laffy.openpos.feature.sales.session.SessionCommandRun
import com.laffy.openpos.feature.sales.session.SessionCommandScope
import com.laffy.openpos.feature.sales.session.SessionRuntime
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
import kotlin.coroutines.coroutineContext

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
    val shiftClosing: Boolean get() = shiftState == WireStates.CLOSING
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
 * serialized command execution, stale-refetch protection, and the active
 * Service Session pointer.
 *
 * Mutations live in [SessionRuntime] consumers under `feature/sales/session`;
 * [runSessionCommand] is the one gate acquisition every Service Session command
 * goes through, and [SaleState.busy] is the single busy state.
 */
class SaleStore(
    private val api: () -> PosApi,
    private val prefs: AppPrefs,
    private val scope: CoroutineScope,
    private val newId: () -> String,
    private val nowMs: () -> Long = System::currentTimeMillis,
) {
    val commands: AppCommands = AppCommands(scope, newId)

    private val _state = MutableStateFlow(SaleState())
    val state: StateFlow<SaleState> = _state.asStateFlow()

    private val gate = CommandGate<DeferredRefresh> { existing, incoming ->
        val topics = LinkedHashSet<String>()
        existing?.topics?.let { topics.addAll(it) }
        topics.addAll(incoming.topics)
        DeferredRefresh(
            topics = topics,
            includeShift = existing?.includeShift == true ||
                (incoming.includeShift && TOPIC_SHIFT in incoming.topics),
            activeOnly = existing?.activeOnly == true || incoming.activeOnly,
        )
    }

    private val followLock = Any()
    private var lastActiveSnapshot: TableSnapshot? = null
    private var lastActiveSnapshotSessionId: String? = null
    private var pendingFollow: PendingFollow? = null

    init {
        commands.bindServiceSession(prefs.activeSessionId?.takeIf { it.isNotBlank() })
    }

    fun applyShift(shift: CurrentShift?) {
        _state.update { current ->
            current.copy(
                shiftOpen = shift?.state == WireStates.OPEN,
                shiftState = shift?.state,
            )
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
        val epochAtStart = gate.epoch()
        val profile = readCatching { api().storeProfile() }.getOrNull() ?: return
        if (!gate.isEpochCurrent(epochAtStart)) return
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
        val ticket = gate.beginRefresh()
        while (true) {
            coroutineContext.ensureActive()
            if (!gate.isLatestRefresh(ticket)) return
            if (gate.isCommandInFlight()) {
                deferRefresh(topics, includeShift, activeOnly)
                return
            }

            val epochAtStart = ticket.epoch
            val versionAtStart = gate.commandVersion()
            val activeId = if (readActive) currentSessionId() else null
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

            if (!gate.isEpochCurrent(epochAtStart)) return
            if (!gate.isRefreshCurrent(ticket)) return
            if (!gate.isCommandVersionCurrent(versionAtStart)) {
                if (gate.isCommandInFlight()) {
                    deferRefresh(topics, includeShift, activeOnly)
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
            if (activeId != null && activeResult != null && currentSessionId() == activeId) {
                if (activeResult.isSuccess) {
                    val fetched = activeResult.getOrThrow()
                    if (mergedSurvivorId(fetched) != null) {
                        followOutcome = followMergedSession(fetched, epochAtStart, ticket, suppressGoneFor = null)
                        if (followOutcome == FollowOutcome.Superseded) return
                    } else if (isSessionGone(fetched)) {
                        dropActive = true
                        showGoneNotice = true
                    } else {
                        resolvedFollowNotice = resolvePendingFollowIfMatches(fetched)
                        recordActiveSnapshot(fetched)
                    }
                } else if (isNotFoundError(activeResult.exceptionOrNull())) {
                    dropActive = true
                    showGoneNotice = true
                }
            }

            if (dropActive) {
                prefs.activeSessionId = null
                commands.bindServiceSession(null)
                clearFollowState()
            }
            if (!gate.isRefreshCurrent(ticket)) return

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
                    shiftResult.getOrNull()?.state == WireStates.OPEN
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
                    activeId == null || (currentSessionId() != activeId && !dropActive) -> current.session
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
            commands.bindServiceSession(currentSessionId())
            return
        }
    }

    /**
     * Runs [block] through the shared command gate and returns its result with the
     * acquired epoch. Returns `null` immediately when another command is already
     * running so impatient double taps never send duplicate commands.
     */
    internal suspend fun <T> runSessionCommand(
        suppressGoneFor: String? = null,
        block: suspend SessionCommandScope.() -> T,
    ): SessionCommandRun<T>? {
        val run = gate.runCommand(
            onAcquired = {
                _state.update { it.copy(busy = true) }
            },
            onReleased = {
                _state.update { it.copy(busy = false) }
            },
            block = { epochAtStart ->
                SessionCommandScope(
                    store = this,
                    api = api(),
                    epochAtStart = epochAtStart,
                    suppressGoneFor = suppressGoneFor,
                ).block()
            },
            onDeferred = { deferred ->
                if (deferred.topics.isNotEmpty()) {
                    refresh(deferred.topics, includeShift = deferred.includeShift)
                } else if (deferred.activeOnly) {
                    refreshActiveSession()
                }
            },
        ) ?: return null
        return SessionCommandRun(run.value, run.epoch)
    }

    /** Convenience wrapper used by tests/blockers: runs one result-returning command. */
    suspend fun <T> command(block: suspend (PosApi) -> T): Result<T>? =
        runSessionCommand { call { api -> block(api) } }?.value

    internal fun updateState(transform: (SaleState) -> SaleState) {
        _state.update(transform)
    }

    internal fun currentSessionId(): String? = prefs.activeSessionId?.takeIf { it.isNotBlank() }

    internal fun isEpochCurrent(epochAtStart: Long): Boolean = gate.isEpochCurrent(epochAtStart)

    internal fun shouldRereadAfterError(error: Throwable): Boolean = when (error) {
        is PosApiException -> error.statusCode == HTTP_CONFLICT || error.isOutcomeUnknown
        is IOException -> true
        else -> false
    }

    internal suspend fun rereadActiveSessionAfterError(
        error: Throwable,
        epochAtStart: Long,
        suppressGoneFor: String?,
    ) {
        val activeId = currentSessionId()
        if (activeId != null) {
            rereadActiveSessionReturning(activeId, epochAtStart, suppressGoneFor)
        } else if (isOutcomeUnknown(error)) {
            _state.update { it.copy(connected = false) }
        }
    }

    internal suspend fun applyActiveIfMatches(
        sessionId: String,
        session: ServiceSession,
        epochAtStart: Long,
        suppressGoneFor: String?,
    ) {
        if (!gate.isEpochCurrent(epochAtStart)) return
        if (currentSessionId() != sessionId) return
        if (mergedSurvivorId(session) != null) {
            val outcome = followMergedSession(session, epochAtStart, suppressGoneFor = suppressGoneFor)
            if (!gate.isEpochCurrent(epochAtStart)) return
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
            dropActivePointer(showGoneNotice = suppressGoneFor != sessionId)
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

    /**
     * Applies a server-returned projection for the active Service Session. When the
     * returned session merged into a survivor, follows the survivor pointer.
     */
    fun applySession(session: ServiceSession) {
        applySessionProjection(session, suppressGoneFor = null)
    }

    internal fun applySessionProjection(
        session: ServiceSession,
        suppressGoneFor: String?,
    ) {
        val activeId = currentSessionId() ?: return
        if (session.id != activeId) return
        commands.bindServiceSession(activeId)
        val intoId = mergedSurvivorId(session)
        if (intoId != null) {
            advanceFollowPointer(session, intoId)
            _state.update { it.copy(session = null) }
            scope.launch { refreshActiveSession() }
        } else if (isSessionGone(session)) {
            dropActivePointer(showGoneNotice = suppressGoneFor != activeId)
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

    internal fun adoptMergedSurvivor(survivor: ServiceSession) {
        prefs.activeSessionId = survivor.id
        commands.bindServiceSession(survivor.id)
        clearFollowState()
        if (survivor.state == WireStates.ACTIVE) {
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

    internal fun activateStartedSession(started: ServiceSession) {
        prefs.activeSessionId = started.id
        commands.bindServiceSession(started.id)
        recordActiveSnapshot(started)
        _state.update { it.copy(session = started, notice = null, followNotice = null) }
    }

    internal fun openSession(sessionId: String) {
        val changed = currentSessionId() != sessionId
        prefs.activeSessionId = sessionId
        commands.bindServiceSession(sessionId)
        if (changed) {
            clearFollowState()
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

    internal fun holdSession() {
        prefs.activeSessionId = null
        commands.bindServiceSession(null)
        clearFollowState()
        _state.update { it.copy(session = null, notice = null, followNotice = null) }
    }

    fun setPreferredPaymentMethod(method: PaymentMethod) {
        _state.update { it.copy(preferredPaymentMethod = method) }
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
        gate.reset()
        commands.bindServiceSession(null)
        commands.clearAll()
        clearFollowState()
        _state.value = SaleState()
    }

    internal suspend fun rereadActiveSessionReturning(
        activeId: String,
        epochAtStart: Long,
        suppressGoneFor: String?,
    ): ServiceSession? {
        return try {
            val fresh = api().session(activeId)
            if (!gate.isEpochCurrent(epochAtStart)) return null
            if (currentSessionId() != activeId) return null
            if (mergedSurvivorId(fresh) != null) {
                when (val outcome = followMergedSession(fresh, epochAtStart, suppressGoneFor = suppressGoneFor)) {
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
                dropActivePointer(showGoneNotice = suppressGoneFor != activeId)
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
            if (!gate.isEpochCurrent(epochAtStart)) return null
            if (currentSessionId() != activeId) return null
            if (e.statusCode == HTTP_NOT_FOUND) {
                dropActivePointer(showGoneNotice = suppressGoneFor != activeId)
            } else {
                _state.update { it.copy(connected = false) }
            }
            null
        } catch (_: IOException) {
            if (!gate.isEpochCurrent(epochAtStart)) return null
            _state.update { it.copy(connected = false) }
            null
        }
    }

    internal suspend fun followMergedSession(
        mergedSession: ServiceSession,
        epochAtStart: Long,
        refreshTicket: RefreshTicket? = null,
        suppressGoneFor: String?,
    ): FollowOutcome {
        val visited = linkedSetOf(mergedSession.id)
        var current = mergedSession
        var hops = 0
        while (hops < MAX_MERGE_FOLLOW_HOPS) {
            val intoId = mergedSurvivorId(current) ?: break
            if (!visited.add(intoId)) {
                dropActivePointer(showGoneNotice = suppressGoneFor != current.id)
                return FollowOutcome.Dropped
            }
            val follow = advanceFollowPointer(current, intoId)
            val nextResult = readCatching { api().session(intoId) }
            if (!gate.isEpochCurrent(epochAtStart)) return FollowOutcome.Superseded
            if (refreshTicket != null && !gate.isRefreshCurrent(refreshTicket)) return FollowOutcome.Superseded
            if (currentSessionId() != intoId) return FollowOutcome.Superseded

            if (nextResult.isFailure) {
                return if (isNotFoundError(nextResult.exceptionOrNull())) {
                    dropActivePointer(showGoneNotice = suppressGoneFor != intoId)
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
            if (fetched.state != WireStates.ACTIVE) {
                dropActivePointer(showGoneNotice = suppressGoneFor != intoId)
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
        commands.bindServiceSession(intoId)
        return follow
    }

    private fun recordActiveSnapshot(session: ServiceSession) {
        if (session.state != WireStates.ACTIVE) return
        synchronized(followLock) {
            lastActiveSnapshot = tableSnapshot(session)
            lastActiveSnapshotSessionId = session.id
        }
    }

    private fun resolvePendingFollowIfMatches(session: ServiceSession): FollowNoticeData? {
        if (session.state != WireStates.ACTIVE) return null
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

    internal fun reportCommandError(
        error: Throwable,
        hadActiveSessionBefore: Boolean,
        isSelfClose: Boolean = false,
    ) {
        if (isSessionNotFoundError(error) && hadActiveSessionBefore) {
            val activeId = currentSessionId()
            if (activeId != null) {
                dropActivePointer(showGoneNotice = !isSelfClose)
            }
            return
        }
        if (hadActiveSessionBefore && currentSessionId() == null) {
            return
        }
        _state.update { it.copy(notice = messageRes(error)) }
    }

    internal fun dropActivePointer(showGoneNotice: Boolean, clearNotice: Boolean = false) {
        prefs.activeSessionId = null
        commands.bindServiceSession(null)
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

    internal fun isSessionGone(session: ServiceSession): Boolean =
        session.state != WireStates.ACTIVE

    internal fun isOutcomeUnknown(error: Throwable): Boolean = when (error) {
        is PosApiException -> error.isOutcomeUnknown
        is IOException -> true
        else -> false
    }

    internal fun isNotFoundError(error: Throwable?): Boolean =
        error is PosApiException && error.statusCode == HTTP_NOT_FOUND

    internal fun isSessionNotFoundError(error: Throwable?): Boolean =
        error is PosApiException &&
            error.statusCode == HTTP_NOT_FOUND &&
            error.code == ServerErrorCodes.SERVICE_SESSION_NOT_FOUND

    private fun deferRefresh(topics: Set<String>, includeShift: Boolean, activeOnly: Boolean) {
        gate.deferRefresh(
            DeferredRefresh(
                topics = topics,
                includeShift = includeShift && TOPIC_SHIFT in topics,
                activeOnly = activeOnly,
            ),
        )
    }

    sealed interface FollowOutcome {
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
        private const val MAX_MERGE_FOLLOW_HOPS = 10
        private const val HTTP_NOT_FOUND = 404
        private const val HTTP_CONFLICT = 409
    }
}
