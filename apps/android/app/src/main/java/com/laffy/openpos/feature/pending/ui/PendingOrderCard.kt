package com.laffy.openpos.feature.pending.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.pending.rules.PendingOrderCardModel
import com.laffy.openpos.feature.pending.rules.PendingOrderLineItem
import com.laffy.openpos.feature.pending.rules.PendingOrderLineItemKind
import com.laffy.openpos.feature.pending.rules.PendingOrderStatusBadge
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.minutesSince
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall

private enum class CardPrimaryAction {
    COMPLETE,
    DELIVER_ALL,
    COLLECT,
    OPEN_POS,
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PendingOrderCard(
    card: PendingOrderCardModel,
    isActiveOnPos: Boolean,
    kdsEnabled: Boolean,
    connected: Boolean,
    pendingUnitIds: Set<String>,
    closingSessionId: String?,
    nowMs: Long,
    onFulfillUnits: (List<String>) -> Unit,
    onCloseSession: () -> Unit,
    onOpenOnPos: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val numberText = if (card.serviceNumber.isNotBlank()) {
        stringResource(R.string.pending_order_number, card.serviceNumber)
    } else {
        stringResource(R.string.pending_order_number_blank)
    }
    val minutes = remember(card.createdAt, nowMs) { minutesSince(card.createdAt, nowMs) }
    val ageText = if (minutes < 1L) {
        stringResource(R.string.pending_age_just_now)
    } else {
        stringResource(R.string.pending_age_minutes, minutes)
    }
    val totalText = if (card.isEstimate) {
        stringResource(R.string.pending_estimate_total, formatVnd(card.totalVnd))
    } else {
        formatVnd(card.totalVnd)
    }
    val cardClosing = closingSessionId == card.sessionId
    val anyClosing = closingSessionId != null
    val cardFulfilling = card.allActiveUnitIds.any { it in pendingUnitIds }

    val primaryAction = when {
        card.phase == PosPhase.READY_TO_CLOSE -> CardPrimaryAction.COMPLETE
        !kdsEnabled && card.allActiveUnitIds.isNotEmpty() -> CardPrimaryAction.DELIVER_ALL
        card.phase == PosPhase.AWAITING_PAYMENT -> CardPrimaryAction.COLLECT
        else -> CardPrimaryAction.OPEN_POS
    }

    val borderColor = when {
        card.phase == PosPhase.READY_TO_CLOSE -> PosTheme.status.onSuccessContainer
        isActiveOnPos -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.outlineVariant
    }

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(
            width = if (card.phase == PosPhase.READY_TO_CLOSE || isActiveOnPos) 1.5.dp else 1.dp,
            color = borderColor,
        ),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            // Header
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = numberText,
                            style = MaterialTheme.typography.monoTitleMedium,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                        )
                        val isDineIn = card.serviceMode == ServiceMode.DINE_IN
                        val modeOrTableText = when {
                            card.tableLabel != null -> card.tableLabel
                            isDineIn -> stringResource(R.string.dine_in_no_table)
                            else -> stringResource(R.string.pending_mode_takeaway)
                        }
                        StatusChip(
                            text = modeOrTableText,
                            containerColor = if (isDineIn) {
                                MaterialTheme.colorScheme.secondaryContainer
                            } else {
                                MaterialTheme.colorScheme.surfaceContainerHighest
                            },
                            contentColor = if (isDineIn) {
                                MaterialTheme.colorScheme.onSecondaryContainer
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            modifier = Modifier.weight(1f, fill = false),
                        )
                        if (isActiveOnPos) {
                            Text(
                                text = stringResource(R.string.pending_current_order),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.primary,
                                maxLines = 1,
                            )
                        }
                    }
                    Text(
                        text = ageText,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }

                if (card.badges.isNotEmpty()) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    ) {
                        for (badge in card.badges) {
                            val (bg, fg) = badgeColors(badge)
                            StatusChip(
                                text = stringResource(badgeLabelRes(badge)),
                                containerColor = bg,
                                contentColor = fg,
                            )
                        }
                    }
                }
            }

            if (card.orderNote != null) {
                Surface(
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(R.string.pending_order_note_label, card.orderNote),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
                    )
                }
            }

            HorizontalDivider()

            // Line items
            if (card.lineItems.isEmpty()) {
                Text(
                    text = stringResource(R.string.pending_item_summary_empty),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                )
            } else {
                Column(modifier = Modifier.fillMaxWidth()) {
                    card.lineItems.forEachIndexed { index, line ->
                        PendingLineItemRow(
                            line = line,
                            kdsEnabled = kdsEnabled,
                            connected = connected,
                            lineInFlight = line.activeUnitIds.any { it in pendingUnitIds },
                            cardClosing = cardClosing,
                            onFulfillLine = { onFulfillUnits(line.activeUnitIds) },
                        )
                        if (index < card.lineItems.lastIndex) {
                            HorizontalDivider()
                        }
                    }
                }
            }

            HorizontalDivider()

            // Footer
            Surface(
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                ) {
                    if (card.progress.total > 0) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = stringResource(
                                    R.string.pending_progress,
                                    card.progress.done,
                                    card.progress.total,
                                ),
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        LinearProgressIndicator(
                            progress = { card.progress.done.toFloat() / card.progress.total.toFloat() },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = totalText,
                            style = MaterialTheme.typography.monoTitleSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )

                        if (primaryAction != CardPrimaryAction.OPEN_POS) {
                            OutlinedButton(
                                onClick = onOpenOnPos,
                                enabled = !cardClosing,
                                contentPadding = PaddingValues(horizontal = PosSpacing.md),
                                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                            ) {
                                Text(
                                    text = stringResource(R.string.pending_action_open_pos),
                                    maxLines = 1,
                                )
                            }
                        }

                        when (primaryAction) {
                            CardPrimaryAction.COMPLETE -> {
                                Button(
                                    onClick = onCloseSession,
                                    enabled = connected && !anyClosing && !cardFulfilling,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    if (cardClosing) {
                                        CircularProgressIndicator(
                                            strokeWidth = 2.dp,
                                            color = LocalContentColor.current,
                                            modifier = Modifier.size(18.dp),
                                        )
                                    } else {
                                        Text(
                                            text = stringResource(R.string.pending_action_complete),
                                            maxLines = 1,
                                        )
                                    }
                                }
                            }

                            CardPrimaryAction.DELIVER_ALL -> {
                                Button(
                                    onClick = { onFulfillUnits(card.allActiveUnitIds) },
                                    enabled = connected && !cardFulfilling && !cardClosing,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    if (cardFulfilling) {
                                        CircularProgressIndicator(
                                            strokeWidth = 2.dp,
                                            color = LocalContentColor.current,
                                            modifier = Modifier.size(18.dp),
                                        )
                                    } else {
                                        Text(
                                            text = stringResource(R.string.pending_action_deliver_all),
                                            maxLines = 1,
                                        )
                                    }
                                }
                            }

                            CardPrimaryAction.COLLECT -> {
                                Button(
                                    onClick = onOpenOnPos,
                                    enabled = !cardClosing,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    Text(
                                        text = stringResource(R.string.pending_action_collect),
                                        maxLines = 1,
                                    )
                                }
                            }

                            CardPrimaryAction.OPEN_POS -> {
                                FilledTonalButton(
                                    onClick = onOpenOnPos,
                                    enabled = !cardClosing,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    Text(
                                        text = stringResource(R.string.pending_action_open_pos),
                                        maxLines = 1,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PendingLineItemRow(
    line: PendingOrderLineItem,
    kdsEnabled: Boolean,
    connected: Boolean,
    lineInFlight: Boolean,
    cardClosing: Boolean,
    onFulfillLine: () -> Unit,
) {
    val isRemoved = line.allCancelled ||
        line.allWasted ||
        (line.kind == PendingOrderLineItemKind.SUBMITTED &&
            line.totalUnitCount > 0 &&
            line.cancelledCount + line.wastedCount == line.totalUnitCount)
    val detailText = buildList {
        line.sizeName?.let(::add)
        addAll(line.modifiers)
    }.joinToString(" · ")

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.weight(1f),
        ) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            ) {
                Text(
                    text = stringResource(R.string.pending_line_qty_name, line.quantity, line.itemName),
                    style = MaterialTheme.typography.titleSmall,
                    color = if (isRemoved) {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    } else {
                        MaterialTheme.colorScheme.onSurface
                    },
                    textDecoration = if (isRemoved) TextDecoration.LineThrough else TextDecoration.None,
                )
                if (line.roundNumber != null) {
                    StatusChip(
                        text = stringResource(R.string.pending_line_round, line.roundNumber),
                        containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                        contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (line.isRemake) {
                    StatusChip(
                        text = stringResource(R.string.pending_line_remake),
                        containerColor = PosTheme.status.warningContainer,
                        contentColor = PosTheme.status.onWarningContainer,
                    )
                }
            }

            if (detailText.isNotEmpty() || line.stationName != null) {
                val combined = buildList {
                    if (detailText.isNotEmpty()) add(detailText)
                    line.stationName?.let(::add)
                }.joinToString(" · ")
                Text(
                    text = combined,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            if (line.preparationNote != null) {
                Text(
                    text = stringResource(R.string.sales_line_note, line.preparationNote),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            if (line.hasPartialRemoval) {
                val removalSummary = buildList {
                    if (line.cancelledCount > 0) {
                        add(stringResource(R.string.pending_line_partial_cancelled, line.cancelledCount))
                    }
                    if (line.wastedCount > 0) {
                        add(stringResource(R.string.pending_line_partial_wasted, line.wastedCount))
                    }
                }.joinToString(" · ")
                if (removalSummary.isNotEmpty()) {
                    Text(
                        text = removalSummary,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        LineStatusOrAction(
            line = line,
            kdsEnabled = kdsEnabled,
            connected = connected,
            lineInFlight = lineInFlight,
            cardClosing = cardClosing,
            onFulfillLine = onFulfillLine,
        )
    }
}

@Composable
private fun LineStatusOrAction(
    line: PendingOrderLineItem,
    kdsEnabled: Boolean,
    connected: Boolean,
    lineInFlight: Boolean,
    cardClosing: Boolean,
    onFulfillLine: () -> Unit,
) {
    when (line.kind) {
        PendingOrderLineItemKind.UNSUBMITTED -> {
            StatusChip(
                text = stringResource(R.string.pending_phase_awaiting_submit),
                containerColor = PosTheme.status.warningContainer,
                contentColor = PosTheme.status.onWarningContainer,
            )
        }

        PendingOrderLineItemKind.DRAFT -> {
            StatusChip(
                text = stringResource(R.string.pending_phase_drafting),
                containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        PendingOrderLineItemKind.SUBMITTED -> {
            if (!kdsEnabled) {
                when {
                    line.activeUnitIds.isNotEmpty() -> {
                        Column(
                            horizontalAlignment = Alignment.End,
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        ) {
                            if (line.fulfilledCount > 0) {
                                StatusChip(
                                    text = stringResource(
                                        R.string.pending_line_partial_delivered,
                                        line.fulfilledCount,
                                        line.quantity,
                                    ),
                                    containerColor = PosTheme.status.infoContainer,
                                    contentColor = PosTheme.status.onInfoContainer,
                                )
                            }
                            FilledTonalButton(
                                onClick = onFulfillLine,
                                enabled = connected && !lineInFlight && !cardClosing,
                                contentPadding = PaddingValues(horizontal = PosSpacing.md),
                                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                            ) {
                                if (lineInFlight) {
                                    CircularProgressIndicator(
                                        strokeWidth = 2.dp,
                                        color = LocalContentColor.current,
                                        modifier = Modifier.size(18.dp),
                                    )
                                } else {
                                    Text(
                                        text = stringResource(R.string.pending_action_deliver_line),
                                        maxLines = 1,
                                    )
                                }
                            }
                        }
                    }

                    line.allFulfilled -> {
                        StatusChip(
                            text = stringResource(R.string.pending_unit_fulfilled),
                            containerColor = PosTheme.status.successContainer,
                            contentColor = PosTheme.status.onSuccessContainer,
                        )
                    }

                    line.allCancelled -> {
                        StatusChip(
                            text = stringResource(R.string.pending_unit_cancelled),
                            containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                            contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }

                    line.allWasted -> {
                        StatusChip(
                            text = stringResource(R.string.pending_unit_wasted),
                            containerColor = MaterialTheme.colorScheme.errorContainer,
                            contentColor = MaterialTheme.colorScheme.onErrorContainer,
                        )
                    }

                    line.cancelledCount > 0 || line.wastedCount > 0 -> {
                        KdsLineStatusChips(line = line)
                    }
                }
            } else {
                KdsLineStatusChips(line = line)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun KdsLineStatusChips(line: PendingOrderLineItem) {
    val noneRemaining = line.activeUnitIds.isEmpty() && line.fulfilledCount == 0
    val entries = buildList {
        if (line.queuedCount > 0) {
            add(
                Triple(
                    line.queuedCount,
                    R.string.pending_unit_queued,
                    MaterialTheme.colorScheme.surfaceContainerHighest to MaterialTheme.colorScheme.onSurfaceVariant,
                ),
            )
        }
        if (line.inPrepCount > 0) {
            add(
                Triple(
                    line.inPrepCount,
                    R.string.pending_unit_in_prep,
                    PosTheme.status.infoContainer to PosTheme.status.onInfoContainer,
                ),
            )
        }
        if (line.readyCount > 0) {
            add(
                Triple(
                    line.readyCount,
                    R.string.pending_unit_ready,
                    PosTheme.status.warningContainer to PosTheme.status.onWarningContainer,
                ),
            )
        }
        if (line.fulfilledCount > 0) {
            add(
                Triple(
                    line.fulfilledCount,
                    R.string.pending_unit_fulfilled,
                    PosTheme.status.successContainer to PosTheme.status.onSuccessContainer,
                ),
            )
        }
        if (line.allCancelled || (noneRemaining && line.cancelledCount > 0)) {
            add(
                Triple(
                    line.cancelledCount,
                    R.string.pending_unit_cancelled,
                    MaterialTheme.colorScheme.surfaceContainerHighest to MaterialTheme.colorScheme.onSurfaceVariant,
                ),
            )
        }
        if (line.allWasted || (noneRemaining && line.wastedCount > 0)) {
            add(
                Triple(
                    line.wastedCount,
                    R.string.pending_unit_wasted,
                    MaterialTheme.colorScheme.errorContainer to MaterialTheme.colorScheme.onErrorContainer,
                ),
            )
        }
    }
    val showCounts = entries.size > 1
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
    ) {
        for ((count, labelRes, colors) in entries) {
            val label = stringResource(labelRes)
            val text = if (showCounts) {
                stringResource(R.string.pending_unit_count_label, count, label)
            } else {
                label
            }
            StatusChip(
                text = text,
                containerColor = colors.first,
                contentColor = colors.second,
            )
        }
    }
}

@Composable
private fun StatusChip(
    text: String,
    containerColor: Color,
    contentColor: Color,
    modifier: Modifier = Modifier,
) {
    Surface(
        shape = MaterialTheme.shapes.small,
        color = containerColor,
        contentColor = contentColor,
        modifier = modifier,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
        )
    }
}

@Composable
private fun badgeColors(badge: PendingOrderStatusBadge): Pair<Color, Color> = when (badge) {
    PendingOrderStatusBadge.READY_TO_CLOSE ->
        PosTheme.status.successContainer to PosTheme.status.onSuccessContainer
    PendingOrderStatusBadge.IN_PREPARATION ->
        PosTheme.status.infoContainer to PosTheme.status.onInfoContainer
    PendingOrderStatusBadge.AWAITING_PAYMENT, PendingOrderStatusBadge.AWAITING_SUBMIT ->
        PosTheme.status.warningContainer to PosTheme.status.onWarningContainer
    PendingOrderStatusBadge.DRAFTING ->
        MaterialTheme.colorScheme.surfaceContainerHighest to MaterialTheme.colorScheme.onSurfaceVariant
}

@StringRes
private fun badgeLabelRes(badge: PendingOrderStatusBadge): Int = when (badge) {
    PendingOrderStatusBadge.READY_TO_CLOSE -> R.string.pending_phase_ready_to_close
    PendingOrderStatusBadge.IN_PREPARATION -> R.string.pending_phase_in_preparation
    PendingOrderStatusBadge.AWAITING_PAYMENT -> R.string.pending_phase_awaiting_payment
    PendingOrderStatusBadge.AWAITING_SUBMIT -> R.string.pending_phase_awaiting_submit
    PendingOrderStatusBadge.DRAFTING -> R.string.pending_phase_drafting
}
