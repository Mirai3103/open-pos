package com.laffy.openpos.feature.sales.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Discount
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.EstimateItem
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.feature.dinein.DineInUiState
import com.laffy.openpos.feature.dinein.ui.DineInPanel
import com.laffy.openpos.feature.dinein.ui.ServiceModeSwitch
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.amountDue
import com.laffy.openpos.feature.sales.rules.canAbandon
import com.laffy.openpos.feature.sales.rules.canSwitchMode
import com.laffy.openpos.feature.sales.rules.holdsMoneyWithoutOrder
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.isPostPaymentPhase
import com.laffy.openpos.feature.sales.rules.lineWarning
import com.laffy.openpos.feature.sales.rules.listLiveChecks
import com.laffy.openpos.feature.sales.rules.preparationProgress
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
) {
    val session = state.session
    val phase = state.phase
    val draftItems = if (phase == PosPhase.DRAFTING) session?.draft?.items.orEmpty() else emptyList()
    val estimateByLineId = session?.draft?.estimate?.items.orEmpty().associateBy { it.draftItemId }
    val draftDiscounts = if (phase == PosPhase.DRAFTING) {
        session?.draft?.estimate?.discounts.orEmpty().filter { it.amountVnd > 0L }
    } else {
        emptyList()
    }
    val liveChecks = listLiveChecks(session)
    val checkDiscountsTotal = if (phase != PosPhase.DRAFTING) {
        liveChecks.sumOf { it.discountVnd }
    } else {
        0L
    }
    val allocations = if (phase != PosPhase.DRAFTING && phase != PosPhase.NO_SESSION) {
        liveChecks.flatMap { it.allocations }.filter { !it.withdrawn }
    } else {
        emptyList()
    }
    val totalItemCount = when (phase) {
        PosPhase.DRAFTING -> draftItems.sumOf { maxOf(1, it.quantity) }
        PosPhase.NO_SESSION -> 0
        else -> allocations.sumOf { maxOf(1, it.allocatedQuantity ?: 1) }
    }
    val hasWarningLine = draftItems.any { lineWarning(it) != null }
    val blockedRefund = holdsMoneyWithoutOrder(session)
    val showAbandon = canAbandon(session) || blockedRefund
    val abandonEnabled = state.connected && !state.busy && !blockedRefund
    val modeLocked = !canSwitchMode(session)
    val showSelectTableButton = session == null && state.preferredMode == ServiceMode.DINE_IN
    val orderTitle = when {
        showSelectTableButton -> stringResource(R.string.dine_in_no_table)
        session == null -> stringResource(R.string.sales_order_takeaway)
        !session.serviceNumber.isNullOrBlank() -> stringResource(R.string.sales_order_number, session.serviceNumber)
        else -> stringResource(R.string.sales_order_takeaway)
    }

    Column(modifier = Modifier.fillMaxHeight()) {
        ServiceModeSwitch(
            mode = state.activeMode,
            locked = modeLocked,
            enabled = state.connected && !state.busy,
            onSelectMode = onSelectMode,
            trailing = if (showAbandon) {
                {
                    TextButton(
                        onClick = onAbandonClick,
                        enabled = abandonEnabled,
                        colors = ButtonDefaults.textButtonColors(
                            contentColor = MaterialTheme.colorScheme.error,
                        ),
                        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                    ) {
                        Text(
                            text = stringResource(R.string.sales_action_abandon),
                            maxLines = 1,
                        )
                    }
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
                .heightIn(min = 52.dp)
                .padding(
                    start = PosSpacing.lg,
                    end = PosSpacing.md,
                    top = PosSpacing.xs,
                    bottom = PosSpacing.xs,
                ),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = orderTitle,
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (totalItemCount > 0) {
                    Text(
                        text = stringResource(R.string.sales_order_item_count, totalItemCount),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            if (showSelectTableButton) {
                OutlinedButton(
                    onClick = onSelectTableClick,
                    enabled = !state.busy,
                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(
                        text = stringResource(R.string.dine_in_select_table),
                        maxLines = 1,
                    )
                }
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
            when (phase) {
                PosPhase.NO_SESSION -> {
                    item(key = "no-session") {
                        EmptyOrderState(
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
                                canSell = state.canSell,
                                canMutate = state.canSell,
                                onClick = { onLineClick(line) },
                                onSetQuantity = { qty -> onSetQuantity(line, qty) },
                                onRemove = { onRemoveLine(line) },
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
                        items = allocations.withIndex().toList(),
                        key = { (index, alloc) -> alloc.id ?: "alloc-$index" },
                    ) { (_, allocation) ->
                        AllocationLineRow(allocation = allocation)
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
                totalVnd = footerTotalVnd,
                discounts = draftDiscounts,
                checkDiscountVnd = checkDiscountsTotal,
                canCheckout = state.canSell && draftItems.isNotEmpty() && !hasWarningLine,
                onSelectPaymentMethod = onSelectPaymentMethod,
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
                Text(
                    text = stringResource(R.string.sales_order_empty),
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
internal fun DraftOrderLineRow(
    line: DraftItem,
    estimateItem: EstimateItem?,
    canSell: Boolean,
    canMutate: Boolean,
    onClick: () -> Unit,
    onSetQuantity: (Int) -> Unit,
    onRemove: () -> Unit,
) {
    val warning = lineWarning(line)
    val basePrice = line.priceVnd ?: 0L
    val surcharges = line.selectedOptions.sumOf { it.surchargeVnd }
    val fallbackTotal = (basePrice + surcharges) * maxOf(1, line.quantity)
    val lineNetPrice = estimateItem?.netVnd ?: fallbackTotal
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
            .padding(horizontal = PosSpacing.lg, vertical = 10.dp),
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
            Text(
                text = formatVnd(lineNetPrice),
                style = MaterialTheme.typography.monoTitleSmall,
                color = MaterialTheme.colorScheme.onSurface,
            )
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

        if (estimateItem != null && estimateItem.discountVnd > 0L) {
            Text(
                text = stringResource(R.string.sales_line_discount, formatVnd(estimateItem.discountVnd)),
                style = MaterialTheme.typography.monoLabelSmall,
                color = PosTheme.status.onSuccessContainer,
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
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = PosSpacing.xs),
        ) {
            PosQuantityStepper(
                quantity = maxOf(1, line.quantity),
                onDecrease = { onSetQuantity(line.quantity - 1) },
                onIncrease = { onSetQuantity(line.quantity + 1) },
                enabled = canMutate,
                minQuantity = 0,
            )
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

@Composable
internal fun AllocationLineRow(allocation: Allocation) {
    val qty = maxOf(1, allocation.allocatedQuantity ?: 1)
    Column(
        verticalArrangement = Arrangement.spacedBy(2.dp),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = PosSpacing.lg, vertical = 10.dp),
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
            Text(
                text = formatVnd(allocation.amountVnd),
                style = MaterialTheme.typography.monoTitleSmall,
                color = MaterialTheme.colorScheme.onSurface,
            )
        }
        allocation.sizeName?.takeIf { it.isNotBlank() }?.let { size ->
            Text(
                text = size,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        allocation.preparationNote?.takeIf { it.isNotBlank() }?.let { note ->
            Text(
                text = stringResource(R.string.sales_line_note, note),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun OrderPanelFooter(
    state: SaleState,
    phase: PosPhase,
    totalVnd: Long,
    discounts: List<Discount>,
    checkDiscountVnd: Long,
    canCheckout: Boolean,
    onSelectPaymentMethod: (PaymentMethod) -> Unit,
    onHold: () -> Unit,
    onCheckout: () -> Unit,
    onSubmit: () -> Unit,
    onClose: () -> Unit,
) {
    Surface(
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        ) {
            for (discount in discounts) {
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
            if (checkDiscountVnd > 0L) {
                PosSummaryRow(
                    label = stringResource(R.string.sales_discount_default),
                    value = stringResource(
                        R.string.sales_discount_amount,
                        formatVnd(checkDiscountVnd),
                    ),
                    valueStyle = MaterialTheme.typography.monoBodySmall,
                    valueColor = PosTheme.status.onSuccessContainer,
                )
            }

            PosSummaryRow(
                label = stringResource(R.string.sales_total_label),
                value = formatVnd(totalVnd),
                labelStyle = MaterialTheme.typography.titleMedium,
                labelColor = MaterialTheme.colorScheme.onSurface,
                valueStyle = MaterialTheme.typography.monoHeadlineSmall,
            )

            when (phase) {
                PosPhase.DRAFTING -> {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        PosChoiceTile(
                            selected = state.preferredPaymentMethod == PaymentMethod.CASH,
                            enabled = !state.busy,
                            role = Role.RadioButton,
                            minHeight = PosSpacing.touchTarget,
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
                            enabled = !state.busy,
                            role = Role.RadioButton,
                            minHeight = PosSpacing.touchTarget,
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
                            enabled = !state.busy,
                            modifier = Modifier.heightIn(min = 56.dp),
                        ) {
                            Text(
                                text = stringResource(R.string.sales_action_hold),
                                style = MaterialTheme.typography.titleMedium,
                                maxLines = 1,
                            )
                        }
                        PosPrimaryButton(
                            text = stringResource(R.string.sales_action_checkout),
                            onClick = onCheckout,
                            enabled = canCheckout,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }

                PosPhase.AWAITING_PAYMENT -> {
                    PosPrimaryButton(
                        text = stringResource(R.string.sales_action_checkout),
                        onClick = onCheckout,
                        enabled = state.canSell,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                PosPhase.AWAITING_SUBMIT -> {
                    PosPrimaryButton(
                        text = stringResource(R.string.sales_action_submit),
                        onClick = onSubmit,
                        enabled = state.canSell,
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
                        enabled = state.connected && !state.busy,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                PosPhase.NO_SESSION -> Unit
            }
        }
    }
}
