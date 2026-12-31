package com.laffy.openpos.app

import com.laffy.openpos.core.command.runOnAppScope
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.features.StoreFeaturesStore
import com.laffy.openpos.core.network.ChangesApi
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.auth.AuthState
import com.laffy.openpos.feature.auth.SessionManager
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.discount.ManualDiscountOutcome
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.pending.PendingOrdersController
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.runChangeLoop
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.ui.components.PosTab
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** App-level UI state owned by [AppCoordinator]: active workspace tab and the completed-sale overlay. */
data class AppUiState(
    val activeTab: PosTab = PosTab.SALES,
    val completedSale: CompletedSale? = null,
)

private data class ShiftProjection(val id: String?, val state: String?)

private data class DetailInputs(
    val cashierActive: Boolean,
    val tab: PosTab,
    val shiftId: String?,
    val shiftState: String?,
    val blindOn: Boolean,
)

/**
 * Pure-Kotlin app coordinator wired by [AppContainer]:
 *
 * - owns the foreground `GET /changes` long-poll lifecycle and topic fan-out;
 * - owns active-tab state, tab-driven `ShiftDetailStore` loading and the
 *   `blind_shift_count` purge/refresh policy;
 * - dispatches UI write actions on the application [scope] (awaiting actions via
 *   [runOnAppScope], fire-and-forget actions via `scope.launch`);
 * - tears down every store through [resetAllStores] on `AuthState.SignedOut`.
 *
 * The coordinator has no Compose/Android view dependencies and is JVM-testable with
 * the same narrow ports the stores already use ([AppPrefs], [ChangesApi]).
 */
class AppCoordinator(
    private val scope: CoroutineScope,
    private val prefs: AppPrefs,
    private val sessionManager: SessionManager,
    private val changes: () -> ChangesApi,
    private val saleStore: SaleStore,
    private val shiftStore: ShiftStore,
    private val shiftDetailStore: ShiftDetailStore,
    private val storeFeaturesStore: StoreFeaturesStore,
    private val sessionCommands: ServiceSessionCommands,
    private val checkoutController: CheckoutController,
    private val pendingOrdersController: PendingOrdersController,
    private val resetAllStores: () -> Unit,
    private val pause: suspend (Long) -> Unit = { delay(it) },
) {
    private val _uiState = MutableStateFlow(AppUiState())
    val uiState: StateFlow<AppUiState> = _uiState.asStateFlow()

    private val _serverUrl = MutableStateFlow(prefs.serverUrl)
    val serverUrl: StateFlow<String?> = _serverUrl.asStateFlow()

    private var foreground = false
    private var syncJob: Job? = null
    private var authRefreshJob: Job? = null

    init {
        scope.launch {
            sessionManager.state.collect { auth ->
                if (auth is AuthState.SignedOut) {
                    resetAllStores()
                    _uiState.value = AppUiState()
                }
                updateSync()
            }
        }
        scope.launch {
            combine(
                sessionManager.state.map { it is AuthState.Active }.distinctUntilChanged(),
                _serverUrl.map { it != null }.distinctUntilChanged(),
                _uiState.map { it.activeTab }.distinctUntilChanged(),
                shiftStore.state
                    .map { ShiftProjection(it.shift?.id, it.shift?.state) }
                    .distinctUntilChanged(),
                storeFeaturesStore.state
                    .map { it.blindShiftCountEnabled }
                    .distinctUntilChanged(),
            ) { cashierActive, serverConfigured, tab, shift, blindOn ->
                DetailInputs(
                    cashierActive = cashierActive && serverConfigured,
                    tab = tab,
                    shiftId = shift.id,
                    shiftState = shift.state,
                    blindOn = blindOn,
                )
            }.collect(::applyDetailPolicy)
        }
    }

    // Host lifecycle and connection state

    fun setForeground(foreground: Boolean) {
        this.foreground = foreground
        updateSync()
    }

    fun onHostResumed() {
        refreshAuth()
    }

    fun refreshAuth() {
        authRefreshJob?.cancel()
        authRefreshJob = scope.launch { sessionManager.refresh() }
    }

    fun onServerConnected() {
        _serverUrl.value = prefs.serverUrl
        _uiState.value = AppUiState()
        restartSync()
    }

    fun onChangeServer() {
        _serverUrl.value = null
        _uiState.value = AppUiState()
        updateSync()
    }

    // Navigation and overlays

    fun selectTab(tab: PosTab) {
        _uiState.update { if (it.activeTab == tab) it else it.copy(activeTab = tab) }
    }

    fun enterSession(sessionId: String) {
        sessionCommands.open(sessionId)
        selectTab(PosTab.SALES)
    }

    fun leaveToFloor() {
        sessionCommands.hold()
        selectTab(PosTab.TABLES)
    }

    fun dismissCompletedSale() {
        val sale = _uiState.value.completedSale
        _uiState.update { current ->
            val nextTab = if (
                sale != null &&
                sale.serviceMode == WireValues.SERVICE_MODE_DINE_IN &&
                sale.tableNames.isNotEmpty()
            ) {
                PosTab.TABLES
            } else {
                current.activeTab
            }
            current.copy(activeTab = nextTab, completedSale = null)
        }
    }

    // Staff Access Session actions

    suspend fun signIn(code: String, pin: String): PosApiException? =
        runOnAppScope(scope) { sessionManager.signIn(code, pin) }

    suspend fun unlock(pin: String): PosApiException? =
        runOnAppScope(scope) { sessionManager.unlock(pin) }

    suspend fun signOut() {
        runOnAppScope(scope) { sessionManager.signOut() }
    }

    fun lock() {
        dispatch {
            val error = sessionManager.lock()
            if (error != null) {
                saleStore.showNotice(messageRes(error))
            }
        }
    }

    // Sales and Service Session actions

    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean =
        runOnAppScope(scope) { sessionCommands.addItem(item, config) }

    suspend fun editLine(line: DraftItem, edit: DraftLineEdit, config: PickerConfig): Boolean =
        runOnAppScope(scope) { sessionCommands.editLine(line, edit, config) }

    fun setQuantity(line: DraftItem, quantity: Int) {
        dispatch { sessionCommands.setQuantity(line, quantity) }
    }

    fun removeLine(line: DraftItem) {
        dispatch { sessionCommands.removeLine(line) }
    }

    fun abandon(reason: String) {
        dispatch { sessionCommands.abandon(reason) }
    }

    fun abandonTable() {
        dispatch {
            val hadTables = saleStore.state.value.session?.tables?.isNotEmpty() == true
            val abandoned = sessionCommands.abandonTable()
            if (abandoned && hadTables) {
                selectTab(PosTab.TABLES)
            }
        }
    }

    fun clearDraft() {
        dispatch { sessionCommands.clearDraft() }
    }

    fun closeOrder() {
        dispatch {
            val sale = sessionCommands.close()
            if (sale != null) {
                _uiState.update { it.copy(completedSale = sale) }
            }
        }
    }

    fun switchMode(mode: ServiceMode) {
        dispatch { sessionCommands.switchMode(mode) }
    }

    fun sendToBar() {
        dispatch { sessionCommands.sendToBar() }
    }

    suspend fun setTables(sessionId: String, tableIds: List<String>): Result<ServiceSession> =
        runOnAppScope(scope) { sessionCommands.setTables(sessionId, tableIds) }

    suspend fun openTable(tableIds: List<String>): Result<ServiceSession> =
        runOnAppScope(scope) {
            sessionCommands.openTable(tableIds).onSuccess { session ->
                sessionCommands.open(session.id)
                sessionCommands.applySession(session)
                selectTab(PosTab.SALES)
            }
        }

    suspend fun mergeInto(intoSessionId: String): Result<ServiceSession> =
        runOnAppScope(scope) { sessionCommands.mergeInto(intoSessionId) }

    suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession> =
        runOnAppScope(scope) { sessionCommands.withdrawRound(reason, note) }

    suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit> =
        runOnAppScope(scope) { sessionCommands.cancelUnit(unitId, reason, note) }

    suspend fun setOrderNote(note: String): Result<ServiceSession> =
        runOnAppScope(scope) { sessionCommands.setOrderNote(note) }

    suspend fun applyManualDiscount(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ): ManualDiscountOutcome = runOnAppScope(scope) {
        sessionCommands.applyDiscount(target, kind, value, reason)
    }

    suspend fun removeManualDiscount(target: ManualDiscountTarget): Result<ServiceSession> =
        runOnAppScope(scope) { sessionCommands.removeDiscount(target) }

    fun confirmZero() {
        dispatch { sessionCommands.confirmZero() }
    }

    // Checkout actions

    fun submitActiveOrder() {
        dispatch { checkoutController.submitActiveOrder() }
    }

    fun prepareQr() {
        dispatch { checkoutController.prepareQr() }
    }

    fun confirmPayment() {
        dispatch { checkoutController.confirm() }
    }

    fun resubmitPayment() {
        dispatch { checkoutController.resubmit() }
    }

    // Pending orders actions

    fun fulfillUnits(unitIds: List<String>) {
        dispatch { pendingOrdersController.fulfillUnits(unitIds) }
    }

    fun closePendingSession(sessionId: String, serviceNumber: String) {
        dispatch { pendingOrdersController.closeSession(sessionId, serviceNumber) }
    }

    // Internals

    private fun dispatch(block: suspend () -> Unit) {
        scope.launch { block() }
    }

    private fun updateSync() {
        val activeCashier = _serverUrl.value != null && sessionManager.state.value is AuthState.Active
        if (!foreground || !activeCashier) {
            syncJob?.cancel()
            syncJob = null
            return
        }
        if (syncJob?.isActive == true) return
        syncJob = scope.launch { runSync() }
    }

    private fun restartSync() {
        syncJob?.cancel()
        syncJob = null
        updateSync()
    }

    private suspend fun runSync() {
        coroutineScope {
            launch { saleStore.refresh(includeShift = false) }
            launch { shiftStore.refresh() }
            launch { storeFeaturesStore.refresh() }
            runChangeLoop(
                fetch = { cursor -> changes().changes(cursor) },
                onTopics = { topics -> dispatchTopics(this, topics) },
                setConnected = saleStore::setConnected,
                pause = pause,
                onForbidden = {
                    sessionManager.refresh()
                    sessionManager.state.value !is AuthState.Active
                },
            )
        }
    }

    private fun dispatchTopics(syncScope: CoroutineScope, topics: Set<String>) {
        if (SaleStore.TOPIC_SHIFT in topics) {
            syncScope.launch { shiftStore.refresh() }
        }
        if (SaleStore.TOPIC_FEATURES in topics) {
            syncScope.launch { storeFeaturesStore.refresh() }
        }
        val activeShift = shiftStore.state.value.shift
        if (
            _uiState.value.activeTab == PosTab.SHIFT &&
            activeShift != null &&
            activeShift.state == WireStates.OPEN &&
            !storeFeaturesStore.state.value.blindShiftCountEnabled &&
            topics.any { it in ShiftDetailStore.REFRESH_TOPICS }
        ) {
            syncScope.launch { shiftDetailStore.refresh(activeShift.id) }
        }
        syncScope.launch { saleStore.refresh(topics, includeShift = false) }
    }

    private fun applyDetailPolicy(inputs: DetailInputs) {
        val shiftId = inputs.shiftId
        if (
            !inputs.cashierActive ||
            shiftId == null ||
            inputs.shiftState != WireStates.OPEN ||
            inputs.blindOn
        ) {
            shiftDetailStore.clear()
            return
        }
        if (inputs.tab == PosTab.SHIFT) {
            scope.launch { shiftDetailStore.refresh(shiftId) }
        }
    }
}
