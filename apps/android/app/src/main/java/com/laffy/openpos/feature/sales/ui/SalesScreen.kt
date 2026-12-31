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
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.feature.dinein.ui.CancelUnitDialog
import com.laffy.openpos.feature.dinein.ui.ChangeTablesDialog
import com.laffy.openpos.feature.dinein.ui.MergeSessionDialog
import com.laffy.openpos.feature.dinein.ui.WithdrawRoundDialog
import com.laffy.openpos.feature.discount.ManualDiscountOutcome
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.discount.ui.ManualDiscountDialog
import com.laffy.openpos.feature.discount.ui.ZeroDiscountConfirmDialog
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.session.SessionUiState
import com.laffy.openpos.feature.sales.session.ZeroConfirmKind
import com.laffy.openpos.feature.sales.rules.BillDiscountTarget
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.SessionPanelModel
import com.laffy.openpos.feature.sales.rules.compactOrderSummary
import com.laffy.openpos.feature.sales.rules.deriveSessionPanelModel
import com.laffy.openpos.feature.sales.rules.initialConfig
import com.laffy.openpos.feature.sales.rules.needsPicker
import com.laffy.openpos.feature.sales.rules.openDraftLine
import com.laffy.openpos.feature.sales.rules.resolveBillDiscountTarget
import com.laffy.openpos.feature.sales.rules.sessionTableLabel
import com.laffy.openpos.feature.sales.rules.takeawayAbandonReason
import com.laffy.openpos.feature.sales.rules.withdrawRoundIsPaid
import com.laffy.openpos.feature.tables.ui.OpenTableDialogHost
import com.laffy.openpos.ui.components.PosConfirmDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.layout.rememberCompactWidth
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch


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
    val onSetTables: suspend (sessionId: String, tableIds: List<String>) -> Result<ServiceSession> =
        { _, _ -> Result.failure(IllegalStateException("Not wired")) },
    val onOpenTable: suspend (tableIds: List<String>) -> Result<ServiceSession> =
        { Result.failure(IllegalStateException("Not wired")) },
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
    val onConfirmZero: () -> Unit = {},
    val onDismissZero: () -> Unit = {},
    val onShowNotice: (Int) -> Unit = {},
)

@Composable
fun SalesScreen(
    state: SaleState,
    sessionUiState: SessionUiState,
    actions: SalesActions,
    modifier: Modifier = Modifier,
    dialogsEnabled: Boolean = true,
) {
    val scope = rememberCoroutineScope()
    val currentSessionId = state.session?.id
    val latestSessionId by rememberUpdatedState(currentSessionId)
    val compact = rememberCompactWidth()

    var selectedCategoryId by remember { mutableStateOf<String?>(null) }
    var searchQuery by remember { mutableStateOf("") }
    var orderSheetOpen by rememberSaveable { mutableStateOf(false) }
    var dialogState by remember { mutableStateOf(SalesDialogState()) }
    var inlineDiscountBusy by remember { mutableStateOf(false) }

    LaunchedEffect(currentSessionId) {
        dialogState = dialogState.resetOnSessionChange(currentSessionId)
        orderSheetOpen = false
        inlineDiscountBusy = false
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
    val validDialog = dialogState.visibleDialog(session, currentSessionId, state.preferredMode)
    val activePickerTarget = (validDialog as? SalesDialog.Picker)?.target
    val activeZero = sessionUiState.zeroConfirm?.takeIf { it.kind != ZeroConfirmKind.CHECKOUT }
    val workspaceDialogOpen = dialogsEnabled && (validDialog != null || activeZero != null)
    val dialogBusy = state.busy
    val discountBusy = dialogBusy || dialogState.busy || inlineDiscountBusy
    val showInlineNotice = activePickerTarget == null
    val panelModel = remember(state, sessionUiState.sendError, discountBusy, showInlineNotice) {
        deriveSessionPanelModel(
            state = state,
            sendErrorRes = sessionUiState.sendError,
            discountBusy = discountBusy,
            showInlineNotice = showInlineNotice,
        )
    }
    val canPickFromMenu = state.canSell && when (val model = panelModel) {
        is SessionPanelModel.DineIn -> !model.showCannotOrderWarning
        is SessionPanelModel.Takeaway ->
            model.phase == PosPhase.NO_SESSION || model.phase == PosPhase.DRAFTING
    }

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

    fun <T> submitDialog(
        dialog: SalesDialog,
        request: suspend () -> Result<T>,
    ) {
        if (dialogState.busy || dialogBusy) return
        dialogState = dialogState.submitting(dialog)
        scope.launch {
            try {
                val result = request()
                if (dialogState.dialog != dialog) return@launch
                dialogState = if (result.isSuccess) {
                    SalesDialogState.Idle
                } else {
                    dialogState.failed(dialog, messageRes(result.exceptionOrNull()!!))
                }
            } catch (e: CancellationException) {
                dialogState = dialogState.cancelled(dialog)
                throw e
            } catch (e: Throwable) {
                dialogState = dialogState.cancelled(dialog)
                throw e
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
                    dialogState = dialogState.open(SalesDialog.Picker(PickerTarget.Add(item)))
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

    val panelActions = OrderPanelActions(
        onLineClick = { line ->
            if (canPickFromMenu) {
                actions.onDismissNotice()
                val liveItem = findMenuItem(state.menu, line.menuItemId)
                val opened = liveItem ?: MenuItem(
                    id = line.menuItemId,
                    name = line.name,
                    priceVnd = line.priceVnd,
                )
                dialogState = dialogState.open(
                    SalesDialog.Picker(
                        PickerTarget.Edit(
                            sessionId = currentSessionId,
                            line = line,
                            opened = opened,
                            edit = openDraftLine(opened, line),
                        ),
                    ),
                )
            }
        },
        onSetQuantity = actions.onSetQuantity,
        onRemoveLine = actions.onRemoveLine,
        onHold = actions.onHold,
        onAbandonClick = {
            currentSessionId?.let { id ->
                dialogState = dialogState.open(
                    SalesDialog.ConfirmCancel(
                        ConfirmCancelRequest(
                            sessionId = id,
                            kind = ConfirmCancelKind.ABANDON_TAKEAWAY,
                            reason = takeawayAbandonReason(state.phase),
                        ),
                    ),
                )
            }
        },
        onCheckout = actions.onCheckout,
        onSubmit = actions.onSubmit,
        onClose = actions.onClose,
        onDismissNotice = actions.onDismissNotice,
        onSelectMode = actions.onSelectMode,
        onSelectPaymentMethod = actions.onSelectPaymentMethod,
        onSelectTableClick = {
            if (state.session == null && state.preferredMode == ServiceMode.DINE_IN) {
                dialogState = dialogState.open(SalesDialog.OpenTableIdle)
            }
        },
        onNewOrder = actions.onHold,
        onChangeTablesClick = {
            currentSessionId?.let { id ->
                dialogState = dialogState.open(SalesDialog.ChangeTables(id))
            }
        },
        onMergeClick = {
            currentSessionId?.let { id ->
                dialogState = dialogState.open(SalesDialog.Merge(id))
            }
        },
        onClearDraftClick = {
            currentSessionId?.let { id ->
                dialogState = dialogState.open(
                    SalesDialog.ConfirmCancel(
                        ConfirmCancelRequest(sessionId = id, kind = ConfirmCancelKind.CLEAR_DRAFT),
                    ),
                )
            }
        },
        onSendToBar = actions.onSendToBar,
        onWithdrawRoundClick = {
            currentSessionId?.let { id ->
                dialogState = dialogState.open(SalesDialog.WithdrawRound(id))
            }
        },
        onCancelUnitClick = { unit ->
            currentSessionId?.let { id ->
                dialogState = dialogState.open(
                    SalesDialog.CancelUnit(CancelUnitTarget(sessionId = id, unit = unit)),
                )
            }
        },
        onAbandonTableClick = {
            currentSessionId?.let { id ->
                dialogState = dialogState.open(
                    SalesDialog.ConfirmCancel(
                        ConfirmCancelRequest(sessionId = id, kind = ConfirmCancelKind.ABANDON_TABLE),
                    ),
                )
            }
        },
        onBackToFloor = actions.onLeaveToFloor,
        onGoToShift = actions.onGoToShift,
        onEditOrderNoteClick = {
            if (!inlineDiscountBusy && !discountBusy && !dialogBusy) {
                currentSessionId?.let { id ->
                    dialogState = dialogState.open(SalesDialog.OrderNote(id))
                }
            }
        },
        onEditDraftItemDiscount = { line ->
            if (!inlineDiscountBusy && !discountBusy && !dialogBusy) {
                currentSessionId?.let { id ->
                    dialogState = dialogState.open(
                        SalesDialog.Discount(
                            DiscountDialogRequest(
                                sessionId = id,
                                target = ManualDiscountTarget.DraftItem(id, line.id),
                                current = line.manualDiscount,
                            ),
                        ),
                    )
                }
            }
        },
        onRemoveDraftItemDiscount = { line ->
            currentSessionId?.let { id ->
                removeInlineDiscount(ManualDiscountTarget.DraftItem(id, line.id))
            }
        },
        onEditCommittedItemDiscount = { committedItemId, current ->
            if (!inlineDiscountBusy && !discountBusy && !dialogBusy) {
                currentSessionId?.let { id ->
                    dialogState = dialogState.open(
                        SalesDialog.Discount(
                            DiscountDialogRequest(
                                sessionId = id,
                                target = ManualDiscountTarget.CommittedItem(id, committedItemId),
                                current = current,
                            ),
                        ),
                    )
                }
            }
        },
        onRemoveCommittedItemDiscount = { committedItemId ->
            currentSessionId?.let { id ->
                removeInlineDiscount(ManualDiscountTarget.CommittedItem(id, committedItemId))
            }
        },
        onEditBillDiscount = {
            if (!inlineDiscountBusy && !discountBusy && !dialogBusy) {
                when (val resolved = resolveBillDiscountTarget(session)) {
                    is BillDiscountTarget.CheckTarget -> currentSessionId?.let { id ->
                        dialogState = dialogState.open(
                            SalesDialog.Discount(
                                DiscountDialogRequest(
                                    sessionId = id,
                                    target = ManualDiscountTarget.CheckBill(id, resolved.checkId),
                                    current = resolved.current,
                                ),
                            ),
                        )
                    }

                    is BillDiscountTarget.DraftTarget -> {
                        dialogState = dialogState.open(
                            SalesDialog.Discount(
                                DiscountDialogRequest(
                                    sessionId = resolved.sessionId,
                                    target = ManualDiscountTarget.DraftBill(resolved.sessionId),
                                    current = resolved.current,
                                ),
                            ),
                        )
                    }

                    BillDiscountTarget.Locked, BillDiscountTarget.None -> Unit
                }
            }
        },
        onRemoveBillDiscount = {
            val target = when (val resolved = resolveBillDiscountTarget(session)) {
                is BillDiscountTarget.CheckTarget -> currentSessionId?.let { id ->
                    ManualDiscountTarget.CheckBill(id, resolved.checkId)
                }

                is BillDiscountTarget.DraftTarget -> ManualDiscountTarget.DraftBill(resolved.sessionId)
                BillDiscountTarget.Locked, BillDiscountTarget.None -> null
            }
            if (target != null) {
                removeInlineDiscount(target)
            }
        },
        onRemoveStrandedDraftDiscount = {
            currentSessionId?.let { id ->
                removeInlineDiscount(ManualDiscountTarget.DraftBill(id))
            }
        },
    )

    val orderPanelContent: @Composable (Modifier) -> Unit = { panelModifier ->
        OrderPanelContent(
            model = panelModel,
            actions = panelActions,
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

        if (dialogsEnabled && validDialog is SalesDialog.Picker) {
            val pickerDialog = validDialog
            val pickerTarget = pickerDialog.target
            val liveItem = findMenuItem(state.menu, pickerTarget.opened.id)
            ItemPickerDialog(
                opened = pickerTarget.opened,
                live = liveItem,
                edit = (pickerTarget as? PickerTarget.Edit)?.edit,
                enabled = canPickFromMenu && !dialogState.busy,
                submitting = dialogState.busy,
                errorMessageRes = state.notice,
                onConfirm = { config ->
                    if (dialogState.busy || !canPickFromMenu) return@ItemPickerDialog
                    dialogState = dialogState.submitting(pickerDialog)
                    scope.launch {
                        val ok = try {
                            when (pickerTarget) {
                                is PickerTarget.Add ->
                                    actions.onAddItem(liveItem ?: pickerTarget.opened, config)
                                is PickerTarget.Edit ->
                                    actions.onEditLine(pickerTarget.line, pickerTarget.edit, config)
                            }
                        } catch (e: CancellationException) {
                            dialogState = dialogState.cancelled(pickerDialog)
                            throw e
                        } catch (e: Throwable) {
                            dialogState = dialogState.cancelled(pickerDialog)
                            throw e
                        }
                        if (dialogState.dialog != pickerDialog) return@launch
                        dialogState = if (ok) {
                            SalesDialogState.Idle
                        } else {
                            dialogState.cancelled(pickerDialog)
                        }
                    }
                },
                onDismiss = {
                    if (!dialogState.busy) {
                        dialogState = dialogState.dismissed(pickerDialog)
                        actions.onDismissNotice()
                    }
                },
            )
        }

        if (dialogsEnabled && validDialog is SalesDialog.ConfirmCancel && session != null) {
            val dialog = validDialog
            val request = dialog.request
            val titleText: String
            val confirmText: String
            val onConfirmAction: () -> Unit
            when (request.kind) {
                ConfirmCancelKind.ABANDON_TAKEAWAY -> {
                    val serviceNumber = session.serviceNumber
                    titleText = if (!serviceNumber.isNullOrBlank()) {
                        stringResource(R.string.sales_abandon_confirm_title, serviceNumber)
                    } else {
                        stringResource(R.string.sales_abandon_confirm_title_plain)
                    }
                    confirmText = stringResource(R.string.sales_action_abandon)
                    onConfirmAction = { actions.onAbandon(request.reason) }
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
                onDismiss = { dialogState = dialogState.dismissed(dialog) },
                onConfirm = {
                    dialogState = dialogState.dismissed(dialog)
                    onConfirmAction()
                },
                maxWidth = 420.dp,
            )
        }

        if (dialogsEnabled && validDialog is SalesDialog.ChangeTables && session != null) {
            val dialog = validDialog
            val targetId = dialog.sessionId
            ChangeTablesDialog(
                session = session,
                tables = state.tables,
                busy = dialogBusy || dialogState.busy,
                errorRes = dialogState.errorRes,
                onSave = { tableIds ->
                    if (dialogState.busy || dialogBusy || tableIds.isEmpty()) return@ChangeTablesDialog
                    submitDialog(dialog) { actions.onSetTables(targetId, tableIds) }
                },
                onDismiss = {
                    if (!dialogState.busy) {
                        dialogState = dialogState.dismissed(dialog)
                    }
                },
            )
        }

        if (dialogsEnabled && validDialog is SalesDialog.Merge && session != null) {
            val dialog = validDialog
            MergeSessionDialog(
                source = session,
                activeSessions = state.sessions,
                busy = dialogBusy || dialogState.busy,
                errorRes = dialogState.errorRes,
                onConfirmMerge = { intoSessionId ->
                    submitDialog(dialog) { actions.onMergeInto(intoSessionId) }
                },
                onDismiss = {
                    if (!dialogState.busy) {
                        dialogState = dialogState.dismissed(dialog)
                    }
                },
            )
        }

        if (dialogsEnabled && validDialog is SalesDialog.WithdrawRound && session != null) {
            val dialog = validDialog
            WithdrawRoundDialog(
                isPaid = withdrawRoundIsPaid(session),
                busy = dialogBusy || dialogState.busy,
                errorRes = dialogState.errorRes,
                onConfirm = { reason, note ->
                    submitDialog(dialog) { actions.onWithdrawRound(reason, note) }
                },
                onDismiss = {
                    if (!dialogState.busy) {
                        dialogState = dialogState.dismissed(dialog)
                    }
                },
            )
        }

        if (dialogsEnabled && validDialog is SalesDialog.CancelUnit && session != null) {
            val dialog = validDialog
            val target = dialog.target
            CancelUnitDialog(
                unit = target.unit,
                busy = dialogBusy || dialogState.busy,
                errorRes = dialogState.errorRes,
                onConfirm = { reason, note ->
                    submitDialog(dialog) { actions.onCancelUnit(target.unit.id, reason, note) }
                },
                onDismiss = {
                    if (!dialogState.busy) {
                        dialogState = dialogState.dismissed(dialog)
                    }
                },
            )
        }

        if (dialogsEnabled && validDialog == SalesDialog.OpenTableIdle) {
            OpenTableDialogHost(
                initialTableId = "",
                tables = state.tables,
                externalBusy = dialogBusy,
                onOpenTable = actions.onOpenTable,
                onSuccess = { dialogState = dialogState.succeeded(SalesDialog.OpenTableIdle) },
                onDismiss = { dialogState = dialogState.dismissed(SalesDialog.OpenTableIdle) },
            )
        }

        if (dialogsEnabled && validDialog is SalesDialog.Discount && session != null) {
            val dialog = validDialog
            val request = dialog.request
            key(request) {
                ManualDiscountDialog(
                    scope = request.target.scope,
                    current = request.current,
                    busy = dialogState.busy || dialogBusy,
                    errorRes = dialogState.errorRes,
                    onSubmit = { kind, value, reason ->
                        if (dialogState.busy || dialogBusy) return@ManualDiscountDialog
                        dialogState = dialogState.submitting(dialog)
                        scope.launch {
                            val outcome = try {
                                actions.onApplyManualDiscount(request.target, kind, value, reason)
                            } catch (e: CancellationException) {
                                dialogState = dialogState.cancelled(dialog)
                                throw e
                            } catch (e: Throwable) {
                                dialogState = dialogState.cancelled(dialog)
                                throw e
                            }
                            if (dialogState.dialog != dialog) return@launch
                            dialogState = when (outcome) {
                                ManualDiscountOutcome.Applied,
                                is ManualDiscountOutcome.NeedsZeroConfirm,
                                -> SalesDialogState.Idle
                                is ManualDiscountOutcome.Failed ->
                                    dialogState.failed(dialog, outcome.errorRes)
                            }
                        }
                    },
                    onRemove = {
                        submitDialog(dialog) { actions.onRemoveManualDiscount(request.target) }
                    },
                    onDismiss = {
                        if (!dialogState.busy && !dialogBusy) {
                            dialogState = dialogState.dismissed(dialog)
                        }
                    },
                )
            }
        }

        if (dialogsEnabled && validDialog is SalesDialog.OrderNote && session != null) {
            val dialog = validDialog
            key(dialog.sessionId) {
                OrderNoteDialog(
                    initialNote = session.orderNote.orEmpty(),
                    busy = dialogState.busy,
                    errorRes = dialogState.errorRes,
                    onSave = { note ->
                        submitDialog(dialog) { actions.onSaveOrderNote(note) }
                    },
                    onDismiss = {
                        if (!dialogState.busy) {
                            dialogState = dialogState.dismissed(dialog)
                        }
                    },
                )
            }
        }

        if (dialogsEnabled && activeZero != null) {
            ZeroDiscountConfirmDialog(
                discountAmountVnd = activeZero.amountVnd,
                busy = state.busy,
                errorRes = sessionUiState.zeroConfirmErrorRes,
                onConfirm = actions.onConfirmZero,
                onDismiss = actions.onDismissZero,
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
