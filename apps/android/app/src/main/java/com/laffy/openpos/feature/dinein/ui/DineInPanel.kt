package com.laffy.openpos.feature.dinein.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.feature.sales.rules.SessionPanelModel
import com.laffy.openpos.feature.sales.ui.AllocationLineRow
import com.laffy.openpos.feature.sales.ui.BillDiscountControlRow
import com.laffy.openpos.feature.sales.ui.CompactTextAction
import com.laffy.openpos.feature.sales.ui.DiscountDisplayRows
import com.laffy.openpos.feature.sales.ui.DraftOrderLineRow
import com.laffy.openpos.feature.sales.ui.OrderNoteRow
import com.laffy.openpos.feature.sales.ui.OrderPanelActions
import com.laffy.openpos.feature.sales.ui.ShiftStatusActionBanner
import com.laffy.openpos.feature.sales.ui.StrandedDraftDiscountRow
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSummaryRow
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoHeadlineSmall
import com.laffy.openpos.ui.theme.monoTitleSmall



private enum class DineInPrimaryAction { SEND, COLLECT, CLOSE }

/**
 * Right-panel workspace for active dine-in sessions: draft round editing, submitted
 * allocations and preparation progress, cancellable queued units, recovery alerts,
 * financial summary, and priority-ordered action footer.
 */
@Composable
fun DineInPanel(
    model: SessionPanelModel.DineIn,
    actions: OrderPanelActions,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxHeight()) {
        DineInHeader(
            model = model,
            actions = actions,
        )

        HorizontalDivider()

        if (model.shiftBannerVisible) {
            ShiftStatusActionBanner(
                shiftClosing = model.shiftClosing,
                onGoToShift = actions.onGoToShift,
                fullBleed = true,
            )
        }

        val noticeRes = model.inlineNoticeRes
        if (noticeRes != null) {
            PosNoticeBanner(
                text = stringResource(noticeRes),
                tone = PosNoticeTone.Error,
                fullBleed = true,
                onDismiss = actions.onDismissNotice,
                dismissContentDescription = stringResource(R.string.sales_dismiss_notice),
            )
        }

        if (model.showMultipleOpenChecksWarning) {
            PosNoticeBanner(
                text = stringResource(R.string.dine_in_multiple_open_checks),
                tone = PosNoticeTone.Error,
                fullBleed = true,
                showWarningIcon = true,
            )
        }

        val sendErrorRes = model.sendErrorRes
        if (sendErrorRes != null) {
            SendErrorBanner(
                message = stringResource(sendErrorRes),
                showWithdrawButton = model.showWithdrawRound,
                withdrawEnabled = model.withdrawEnabled,
                onWithdrawClick = actions.onWithdrawRoundClick,
            )
        }

        LazyColumn(
            contentPadding = PaddingValues(vertical = PosSpacing.xs),
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
        ) {
            if (!model.orderNote.isNullOrBlank()) {
                item(key = "order-note") {
                    OrderNoteRow(
                        note = model.orderNote,
                        enabled = model.canAct,
                        onEditClick = actions.onEditOrderNoteClick,
                    )
                }
            }

            if (model.showCannotOrderWarning) {
                item(key = "cannot-order-warning") {
                    PosNoticeBanner(
                        text = stringResource(R.string.dine_in_send_first_hint),
                        tone = PosNoticeTone.Warning,
                        showWarningIcon = true,
                        modifier = Modifier.padding(
                            horizontal = PosSpacing.lg,
                            vertical = PosSpacing.xs,
                        ),
                    )
                }
            }

            if (model.showEmptyRound) {
                item(key = "empty-draft-round") {
                    Text(
                        text = stringResource(R.string.dine_in_empty_round),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                    )
                }
            } else {
                items(items = model.draftItems, key = { "draft-${it.id}" }) { line ->
                    DraftOrderLineRow(
                        line = line,
                        estimateItem = model.estimateByLineId[line.id],
                        canSell = model.canAct,
                        canMutate = model.canAct,
                        onClick = { actions.onLineClick(line) },
                        onSetQuantity = { qty -> actions.onSetQuantity(line, qty) },
                        onRemove = { actions.onRemoveLine(line) },
                        showDiscountControls = true,
                        discountEnabled = model.canAct,
                        onEditDiscount = { actions.onEditDraftItemDiscount(line) },
                        onRemoveDiscount = { actions.onRemoveDraftItemDiscount(line) },
                    )
                    HorizontalDivider()
                }

                if (model.unsubmittedAllocationRows.isNotEmpty()) {
                    item(key = "unsubmitted-label") {
                        Text(
                            text = stringResource(R.string.pending_phase_awaiting_submit),
                            style = MaterialTheme.typography.labelMedium,
                            color = PosTheme.status.onWarningContainer,
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.xs),
                        )
                    }
                    items(
                        items = model.unsubmittedAllocationRows.withIndex().toList(),
                        key = { (index, row) -> "unsent-${row.allocation.id ?: index}" },
                    ) { (_, row) ->
                        AllocationLineRow(
                            allocation = row.allocation,
                            check = row.check,
                        )
                        HorizontalDivider()
                    }
                }
            }

            if (model.showDraftEstimateSummary) {
                val estimate = model.draftEstimate
                if (estimate != null) {
                    item(key = "draft-estimate-summary") {
                        DraftEstimateSummary(estimate = estimate)
                    }
                }
            }

            if (model.showSentSection) {
                item(key = "section-sent-divider") {
                    HorizontalDivider(modifier = Modifier.padding(top = PosSpacing.sm))
                }
                item(key = "section-sent-header") {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(
                                start = PosSpacing.lg,
                                end = PosSpacing.lg,
                                top = PosSpacing.md,
                                bottom = PosSpacing.xs,
                            ),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = stringResource(R.string.dine_in_round_sent),
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                            if (model.progress.total > 0) {
                                Text(
                                    text = stringResource(
                                        R.string.pending_progress,
                                        model.progress.done,
                                        model.progress.total,
                                    ),
                                    style = MaterialTheme.typography.monoBodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                        if (model.progress.total > 0) {
                            val fraction = model.progress.done.toFloat() / model.progress.total.toFloat()
                            LinearProgressIndicator(
                                progress = { fraction },
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }

                items(
                    items = model.submittedAllocationRows.withIndex().toList(),
                    key = { (index, row) -> "sent-${row.allocation.id ?: index}" },
                ) { (_, row) ->
                    AllocationLineRow(
                        allocation = row.allocation,
                        check = row.check,
                        showDiscountControls = row.showDiscountControls,
                        discountEnabled = model.canAct,
                        onEditDiscount = {
                            row.allocation.committedItemId?.let { id ->
                                actions.onEditCommittedItemDiscount(id, row.allocation.manualDiscount)
                            }
                        },
                        onRemoveDiscount = {
                            row.allocation.committedItemId?.let(actions.onRemoveCommittedItemDiscount)
                        },
                    )
                    HorizontalDivider()
                }

                if (model.cancellableUnits.isNotEmpty()) {
                    items(
                        items = model.cancellableUnits,
                        key = { unit -> "cancel-unit-${unit.id}" },
                    ) { unit ->
                        CancellableUnitRow(
                            unit = unit,
                            enabled = model.connected && !model.effectiveBusy,
                            onCancelClick = { actions.onCancelUnitClick(unit) },
                        )
                        HorizontalDivider()
                    }
                }
            }
        }

        // Fixed footer: financial summary + DineInActions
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
                val strandedDiscount = model.strandedDiscount
                if (strandedDiscount != null) {
                    StrandedDraftDiscountRow(
                        discount = strandedDiscount,
                        enabled = model.canAct,
                        onRemove = actions.onRemoveStrandedDraftDiscount,
                    )
                }
                if (model.billDiscountControl.visible) {
                    BillDiscountControlRow(
                        current = model.billDiscountControl.current,
                        enabled = model.billDiscountControl.enabled,
                        onEdit = actions.onEditBillDiscount,
                        onRemove = actions.onRemoveBillDiscount,
                    )
                }
                if (model.hasAnyCheckDiscounts) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_subtotal_label),
                        value = formatVnd(model.money.baseChargeVnd),
                        valueStyle = MaterialTheme.typography.monoBodySmall,
                    )
                    DiscountDisplayRows(lines = model.money.deductions)
                    PosSummaryRow(
                        label = stringResource(R.string.sales_payable_label),
                        value = formatVnd(
                            if (model.money.totalAppliedVnd > 0L) {
                                model.money.totalChargeVnd
                            } else {
                                model.money.owedVnd
                            },
                        ),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                    )
                    if (model.showOwedRowInCheckSummary) {
                        PosSummaryRow(
                            label = stringResource(R.string.dine_in_owed_label),
                            value = formatVnd(model.money.owedVnd),
                            labelStyle = MaterialTheme.typography.titleSmall,
                            labelColor = MaterialTheme.colorScheme.onSurfaceVariant,
                            valueStyle = MaterialTheme.typography.monoTitleSmall,
                        )
                    }
                } else if (model.showExpectedTotal) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_expected_total_label),
                        value = formatVnd(model.expectedTotalVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                        valueColor = PosTheme.status.onSuccessContainer,
                    )
                } else if (model.showOwedSummary) {
                    PosSummaryRow(
                        label = stringResource(R.string.dine_in_owed_label),
                        value = formatVnd(model.money.owedVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                    )
                }

                DineInActions(
                    showSend = model.showSend,
                    canSend = model.canSend,
                    sending = model.sending,
                    showCollect = model.showCollect,
                    canCollect = model.canCollect,
                    showCollectBlockedHint = model.showCollectBlockedHint,
                    showClose = model.showClose,
                    canClose = model.canClose,
                    showAbandon = model.showAbandonTable,
                    abandonLabel = stringResource(
                        if (model.abandonUsesTableLabel) {
                            R.string.dine_in_abandon_table
                        } else {
                            R.string.dine_in_abandon_session
                        },
                    ),
                    abandonEnabled = model.abandonEnabled,
                    backEnabled = model.backEnabled,
                    onSendToBar = actions.onSendToBar,
                    onCheckout = actions.onCheckout,
                    onClose = actions.onClose,
                    onAbandonTableClick = actions.onAbandonTableClick,
                    onBackToFloor = actions.onBackToFloor,
                )
            }
        }
    }
}

@Composable
private fun SendErrorBanner(
    message: String,
    showWithdrawButton: Boolean,
    withdrawEnabled: Boolean,
    onWithdrawClick: () -> Unit,
) {
    PosNoticeBanner(
        tone = PosNoticeTone.Warning,
        fullBleed = true,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Icon(
                    painter = painterResource(R.drawable.ic_warning),
                    contentDescription = null,
                    modifier = Modifier.size(20.dp),
                )
                Text(
                    text = message,
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.weight(1f),
                )
            }
            if (showWithdrawButton) {
                Button(
                    onClick = onWithdrawClick,
                    enabled = withdrawEnabled,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError,
                    ),
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(
                        text = stringResource(R.string.withdraw_title),
                        maxLines = 1,
                    )
                }
            }
        }
    }
}

@Composable
private fun DraftEstimateSummary(estimate: Estimate) {
    val discounts = estimate.discounts.filter { it.amountVnd > 0L }
    Surface(
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
        shape = MaterialTheme.shapes.small,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
        ) {
            PosSummaryRow(
                label = stringResource(R.string.sales_subtotal_label),
                value = formatVnd(estimate.draftSubtotalVnd),
                valueStyle = MaterialTheme.typography.monoBodySmall,
            )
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
            PosSummaryRow(
                label = stringResource(R.string.sales_expected_total_label),
                value = formatVnd(estimate.addedChargeVnd),
                labelStyle = MaterialTheme.typography.titleSmall,
                labelColor = MaterialTheme.colorScheme.onSurface,
                valueStyle = MaterialTheme.typography.monoTitleSmall,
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
        }
    }
}

@Composable
private fun CancellableUnitRow(
    unit: PreparationUnit,
    enabled: Boolean,
    onCancelClick: () -> Unit,
) {
    val displayName = buildList {
        unit.itemName?.takeIf { it.isNotBlank() }?.let(::add)
        unit.sizeName?.takeIf { it.isNotBlank() }?.let(::add)
    }.joinToString(" · ").ifBlank { "—" }

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier
            .fillMaxWidth()
            .padding(
                start = PosSpacing.lg,
                end = PosSpacing.sm,
                top = PosSpacing.xs,
                bottom = PosSpacing.xs,
            ),
    ) {
        Text(
            text = displayName,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        TextButton(
            onClick = onCancelClick,
            enabled = enabled,
            colors = ButtonDefaults.textButtonColors(
                contentColor = MaterialTheme.colorScheme.error,
            ),
            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
        ) {
            Text(
                text = stringResource(R.string.cancel_unit_button),
                maxLines = 1,
            )
        }
    }
}

@Composable
private fun DineInActions(
    showSend: Boolean,
    canSend: Boolean,
    sending: Boolean,
    showCollect: Boolean,
    canCollect: Boolean,
    showCollectBlockedHint: Boolean,
    showClose: Boolean,
    canClose: Boolean,
    showAbandon: Boolean,
    abandonLabel: String,
    abandonEnabled: Boolean,
    backEnabled: Boolean,
    onSendToBar: () -> Unit,
    onCheckout: () -> Unit,
    onClose: () -> Unit,
    onAbandonTableClick: () -> Unit,
    onBackToFloor: () -> Unit,
) {
    val primaryAction = when {
        canSend -> DineInPrimaryAction.SEND
        canCollect -> DineInPrimaryAction.COLLECT
        canClose -> DineInPrimaryAction.CLOSE
        else -> null
    }

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (showSend) {
            ActionSlot(
                text = stringResource(R.string.sales_action_submit),
                isPrimary = primaryAction == DineInPrimaryAction.SEND,
                enabled = canSend,
                loading = sending,
                onClick = onSendToBar,
            )
        }

        if (showCollect) {
            if (showCollectBlockedHint) {
                Text(
                    text = stringResource(R.string.dine_in_collect_blocked_by_draft),
                    style = MaterialTheme.typography.bodySmall,
                    color = PosTheme.status.onWarningContainer,
                )
            }
            ActionSlot(
                text = stringResource(R.string.sales_action_checkout),
                isPrimary = primaryAction == DineInPrimaryAction.COLLECT,
                enabled = canCollect,
                loading = false,
                onClick = onCheckout,
            )
        }

        if (showClose) {
            ActionSlot(
                text = stringResource(R.string.sales_action_close),
                isPrimary = primaryAction == DineInPrimaryAction.CLOSE,
                enabled = canClose,
                loading = false,
                onClick = onClose,
            )
        }

        Row(
            horizontalArrangement = if (showAbandon) Arrangement.SpaceBetween else Arrangement.End,
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.fillMaxWidth(),
        ) {
            if (showAbandon) {
                CompactTextAction(
                    text = abandonLabel,
                    onClick = onAbandonTableClick,
                    enabled = abandonEnabled,
                    color = MaterialTheme.colorScheme.error,
                )
            }
            CompactTextAction(
                text = stringResource(R.string.dine_in_back_to_floor),
                onClick = onBackToFloor,
                enabled = backEnabled,
            )
        }
    }
}

@Composable
private fun ActionSlot(
    text: String,
    isPrimary: Boolean,
    enabled: Boolean,
    loading: Boolean,
    onClick: () -> Unit,
) {
    if (isPrimary) {
        PosPrimaryButton(
            text = text,
            onClick = onClick,
            enabled = enabled,
            loading = loading,
            minHeight = PosSpacing.touchTarget,
            modifier = Modifier.fillMaxWidth(),
        )
    } else {
        OutlinedButton(
            onClick = onClick,
            enabled = enabled && !loading,
            contentPadding = PaddingValues(horizontal = PosSpacing.md, vertical = PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 42.dp),
        ) {
            Text(
                text = text,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 1,
            )
        }
    }
}
