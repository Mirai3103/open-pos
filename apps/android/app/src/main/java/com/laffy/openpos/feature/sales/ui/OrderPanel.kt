package com.laffy.openpos.feature.sales.ui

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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Discount
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.EstimateItem
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.amountDue
import com.laffy.openpos.feature.sales.rules.canAbandon
import com.laffy.openpos.feature.sales.rules.isPostPaymentPhase
import com.laffy.openpos.feature.sales.rules.lineWarning
import com.laffy.openpos.feature.sales.rules.listLiveChecks
import com.laffy.openpos.feature.sales.rules.preparationProgress
import com.laffy.openpos.ui.theme.JetBrainsMono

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
    val hasWarningLine = draftItems.any { lineWarning(it, canEdit = true) != null }
    val showAbandon = canAbandon(session)
    val orderTitle = when {
        session == null -> stringResource(R.string.sales_order_takeaway)
        !session.serviceNumber.isNullOrBlank() -> stringResource(R.string.sales_order_number, session.serviceNumber)
        else -> stringResource(R.string.sales_order_takeaway)
    }

    Row(modifier = modifier.width(ORDER_PANEL_WIDTH).fillMaxHeight()) {
        VerticalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Surface(
            color = MaterialTheme.colorScheme.surface,
            modifier = Modifier.weight(1f).fillMaxHeight(),
        ) {
            Column(modifier = Modifier.fillMaxHeight()) {
                // Header
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 52.dp)
                        .padding(start = 16.dp, end = 8.dp, top = 4.dp, bottom = 4.dp),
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
                    if (showAbandon) {
                        TextButton(
                            onClick = onAbandonClick,
                            enabled = state.connected && !state.busy,
                            colors = ButtonDefaults.textButtonColors(
                                contentColor = MaterialTheme.colorScheme.error,
                            ),
                            modifier = Modifier.heightIn(min = 48.dp),
                        ) {
                            Text(stringResource(R.string.sales_action_abandon))
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

                // No-shift banner when a session is still visible
                if (state.shiftOpen == false && session != null) {
                    Surface(
                        color = MaterialTheme.colorScheme.errorContainer,
                        contentColor = MaterialTheme.colorScheme.onErrorContainer,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = stringResource(R.string.sales_no_shift_title),
                            style = MaterialTheme.typography.labelLarge,
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
                        )
                    }
                }

                // Inline command notice (hidden while the picker dialog shows it)
                if (showInlineNotice && state.notice != null) {
                    Surface(
                        color = MaterialTheme.colorScheme.errorContainer,
                        contentColor = MaterialTheme.colorScheme.onErrorContainer,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(start = 16.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
                        ) {
                            Text(
                                text = stringResource(state.notice),
                                style = MaterialTheme.typography.bodySmall,
                                modifier = Modifier.weight(1f).padding(vertical = 4.dp),
                            )
                            IconButton(
                                onClick = onDismissNotice,
                                modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp),
                            ) {
                                Icon(
                                    painter = painterResource(R.drawable.ic_close),
                                    contentDescription = stringResource(R.string.sales_dismiss_notice),
                                    modifier = Modifier.size(18.dp),
                                )
                            }
                        }
                    }
                }

                // Scrolling body — ALWAYS weight(1f) so the footer stays visible
                LazyColumn(
                    contentPadding = PaddingValues(vertical = 4.dp),
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    when (phase) {
                        PosPhase.NO_SESSION -> {
                            item(key = "no-session") {
                                EmptyOrderState(shiftOpen = state.shiftOpen)
                            }
                        }

                        PosPhase.DRAFTING -> {
                            if (draftItems.isEmpty()) {
                                item(key = "empty-draft") {
                                    EmptyOrderState(shiftOpen = state.shiftOpen)
                                }
                            } else {
                                items(items = draftItems, key = { it.id }) { line ->
                                    DraftOrderLineRow(
                                        line = line,
                                        estimateItem = estimateByLineId[line.id],
                                        canSell = state.canSell,
                                        canMutate = state.connected && !state.busy,
                                        onClick = { onLineClick(line) },
                                        onSetQuantity = { qty -> onSetQuantity(line, qty) },
                                        onRemove = { onRemoveLine(line) },
                                    )
                                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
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
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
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
                        onHold = onHold,
                        onCheckout = onCheckout,
                        onSubmit = onSubmit,
                        onClose = onClose,
                    )
                }
            }
        }
    }
}

@Composable
private fun EmptyOrderState(shiftOpen: Boolean?) {
    Column(
        verticalArrangement = Arrangement.spacedBy(8.dp),
        modifier = Modifier
            .fillMaxWidth()
            .padding(20.dp),
    ) {
        when (shiftOpen) {
            false -> {
                Surface(
                    color = MaterialTheme.colorScheme.errorContainer,
                    contentColor = MaterialTheme.colorScheme.onErrorContainer,
                    shape = MaterialTheme.shapes.medium,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier.padding(16.dp),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                painter = painterResource(R.drawable.ic_warning),
                                contentDescription = null,
                                modifier = Modifier.size(20.dp),
                            )
                            Text(
                                text = stringResource(R.string.sales_no_shift_title),
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.SemiBold,
                            )
                        }
                        Text(
                            text = stringResource(R.string.sales_no_shift_body),
                            style = MaterialTheme.typography.bodyMedium,
                        )
                    }
                }
            }

            null -> {
                Text(
                    text = stringResource(R.string.sales_order_loading),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            true -> {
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
private fun DraftOrderLineRow(
    line: DraftItem,
    estimateItem: EstimateItem?,
    canSell: Boolean,
    canMutate: Boolean,
    onClick: () -> Unit,
    onSetQuantity: (Int) -> Unit,
    onRemove: () -> Unit,
) {
    val warning = lineWarning(line, canEdit = true)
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
        verticalArrangement = Arrangement.spacedBy(4.dp),
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = canOpenPicker, onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 10.dp),
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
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
                style = MaterialTheme.typography.titleSmall.copy(fontFamily = JetBrainsMono),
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
                style = MaterialTheme.typography.labelSmall.copy(fontFamily = JetBrainsMono),
                color = MaterialTheme.colorScheme.primary,
            )
        }

        if (warning != null) {
            Surface(
                color = MaterialTheme.colorScheme.errorContainer,
                contentColor = MaterialTheme.colorScheme.onErrorContainer,
                shape = MaterialTheme.shapes.small,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                ) {
                    Text(
                        text = stringResource(warning.badge),
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.SemiBold,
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
                .padding(top = 4.dp),
        ) {
            QuantityStepper(
                quantity = maxOf(1, line.quantity),
                onDecrease = { onSetQuantity(line.quantity - 1) },
                onIncrease = { onSetQuantity(line.quantity + 1) },
                enabled = canMutate,
                minQuantity = 0,
            )
            IconButton(
                onClick = onRemove,
                enabled = canMutate,
                modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp),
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
private fun AllocationLineRow(allocation: Allocation) {
    val qty = maxOf(1, allocation.allocatedQuantity ?: 1)
    Column(
        verticalArrangement = Arrangement.spacedBy(2.dp),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 10.dp),
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.Top,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = "${qty}× ${allocation.name}",
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.weight(1f),
            )
            Text(
                text = formatVnd(allocation.amountVnd),
                style = MaterialTheme.typography.titleSmall.copy(fontFamily = JetBrainsMono),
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
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 12.dp),
        ) {
            for (discount in discounts) {
                Row(
                    horizontalArrangement = Arrangement.SpaceBetween,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = discount.promotionName?.takeIf { it.isNotBlank() }
                            ?: stringResource(R.string.sales_discount_default),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = "-${formatVnd(discount.amountVnd)}",
                        style = MaterialTheme.typography.bodySmall.copy(fontFamily = JetBrainsMono),
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
            }
            if (checkDiscountVnd > 0L) {
                Row(
                    horizontalArrangement = Arrangement.SpaceBetween,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(R.string.sales_discount_default),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = "-${formatVnd(checkDiscountVnd)}",
                        style = MaterialTheme.typography.bodySmall.copy(fontFamily = JetBrainsMono),
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = stringResource(R.string.sales_total_label),
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = formatVnd(totalVnd),
                    style = MaterialTheme.typography.titleLarge.copy(fontFamily = JetBrainsMono),
                    color = MaterialTheme.colorScheme.onSurface,
                    fontWeight = FontWeight.SemiBold,
                )
            }

            when (phase) {
                PosPhase.DRAFTING -> {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        OutlinedButton(
                            onClick = onHold,
                            enabled = !state.busy,
                            modifier = Modifier.heightIn(min = 48.dp),
                        ) {
                            Text(
                                text = stringResource(R.string.sales_action_hold),
                                maxLines = 1,
                            )
                        }
                        Button(
                            onClick = onCheckout,
                            enabled = canCheckout,
                            modifier = Modifier
                                .weight(1f)
                                .heightIn(min = 48.dp),
                        ) {
                            Text(
                                text = stringResource(R.string.sales_action_checkout),
                                maxLines = 1,
                            )
                        }
                    }
                }

                PosPhase.AWAITING_PAYMENT -> {
                    Button(
                        onClick = onCheckout,
                        enabled = state.canSell,
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                    ) {
                        Text(stringResource(R.string.sales_action_checkout))
                    }
                }

                PosPhase.AWAITING_SUBMIT -> {
                    Button(
                        onClick = onSubmit,
                        enabled = state.canSell,
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                    ) {
                        Text(stringResource(R.string.sales_action_submit))
                    }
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
                    Button(
                        onClick = onClose,
                        enabled = state.connected && !state.busy,
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                    ) {
                        Text(stringResource(R.string.sales_action_close))
                    }
                }

                PosPhase.NO_SESSION -> Unit
            }
        }
    }
}
