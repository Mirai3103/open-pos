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
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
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
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.feature.dinein.DineInUiState
import com.laffy.openpos.feature.dinein.ui.CancelUnitDialog
import com.laffy.openpos.feature.dinein.ui.ChangeTablesDialog
import com.laffy.openpos.feature.dinein.ui.MergeSessionDialog
import com.laffy.openpos.feature.dinein.ui.WithdrawRoundDialog
import com.laffy.openpos.feature.discount.ManualDiscountOutcome
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.discount.ManualDiscountUiState
import com.laffy.openpos.feature.discount.ui.ManualDiscountDialog
import com.laffy.openpos.feature.discount.ui.ZeroDiscountConfirmDialog
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.rules.BillDiscountTarget
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.compactOrderSummary
import com.laffy.openpos.feature.sales.rules.deriveDineInStatus
import com.laffy.openpos.feature.sales.rules.initialConfig
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.needsPicker
import com.laffy.openpos.feature.sales.rules.openDraftLine
import com.laffy.openpos.feature.sales.rules.resolveBillDiscountTarget
import com.laffy.openpos.feature.sales.rules.sessionTableLabel
import com.laffy.openpos.feature.sales.rules.takeawayAbandonReason
import com.laffy.openpos.feature.sales.rules.withdrawRoundIsPaid
import com.laffy.openpos.feature.tables.ui.OpenTableDialog
import com.laffy.openpos.ui.components.PosConfirmDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.layout.rememberCompactWidth
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch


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
    val onSaveOrderNote: suspend (String) -> Result<ServiceSession> =
        { Result.failure(IllegalStateException("Not wired")) },
    val onApplyManualDiscount: suspend (
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ) -> ManualDiscountOutcome = { _, _, _, _ -> ManualDiscountOutcome.Failed(R.string.error_generic) },
    val onRemoveManualDiscount: suspend (ManualDiscountTarget) -> Result<ServiceSession> =
        { Result.failure(IllegalStateException("Not wired")) },
    val onConfirmZeroManualDiscount: () -> Unit = {},
    val onDismissZeroManualDiscount: () -> Unit = {},
    val onConfirmZeroSend: () -> Unit = {},
    val onDismissZeroSend: () -> Unit = {},
    val onShowNotice: (Int) -> Unit = {},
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

private data class DiscountDialogRequest(
    val sessionId: String,
    val target: ManualDiscountTarget,
    val current: ManualDiscount?,
)

@Composable
fun SalesScreen(
    state: SaleState,
    dineInState: DineInUiState,
    actions: SalesActions,
    modifier: Modifier = Modifier,
    dialogsEnabled: Boolean = true,
    manualDiscountState: ManualDiscountUiState = ManualDiscountUiState(),
) {
    val scope = rememberCoroutineScope()
    val currentSessionId = state.session?.id
    val latestSessionId by rememberUpdatedState(currentSessionId)
    val dineInStatus = remember(state.session) { deriveDineInStatus(state.session) }
    val sessionIsDineIn = isDineIn(state.session)
    val compact = rememberCompactWidth()

    var selectedCategoryId by remember { mutableStateOf<String?>(null) }
    var searchQuery by remember { mutableStateOf("") }
    var orderSheetOpen by rememberSaveable { mutableStateOf(false) }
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

    var discountDialogRequest by remember { mutableStateOf<DiscountDialogRequest?>(null) }
    var discountDialogErrorRes by remember { mutableStateOf<Int?>(null) }
    var discountDialogBusy by remember { mutableStateOf(false) }
    var inlineDiscountBusy by remember { mutableStateOf(false) }

    var orderNoteDialogSessionId by remember { mutableStateOf<String?>(null) }
    var orderNoteErrorRes by remember { mutableStateOf<Int?>(null) }
    var orderNoteBusy by remember { mutableStateOf(false) }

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
        discountDialogRequest = null
        discountDialogErrorRes = null
        discountDialogBusy = false
        inlineDiscountBusy = false
        orderNoteDialogSessionId = null
        orderNoteErrorRes = null
        orderNoteBusy = false
        orderSheetOpen = false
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
        !manualDiscountState.mutating &&
        if (sessionIsDineIn) {
            dineInStatus.canOrder
        } else {
            state.phase == PosPhase.NO_SESSION || state.phase == PosPhase.DRAFTING
        }

    val quantitiesByItemId = remember(state.session?.draft?.state, state.session?.draft?.items) {
        val counts = HashMap<String, Int>()
        val draft = state.session?.draft
        if (draft?.state == WireStates.EDITABLE) {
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
    val activeDiscountRequest = discountDialogRequest?.takeIf {
        session != null && it.sessionId == currentSessionId
    }
    val activeOrderNoteSession = session?.takeIf { orderNoteDialogSessionId == currentSessionId }
    val activeZeroManualDiscount = manualDiscountState.pendingZeroConfirm?.takeIf {
        session != null && it.target.sessionId == currentSessionId
    }
    val activeZeroSendVnd = dineInState.pendingZeroConfirmVnd

    val workspaceDialogOpen = dialogsEnabled && (
        activePickerTarget != null ||
            activeConfirmCancel != null ||
            activeChangeTablesSession != null ||
            activeMergeSession != null ||
            activeWithdrawSession != null ||
            activeCancelUnitTarget != null ||
            showOpenTableIdle ||
            activeDiscountRequest != null ||
            activeOrderNoteSession != null ||
            activeZeroManualDiscount != null ||
            activeZeroSendVnd != null
        )
    val dialogBusy = state.busy || dineInState.sending || dineInState.mutating || manualDiscountState.mutating
    val discountBusy = manualDiscountState.mutating || discountDialogBusy || inlineDiscountBusy || orderNoteBusy

    fun removeInlineDiscount(target: ManualDiscountTarget) {
        if (inlineDiscountBusy || discountBusy || dialogBusy) return
        inlineDiscountBusy = true
        scope.launch {
            try {
                actions.onRemoveManualDiscount(target).onFailure { err ->
                    if (latestSessionId == target.sessionId) {
                        actions.onShowNotice(messageRes(err))
                    }
                }
            } finally {
                if (latestSessionId == target.sessionId) {
                    inlineDiscountBusy = false
                }
            }
        }
    }

    val menuPaneContent: @Composable (Modifier) -> Unit = { menuModifier ->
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
            modifier = menuModifier,
        )
    }

    val orderPanelContent: @Composable (Modifier) -> Unit = { panelModifier ->
        OrderPanelContent(
            state = state,
            showInlineNotice = activePickerTarget == null,
            onLineClick = { line ->
                if (!canPickFromMenu) return@OrderPanelContent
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
            onEditOrderNoteClick = {
                if (inlineDiscountBusy || discountBusy || dialogBusy) return@OrderPanelContent
                currentSessionId?.let { id ->
                    orderNoteErrorRes = null
                    orderNoteDialogSessionId = id
                }
            },
            onEditDraftItemDiscount = { line ->
                if (inlineDiscountBusy || discountBusy || dialogBusy) return@OrderPanelContent
                currentSessionId?.let { id ->
                    discountDialogErrorRes = null
                    discountDialogRequest = DiscountDialogRequest(
                        sessionId = id,
                        target = ManualDiscountTarget.DraftItem(id, line.id),
                        current = line.manualDiscount,
                    )
                }
            },
            onRemoveDraftItemDiscount = { line ->
                currentSessionId?.let { id ->
                    removeInlineDiscount(ManualDiscountTarget.DraftItem(id, line.id))
                }
            },
            onEditCommittedItemDiscount = { committedItemId, current ->
                if (inlineDiscountBusy || discountBusy || dialogBusy) return@OrderPanelContent
                currentSessionId?.let { id ->
                    discountDialogErrorRes = null
                    discountDialogRequest = DiscountDialogRequest(
                        sessionId = id,
                        target = ManualDiscountTarget.CommittedItem(id, committedItemId),
                        current = current,
                    )
                }
            },
            onRemoveCommittedItemDiscount = { committedItemId ->
                currentSessionId?.let { id ->
                    removeInlineDiscount(ManualDiscountTarget.CommittedItem(id, committedItemId))
                }
            },
            onEditBillDiscount = {
                if (inlineDiscountBusy || discountBusy || dialogBusy) return@OrderPanelContent
                when (val resolved = resolveBillDiscountTarget(session)) {
                    is BillDiscountTarget.CheckTarget -> currentSessionId?.let { id ->
                        discountDialogErrorRes = null
                        discountDialogRequest = DiscountDialogRequest(
                            sessionId = id,
                            target = ManualDiscountTarget.CheckBill(id, resolved.checkId),
                            current = resolved.current,
                        )
                    }

                    is BillDiscountTarget.DraftTarget -> {
                        discountDialogErrorRes = null
                        discountDialogRequest = DiscountDialogRequest(
                            sessionId = resolved.sessionId,
                            target = ManualDiscountTarget.DraftBill(resolved.sessionId),
                            current = resolved.current,
                        )
                    }

                    BillDiscountTarget.Locked, BillDiscountTarget.None -> Unit
                }
            },
            onRemoveBillDiscount = {
                val target = when (val resolved = resolveBillDiscountTarget(session)) {
                    is BillDiscountTarget.CheckTarget -> currentSessionId?.let { id ->
                        ManualDiscountTarget.CheckBill(id, resolved.checkId)
                    }

                    is BillDiscountTarget.DraftTarget -> ManualDiscountTarget.DraftBill(resolved.sessionId)
                    BillDiscountTarget.Locked, BillDiscountTarget.None -> null
                } ?: return@OrderPanelContent
                removeInlineDiscount(target)
            },
            onRemoveStrandedDraftDiscount = {
                currentSessionId?.let { id ->
                    removeInlineDiscount(ManualDiscountTarget.DraftBill(id))
                }
            },
            discountBusy = discountBusy,
            modifier = panelModifier,
        )
    }

    Box(modifier = modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .then(
                    if (workspaceDialogOpen || (compact && orderSheetOpen)) {
                        Modifier.clearAndSetSemantics {}
                    } else {
                        Modifier
                    },
                ),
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

            if (compact) {
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    menuPaneContent(
                        Modifier
                            .weight(1f)
                            .fillMaxWidth(),
                    )
                    CompactOrderBar(
                        summary = compactOrderSummary(state),
                        onOpenOrder = { orderSheetOpen = true },
                    )
                }
            } else {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    menuPaneContent(
                        Modifier
                            .weight(1f)
                            .fillMaxSize(),
                    )
                    OrderPanelPane {
                        orderPanelContent(Modifier.fillMaxSize())
                    }
                }
            }
        }

        if (compact && orderSheetOpen) {
            OrderSheet(
                onClose = { orderSheetOpen = false },
                content = { orderPanelContent(Modifier.fillMaxSize()) },
                modifier = if (workspaceDialogOpen) Modifier.clearAndSetSemantics {} else Modifier,
            )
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
                    confirmText = stringResource(R.string.dine_in_clear_draft_action)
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

        if (dialogsEnabled && activeDiscountRequest != null) {
            val req = activeDiscountRequest
            key(req) {
                ManualDiscountDialog(
                    scope = req.target.scope,
                    current = req.current,
                    busy = discountDialogBusy || manualDiscountState.mutating,
                    errorRes = discountDialogErrorRes,
                    onSubmit = { kind, value, reason ->
                        if (discountDialogBusy || dialogBusy) return@ManualDiscountDialog
                        discountDialogBusy = true
                        discountDialogErrorRes = null
                        scope.launch {
                            val outcome = try {
                                actions.onApplyManualDiscount(req.target, kind, value, reason)
                            } finally {
                                if (discountDialogRequest == req) {
                                    discountDialogBusy = false
                                }
                            }
                            if (discountDialogRequest != req) return@launch
                            when (outcome) {
                                ManualDiscountOutcome.Applied,
                                is ManualDiscountOutcome.NeedsZeroConfirm,
                                -> {
                                    discountDialogRequest = null
                                    discountDialogErrorRes = null
                                }

                                is ManualDiscountOutcome.Failed -> {
                                    discountDialogErrorRes = outcome.errorRes
                                }
                            }
                        }
                    },
                    onRemove = {
                        if (discountDialogBusy || dialogBusy) return@ManualDiscountDialog
                        discountDialogBusy = true
                        discountDialogErrorRes = null
                        scope.launch {
                            val result = try {
                                actions.onRemoveManualDiscount(req.target)
                            } finally {
                                if (discountDialogRequest == req) {
                                    discountDialogBusy = false
                                }
                            }
                            if (discountDialogRequest != req) return@launch
                            result.fold(
                                onSuccess = {
                                    discountDialogRequest = null
                                    discountDialogErrorRes = null
                                },
                                onFailure = { error ->
                                    discountDialogErrorRes = messageRes(error)
                                },
                            )
                        }
                    },
                    onDismiss = {
                        if (!discountDialogBusy && !manualDiscountState.mutating) {
                            discountDialogRequest = null
                            discountDialogErrorRes = null
                        }
                    },
                )
            }
        }

        if (dialogsEnabled && activeOrderNoteSession != null) {
            val targetSessionId = activeOrderNoteSession.id
            key(targetSessionId) {
                OrderNoteDialog(
                    initialNote = activeOrderNoteSession.orderNote.orEmpty(),
                    busy = orderNoteBusy,
                    errorRes = orderNoteErrorRes,
                    onSave = { note ->
                        if (orderNoteBusy || dialogBusy) return@OrderNoteDialog
                        orderNoteBusy = true
                        orderNoteErrorRes = null
                        scope.launch {
                            val result = try {
                                actions.onSaveOrderNote(note)
                            } finally {
                                if (orderNoteDialogSessionId == targetSessionId) {
                                    orderNoteBusy = false
                                }
                            }
                            if (orderNoteDialogSessionId != targetSessionId) return@launch
                            result.fold(
                                onSuccess = {
                                    orderNoteDialogSessionId = null
                                    orderNoteErrorRes = null
                                },
                                onFailure = { error ->
                                    orderNoteErrorRes = messageRes(error)
                                },
                            )
                        }
                    },
                    onDismiss = {
                        if (!orderNoteBusy) {
                            orderNoteDialogSessionId = null
                            orderNoteErrorRes = null
                        }
                    },
                )
            }
        }

        if (dialogsEnabled && activeZeroManualDiscount != null) {
            ZeroDiscountConfirmDialog(
                discountAmountVnd = activeZeroManualDiscount.discountAmountVnd,
                busy = manualDiscountState.mutating,
                errorRes = manualDiscountState.zeroConfirmErrorRes,
                onConfirm = actions.onConfirmZeroManualDiscount,
                onDismiss = actions.onDismissZeroManualDiscount,
            )
        } else if (dialogsEnabled && activeZeroSendVnd != null) {
            ZeroDiscountConfirmDialog(
                discountAmountVnd = activeZeroSendVnd,
                busy = dineInState.sending,
                errorRes = null,
                onConfirm = actions.onConfirmZeroSend,
                onDismiss = actions.onDismissZeroSend,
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
