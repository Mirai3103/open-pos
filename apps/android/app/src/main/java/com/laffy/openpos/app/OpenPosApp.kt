package com.laffy.openpos.app

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.res.Configuration
import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.annotation.StringRes
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import coil3.ImageLoader
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.image.LocalMenuImageLoader
import com.laffy.openpos.core.image.LocalMenuServerUrl
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.auth.AuthState
import com.laffy.openpos.feature.auth.LockScreen
import com.laffy.openpos.feature.auth.SignInScreen
import com.laffy.openpos.feature.checkout.CheckoutState
import com.laffy.openpos.feature.checkout.PaymentDialog
import com.laffy.openpos.feature.connect.ConnectController
import com.laffy.openpos.feature.connect.ConnectScreen
import com.laffy.openpos.feature.dinein.DineInUiState
import com.laffy.openpos.feature.discount.ManualDiscountUiState
import com.laffy.openpos.feature.discount.ui.ZeroDiscountConfirmDialog
import com.laffy.openpos.feature.pending.CompletedSaleDialog
import com.laffy.openpos.feature.pending.PendingOrdersUiState
import com.laffy.openpos.feature.pending.ui.PendingOrdersScreen
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.runChangeLoop
import com.laffy.openpos.feature.sales.ui.SalesActions
import com.laffy.openpos.feature.sales.ui.SalesScreen
import com.laffy.openpos.feature.shift.ShiftDetailState
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftState
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.ui.ClosedShiftSummaryDialog
import com.laffy.openpos.feature.shift.ui.ShiftScreen
import com.laffy.openpos.feature.tables.rules.TableCardState
import com.laffy.openpos.feature.tables.ui.TablesScreen
import com.laffy.openpos.ui.components.LocalUserActivity
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosSetupScreen
import com.laffy.openpos.ui.components.PosTab
import com.laffy.openpos.ui.components.PosTopBar
import com.laffy.openpos.ui.components.ShiftTabStatus
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodySmall
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val SERVICE_MODE_DINE_IN = "DINE_IN"
private const val SHIFT_STATE_OPEN = "OPEN"
private const val SHIFT_STATE_CLOSING = "CLOSING"
private const val ROLE_MANAGER = "MANAGER"

@Composable
fun OpenPosApp(
    container: AppContainer,
    modifier: Modifier = Modifier,
) {
    var serverUrl by remember(container) { mutableStateOf(container.prefs.serverUrl) }
    var connectionEpoch by remember(container) { mutableIntStateOf(0) }
    val authState by container.sessionManager.state.collectAsStateWithLifecycle()
    val refreshError by container.sessionManager.refreshError.collectAsStateWithLifecycle()
    val saleState by container.saleStore.state.collectAsStateWithLifecycle()
    val shiftState by container.shiftStore.state.collectAsStateWithLifecycle()
    val shiftDetailState by container.shiftDetailStore.state.collectAsStateWithLifecycle()
    val dineInState by container.dineInController.state.collectAsStateWithLifecycle()
    val manualDiscountState by container.manualDiscountController.state.collectAsStateWithLifecycle()
    val checkoutState by container.checkoutController.state.collectAsStateWithLifecycle()
    val storeFeaturesState by container.storeFeaturesStore.state.collectAsStateWithLifecycle()
    val pendingOrdersState by container.pendingOrdersController.state.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()
    val authRefreshJob = remember { mutableStateOf<Job?>(null) }
    fun launchAuthRefresh() {
        authRefreshJob.value?.cancel()
        authRefreshJob.value = scope.launch { container.sessionManager.refresh() }
    }
    var activeTab by remember(serverUrl) { mutableStateOf(PosTab.SALES) }
    val latestActiveTab by rememberUpdatedState(activeTab)
    var completedSale by remember(serverUrl) { mutableStateOf<CompletedSale?>(null) }
    var closedShiftSummary by remember(serverUrl) { mutableStateOf<ClosedShiftDetail?>(null) }
    var managerApprovalVisible by remember(serverUrl) { mutableStateOf(false) }

    val openTableAndEnter: suspend (List<String>, String) -> Result<ServiceSession> =
        remember(container) {
            { tableIds, requestId ->
                container.dineInController.openTable(tableIds, requestId).onSuccess { session ->
                    container.saleStore.open(session.id)
                    container.saleStore.applySession(session)
                    activeTab = PosTab.SALES
                }
            }
        }

    val salesActions = remember(container, scope, serverUrl) {
        SalesActions(
            onAddItem = container.saleStore::addItem,
            onEditLine = container.saleStore::editLine,
            onSetQuantity = { line, qty ->
                scope.launch { container.saleStore.setQuantity(line, qty) }
            },
            onRemoveLine = { line ->
                scope.launch { container.saleStore.removeLine(line) }
            },
            onHold = container.saleStore::hold,
            onAbandon = { reason ->
                scope.launch { container.saleStore.abandon(reason) }
            },
            onAbandonTable = {
                scope.launch {
                    val hadTables = container.saleStore.state.value.session?.tables?.isNotEmpty() == true
                    val abandoned = container.dineInController.abandonTable()
                    if (abandoned && hadTables) {
                        activeTab = PosTab.TABLES
                    }
                }
            },
            onClearDraft = {
                scope.launch { container.dineInController.clearDraft() }
            },
            onCheckout = container.checkoutController::open,
            onSubmit = {
                container.scope.launch { container.checkoutController.submitActiveOrder() }
            },
            onClose = {
                scope.launch {
                    val sale = container.saleStore.close()
                    if (sale != null) {
                        completedSale = sale
                    }
                }
            },
            onDismissNotice = container.saleStore::dismissNotice,
            onDismissFollowNotice = container.saleStore::dismissFollowNotice,
            onSelectMode = { mode ->
                scope.launch { container.saleStore.switchMode(mode) }
            },
            onSelectPaymentMethod = container.saleStore::setPreferredPaymentMethod,
            onSendToBar = {
                scope.launch { container.dineInController.sendToBar() }
            },
            onSetTables = container.dineInController::setTables,
            onOpenTable = openTableAndEnter,
            onMergeInto = container.dineInController::mergeInto,
            onWithdrawRound = container.dineInController::withdrawRound,
            onCancelUnit = container.dineInController::cancelUnit,
            onLeaveToFloor = {
                container.saleStore.hold()
                activeTab = PosTab.TABLES
            },
            onGoToShift = { activeTab = PosTab.SHIFT },
            onSaveOrderNote = container.saleStore::setOrderNote,
            onApplyManualDiscount = container.manualDiscountController::applyDiscount,
            onRemoveManualDiscount = container.manualDiscountController::removeDiscount,
            onConfirmZeroManualDiscount = {
                container.scope.launch { container.manualDiscountController.confirmZeroDiscount() }
            },
            onDismissZeroManualDiscount = container.manualDiscountController::dismissZeroConfirm,
            onConfirmZeroSend = {
                container.scope.launch { container.dineInController.confirmZeroSend() }
            },
            onDismissZeroSend = container.dineInController::dismissZeroSend,
            onShowNotice = container.saleStore::showNotice,
        )
    }
    val connectController = remember(container) {
        ConnectController(
            prefs = container.prefs,
            probe = container::probeHealth,
        )
    }

    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner, serverUrl, connectionEpoch) {
        if (serverUrl == null) {
            return@DisposableEffect onDispose {}
        }
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                launchAuthRefresh()
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
            authRefreshJob.value?.cancel()
            authRefreshJob.value = null
        }
    }

    val isActiveCashier = serverUrl != null && authState is AuthState.Active
    val blindCountOn = storeFeaturesState.blindShiftCountEnabled
    val currentShiftId = shiftState.shift?.id
    val currentShiftState = shiftState.shift?.state

    LaunchedEffect(isActiveCashier, currentShiftId, currentShiftState, blindCountOn) {
        if (!isActiveCashier || currentShiftId == null || currentShiftState != SHIFT_STATE_OPEN || blindCountOn) {
            container.shiftDetailStore.clear()
        }
    }

    LaunchedEffect(isActiveCashier, activeTab, currentShiftId, currentShiftState, blindCountOn) {
        if (isActiveCashier &&
            activeTab == PosTab.SHIFT &&
            currentShiftId != null &&
            currentShiftState == SHIFT_STATE_OPEN &&
            !blindCountOn
        ) {
            container.shiftDetailStore.refresh(currentShiftId)
        }
    }

    LaunchedEffect(lifecycleOwner, isActiveCashier, serverUrl, connectionEpoch) {
        if (!isActiveCashier) return@LaunchedEffect
        lifecycleOwner.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            launch { container.saleStore.refresh(includeShift = false) }
            launch { container.shiftStore.refresh() }
            launch { container.storeFeaturesStore.refresh() }
            runChangeLoop(
                fetch = { cursor -> container.api().changes(cursor) },
                onTopics = { topics ->
                    if (SaleStore.TOPIC_SHIFT in topics) {
                        launch { container.shiftStore.refresh() }
                    }
                    if (SaleStore.TOPIC_FEATURES in topics) {
                        launch { container.storeFeaturesStore.refresh() }
                    }
                    val activeShift = container.shiftStore.state.value.shift
                    if (latestActiveTab == PosTab.SHIFT &&
                        activeShift != null &&
                        activeShift.state == SHIFT_STATE_OPEN &&
                        !container.storeFeaturesStore.state.value.blindShiftCountEnabled &&
                        topics.any { it in ShiftDetailStore.REFRESH_TOPICS }
                    ) {
                        launch { container.shiftDetailStore.refresh(activeShift.id) }
                    }
                    container.saleStore.refresh(topics, includeShift = false)
                },
                setConnected = container.saleStore::setConnected,
                pause = { ms -> delay(ms) },
                onForbidden = {
                    container.sessionManager.refresh()
                    container.sessionManager.state.value !is AuthState.Active
                },
            )
        }
    }

    val isPinScreenVisible = serverUrl != null &&
        (authState is AuthState.SignedOut || authState is AuthState.Locked || managerApprovalVisible)
    SecureWindowEffect(enabled = isPinScreenVisible)

    LaunchedEffect(authState) {
        if (authState is AuthState.SignedOut) {
            activeTab = PosTab.SALES
            completedSale = null
            closedShiftSummary = null
            managerApprovalVisible = false
        }
    }

    CompositionLocalProvider(LocalUserActivity provides container.sessionManager::onUserTouch) {
        OpenPosApp(
            serverUrl = serverUrl,
            connectController = connectController,
            onConnected = {
                serverUrl = container.prefs.serverUrl
                connectionEpoch += 1
            },
            onChangeServer = { serverUrl = null },
            authState = authState,
            refreshError = refreshError,
            lastLoginCode = container.prefs.lastLoginCode.orEmpty(),
            onRetryRefresh = { launchAuthRefresh() },
            onSignIn = container.sessionManager::signIn,
            onUnlock = container.sessionManager::unlock,
            onSignOut = container.sessionManager::signOut,
            onLock = {
                scope.launch {
                    val error = container.sessionManager.lock()
                    if (error != null) {
                        container.saleStore.showNotice(messageRes(error))
                    }
                }
            },
            activeTab = activeTab,
            onSelectTab = { activeTab = it },
            saleState = saleState,
            shiftState = shiftState,
            shiftStore = container.shiftStore,
            shiftDetailState = shiftDetailState,
            blindCountOn = blindCountOn,
            onRefreshShiftDetail = { id ->
                scope.launch {
                    val activeShift = container.shiftStore.state.value.shift
                    if (!container.storeFeaturesStore.state.value.blindShiftCountEnabled &&
                        activeShift?.id == id &&
                        activeShift.state == SHIFT_STATE_OPEN
                    ) {
                        container.shiftDetailStore.refresh(id)
                    }
                }
            },
            onLoadCompletedSale = { id -> container.api().completedSale(id) },
            dineInState = dineInState,
            manualDiscountState = manualDiscountState,
            salesActions = salesActions,
            onOpenTable = openTableAndEnter,
            onEnterSession = { sessionId ->
                container.saleStore.open(sessionId)
                activeTab = PosTab.SALES
            },
            onGoToShift = { activeTab = PosTab.SHIFT },
            onManagerApprovalVisibleChanged = { managerApprovalVisible = it },
            closedShiftSummary = closedShiftSummary,
            onShowClosedShiftSummary = { closedShiftSummary = it },
            onClosedShiftSummaryDismiss = { closedShiftSummary = null },
            kdsEnabled = storeFeaturesState.kdsEnabled,
            pendingOrdersState = pendingOrdersState,
            onFulfillUnits = { ids ->
                scope.launch { container.pendingOrdersController.fulfillUnits(ids) }
            },
            onClosePendingSession = { sessionId, num ->
                scope.launch { container.pendingOrdersController.closeSession(sessionId, num) }
            },
            onDismissPendingNotice = container.pendingOrdersController::dismissNotice,
            completedSale = completedSale,
            onCompletedSaleDismiss = {
                val sale = completedSale
                completedSale = null
                if (sale != null && sale.serviceMode == SERVICE_MODE_DINE_IN && sale.tableNames.isNotEmpty()) {
                    activeTab = PosTab.TABLES
                }
            },
            checkoutState = checkoutState,
            onCheckoutSelectMethod = container.checkoutController::selectMethod,
            onCheckoutSetTender = container.checkoutController::setTender,
            onCheckoutPrepareQr = { container.scope.launch { container.checkoutController.prepareQr() } },
            onCheckoutConfirm = { container.scope.launch { container.checkoutController.confirm() } },
            onCheckoutConfirmZero = { container.scope.launch { container.checkoutController.confirmZeroCommit() } },
            onCheckoutDismissZero = container.checkoutController::dismissZeroCommit,
            onCheckoutResubmit = { container.scope.launch { container.checkoutController.resubmit() } },
            onCheckoutClose = container.checkoutController::close,
            onCheckoutNextCustomer = container.checkoutController::nextCustomer,
            imageLoader = container.imageLoader,
            modifier = modifier,
        )
    }
}

@Composable
private fun OpenPosApp(
    serverUrl: String?,
    connectController: ConnectController,
    onConnected: () -> Unit,
    onChangeServer: () -> Unit,
    authState: AuthState,
    @StringRes refreshError: Int?,
    lastLoginCode: String,
    onRetryRefresh: () -> Unit,
    onSignIn: suspend (code: String, pin: String) -> PosApiException?,
    onUnlock: suspend (pin: String) -> PosApiException?,
    onSignOut: suspend () -> Unit,
    onLock: () -> Unit,
    activeTab: PosTab,
    onSelectTab: (PosTab) -> Unit,
    saleState: SaleState,
    shiftState: ShiftState,
    shiftStore: ShiftStore,
    shiftDetailState: ShiftDetailState,
    blindCountOn: Boolean,
    onRefreshShiftDetail: (String) -> Unit,
    onLoadCompletedSale: suspend (String) -> CompletedSale,
    dineInState: DineInUiState,
    manualDiscountState: ManualDiscountUiState,
    salesActions: SalesActions,
    onOpenTable: suspend (tableIds: List<String>, requestId: String) -> Result<ServiceSession>,
    onEnterSession: (sessionId: String) -> Unit,
    onGoToShift: () -> Unit,
    onManagerApprovalVisibleChanged: (Boolean) -> Unit,
    closedShiftSummary: ClosedShiftDetail?,
    onShowClosedShiftSummary: (ClosedShiftDetail) -> Unit,
    onClosedShiftSummaryDismiss: () -> Unit,
    kdsEnabled: Boolean,
    pendingOrdersState: PendingOrdersUiState,
    onFulfillUnits: (List<String>) -> Unit,
    onClosePendingSession: (sessionId: String, serviceNumber: String) -> Unit,
    onDismissPendingNotice: () -> Unit,
    completedSale: CompletedSale?,
    onCompletedSaleDismiss: () -> Unit,
    checkoutState: CheckoutState,
    onCheckoutSelectMethod: (PaymentMethod) -> Unit,
    onCheckoutSetTender: (Long) -> Unit,
    onCheckoutPrepareQr: () -> Unit,
    onCheckoutConfirm: () -> Unit,
    onCheckoutConfirmZero: () -> Unit,
    onCheckoutDismissZero: () -> Unit,
    onCheckoutResubmit: () -> Unit,
    onCheckoutClose: () -> Unit,
    onCheckoutNextCustomer: () -> Unit,
    imageLoader: ImageLoader?,
    modifier: Modifier = Modifier,
) {
    var lastActive by remember(serverUrl) { mutableStateOf<AuthState.Active?>(null) }
    LaunchedEffect(authState) {
        when (authState) {
            is AuthState.Active -> lastActive = authState
            is AuthState.SignedOut -> lastActive = null
            else -> Unit
        }
    }

    OrientationGuard(modifier = modifier) {
        if (serverUrl == null) {
            ConnectScreen(
                controller = connectController,
                onConnected = onConnected,
            )
        } else {
            when (authState) {
                is AuthState.Checking -> CheckingScreen(
                    serverUrl = serverUrl,
                    errorRes = refreshError,
                    onRetry = onRetryRefresh,
                    onChangeServer = onChangeServer,
                )

                is AuthState.SignedOut -> SignInScreen(
                    serverUrl = serverUrl,
                    initialLoginCode = lastLoginCode,
                    notice = authState.notice,
                    onSignIn = onSignIn,
                    onChangeServer = onChangeServer,
                )

                is AuthState.Active, is AuthState.Locked -> {
                    val isLocked = authState is AuthState.Locked
                    val isLandscape = LocalConfiguration.current.orientation != Configuration.ORIENTATION_PORTRAIT
                    val isPaymentOpen = !isLocked && isLandscape && checkoutState !is CheckoutState.Closed
                    val isCompletedSaleOpen = !isLocked && isLandscape && completedSale != null
                    val isClosedShiftSummaryOpen = !isLocked && isLandscape && closedShiftSummary != null
                    val hasTopLevelOverlay = isPaymentOpen ||
                        isCompletedSaleOpen ||
                        isClosedShiftSummaryOpen
                    val workspaceDialogsEnabled = !isLocked && isLandscape && !hasTopLevelOverlay
                    val activeIdentity = (authState as? AuthState.Active) ?: lastActive
                    val occupiedTableCount = remember(saleState.tables) {
                        saleState.tables.count { it.state == TableCardState.OCCUPIED }
                    }
                    val shiftTabStatus = when {
                        !shiftState.loaded -> ShiftTabStatus.UNKNOWN
                        shiftState.shift == null -> ShiftTabStatus.CLOSED
                        shiftState.shift.state == SHIFT_STATE_CLOSING -> ShiftTabStatus.CLOSING
                        else -> ShiftTabStatus.OPEN
                    }
                    Box(modifier = Modifier.fillMaxSize()) {
                        if (activeIdentity != null) {
                            Scaffold(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .then(
                                        if (isLocked || hasTopLevelOverlay) {
                                            Modifier.clearAndSetSemantics {}
                                        } else {
                                            Modifier
                                        },
                                    ),
                            ) { innerPadding ->
                                Column(
                                    modifier = Modifier
                                        .fillMaxSize()
                                        .padding(innerPadding),
                                ) {
                                    PosTopBar(
                                        activeTab = activeTab,
                                        occupiedTableCount = occupiedTableCount,
                                        pendingCount = saleState.pending.size,
                                        staffName = activeIdentity.displayName,
                                        onSelectTab = onSelectTab,
                                        onLock = onLock,
                                        shiftStatus = shiftTabStatus,
                                    )
                                    if (!saleState.connected) {
                                        PosNoticeBanner(
                                            text = stringResource(R.string.sales_disconnected_banner),
                                            tone = PosNoticeTone.Error,
                                            fullBleed = true,
                                            showWarningIcon = true,
                                        )
                                    }
                                    Box(
                                        modifier = Modifier
                                            .weight(1f)
                                            .fillMaxWidth(),
                                    ) {
                                        when (activeTab) {
                                            PosTab.SALES -> {
                                                CompositionLocalProvider(
                                                    LocalMenuImageLoader provides imageLoader,
                                                    LocalMenuServerUrl provides serverUrl,
                                                ) {
                                                    SalesScreen(
                                                        state = saleState,
                                                        dineInState = dineInState,
                                                        actions = salesActions,
                                                        dialogsEnabled = workspaceDialogsEnabled,
                                                        manualDiscountState = manualDiscountState,
                                                    )
                                                }
                                            }

                                            PosTab.TABLES -> {
                                                TablesScreen(
                                                    tables = saleState.tables,
                                                    tablesLoaded = saleState.tablesLoaded,
                                                    unassigned = saleState.unassigned,
                                                    shiftOpen = saleState.shiftOpen,
                                                    connected = saleState.connected,
                                                    busy = saleState.busy ||
                                                        dineInState.sending ||
                                                        dineInState.mutating ||
                                                        manualDiscountState.mutating,
                                                    onOpenTable = onOpenTable,
                                                    onEnterSession = onEnterSession,
                                                    dialogsEnabled = workspaceDialogsEnabled,
                                                    shiftClosing = saleState.shiftClosing,
                                                    onGoToShift = onGoToShift,
                                                )
                                            }

                                            PosTab.ORDERS -> {
                                                PendingOrdersScreen(
                                                    sessions = saleState.sessions,
                                                    activeSessionId = saleState.session?.id,
                                                    kdsEnabled = kdsEnabled,
                                                    connected = saleState.connected,
                                                    uiState = pendingOrdersState,
                                                    onFulfillUnits = onFulfillUnits,
                                                    onCloseSession = onClosePendingSession,
                                                    onOpenOnPos = onEnterSession,
                                                    onDismissNotice = onDismissPendingNotice,
                                                )
                                            }

                                            PosTab.SHIFT -> {
                                                ShiftScreen(
                                                    state = shiftState,
                                                    store = shiftStore,
                                                    detailState = shiftDetailState,
                                                    blindCountOn = blindCountOn,
                                                    connected = saleState.connected,
                                                    managerPrefillCode = if (ROLE_MANAGER in activeIdentity.roles) {
                                                        activeIdentity.loginCode
                                                    } else {
                                                        ""
                                                    },
                                                    dialogsEnabled = workspaceDialogsEnabled,
                                                    onApprovalVisibleChanged = onManagerApprovalVisibleChanged,
                                                    onShowClosedSummary = onShowClosedShiftSummary,
                                                    onRefreshDetail = onRefreshShiftDetail,
                                                    onLoadCompletedSale = onLoadCompletedSale,
                                                    onEnterSession = onEnterSession,
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                        if (authState is AuthState.Locked) {
                            LockScreen(
                                displayName = authState.displayName,
                                loginCode = authState.loginCode,
                                onUnlock = onUnlock,
                                onSignOut = onSignOut,
                            )
                        }
                        if (isPaymentOpen) {
                            PaymentDialog(
                                state = checkoutState,
                                onSetTender = onCheckoutSetTender,
                                onConfirm = onCheckoutConfirm,
                                onResubmit = onCheckoutResubmit,
                                onClose = onCheckoutClose,
                                onNextCustomer = onCheckoutNextCustomer,
                                onSelectMethod = onCheckoutSelectMethod,
                                onPrepareQr = onCheckoutPrepareQr,
                            )
                            if (checkoutState is CheckoutState.Collecting &&
                                checkoutState.pendingZeroConfirmVnd != null
                            ) {
                                ZeroDiscountConfirmDialog(
                                    discountAmountVnd = checkoutState.pendingZeroConfirmVnd,
                                    busy = checkoutState.working,
                                    errorRes = null,
                                    onConfirm = onCheckoutConfirmZero,
                                    onDismiss = onCheckoutDismissZero,
                                )
                            }
                        }
                        if (isCompletedSaleOpen) {
                            CompletedSaleDialog(
                                sale = completedSale,
                                onDismiss = onCompletedSaleDismiss,
                            )
                        }
                        if (isClosedShiftSummaryOpen) {
                            ClosedShiftSummaryDialog(
                                detail = closedShiftSummary,
                                onDismiss = onClosedShiftSummaryDismiss,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SecureWindowEffect(enabled: Boolean) {
    val context = LocalContext.current
    DisposableEffect(context, enabled) {
        val window = context.findActivity()?.window
        if (enabled) {
            window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        } else {
            window?.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
        onDispose {
            window?.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
    }
}

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}

@Composable
fun OrientationGuard(
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val isPortrait = LocalConfiguration.current.orientation == Configuration.ORIENTATION_PORTRAIT
    Box(modifier = modifier.fillMaxSize()) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .then(if (isPortrait) Modifier.clearAndSetSemantics {} else Modifier),
        ) {
            content()
        }
        if (isPortrait) {
            PortraitCover(modifier = Modifier.fillMaxSize())
        }
    }
}

@Composable
private fun PortraitCover(modifier: Modifier = Modifier) {
    BackHandler(enabled = true) {}
    val message = stringResource(R.string.rotate_to_landscape)
    Surface(
        modifier = modifier
            .fillMaxSize()
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = {},
            ),
        color = MaterialTheme.colorScheme.background,
    ) {
        Box(
            modifier = Modifier.fillMaxSize().padding(32.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = message,
                style = MaterialTheme.typography.headlineSmall,
                textAlign = TextAlign.Center,
            )
        }
    }
}

@Composable
private fun CheckingScreen(
    serverUrl: String,
    @StringRes errorRes: Int?,
    onRetry: () -> Unit,
    onChangeServer: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(modifier = modifier.fillMaxSize()) { innerPadding ->
        PosSetupScreen(
            modifier = Modifier.padding(innerPadding),
            maxWidth = 520.dp,
        ) {
            Column(
                modifier = Modifier.padding(PosSpacing.xxl),
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                if (errorRes == null) {
                    CircularProgressIndicator()
                    Text(
                        text = stringResource(R.string.auth_checking),
                        style = MaterialTheme.typography.titleMedium,
                        textAlign = TextAlign.Center,
                    )
                } else {
                    PosNoticeBanner(
                        text = stringResource(errorRes),
                        tone = PosNoticeTone.Error,
                    )
                }
                Text(
                    text = serverUrl,
                    style = MaterialTheme.typography.monoBodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                )
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (errorRes != null) {
                        Button(
                            onClick = onRetry,
                            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(stringResource(R.string.auth_retry))
                        }
                    }
                    OutlinedButton(
                        onClick = onChangeServer,
                        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                    ) {
                        Text(stringResource(R.string.change_server))
                    }
                }
            }
        }
    }
}
