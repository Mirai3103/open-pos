package com.laffy.openpos.feature.sales.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Discount
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.EstimateItem
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.feature.dinein.DineInUiState
import com.laffy.openpos.feature.dinein.ui.DineInPanel
import com.laffy.openpos.feature.dinein.ui.ServiceModeSwitch
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.rules.BillDiscountTarget
import com.laffy.openpos.feature.sales.rules.DiscountDisplayLine
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.amountDue
import com.laffy.openpos.feature.sales.rules.canAbandon
import com.laffy.openpos.feature.sales.rules.canSwitchMode
import com.laffy.openpos.feature.sales.rules.draftSubtotal
import com.laffy.openpos.feature.sales.rules.formatManualDiscountSummary
import com.laffy.openpos.feature.sales.rules.hasMultipleOpenChecks
import com.laffy.openpos.feature.sales.rules.holdsMoneyWithoutOrder
import com.laffy.openpos.feature.sales.rules.isCheckDiscountsLocked
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.isEstimateFreshForLine
import com.laffy.openpos.feature.sales.rules.isPostPaymentPhase
import com.laffy.openpos.feature.sales.rules.itemDiscountVnd
import com.laffy.openpos.feature.sales.rules.itemDiscounts
import com.laffy.openpos.feature.sales.rules.latestOpenCheck
import com.laffy.openpos.feature.sales.rules.lineWarning
import com.laffy.openpos.feature.sales.rules.listLiveChecks
import com.laffy.openpos.feature.sales.rules.preparationProgress
import com.laffy.openpos.feature.sales.rules.resolveBillDiscountTarget
import com.laffy.openpos.feature.sales.rules.strandedDraftDiscount
import com.laffy.openpos.feature.sales.rules.summaryDeductions
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosQuantityStepper
import com.laffy.openpos.ui.components.PosSummaryRow
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoHeadlineSmall
import com.laffy.openpos.ui.theme.monoLabelSmall
import com.laffy.openpos.ui.theme.monoTitleSmall

val ORDER_PANEL_WIDTH = 372.dp
private const val CHECK_OPEN = "OPEN"

@Composable
fun OrderPanel(
    state: SaleState,
    showInlineNotice: Boolean,
    onLineClick: (DraftItem) -> Unit,
    onSetQuantity: (DraftItem, Int) -> Unit,
    onRemoveLine: (DraftItem) -> Unit,
    onHold: () -> Unit,
    onAbandonClick: () -> Unit,
    onCheckout: () -> Unit,
    onSubmit: () -> Unit,
    onClose: () -> Unit,
    onDismissNotice: () -> Unit,
    modifier: Modifier = Modifier,
    dineInState: DineInUiState = DineInUiState(),
    onSelectMode: (ServiceMode) -> Unit = {},
    onSelectPaymentMethod: (PaymentMethod) -> Unit = {},
    onSelectTableClick: () -> Unit = {},
    onNewOrder: () -> Unit = onHold,
    onChangeTablesClick: () -> Unit = {},
    onMergeClick: () -> Unit = {},
    onClearDraftClick: () -> Unit = {},
    onSendToBar: () -> Unit = {},
    onWithdrawRoundClick: () -> Unit = {},
    onCancelUnitClick: (PreparationUnit) -> Unit = {},
    onAbandonTableClick: () -> Unit = onAbandonClick,
    onBackToFloor: () -> Unit = {},
    onGoToShift: () -> Unit = {},
    onEditOrderNoteClick: () -> Unit = {},
    onEditDraftItemDiscount: (DraftItem) -> Unit = {},
    onRemoveDraftItemDiscount: (DraftItem) -> Unit = {},
    onEditCommittedItemDiscount: (committedItemId: String, current: ManualDiscount?) -> Unit = { _, _ -> },
    onRemoveCommittedItemDiscount: (committedItemId: String) -> Unit = {},
    onEditBillDiscount: () -> Unit = {},
    onRemoveBillDiscount: () -> Unit = {},
    onRemoveStrandedDraftDiscount: () -> Unit = {},
    discountBusy: Boolean = false,
) {
    val session = state.session
    Row(modifier = modifier.width(ORDER_PANEL_WIDTH).fillMaxHeight()) {
        VerticalDivider()
        Surface(
            color = MaterialTheme.colorScheme.surfaceContainerLowest,
            modifier = Modifier.weight(1f).fillMaxHeight(),
        ) {
            if (session != null && isDineIn(session)) {
                DineInPanel(
                    state = state,
                    session = session,
                    dineInState = dineInState,
                    showInlineNotice = showInlineNotice,
                    onSelectMode = onSelectMode,
                    onNewOrder = onNewOrder,
                    onChangeTablesClick = onChangeTablesClick,
                    onMergeClick = onMergeClick,
                    onLineClick = onLineClick,
                    onSetQuantity = onSetQuantity,
                    onRemoveLine = onRemoveLine,
                    onClearDraftClick = onClearDraftClick,
                    onSendToBar = onSendToBar,
                    onWithdrawRoundClick = onWithdrawRoundClick,
                    onCancelUnitClick = onCancelUnitClick,
                    onCheckout = onCheckout,
                    onClose = onClose,
                    onAbandonTableClick = onAbandonTableClick,
                    onBackToFloor = onBackToFloor,
                    onDismissNotice = onDismissNotice,
                    onGoToShift = onGoToShift,
                    onEditOrderNoteClick = onEditOrderNoteClick,
                    onEditDraftItemDiscount = onEditDraftItemDiscount,
                    onRemoveDraftItemDiscount = onRemoveDraftItemDiscount,
                    onEditCommittedItemDiscount = onEditCommittedItemDiscount,
                    onRemoveCommittedItemDiscount = onRemoveCommittedItemDiscount,
                    onEditBillDiscount = onEditBillDiscount,
                    onRemoveBillDiscount = onRemoveBillDiscount,
                    onRemoveStrandedDraftDiscount = onRemoveStrandedDraftDiscount,
                    discountBusy = discountBusy,
                )
            } else {
                TakeawayOrderPanelContent(
                    state = state,
                    showInlineNotice = showInlineNotice,
                    onSelectMode = onSelectMode,
                    onSelectPaymentMethod = onSelectPaymentMethod,
                    onSelectTableClick = onSelectTableClick,
                    onLineClick = onLineClick,
                    onSetQuantity = onSetQuantity,
                    onRemoveLine = onRemoveLine,
                    onHold = onHold,
                    onAbandonClick = onAbandonClick,
                    onCheckout = onCheckout,
                    onSubmit = onSubmit,
                    onClose = onClose,
                    onDismissNotice = onDismissNotice,
                    onGoToShift = onGoToShift,
                    onEditOrderNoteClick = onEditOrderNoteClick,
                    onEditDraftItemDiscount = onEditDraftItemDiscount,
                    onRemoveDraftItemDiscount = onRemoveDraftItemDiscount,
                    onEditCommittedItemDiscount = onEditCommittedItemDiscount,
                    onRemoveCommittedItemDiscount = onRemoveCommittedItemDiscount,
                    onEditBillDiscount = onEditBillDiscount,
                    onRemoveBillDiscount = onRemoveBillDiscount,
                    onRemoveStrandedDraftDiscount = onRemoveStrandedDraftDiscount,
                    discountBusy = discountBusy,
                )
            }
        }
    }
}

@Composable
private fun TakeawayOrderPanelContent(
    state: SaleState,
    showInlineNotice: Boolean,
    onSelectMode: (ServiceMode) -> Unit,
    onSelectPaymentMethod: (PaymentMethod) -> Unit,
    onSelectTableClick: () -> Unit,
    onLineClick: (DraftItem) -> Unit,
    onSetQuantity: (DraftItem, Int) -> Unit,
    onRemoveLine: (DraftItem) -> Unit,
    onHold: () -> Unit,
    onAbandonClick: () -> Unit,
    onCheckout: () -> Unit,
    onSubmit: () -> Unit,
    onClose: () -> Unit,
    onDismissNotice: () -> Unit,
    onGoToShift: () -> Unit,
    onEditOrderNoteClick: () -> Unit,
    onEditDraftItemDiscount: (DraftItem) -> Unit,
    onRemoveDraftItemDiscount: (DraftItem) -> Unit,
    onEditCommittedItemDiscount: (committedItemId: String, current: ManualDiscount?) -> Unit,
    onRemoveCommittedItemDiscount: (committedItemId: String) -> Unit,
    onEditBillDiscount: () -> Unit,
    onRemoveBillDiscount: () -> Unit,
    onRemoveStrandedDraftDiscount: () -> Unit,
    discountBusy: Boolean,
) {
    val session = state.session
    val phase = state.phase
    val draftItems = if (phase == PosPhase.DRAFTING) session?.draft?.items.orEmpty() else emptyList()
    val draftEstimate = if (phase == PosPhase.DRAFTING) session?.draft?.estimate else null
    val estimateByLineId = draftEstimate?.items.orEmpty().associateBy { it.draftItemId }
    val draftDiscounts = if (phase == PosPhase.DRAFTING) {
        draftEstimate?.discounts.orEmpty().filter { it.amountVnd > 0L }
    } else {
        emptyList()
    }
    val liveChecks = listLiveChecks(session)
    val allocationEntries = if (phase != PosPhase.DRAFTING && phase != PosPhase.NO_SESSION) {
        liveChecks.flatMap { check ->
            check.allocations.filter { !it.withdrawn }.map { check to it }
        }
    } else {
        emptyList()
    }
    val totalItemCount = when (phase) {
        PosPhase.DRAFTING -> draftItems.sumOf { maxOf(1, it.quantity) }
        PosPhase.NO_SESSION -> 0
        else -> allocationEntries.sumOf { (_, alloc) -> maxOf(1, alloc.allocatedQuantity ?: 1) }
    }
    val hasWarningLine = draftItems.any { lineWarning(it) != null }
    val blockedRefund = holdsMoneyWithoutOrder(session)
    val showAbandon = canAbandon(session) || blockedRefund
    val effectiveBusy = state.busy || discountBusy
    val canAct = state.canSell && !discountBusy
    val abandonEnabled = state.connected && !effectiveBusy && !blockedRefund
    val modeLocked = !canSwitchMode(session)
    val showSelectTableButton = session == null && state.preferredMode == ServiceMode.DINE_IN
    val orderTitle = when {
        showSelectTableButton -> stringResource(R.string.dine_in_no_table)
        session == null -> stringResource(R.string.sales_order_takeaway)
        !session.serviceNumber.isNullOrBlank() -> stringResource(R.string.sales_order_number, session.serviceNumber)
        else -> stringResource(R.string.sales_order_takeaway)
    }
    val multipleOpenChecks = hasMultipleOpenChecks(session)

    Column(modifier = Modifier.fillMaxHeight()) {
        ServiceModeSwitch(
            mode = state.activeMode,
            locked = modeLocked,
            enabled = state.connected && !effectiveBusy,
            onSelectMode = onSelectMode,
            trailing = if (showAbandon) {
                {
                    CompactTextAction(
                        text = stringResource(R.string.sales_action_abandon),
                        onClick = onAbandonClick,
                        enabled = abandonEnabled,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            } else {
                null
            },
            modifier = Modifier.padding(
                start = PosSpacing.md,
                end = PosSpacing.sm,
                top = PosSpacing.sm,
                bottom = PosSpacing.xs,
            ),
        )

        // Header
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(
                    start = PosSpacing.md,
                    end = PosSpacing.xs,
                    top = 2.dp,
                    bottom = 4.dp,
                ),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = orderTitle,
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (totalItemCount > 0) {
                    Text(
                        text = stringResource(R.string.sales_order_item_count, totalItemCount),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
            }
            if (showSelectTableButton) {
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier
                        .clip(MaterialTheme.shapes.small)
                        .clickable(
                            enabled = !effectiveBusy,
                            role = Role.Button,
                            onClick = onSelectTableClick,
                        ),
                ) {
                    Text(
                        text = stringResource(R.string.dine_in_select_table),
                        style = MaterialTheme.typography.labelLarge,
                        color = if (!effectiveBusy) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            PosTheme.state.disabledContent
                        },
                        maxLines = 1,
                        modifier = Modifier.padding(horizontal = PosSpacing.md, vertical = 6.dp),
                    )
                }
            } else if (session != null && session.orderNote.isNullOrBlank()) {
                CompactTextAction(
                    text = stringResource(R.string.order_note_add),
                    onClick = onEditOrderNoteClick,
                    enabled = canAct,
                )
            }
        }

        HorizontalDivider()

        val showEmptyDraft = phase == PosPhase.DRAFTING && draftItems.isEmpty()

        // Shift-closed or shift-closing banner when a session is still visible
        // (EmptyOrderState renders the banner for empty drafts so it is never duplicated)
        if ((state.shiftClosing || state.shiftOpen == false) && session != null && !showEmptyDraft) {
            ShiftStatusActionBanner(
                shiftClosing = state.shiftClosing,
                onGoToShift = onGoToShift,
                fullBleed = true,
            )
        }

        // Refund-first hint when a takeaway session holds money without an order
        if (blockedRefund) {
            PosNoticeBanner(
                text = stringResource(R.string.dine_in_refund_first_hint),
                tone = PosNoticeTone.Warning,
                fullBleed = true,
                showWarningIcon = true,
            )
        }

        // Inline command notice (hidden while the picker dialog shows it)
        if (showInlineNotice && state.notice != null) {
            PosNoticeBanner(
                text = stringResource(state.notice),
                tone = PosNoticeTone.Error,
                fullBleed = true,
                onDismiss = onDismissNotice,
                dismissContentDescription = stringResource(R.string.sales_dismiss_notice),
            )
        }

        // Scrolling body — ALWAYS weight(1f) so the footer stays visible
        LazyColumn(
            contentPadding = PaddingValues(vertical = PosSpacing.xs),
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
        ) {
            if (session != null && !session.orderNote.isNullOrBlank()) {
                item(key = "order-note") {
                    OrderNoteRow(
                        note = session.orderNote,
                        enabled = canAct,
                        onEditClick = onEditOrderNoteClick,
                    )
                }
            }

            when (phase) {
                PosPhase.NO_SESSION -> {
                    item(key = "no-session") {
                        EmptyOrderState(
                            mode = state.activeMode,
                            shiftOpen = state.shiftOpen,
                            shiftClosing = state.shiftClosing,
                            onGoToShift = onGoToShift,
                        )
                    }
                }

                PosPhase.DRAFTING -> {
                    if (draftItems.isEmpty()) {
                        item(key = "empty-draft") {
                            EmptyOrderState(
                                mode = state.activeMode,
                                shiftOpen = state.shiftOpen,
                                shiftClosing = state.shiftClosing,
                                onGoToShift = onGoToShift,
                            )
                        }
                    } else {
                        items(items = draftItems, key = { it.id }) { line ->
                            DraftOrderLineRow(
                                line = line,
                                estimateItem = estimateByLineId[line.id],
                                canSell = canAct,
                                canMutate = canAct,
                                onClick = { onLineClick(line) },
                                onSetQuantity = { qty -> onSetQuantity(line, qty) },
                                onRemove = { onRemoveLine(line) },
                                showDiscountControls = true,
                                discountEnabled = canAct,
                                onEditDiscount = { onEditDraftItemDiscount(line) },
                                onRemoveDiscount = { onRemoveDraftItemDiscount(line) },
                            )
                            HorizontalDivider()
                        }
                    }
                }

                PosPhase.AWAITING_PAYMENT,
                PosPhase.AWAITING_SUBMIT,
                PosPhase.IN_PREPARATION,
                PosPhase.READY_TO_CLOSE,
                -> {
                    items(
                        items = allocationEntries.withIndex().toList(),
                        key = { (index, pair) -> pair.second.id ?: "alloc-$index" },
                    ) { (_, pair) ->
                        val (check, allocation) = pair
                        val showLineDiscountControls = !multipleOpenChecks &&
                            !isCheckDiscountsLocked(check)
                        AllocationLineRow(
                            allocation = allocation,
                            check = check,
                            showDiscountControls = showLineDiscountControls,
                            discountEnabled = canAct,
                            onEditDiscount = {
                                allocation.committedItemId?.let { id ->
                                    onEditCommittedItemDiscount(id, allocation.manualDiscount)
                                }
                            },
                            onRemoveDiscount = {
                                allocation.committedItemId?.let(onRemoveCommittedItemDiscount)
                            },
                        )
                        HorizontalDivider()
                    }
                }
            }
        }

        // Fixed footer
        if (phase != PosPhase.NO_SESSION) {
            val footerTotalVnd = if (isPostPaymentPhase(phase)) {
                liveChecks.sumOf { it.chargeVnd }
            } else {
                amountDue(session)
            }
            OrderPanelFooter(
                state = state,
                phase = phase,
                draftItems = draftItems,
                draftDiscounts = draftDiscounts,
                liveChecks = liveChecks,
                totalVnd = footerTotalVnd,
                effectiveBusy = effectiveBusy,
                canAct = canAct,
                canCheckout = canAct && draftItems.isNotEmpty() && !hasWarningLine,
                onSelectPaymentMethod = onSelectPaymentMethod,
                onEditBillDiscount = onEditBillDiscount,
                onRemoveBillDiscount = onRemoveBillDiscount,
                onRemoveStrandedDraftDiscount = onRemoveStrandedDraftDiscount,
                onHold = onHold,
                onCheckout = onCheckout,
                onSubmit = onSubmit,
                onClose = onClose,
            )
        }
    }
}

@Composable
private fun EmptyOrderState(
    mode: ServiceMode,
    shiftOpen: Boolean?,
    shiftClosing: Boolean,
    onGoToShift: () -> Unit,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier
            .fillMaxWidth()
            .padding(20.dp),
    ) {
        when {
            shiftClosing || shiftOpen == false -> {
                ShiftStatusActionBanner(
                    shiftClosing = shiftClosing,
                    onGoToShift = onGoToShift,
                    fullBleed = false,
                )
            }

            shiftOpen == null -> {
                Text(
                    text = stringResource(R.string.sales_order_loading),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            else -> {
                val emptyTextRes = if (mode == ServiceMode.DINE_IN) {
                    R.string.sales_order_empty_dine_in
                } else {
                    R.string.sales_order_empty
                }
                Text(
                    text = stringResource(emptyTextRes),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

@Composable
internal fun ShiftStatusActionBanner(
    shiftClosing: Boolean,
    onGoToShift: () -> Unit,
    fullBleed: Boolean,
    modifier: Modifier = Modifier,
) {
    val titleRes = if (shiftClosing) {
        R.string.sales_shift_closing_title
    } else {
        R.string.sales_no_shift_title
    }
    val bodyRes = if (shiftClosing) {
        R.string.sales_shift_closing_body
    } else {
        R.string.sales_no_shift_body
    }
    val buttonRes = if (shiftClosing) {
        R.string.shift_go_to_tab_action
    } else {
        R.string.shift_open_action
    }
    val tone = if (shiftClosing) PosNoticeTone.Warning else PosNoticeTone.Error

    PosNoticeBanner(
        title = stringResource(titleRes),
        body = stringResource(bodyRes),
        tone = tone,
        fullBleed = fullBleed,
        modifier = modifier,
        action = {
            val contentColor = LocalContentColor.current
            OutlinedButton(
                onClick = onGoToShift,
                colors = ButtonDefaults.outlinedButtonColors(contentColor = contentColor),
                border = BorderStroke(1.dp, contentColor),
                modifier = Modifier
                    .padding(top = PosSpacing.xs)
                    .fillMaxWidth()
                    .heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(buttonRes),
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        },
    )
}

@Composable
internal fun CompactTextAction(
    text: String,
    onClick: () -> Unit,
    enabled: Boolean,
    modifier: Modifier = Modifier,
    color: Color = MaterialTheme.colorScheme.primary,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier
            .clip(MaterialTheme.shapes.small)
            .clickable(
                enabled = enabled,
                role = Role.Button,
                onClick = onClick,
            )
            .padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelLarge,
            color = if (enabled) color else PosTheme.state.disabledContent,
            maxLines = 1,
        )
    }
}

@Composable
internal fun StrandedDraftDiscountRow(
    discount: ManualDiscount,
    enabled: Boolean,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = modifier.fillMaxWidth(),
    ) {
        Text(
            text = stringResource(
                R.string.manual_discount_stranded_label,
                formatManualDiscountSummary(discount),
            ),
            style = MaterialTheme.typography.bodySmall,
            color = PosTheme.status.onWarningContainer,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        CompactTextAction(
            text = stringResource(R.string.manual_discount_action_remove),
            onClick = onRemove,
            enabled = enabled,
            color = MaterialTheme.colorScheme.error,
        )
    }
}

@Composable
internal fun BillDiscountControlRow(
    current: ManualDiscount?,
    enabled: Boolean,
    onEdit: () -> Unit,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
) {
    if (current != null) {
        ManualDiscountActionRow(
            label = stringResource(
                R.string.manual_discount_bill_summary,
                formatManualDiscountSummary(current),
            ),
            amountVnd = 0L,
            enabled = enabled,
            onEdit = onEdit,
            onRemove = onRemove,
            modifier = modifier,
        )
    } else {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = modifier.fillMaxWidth(),
        ) {
            Text(
                text = stringResource(R.string.manual_discount_title_bill),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            CompactTextAction(
                text = stringResource(R.string.manual_discount_action_add),
                onClick = onEdit,
                enabled = enabled,
            )
        }
    }
}

@Composable
internal fun DiscountDisplayRows(lines: List<DiscountDisplayLine>) {
    for (line in lines) {
        val label = line.labelRes?.let { stringResource(it) } ?: line.label.orEmpty()
        val valueColor = if (line.isAdjustment) {
            MaterialTheme.colorScheme.onSurfaceVariant
        } else {
            PosTheme.status.onSuccessContainer
        }
        PosSummaryRow(
            label = label,
            value = stringResource(R.string.sales_discount_amount, formatVnd(line.amountVnd)),
            labelStyle = MaterialTheme.typography.bodySmall,
            labelColor = valueColor,
            valueStyle = MaterialTheme.typography.monoBodySmall,
            valueColor = valueColor,
        )
    }
}

@Composable
private fun ManualDiscountActionRow(
    label: String,
    amountVnd: Long,
    enabled: Boolean,
    onEdit: () -> Unit,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        modifier = modifier.fillMaxWidth(),
    ) {
        Surface(
            shape = MaterialTheme.shapes.small,
            color = PosTheme.status.successContainer,
            contentColor = PosTheme.status.onSuccessContainer,
            modifier = Modifier
                .weight(1f)
                .clip(MaterialTheme.shapes.small)
                .clickable(
                    enabled = enabled,
                    role = Role.Button,
                    onClick = onEdit,
                ),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = 6.dp),
            ) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.labelMedium,
                    color = PosTheme.status.onSuccessContainer,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (amountVnd > 0L) {
                    Text(
                        text = stringResource(R.string.sales_discount_amount, formatVnd(amountVnd)),
                        style = MaterialTheme.typography.monoLabelSmall,
                        color = PosTheme.status.onSuccessContainer,
                        maxLines = 1,
                    )
                }
                Text(
                    text = stringResource(R.string.manual_discount_action_edit),
                    style = MaterialTheme.typography.labelSmall,
                    color = PosTheme.status.onSuccessContainer,
                    maxLines = 1,
                )
            }
        }
        CompactTextAction(
            text = stringResource(R.string.manual_discount_action_remove),
            onClick = onRemove,
            enabled = enabled,
            color = MaterialTheme.colorScheme.error,
        )
    }
}

@Composable
internal fun DraftOrderLineRow(
    line: DraftItem,
    estimateItem: EstimateItem?,
    canSell: Boolean,
    canMutate: Boolean,
    onClick: () -> Unit,
    onSetQuantity: (Int) -> Unit,
    onRemove: () -> Unit,
    showDiscountControls: Boolean = false,
    discountEnabled: Boolean = false,
    onEditDiscount: () -> Unit = {},
    onRemoveDiscount: () -> Unit = {},
) {
    val warning = lineWarning(line)
    val basePrice = line.priceVnd ?: 0L
    val surcharges = line.selectedOptions.sumOf { it.surchargeVnd }
    val fallbackTotal = (basePrice + surcharges) * maxOf(1, line.quantity)
    val isFresh = isEstimateFreshForLine(line, estimateItem)
    val promoDiscountVnd = if (isFresh && estimateItem != null) estimateItem.discountVnd else 0L
    val manualDiscountVnd = if (isFresh && estimateItem != null) estimateItem.manualDiscountVnd else 0L
    val totalLineDiscountVnd = promoDiscountVnd + manualDiscountVnd
    val lineNetPrice = if (isFresh && estimateItem != null) {
        estimateItem.netVnd
    } else {
        fallbackTotal
    }
    val choiceSummary = buildList {
        line.sizeName?.takeIf { it.isNotBlank() }?.let(::add)
        line.selectedOptions.mapNotNull { it.name.takeIf(String::isNotBlank) }.forEach(::add)
    }.joinToString(", ")
    val canOpenPicker = canSell && (warning == null || !warning.mustRemove)

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = canOpenPicker, onClick = onClick)
            .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            verticalAlignment = Alignment.Top,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = line.name,
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.weight(1f),
            )
            Column(horizontalAlignment = Alignment.End) {
                if (totalLineDiscountVnd > 0L) {
                    Text(
                        text = formatVnd(fallbackTotal),
                        style = MaterialTheme.typography.monoLabelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textDecoration = TextDecoration.LineThrough,
                    )
                }
                Text(
                    text = formatVnd(lineNetPrice),
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                )
            }
        }

        if (choiceSummary.isNotEmpty()) {
            Text(
                text = choiceSummary,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        val note = line.preparationNote?.trim().orEmpty()
        if (note.isNotEmpty()) {
            Text(
                text = stringResource(R.string.sales_line_note, note),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        if (promoDiscountVnd > 0L) {
            PosSummaryRow(
                label = stringResource(R.string.sales_discount_item_auto),
                value = stringResource(R.string.sales_discount_amount, formatVnd(promoDiscountVnd)),
                labelStyle = MaterialTheme.typography.labelSmall,
                labelColor = PosTheme.status.onSuccessContainer,
                valueStyle = MaterialTheme.typography.monoLabelSmall,
                valueColor = PosTheme.status.onSuccessContainer,
            )
        }

        if (line.manualDiscount != null) {
            ManualDiscountActionRow(
                label = stringResource(
                    R.string.manual_discount_item_summary,
                    formatManualDiscountSummary(line.manualDiscount),
                ),
                amountVnd = manualDiscountVnd,
                enabled = discountEnabled,
                onEdit = onEditDiscount,
                onRemove = onRemoveDiscount,
            )
        }

        if (warning != null) {
            PosNoticeBanner(
                tone = PosNoticeTone.Error,
                shape = MaterialTheme.shapes.small,
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                    modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                ) {
                    Text(
                        text = stringResource(warning.badge),
                        style = MaterialTheme.typography.labelMedium,
                    )
                    if (warning.hint != null) {
                        Text(
                            text = stringResource(warning.hint),
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                }
            }
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth(),
        ) {
            PosQuantityStepper(
                quantity = maxOf(1, line.quantity),
                onDecrease = { onSetQuantity(line.quantity - 1) },
                onIncrease = { onSetQuantity(line.quantity + 1) },
                enabled = canMutate,
                minQuantity = 0,
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            ) {
                if (line.manualDiscount == null && showDiscountControls && warning?.mustRemove != true) {
                    TextButton(
                        onClick = onEditDiscount,
                        enabled = discountEnabled,
                        contentPadding = PaddingValues(horizontal = PosSpacing.sm),
                        modifier = Modifier
                            .widthIn(min = PosSpacing.touchTarget)
                            .heightIn(min = PosSpacing.touchTarget),
                    ) {
                        Text(
                            text = stringResource(R.string.manual_discount_action_add),
                            style = MaterialTheme.typography.labelLarge,
                            maxLines = 1,
                        )
                    }
                }
                IconButton(
                    onClick = onRemove,
                    enabled = canMutate,
                    modifier = Modifier.sizeIn(
                        minWidth = PosSpacing.touchTarget,
                        minHeight = PosSpacing.touchTarget,
                    ),
                ) {
                    Icon(
                        painter = painterResource(R.drawable.ic_delete),
                        contentDescription = stringResource(R.string.sales_line_remove),
                        tint = MaterialTheme.colorScheme.error,
                    )
                }
            }
        }
    }
}

internal fun formatAllocationChoiceSummary(allocation: Allocation): String = buildList {
    allocation.sizeName?.trim()?.takeIf { it.isNotEmpty() }?.let(::add)
    allocation.modifiers.mapNotNull { it.optionName.trim().takeIf(String::isNotEmpty) }.forEach(::add)
}.joinToString(", ")

@Composable
internal fun AllocationLineRow(
    allocation: Allocation,
    check: Check? = null,
    showDiscountControls: Boolean = false,
    discountEnabled: Boolean = false,
    onEditDiscount: () -> Unit = {},
    onRemoveDiscount: () -> Unit = {},
) {
    val qty = maxOf(1, allocation.allocatedQuantity ?: 1)
    val lineDiscounts = if (check != null && allocation.id != null) {
        itemDiscounts(check, allocation.id)
    } else {
        emptyList()
    }
    val lineDiscountTotal = if (check != null && allocation.id != null) {
        itemDiscountVnd(check, allocation.id)
    } else {
        0L
    }
    val netAmountVnd = maxOf(0L, allocation.amountVnd - lineDiscountTotal)

    val showAddDiscountInline = showDiscountControls &&
        allocation.committedItemId != null &&
        allocation.manualDiscount == null
    val choiceSummary = formatAllocationChoiceSummary(allocation).ifEmpty { null }
    val noteText = allocation.preparationNote?.takeIf { it.isNotBlank() }

    Column(
        verticalArrangement = Arrangement.spacedBy(2.dp),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            verticalAlignment = Alignment.Top,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = stringResource(R.string.sales_allocation_line, qty, allocation.name),
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.weight(1f),
            )
            Column(horizontalAlignment = Alignment.End) {
                if (lineDiscountTotal > 0L) {
                    Text(
                        text = formatVnd(allocation.amountVnd),
                        style = MaterialTheme.typography.monoLabelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textDecoration = TextDecoration.LineThrough,
                    )
                }
                Text(
                    text = formatVnd(netAmountVnd),
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                )
            }
        }
        if (choiceSummary != null || noteText != null || showAddDiscountInline) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                    modifier = Modifier.weight(1f),
                ) {
                    if (choiceSummary != null) {
                        Text(
                            text = choiceSummary,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    if (noteText != null) {
                        Text(
                            text = stringResource(R.string.sales_line_note, noteText),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                if (showAddDiscountInline) {
                    CompactTextAction(
                        text = stringResource(R.string.manual_discount_action_add),
                        onClick = onEditDiscount,
                        enabled = discountEnabled,
                    )
                }
            }
        }
        if (lineDiscounts.isNotEmpty()) {
            DiscountDisplayRows(lines = lineDiscounts)
        }
        if (showDiscountControls && allocation.committedItemId != null && allocation.manualDiscount != null) {
            ManualDiscountActionRow(
                label = stringResource(
                    R.string.manual_discount_item_summary,
                    formatManualDiscountSummary(allocation.manualDiscount),
                ),
                amountVnd = 0L,
                enabled = discountEnabled,
                onEdit = onEditDiscount,
                onRemove = onRemoveDiscount,
            )
        }
    }
}

@Composable
private fun OrderPanelFooter(
    state: SaleState,
    phase: PosPhase,
    draftItems: List<DraftItem>,
    draftDiscounts: List<Discount>,
    liveChecks: List<Check>,
    totalVnd: Long,
    effectiveBusy: Boolean,
    canAct: Boolean,
    canCheckout: Boolean,
    onSelectPaymentMethod: (PaymentMethod) -> Unit,
    onEditBillDiscount: () -> Unit,
    onRemoveBillDiscount: () -> Unit,
    onRemoveStrandedDraftDiscount: () -> Unit,
    onHold: () -> Unit,
    onCheckout: () -> Unit,
    onSubmit: () -> Unit,
    onClose: () -> Unit,
) {
    val session = state.session
    val estimate = session?.draft?.estimate
    val billTarget = resolveBillDiscountTarget(session)
    val billManualDiscount = when (billTarget) {
        is BillDiscountTarget.CheckTarget -> billTarget.current
        is BillDiscountTarget.DraftTarget -> billTarget.current
        BillDiscountTarget.Locked, BillDiscountTarget.None -> null
    }
    val strandedDiscount = strandedDraftDiscount(session)

    Surface(
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
        ) {
            if (phase == PosPhase.DRAFTING) {
                val showEstimate = estimate != null && (
                    draftDiscounts.isNotEmpty() ||
                        (estimate.checkChargeVnd != null && estimate.checkChargeVnd != estimate.addedChargeVnd)
                    )
                val showSubtotal = draftItems.isNotEmpty() ||
                    showEstimate ||
                    billManualDiscount != null ||
                    strandedDiscount != null
                if (showSubtotal) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_subtotal_label),
                        value = formatVnd(estimate?.draftSubtotalVnd ?: draftSubtotal(draftItems)),
                        valueStyle = MaterialTheme.typography.monoBodySmall,
                    )
                }
                if (strandedDiscount != null) {
                    StrandedDraftDiscountRow(
                        discount = strandedDiscount,
                        enabled = canAct,
                        onRemove = onRemoveStrandedDraftDiscount,
                    )
                }
                if (
                    billTarget !is BillDiscountTarget.Locked &&
                    billTarget !is BillDiscountTarget.None &&
                    (draftItems.isNotEmpty() || billManualDiscount != null)
                ) {
                    BillDiscountControlRow(
                        current = billManualDiscount,
                        enabled = canAct,
                        onEdit = onEditBillDiscount,
                        onRemove = onRemoveBillDiscount,
                    )
                }
                for (discount in draftDiscounts) {
                    PosSummaryRow(
                        label = discount.promotionName?.takeIf { it.isNotBlank() }
                            ?: stringResource(R.string.sales_discount_default),
                        value = stringResource(
                            R.string.sales_discount_amount,
                            formatVnd(discount.amountVnd),
                        ),
                        valueStyle = MaterialTheme.typography.monoBodySmall,
                        valueColor = PosTheme.status.onSuccessContainer,
                    )
                }
                if (showEstimate) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_expected_total_label),
                        value = formatVnd(estimate.addedChargeVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                        valueColor = PosTheme.status.onSuccessContainer,
                    )
                    if (estimate.checkChargeVnd != null && estimate.checkChargeVnd != estimate.addedChargeVnd) {
                        PosSummaryRow(
                            label = stringResource(R.string.dine_in_projected_bill),
                            value = formatVnd(estimate.checkChargeVnd),
                            labelStyle = MaterialTheme.typography.titleSmall,
                            labelColor = MaterialTheme.colorScheme.onSurface,
                            valueStyle = MaterialTheme.typography.monoTitleSmall,
                        )
                    }
                } else {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_total_label),
                        value = formatVnd(totalVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                    )
                }
            } else {
                val activeCheck = latestOpenCheck(session) ?: liveChecks.lastOrNull()
                val showBillDiscountControl = activeCheck != null &&
                    !hasMultipleOpenChecks(session) &&
                    !isCheckDiscountsLocked(activeCheck)
                if (showBillDiscountControl) {
                    BillDiscountControlRow(
                        current = activeCheck.manualDiscount,
                        enabled = canAct,
                        onEdit = onEditBillDiscount,
                        onRemove = onRemoveBillDiscount,
                    )
                }

                val baseChargeVnd = liveChecks.sumOf { it.baseChargeVnd ?: it.chargeVnd }
                val totalChargeVnd = liveChecks.sumOf { it.chargeVnd }
                val totalAppliedVnd = liveChecks.sumOf { it.totalAppliedVnd }
                val owedVnd = liveChecks.filter { it.state == CHECK_OPEN }.sumOf { it.balanceVnd }
                val changeDueVnd = liveChecks
                    .flatMap { it.payments }
                    .filter { it.void == null }
                    .sumOf { it.changeDueVnd ?: 0L }
                val deductions = summaryDeductions(liveChecks)

                if (deductions.isNotEmpty()) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_subtotal_label),
                        value = formatVnd(baseChargeVnd),
                        valueStyle = MaterialTheme.typography.monoBodySmall,
                    )
                    DiscountDisplayRows(lines = deductions)
                }

                if (isPostPaymentPhase(phase)) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_payable_label),
                        value = formatVnd(totalChargeVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                    )
                    PosSummaryRow(
                        label = stringResource(R.string.sales_paid_label),
                        value = formatVnd(totalAppliedVnd),
                        valueStyle = MaterialTheme.typography.monoBodySmall,
                    )
                    if (changeDueVnd > 0L) {
                        PosSummaryRow(
                            label = stringResource(R.string.sales_change_label),
                            value = formatVnd(changeDueVnd),
                            valueStyle = MaterialTheme.typography.monoBodySmall,
                        )
                    }
                } else {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_payable_label),
                        value = formatVnd(if (totalAppliedVnd > 0L) totalChargeVnd else owedVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                    )
                    if (totalAppliedVnd > 0L) {
                        PosSummaryRow(
                            label = stringResource(R.string.dine_in_owed_label),
                            value = formatVnd(owedVnd),
                            labelStyle = MaterialTheme.typography.titleSmall,
                            labelColor = MaterialTheme.colorScheme.onSurfaceVariant,
                            valueStyle = MaterialTheme.typography.monoTitleSmall,
                        )
                    }
                }
            }

            when (phase) {
                PosPhase.DRAFTING -> {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        PosChoiceTile(
                            selected = state.preferredPaymentMethod == PaymentMethod.CASH,
                            enabled = !effectiveBusy,
                            role = Role.RadioButton,
                            minHeight = 38.dp,
                            onClick = { onSelectPaymentMethod(PaymentMethod.CASH) },
                            modifier = Modifier.weight(1f),
                        ) {
                            Text(
                                text = stringResource(R.string.payment_method_cash),
                                style = MaterialTheme.typography.labelLarge,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        PosChoiceTile(
                            selected = state.preferredPaymentMethod == PaymentMethod.MANUAL_QR,
                            enabled = !effectiveBusy,
                            role = Role.RadioButton,
                            minHeight = 38.dp,
                            onClick = { onSelectPaymentMethod(PaymentMethod.MANUAL_QR) },
                            modifier = Modifier.weight(1f),
                        ) {
                            Text(
                                text = stringResource(R.string.payment_method_vietqr),
                                style = MaterialTheme.typography.labelLarge,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        OutlinedButton(
                            onClick = onHold,
                            enabled = !effectiveBusy,
                            contentPadding = PaddingValues(horizontal = PosSpacing.md, vertical = PosSpacing.xs),
                            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(
                                text = stringResource(R.string.sales_action_hold),
                                style = MaterialTheme.typography.titleSmall,
                                maxLines = 1,
                            )
                        }
                        PosPrimaryButton(
                            text = stringResource(R.string.sales_action_checkout),
                            onClick = onCheckout,
                            enabled = canCheckout,
                            minHeight = PosSpacing.touchTarget,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }

                PosPhase.AWAITING_PAYMENT -> {
                    PosPrimaryButton(
                        text = stringResource(R.string.sales_action_checkout),
                        onClick = onCheckout,
                        enabled = canAct,
                        minHeight = PosSpacing.touchTarget,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                PosPhase.AWAITING_SUBMIT -> {
                    PosPrimaryButton(
                        text = stringResource(R.string.sales_action_submit),
                        onClick = onSubmit,
                        enabled = canAct,
                        minHeight = PosSpacing.touchTarget,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                PosPhase.IN_PREPARATION -> {
                    val progress = preparationProgress(state.session)
                    Column(
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = stringResource(
                                R.string.sales_in_preparation_progress,
                                progress.done,
                                progress.total,
                            ),
                            style = MaterialTheme.typography.titleSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        val fraction = if (progress.total > 0) {
                            progress.done.toFloat() / progress.total.toFloat()
                        } else {
                            0f
                        }
                        LinearProgressIndicator(
                            progress = { fraction },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }

                PosPhase.READY_TO_CLOSE -> {
                    PosPrimaryButton(
                        text = stringResource(R.string.sales_action_close),
                        onClick = onClose,
                        enabled = state.connected && !effectiveBusy,
                        minHeight = PosSpacing.touchTarget,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                PosPhase.NO_SESSION -> Unit
            }
        }
    }
}
