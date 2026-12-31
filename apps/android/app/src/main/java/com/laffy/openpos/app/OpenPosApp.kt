package com.laffy.openpos.app

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.view.WindowManager
import androidx.annotation.StringRes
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
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.laffy.openpos.R
import com.laffy.openpos.core.image.LocalMenuImageLoader
import com.laffy.openpos.core.image.LocalMenuServerUrl
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.feature.auth.AuthState
import com.laffy.openpos.feature.auth.LockScreen
import com.laffy.openpos.feature.auth.SignInScreen
import com.laffy.openpos.feature.checkout.CheckoutState
import com.laffy.openpos.feature.checkout.PaymentDialog
import com.laffy.openpos.feature.connect.ConnectController
import com.laffy.openpos.feature.connect.ConnectScreen
import com.laffy.openpos.feature.discount.ui.ZeroDiscountConfirmDialog
import com.laffy.openpos.feature.pending.CompletedSaleDialog
import com.laffy.openpos.feature.pending.ui.PendingOrdersScreen
import com.laffy.openpos.feature.sales.session.ZeroConfirmKind
import com.laffy.openpos.feature.sales.ui.SalesActions
import com.laffy.openpos.feature.sales.ui.SalesScreen
import com.laffy.openpos.feature.shift.ui.ClosedShiftSummaryDialog
import com.laffy.openpos.feature.shift.ui.ShiftScreen
import com.laffy.openpos.feature.tables.rules.TableCardState
import com.laffy.openpos.feature.tables.ui.TablesScreen
import com.laffy.openpos.ui.components.LocalUserActivity
import com.laffy.openpos.ui.components.PosBottomBar
import com.laffy.openpos.ui.components.PosCompactTopBar
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosSetupScreen
import com.laffy.openpos.ui.components.PosTab
import com.laffy.openpos.ui.components.PosTopBar
import com.laffy.openpos.ui.components.ShiftTabStatus
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodySmall

/**
 * Declarative app shell: screen routing, secure-window posture, lifecycle event
 * forwarding and the workspace overlays. Cross-module runtime behavior
 * (`/changes` loop, topic fan-out, tab refresh rules, sign-out teardown and
 * app-scope command dispatch) lives in [AppCoordinator].
 */
@Composable
fun OpenPosApp(
    container: AppContainer,
    modifier: Modifier = Modifier,
) {
    val coordinator = container.coordinator
    val serverUrl by coordinator.serverUrl.collectAsStateWithLifecycle()
    val authState by container.sessionManager.state.collectAsStateWithLifecycle()
    val refreshError by container.sessionManager.refreshError.collectAsStateWithLifecycle()
    val connectController = remember(container) {
        ConnectController(
            prefs = container.prefs,
            probe = container::probeHealth,
        )
    }
    var managerApprovalVisible by remember(serverUrl, authState is AuthState.SignedOut) {
        mutableStateOf(false)
    }

    HostLifecycleEffect(coordinator)

    val isPinScreenVisible = serverUrl != null &&
        (authState is AuthState.SignedOut || authState is AuthState.Locked || managerApprovalVisible)
    SecureWindowEffect(enabled = isPinScreenVisible)

    CompositionLocalProvider(LocalUserActivity provides container.sessionManager::onUserTouch) {
        Box(modifier = modifier.fillMaxSize()) {
            if (serverUrl == null) {
                ConnectScreen(
                    controller = connectController,
                    onConnected = coordinator::onServerConnected,
                )
            } else {
                val state = authState
                when (state) {
                    is AuthState.Checking -> CheckingScreen(
                        serverUrl = serverUrl.orEmpty(),
                        errorRes = refreshError,
                        onRetry = coordinator::refreshAuth,
                        onChangeServer = coordinator::onChangeServer,
                    )

                    is AuthState.SignedOut -> SignInScreen(
                        serverUrl = serverUrl.orEmpty(),
                        initialLoginCode = container.prefs.lastLoginCode.orEmpty(),
                        notice = state.notice,
                        onSignIn = coordinator::signIn,
                        onChangeServer = coordinator::onChangeServer,
                    )

                    is AuthState.Active, is AuthState.Locked -> WorkspaceHost(
                        container = container,
                        authState = state,
                        onManagerApprovalVisibleChanged = { managerApprovalVisible = it },
                    )
                }
            }
        }
    }
}

@Composable
private fun HostLifecycleEffect(coordinator: AppCoordinator) {
    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner, coordinator) {
        val lifecycle = lifecycleOwner.lifecycle
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> coordinator.setForeground(true)
                Lifecycle.Event.ON_RESUME -> coordinator.onHostResumed()
                Lifecycle.Event.ON_STOP -> coordinator.setForeground(false)
                else -> Unit
            }
        }
        lifecycle.addObserver(observer)
        val current = lifecycle.currentState
        if (current.isAtLeast(Lifecycle.State.STARTED)) {
            coordinator.setForeground(true)
        }
        if (current.isAtLeast(Lifecycle.State.RESUMED)) {
            coordinator.onHostResumed()
        }
        onDispose {
            lifecycle.removeObserver(observer)
            coordinator.setForeground(false)
        }
    }
}

@Composable
private fun WorkspaceHost(
    container: AppContainer,
    authState: AuthState,
    onManagerApprovalVisibleChanged: (Boolean) -> Unit,
) {
    val coordinator = container.coordinator
    val uiState by coordinator.uiState.collectAsStateWithLifecycle()
    val serverUrl by coordinator.serverUrl.collectAsStateWithLifecycle()
    val saleState by container.saleStore.state.collectAsStateWithLifecycle()
    val shiftState by container.shiftStore.state.collectAsStateWithLifecycle()
    val shiftDetailState by container.shiftDetailStore.state.collectAsStateWithLifecycle()
    val sessionUiState by container.sessionCommands.uiState.collectAsStateWithLifecycle()
    val checkoutState by container.checkoutController.state.collectAsStateWithLifecycle()
    val storeFeaturesState by container.storeFeaturesStore.state.collectAsStateWithLifecycle()
    val pendingOrdersState by container.pendingOrdersController.state.collectAsStateWithLifecycle()

    var lastActive by remember { mutableStateOf<AuthState.Active?>(null) }
    LaunchedEffect(authState) {
        when (authState) {
            is AuthState.Active -> lastActive = authState
            is AuthState.SignedOut -> lastActive = null
            else -> Unit
        }
    }
    var closedShiftSummary by remember { mutableStateOf<ClosedShiftDetail?>(null) }

    val salesActions = remember(container, coordinator) {
        SalesActions(
            onAddItem = coordinator::addItem,
            onEditLine = coordinator::editLine,
            onSetQuantity = coordinator::setQuantity,
            onRemoveLine = coordinator::removeLine,
            onHold = container.sessionCommands::hold,
            onAbandon = coordinator::abandon,
            onAbandonTable = coordinator::abandonTable,
            onClearDraft = coordinator::clearDraft,
            onCheckout = container.checkoutController::open,
            onSubmit = coordinator::submitActiveOrder,
            onClose = coordinator::closeOrder,
            onDismissNotice = container.saleStore::dismissNotice,
            onDismissFollowNotice = container.saleStore::dismissFollowNotice,
            onSelectMode = coordinator::switchMode,
            onSelectPaymentMethod = container.saleStore::setPreferredPaymentMethod,
            onSendToBar = coordinator::sendToBar,
            onSetTables = coordinator::setTables,
            onOpenTable = coordinator::openTable,
            onMergeInto = coordinator::mergeInto,
            onWithdrawRound = coordinator::withdrawRound,
            onCancelUnit = coordinator::cancelUnit,
            onLeaveToFloor = coordinator::leaveToFloor,
            onGoToShift = { coordinator.selectTab(PosTab.SHIFT) },
            onSaveOrderNote = coordinator::setOrderNote,
            onApplyManualDiscount = coordinator::applyManualDiscount,
            onRemoveManualDiscount = coordinator::removeManualDiscount,
            onConfirmZero = coordinator::confirmZero,
            onDismissZero = container.sessionCommands::dismissZero,
            onShowNotice = container.saleStore::showNotice,
        )
    }

    val isLocked = authState is AuthState.Locked
    val completedSale = uiState.completedSale
    val closedShift = closedShiftSummary
    val isPaymentOpen = !isLocked && checkoutState !is CheckoutState.Closed
    val isCompletedSaleOpen = !isLocked && completedSale != null
    val isClosedShiftSummaryOpen = !isLocked && closedShift != null
    val hasTopLevelOverlay = isPaymentOpen ||
        isCompletedSaleOpen ||
        isClosedShiftSummaryOpen
    val workspaceDialogsEnabled = !isLocked && !hasTopLevelOverlay
    val activeIdentity = (authState as? AuthState.Active) ?: lastActive
    val occupiedTableCount = remember(saleState.tables) {
        saleState.tables.count { it.state == TableCardState.OCCUPIED }
    }
    val currentShift = shiftState.shift
    val shiftTabStatus = when {
        !shiftState.loaded -> ShiftTabStatus.UNKNOWN
        currentShift == null -> ShiftTabStatus.CLOSED
        currentShift.state == WireStates.CLOSING -> ShiftTabStatus.CLOSING
        else -> ShiftTabStatus.OPEN
    }
    val compact = rememberCompactWidth()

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
                    if (compact) {
                        PosCompactTopBar(
                            staffName = activeIdentity.displayName,
                            onLock = coordinator::lock,
                        )
                    } else {
                        PosTopBar(
                            activeTab = uiState.activeTab,
                            occupiedTableCount = occupiedTableCount,
                            pendingCount = saleState.pendingCount,
                            staffName = activeIdentity.displayName,
                            onSelectTab = coordinator::selectTab,
                            onLock = coordinator::lock,
                            shiftStatus = shiftTabStatus,
                        )
                    }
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
                        when (uiState.activeTab) {
                            PosTab.SALES -> {
                                CompositionLocalProvider(
                                    LocalMenuImageLoader provides container.imageLoader,
                                    LocalMenuServerUrl provides serverUrl,
                                ) {
                                    SalesScreen(
                                        state = saleState,
                                        sessionUiState = sessionUiState,
                                        actions = salesActions,
                                        dialogsEnabled = workspaceDialogsEnabled,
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
                                    busy = saleState.busy,
                                    onOpenTable = coordinator::openTable,
                                    onEnterSession = coordinator::enterSession,
                                    dialogsEnabled = workspaceDialogsEnabled,
                                    shiftClosing = saleState.shiftClosing,
                                    onGoToShift = { coordinator.selectTab(PosTab.SHIFT) },
                                )
                            }

                            PosTab.ORDERS -> {
                                PendingOrdersScreen(
                                    sessions = saleState.sessions,
                                    activeSessionId = saleState.session?.id,
                                    kdsEnabled = storeFeaturesState.kdsEnabled,
                                    connected = saleState.connected,
                                    uiState = pendingOrdersState,
                                    onFulfillUnits = coordinator::fulfillUnits,
                                    onCloseSession = coordinator::closePendingSession,
                                    onOpenOnPos = coordinator::enterSession,
                                    onDismissNotice = container.pendingOrdersController::dismissNotice,
                                )
                            }

                            PosTab.SHIFT -> {
                                ShiftScreen(
                                    state = shiftState,
                                    store = container.shiftStore,
                                    detailState = shiftDetailState,
                                    blindCountOn = storeFeaturesState.blindShiftCountEnabled,
                                    connected = saleState.connected,
                                    managerPrefillCode = if (WireValues.ROLE_MANAGER in activeIdentity.roles) {
                                        activeIdentity.loginCode
                                    } else {
                                        ""
                                    },
                                    dialogsEnabled = workspaceDialogsEnabled,
                                    onApprovalVisibleChanged = onManagerApprovalVisibleChanged,
                                    onShowClosedSummary = { closedShiftSummary = it },
                                    onLoadCompletedSale = { id -> container.api().completedSale(id) },
                                    onEnterSession = coordinator::enterSession,
                                )
                            }
                        }
                    }
                    if (compact) {
                        PosBottomBar(
                            activeTab = uiState.activeTab,
                            occupiedTableCount = occupiedTableCount,
                            pendingCount = saleState.pendingCount,
                            shiftStatus = shiftTabStatus,
                            onSelectTab = coordinator::selectTab,
                        )
                    }
                }
            }
        }
        if (authState is AuthState.Locked) {
            LockScreen(
                displayName = authState.displayName,
                loginCode = authState.loginCode,
                onUnlock = coordinator::unlock,
                onSignOut = coordinator::signOut,
            )
        }
        if (isPaymentOpen) {
            PaymentDialog(
                state = checkoutState,
                busy = saleState.busy,
                zeroPending = sessionUiState.zeroConfirm != null,
                onSetTender = container.checkoutController::setTender,
                onConfirm = coordinator::confirmPayment,
                onResubmit = coordinator::resubmitPayment,
                onClose = container.checkoutController::close,
                onNextCustomer = container.checkoutController::nextCustomer,
                onSelectMethod = container.checkoutController::selectMethod,
                onPrepareQr = coordinator::prepareQr,
            )
            val checkoutZero = sessionUiState.zeroConfirm?.takeIf {
                it.kind == ZeroConfirmKind.CHECKOUT
            }
            if (checkoutZero != null) {
                ZeroDiscountConfirmDialog(
                    discountAmountVnd = checkoutZero.amountVnd,
                    busy = saleState.busy,
                    errorRes = sessionUiState.zeroConfirmErrorRes,
                    onConfirm = coordinator::confirmZero,
                    onDismiss = container.sessionCommands::dismissZero,
                )
            }
        }
        if (!isLocked && completedSale != null) {
            CompletedSaleDialog(
                sale = completedSale,
                onDismiss = coordinator::dismissCompletedSale,
            )
        }
        if (!isLocked && closedShift != null) {
            ClosedShiftSummaryDialog(
                detail = closedShift,
                onDismiss = { closedShiftSummary = null },
            )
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
