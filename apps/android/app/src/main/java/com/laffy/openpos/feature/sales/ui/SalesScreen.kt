package com.laffy.openpos.feature.sales.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.image.LocalMenuImageLoader
import com.laffy.openpos.core.image.LocalMenuServerUrl
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.dinein.DineInUiState
import com.laffy.openpos.feature.dinein.ui.CancelUnitDialog
import com.laffy.openpos.feature.dinein.ui.ChangeTablesDialog
import com.laffy.openpos.feature.dinein.ui.MergeSessionDialog
import com.laffy.openpos.feature.dinein.ui.WithdrawRoundDialog
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.deriveDineInStatus
import com.laffy.openpos.feature.sales.rules.initialConfig
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.needsPicker
import com.laffy.openpos.feature.sales.rules.openDraftLine
import com.laffy.openpos.feature.sales.rules.sessionTableLabel
import com.laffy.openpos.feature.sales.rules.takeawayAbandonReason
import com.laffy.openpos.feature.sales.rules.withdrawRoundIsPaid
import com.laffy.openpos.feature.tables.ui.OpenTableDialog
import com.laffy.openpos.ui.components.PosConfirmDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val DRAFT_EDITABLE = "EDITABLE"
private const val HTTP_CONFLICT = 409
private const val FOLLOW_NOTICE_DURATION_MS = 5_000L

@Immutable
class SalesActions(
    val onAddItem: suspend (MenuItem, PickerConfig) -> Boolean = { _, _ -> false },
    val onEditLine: suspend (DraftItem, DraftLineEdit, PickerConfig) -> Boolean = { _, _, _ -> false },
    val onSetQuantity: (DraftItem, Int) -> Unit = { _, _ -> },
    val onRemoveLine: (DraftItem) -> Unit = {},
    val onHold: () -> Unit = {},
    val onAbandon: (String) -> Unit = {},
    val onAbandonTable: () -> Unit = {},
    val onClearDraft: () -> Unit = {},
    val onCheckout: () -> Unit = {},
    val onSubmit: () -> Unit = {},
    val onClose: () -> Unit = {},
    val onDismissNotice: () -> Unit = {},
    val onDismissFollowNotice: () -> Unit = {},
    val onSelectMode: (ServiceMode) -> Unit = {},
    val onSelectPaymentMethod: (PaymentMethod) -> Unit = {},
    val onSendToBar: () -> Unit = {},
    val onSetTables: suspend (sessionId: String, tableIds: List<String>, requestId: String) -> Result<ServiceSession> =
        { _, _, _ -> Result.failure(IllegalStateException("Not wired")) },
    val onOpenTable: suspend (tableIds: List<String>, requestId: String) -> Result<ServiceSession> =
        { _, _ -> Result.failure(IllegalStateException("Not wired")) },
    val onMergeInto: suspend (intoSessionId: String) -> Result<ServiceSession> =
        { Result.failure(IllegalStateException("Not wired")) },
    val onWithdrawRound: suspend (reason: String, note: String?) -> Result<ServiceSession> =
        { _, _ -> Result.failure(IllegalStateException("Not wired")) },
    val onCancelUnit: suspend (unitId: String, reason: String, note: String?) -> Result<Unit> =
        { _, _, _ -> Result.failure(IllegalStateException("Not wired")) },
    val onLeaveToFloor: () -> Unit = {},
    val onGoToShift: () -> Unit = {},
)

private sealed interface PickerTarget {
    val opened: MenuItem

    data class Add(override val opened: MenuItem) : PickerTarget

    data class Edit(
        val sessionId: String?,
        val line: DraftItem,
        override val opened: MenuItem,
        val edit: DraftLineEdit,
    ) : PickerTarget
}

private enum class ConfirmCancelKind {
    ABANDON_TAKEAWAY,
    CLEAR_DRAFT,
    ABANDON_TABLE,
}

private data class ConfirmCancelRequest(
    val sessionId: String,
    val kind: ConfirmCancelKind,
    val reason: String = takeawayAbandonReason(PosPhase.DRAFTING),
)

private data class CancelUnitTarget(
    val sessionId: String,
    val unit: PreparationUnit,
)

@Composable
fun SalesScreen(
    state: SaleState,
    dineInState: DineInUiState,
    actions: SalesActions,
    modifier: Modifier = Modifier,
    dialogsEnabled: Boolean = true,
) {
    val scope = rememberCoroutineScope()
    val currentSessionId = state.session?.id
    val dineInStatus = remember(state.session) { deriveDineInStatus(state.session) }
    val sessionIsDineIn = isDineIn(state.session)

    var selectedCategoryId by remember { mutableStateOf<String?>(null) }
    var searchQuery by remember { mutableStateOf("") }
    var pickerTarget by remember { mutableStateOf<PickerTarget?>(null) }
    var pickerSubmitting by remember { mutableStateOf(false) }

    var confirmCancelRequest by remember { mutableStateOf<ConfirmCancelRequest?>(null) }
    var changeTablesSessionId by remember { mutableStateOf<String?>(null) }
    var changeTablesErrorRes by remember { mutableStateOf<Int?>(null) }
    var changeTablesResetKey by remember { mutableIntStateOf(0) }
    var changeTablesBusy by remember { mutableStateOf(false) }

    var mergeSessionId by remember { mutableStateOf<String?>(null) }
    var mergeErrorRes by remember { mutableStateOf<Int?>(null) }
    var mergeBusy by remember { mutableStateOf(false) }

    var withdrawSessionId by remember { mutableStateOf<String?>(null) }
    var withdrawErrorRes by remember { mutableStateOf<Int?>(null) }
    var withdrawBusy by remember { mutableStateOf(false) }

    var cancelUnitTarget by remember { mutableStateOf<CancelUnitTarget?>(null) }
    var cancelUnitErrorRes by remember { mutableStateOf<Int?>(null) }
    var cancelUnitBusy by remember { mutableStateOf(false) }

    var openTableIdleOpen by remember { mutableStateOf(false) }
    var openTableIdleErrorRes by remember { mutableStateOf<Int?>(null) }
    var openTableIdleResetKey by remember { mutableIntStateOf(0) }
    var openTableIdleBusy by remember { mutableStateOf(false) }

    LaunchedEffect(currentSessionId) {
        confirmCancelRequest = null
        changeTablesSessionId = null
        changeTablesErrorRes = null
        changeTablesResetKey = 0
        changeTablesBusy = false
        mergeSessionId = null
        mergeErrorRes = null
        mergeBusy = false
        withdrawSessionId = null
        withdrawErrorRes = null
        withdrawBusy = false
        cancelUnitTarget = null
        cancelUnitErrorRes = null
        cancelUnitBusy = false
        if (pickerTarget is PickerTarget.Edit) {
            pickerTarget = null
        }
        if (currentSessionId != null) {
            openTableIdleOpen = false
            openTableIdleErrorRes = null
            openTableIdleResetKey = 0
            openTableIdleBusy = false
        }
    }

    val followNotice = state.followNotice
    LaunchedEffect(followNotice) {
        if (followNotice != null) {
            delay(FOLLOW_NOTICE_DURATION_MS)
            actions.onDismissFollowNotice()
        }
    }

    val imageLoader = LocalMenuImageLoader.current
    val serverUrl = LocalMenuServerUrl.current

    val canPickFromMenu = state.canSell && !dineInState.sending && !dineInState.mutating &&
        if (sessionIsDineIn) {
            dineInStatus.canOrder
        } else {
            state.phase == PosPhase.NO_SESSION || state.phase == PosPhase.DRAFTING
        }

    val quantitiesByItemId = remember(state.session?.draft?.state, state.session?.draft?.items) {
        val counts = HashMap<String, Int>()
        val draft = state.session?.draft
        if (draft?.state == DRAFT_EDITABLE) {
            draft.items.forEach { line ->
                counts[line.menuItemId] = (counts[line.menuItemId] ?: 0) + maxOf(1, line.quantity)
            }
        }
        counts
    }

    val session = state.session
    val activePickerTarget = pickerTarget?.takeIf {
        it !is PickerTarget.Edit || it.sessionId == currentSessionId
    }
    val activeConfirmCancel = confirmCancelRequest?.takeIf {
        session != null && it.sessionId == currentSessionId
    }
    val activeChangeTablesSession = session?.takeIf { changeTablesSessionId == currentSessionId }
    val activeMergeSession = session?.takeIf { mergeSessionId == currentSessionId }
    val activeWithdrawSession = session?.takeIf { withdrawSessionId == currentSessionId }
    val activeCancelUnitTarget = cancelUnitTarget?.takeIf {
        session != null && it.sessionId == currentSessionId
    }
    val showOpenTableIdle = openTableIdleOpen && session == null && state.preferredMode == ServiceMode.DINE_IN

    val overlayOpen = dialogsEnabled && (
        activePickerTarget != null ||
            activeConfirmCancel != null ||
            activeChangeTablesSession != null ||
            activeMergeSession != null ||
            activeWithdrawSession != null ||
            activeCancelUnitTarget != null ||
            showOpenTableIdle
        )
    val dialogBusy = state.busy || dineInState.sending || dineInState.mutating

    Box(modifier = modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .then(if (overlayOpen) Modifier.clearAndSetSemantics {} else Modifier),
        ) {
            if (followNotice != null) {
                val text = if (!followNotice.fromLabel.isNullOrBlank()) {
                    stringResource(
                        R.string.dine_in_follow_notice,
                        followNotice.fromLabel,
                        followNotice.intoLabel,
                    )
                } else {
                    stringResource(
                        R.string.dine_in_follow_notice_generic,
                        followNotice.intoLabel,
                    )
                }
                PosNoticeBanner(
                    text = text,
                    tone = PosNoticeTone.Info,
                    fullBleed = true,
                    onDismiss = actions.onDismissFollowNotice,
                    dismissContentDescription = stringResource(R.string.sales_dismiss_notice),
                )
            }

            Row(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
            ) {
                MenuPane(
                    menu = state.menu,
                    selectedCategoryId = selectedCategoryId,
                    searchQuery = searchQuery,
                    quantitiesByItemId = quantitiesByItemId,
                    canSell = canPickFromMenu,
                    connected = state.connected,
                    onSelectCategory = { categoryId ->
                        selectedCategoryId = categoryId
                        searchQuery = ""
                    },
                    onSearchChange = { query ->
                        searchQuery = query
                    },
                    onItemClick = { item ->
                        if (!canPickFromMenu) return@MenuPane
                        actions.onDismissNotice()
                        if (needsPicker(item)) {
                            pickerTarget = PickerTarget.Add(opened = item)
                        } else {
                            scope.launch {
                                if (!actions.onAddItem(item, initialConfig(item))) {
                                    return@launch
                                }
                            }
                        }
                    },
                    imageLoader = imageLoader,
                    serverUrl = serverUrl,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxSize(),
                )

                OrderPanel(
                    state = state,
                    showInlineNotice = activePickerTarget == null,
                    onLineClick = { line ->
                        if (!canPickFromMenu) return@OrderPanel
                        actions.onDismissNotice()
                        val liveItem = findMenuItem(state.menu, line.menuItemId)
                        val opened = liveItem ?: MenuItem(
                            id = line.menuItemId,
                            name = line.name,
                            priceVnd = line.priceVnd,
                        )
                        pickerTarget = PickerTarget.Edit(
                            sessionId = currentSessionId,
                            line = line,
                            opened = opened,
                            edit = openDraftLine(opened, line),
                        )
                    },
                    onSetQuantity = actions.onSetQuantity,
                    onRemoveLine = actions.onRemoveLine,
                    onHold = actions.onHold,
                    onAbandonClick = {
                        currentSessionId?.let { id ->
                            confirmCancelRequest = ConfirmCancelRequest(
                                sessionId = id,
                                kind = ConfirmCancelKind.ABANDON_TAKEAWAY,
                                reason = takeawayAbandonReason(state.phase),
                            )
                        }
                    },
                    onCheckout = actions.onCheckout,
                    onSubmit = actions.onSubmit,
                    onClose = actions.onClose,
                    onDismissNotice = actions.onDismissNotice,
                    dineInState = dineInState,
                    onSelectMode = actions.onSelectMode,
                    onSelectPaymentMethod = actions.onSelectPaymentMethod,
                    onSelectTableClick = {
                        if (state.session == null && state.preferredMode == ServiceMode.DINE_IN) {
                            openTableIdleErrorRes = null
                            openTableIdleOpen = true
                        }
                    },
                    onNewOrder = actions.onHold,
                    onChangeTablesClick = {
                        currentSessionId?.let { id ->
                            changeTablesErrorRes = null
                            changeTablesResetKey = 0
                            changeTablesSessionId = id
                        }
                    },
                    onMergeClick = {
                        currentSessionId?.let { id ->
                            mergeErrorRes = null
                            mergeSessionId = id
                        }
                    },
                    onClearDraftClick = {
                        currentSessionId?.let { id ->
                            confirmCancelRequest = ConfirmCancelRequest(
                                sessionId = id,
                                kind = ConfirmCancelKind.CLEAR_DRAFT,
                            )
                        }
                    },
                    onSendToBar = actions.onSendToBar,
                    onWithdrawRoundClick = {
                        currentSessionId?.let { id ->
                            withdrawErrorRes = null
                            withdrawSessionId = id
                        }
                    },
                    onCancelUnitClick = { unit ->
                        currentSessionId?.let { id ->
                            cancelUnitErrorRes = null
                            cancelUnitTarget = CancelUnitTarget(sessionId = id, unit = unit)
                        }
                    },
                    onAbandonTableClick = {
                        currentSessionId?.let { id ->
                            confirmCancelRequest = ConfirmCancelRequest(
                                sessionId = id,
                                kind = ConfirmCancelKind.ABANDON_TABLE,
                            )
                        }
                    },
                    onBackToFloor = actions.onLeaveToFloor,
                    onGoToShift = actions.onGoToShift,
                )
            }
        }

        if (dialogsEnabled && activePickerTarget != null) {
            val liveItem = findMenuItem(state.menu, activePickerTarget.opened.id)
            ItemPickerDialog(
                opened = activePickerTarget.opened,
                live = liveItem,
                edit = (activePickerTarget as? PickerTarget.Edit)?.edit,
                enabled = canPickFromMenu && !pickerSubmitting,
                submitting = pickerSubmitting,
                errorMessageRes = state.notice,
                onConfirm = { config ->
                    if (pickerSubmitting || !canPickFromMenu) return@ItemPickerDialog
                    pickerSubmitting = true
                    scope.launch {
                        val ok = try {
                            when (activePickerTarget) {
                                is PickerTarget.Add ->
                                    actions.onAddItem(liveItem ?: activePickerTarget.opened, config)
                                is PickerTarget.Edit ->
                                    actions.onEditLine(activePickerTarget.line, activePickerTarget.edit, config)
                            }
                        } finally {
                            pickerSubmitting = false
                        }
                        if (ok) {
                            pickerTarget = null
                        }
                    }
                },
                onDismiss = {
                    if (!pickerSubmitting) {
                        pickerTarget = null
                        actions.onDismissNotice()
                    }
                },
            )
        }

        if (dialogsEnabled && activeConfirmCancel != null && session != null) {
            val titleText: String
            val confirmText: String
            val onConfirmAction: () -> Unit
            when (activeConfirmCancel.kind) {
                ConfirmCancelKind.ABANDON_TAKEAWAY -> {
                    val serviceNumber = session.serviceNumber
                    titleText = if (!serviceNumber.isNullOrBlank()) {
                        stringResource(R.string.sales_abandon_confirm_title, serviceNumber)
                    } else {
                        stringResource(R.string.sales_abandon_confirm_title_plain)
                    }
                    confirmText = stringResource(R.string.sales_action_abandon)
                    onConfirmAction = { actions.onAbandon(activeConfirmCancel.reason) }
                }

                ConfirmCancelKind.CLEAR_DRAFT -> {
                    titleText = stringResource(R.string.dine_in_clear_draft_title)
                    confirmText = stringResource(R.string.sales_action_abandon)
                    onConfirmAction = actions.onClearDraft
                }

                ConfirmCancelKind.ABANDON_TABLE -> {
                    if (session.tables.isNotEmpty()) {
                        titleText = stringResource(
                            R.string.dine_in_abandon_table_title,
                            sessionTableLabel(session),
                        )
                        confirmText = stringResource(R.string.dine_in_abandon_table)
                    } else {
                        val number = session.serviceNumber?.takeIf { it.isNotBlank() } ?: "—"
                        titleText = stringResource(R.string.dine_in_abandon_unassigned_title, number)
                        confirmText = stringResource(R.string.dine_in_abandon_session)
                    }
                    onConfirmAction = actions.onAbandonTable
                }
            }

            PosConfirmDialog(
                title = titleText,
                confirmText = confirmText,
                dismissText = stringResource(R.string.sales_abandon_keep),
                destructive = true,
                onDismiss = { confirmCancelRequest = null },
                onConfirm = {
                    confirmCancelRequest = null
                    onConfirmAction()
                },
                maxWidth = 420.dp,
            )
        }

        if (dialogsEnabled && activeChangeTablesSession != null) {
            val targetId = activeChangeTablesSession.id
            ChangeTablesDialog(
                session = activeChangeTablesSession,
                tables = state.tables,
                busy = dialogBusy || changeTablesBusy,
                errorRes = changeTablesErrorRes,
                requestIdResetKey = changeTablesResetKey,
                onSave = { tableIds, requestId ->
                    if (changeTablesBusy || dialogBusy || tableIds.isEmpty()) return@ChangeTablesDialog
                    changeTablesBusy = true
                    changeTablesErrorRes = null
                    scope.launch {
                        val result = try {
                            actions.onSetTables(targetId, tableIds, requestId)
                        } finally {
                            if (changeTablesSessionId == targetId) {
                                changeTablesBusy = false
                            }
                        }
                        if (changeTablesSessionId != targetId) return@launch
                        result.fold(
                            onSuccess = {
                                changeTablesSessionId = null
                                changeTablesErrorRes = null
                                changeTablesResetKey = 0
                            },
                            onFailure = { error ->
                                changeTablesErrorRes = messageRes(error)
                                if (error is PosApiException && error.statusCode == HTTP_CONFLICT) {
                                    changeTablesResetKey += 1
                                }
                            },
                        )
                    }
                },
                onDismiss = {
                    if (!changeTablesBusy) {
                        changeTablesSessionId = null
                        changeTablesErrorRes = null
                    }
                },
            )
        }

        if (dialogsEnabled && activeMergeSession != null) {
            val targetId = activeMergeSession.id
            MergeSessionDialog(
                source = activeMergeSession,
                activeSessions = state.sessions,
                busy = dialogBusy || mergeBusy,
                errorRes = mergeErrorRes,
                onConfirmMerge = { intoSessionId ->
                    if (mergeBusy || dialogBusy) return@MergeSessionDialog
                    mergeBusy = true
                    mergeErrorRes = null
                    scope.launch {
                        val result = try {
                            actions.onMergeInto(intoSessionId)
                        } finally {
                            if (mergeSessionId == targetId) {
                                mergeBusy = false
                            }
                        }
                        if (mergeSessionId != targetId) return@launch
                        result.fold(
                            onSuccess = {
                                mergeSessionId = null
                                mergeErrorRes = null
                            },
                            onFailure = { error ->
                                mergeErrorRes = messageRes(error)
                            },
                        )
                    }
                },
                onDismiss = {
                    if (!mergeBusy) {
                        mergeSessionId = null
                        mergeErrorRes = null
                    }
                },
            )
        }

        if (dialogsEnabled && activeWithdrawSession != null) {
            val targetId = activeWithdrawSession.id
            WithdrawRoundDialog(
                isPaid = withdrawRoundIsPaid(activeWithdrawSession),
                busy = dialogBusy || withdrawBusy,
                errorRes = withdrawErrorRes,
                onConfirm = { reason, note ->
                    if (withdrawBusy || dialogBusy) return@WithdrawRoundDialog
                    withdrawBusy = true
                    withdrawErrorRes = null
                    scope.launch {
                        val result = try {
                            actions.onWithdrawRound(reason, note)
                        } finally {
                            if (withdrawSessionId == targetId) {
                                withdrawBusy = false
                            }
                        }
                        if (withdrawSessionId != targetId) return@launch
                        result.fold(
                            onSuccess = {
                                withdrawSessionId = null
                                withdrawErrorRes = null
                            },
                            onFailure = { error ->
                                withdrawErrorRes = messageRes(error)
                            },
                        )
                    }
                },
                onDismiss = {
                    if (!withdrawBusy) {
                        withdrawSessionId = null
                        withdrawErrorRes = null
                    }
                },
            )
        }

        if (dialogsEnabled && activeCancelUnitTarget != null) {
            val targetSessionId = activeCancelUnitTarget.sessionId
            CancelUnitDialog(
                unit = activeCancelUnitTarget.unit,
                busy = dialogBusy || cancelUnitBusy,
                errorRes = cancelUnitErrorRes,
                onConfirm = { reason, note ->
                    if (cancelUnitBusy || dialogBusy) return@CancelUnitDialog
                    cancelUnitBusy = true
                    cancelUnitErrorRes = null
                    scope.launch {
                        val result = try {
                            actions.onCancelUnit(activeCancelUnitTarget.unit.id, reason, note)
                        } finally {
                            if (cancelUnitTarget?.sessionId == targetSessionId) {
                                cancelUnitBusy = false
                            }
                        }
                        if (cancelUnitTarget?.sessionId != targetSessionId) return@launch
                        result.fold(
                            onSuccess = {
                                cancelUnitTarget = null
                                cancelUnitErrorRes = null
                            },
                            onFailure = { error ->
                                cancelUnitErrorRes = messageRes(error)
                            },
                        )
                    }
                },
                onDismiss = {
                    if (!cancelUnitBusy) {
                        cancelUnitTarget = null
                        cancelUnitErrorRes = null
                    }
                },
            )
        }

        if (dialogsEnabled && showOpenTableIdle) {
            OpenTableDialog(
                initialTableId = "",
                tables = state.tables,
                busy = dialogBusy || openTableIdleBusy,
                errorRes = openTableIdleErrorRes,
                requestIdResetKey = openTableIdleResetKey,
                onConfirm = { selectedIds, requestId ->
                    if (openTableIdleBusy || dialogBusy || selectedIds.isEmpty()) return@OpenTableDialog
                    openTableIdleBusy = true
                    openTableIdleErrorRes = null
                    scope.launch {
                        val result = try {
                            actions.onOpenTable(selectedIds, requestId)
                        } finally {
                            if (openTableIdleOpen) {
                                openTableIdleBusy = false
                            }
                        }
                        if (!openTableIdleOpen) return@launch
                        result.fold(
                            onSuccess = {
                                openTableIdleOpen = false
                                openTableIdleErrorRes = null
                                openTableIdleResetKey = 0
                            },
                            onFailure = { error ->
                                openTableIdleErrorRes = messageRes(error)
                                if (error is PosApiException && error.statusCode == HTTP_CONFLICT) {
                                    openTableIdleResetKey += 1
                                }
                            },
                        )
                    }
                },
                onDismiss = {
                    if (!openTableIdleBusy) {
                        openTableIdleOpen = false
                        openTableIdleErrorRes = null
                    }
                },
            )
        }
    }
}

private fun findMenuItem(menu: List<MenuCategory>?, id: String): MenuItem? {
    if (menu == null) return null
    for (category in menu) {
        for (item in category.items) {
            if (item.id == id) return item
        }
    }
    return null
}
