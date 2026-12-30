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
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.feature.dinein.DineInUiState
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.rules.BillDiscountTarget
import com.laffy.openpos.feature.sales.rules.CancelAction
import com.laffy.openpos.feature.sales.rules.CancelSurface
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.cancelActionFor
import com.laffy.openpos.feature.sales.rules.canCollect
import com.laffy.openpos.feature.sales.rules.canSwitchMode
import com.laffy.openpos.feature.sales.rules.canWithdrawRound
import com.laffy.openpos.feature.sales.rules.checkHasDiscounts
import com.laffy.openpos.feature.sales.rules.deriveDineInStatus
import com.laffy.openpos.feature.sales.rules.draftSubtotal
import com.laffy.openpos.feature.sales.rules.isCheckDiscountsLocked
import com.laffy.openpos.feature.sales.rules.lineWarning
import com.laffy.openpos.feature.sales.rules.listLiveChecks
import com.laffy.openpos.feature.sales.rules.planSendToBar
import com.laffy.openpos.feature.sales.rules.resolveBillDiscountTarget
import com.laffy.openpos.feature.sales.rules.selectCancellableQueuedUnits
import com.laffy.openpos.feature.sales.rules.strandedDraftDiscount
import com.laffy.openpos.feature.sales.rules.summaryDeductions
import com.laffy.openpos.feature.sales.ui.AllocationLineRow
import com.laffy.openpos.feature.sales.ui.BillDiscountControlRow
import com.laffy.openpos.feature.sales.ui.CompactTextAction
import com.laffy.openpos.feature.sales.ui.DiscountDisplayRows
import com.laffy.openpos.feature.sales.ui.DraftOrderLineRow
import com.laffy.openpos.feature.sales.ui.OrderNoteRow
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
    state: SaleState,
    session: ServiceSession,
    dineInState: DineInUiState,
    showInlineNotice: Boolean,
    onSelectMode: (ServiceMode) -> Unit,
    onNewOrder: () -> Unit,
    onChangeTablesClick: () -> Unit,
    onMergeClick: () -> Unit,
    onLineClick: (DraftItem) -> Unit,
    onSetQuantity: (DraftItem, Int) -> Unit,
    onRemoveLine: (DraftItem) -> Unit,
    onClearDraftClick: () -> Unit,
    onSendToBar: () -> Unit,
    onWithdrawRoundClick: () -> Unit,
    onCancelUnitClick: (PreparationUnit) -> Unit,
    onCheckout: () -> Unit,
    onClose: () -> Unit,
    onAbandonTableClick: () -> Unit,
    onBackToFloor: () -> Unit,
    onDismissNotice: () -> Unit,
    modifier: Modifier = Modifier,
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
    val status = deriveDineInStatus(session)
    val sendPlan = planSendToBar(status)
    val busy = state.busy || dineInState.sending || dineInState.mutating || discountBusy
    val canMutateDraft = state.connected && !busy && state.shiftOpen == true
    val modeLocked = !canSwitchMode(session)

    val draftItems = if (status.hasEditableDraft) session.draft?.items.orEmpty() else emptyList()
    val draftEstimate = if (status.hasEditableDraft) session.draft?.estimate else null
    val estimateByLineId = draftEstimate?.items.orEmpty().associateBy { it.draftItemId }
    val hasWarningLine = draftItems.any { lineWarning(it) != null }

    val liveChecks = listLiveChecks(session)
    val unsubmittedAllocationEntries = liveChecks.flatMap { check ->
        check.allocations.filter { !it.submitted && !it.withdrawn }.map { check to it }
    }
    val submittedAllocationEntries = liveChecks.flatMap { check ->
        check.allocations.filter { it.submitted && !it.withdrawn }.map { check to it }
    }
    val cancellableUnits = selectCancellableQueuedUnits(session)

    val showClearDraft = cancelActionFor(session, CancelSurface.DRAFT) == CancelAction.CLEAR_DRAFT
    val showAbandonTable = cancelActionFor(session, CancelSurface.DINE_IN_PANEL) == CancelAction.ABANDON_TABLE
    val showWithdrawRound = canWithdrawRound(session, hasSendError = dineInState.sendError != null)

    val baseChargeVnd = liveChecks.sumOf { it.baseChargeVnd ?: it.chargeVnd }
    val totalChargeVnd = liveChecks.sumOf { it.chargeVnd }
    val totalAppliedVnd = liveChecks.sumOf { it.totalAppliedVnd }
    val owedVnd = liveChecks.filter { it.state == WireStates.OPEN }.sumOf { it.balanceVnd }
    val deductions = summaryDeductions(liveChecks)
    val hasAnyCheckDiscounts = liveChecks.any(::checkHasDiscounts) || deductions.isNotEmpty()
    val nothingBilledYet = draftItems.isNotEmpty() && baseChargeVnd == 0L && totalAppliedVnd == 0L
    val addedChargeVnd = draftEstimate?.addedChargeVnd ?: draftSubtotal(draftItems)
    val strandedDiscount = strandedDraftDiscount(session)
    val billTarget = resolveBillDiscountTarget(session)
    val billDiscountCurrent = when (billTarget) {
        is BillDiscountTarget.CheckTarget -> billTarget.current
        is BillDiscountTarget.DraftTarget -> billTarget.current
        BillDiscountTarget.Locked, BillDiscountTarget.None -> null
    }
    val showBillDiscountControl = when (billTarget) {
        is BillDiscountTarget.CheckTarget -> !status.hasMultipleOpenChecks
        is BillDiscountTarget.DraftTarget -> draftItems.isNotEmpty() || billTarget.current != null
        BillDiscountTarget.Locked, BillDiscountTarget.None -> false
    }

    val canSend = canMutateDraft && sendPlan.submit && !(sendPlan.commit && hasWarningLine)
    val canPay = canMutateDraft && canCollect(status)
    val canFinish = state.connected && !busy && status.canClose
    val showCollectBlockedHint =
        status.openCheck != null && !status.hasMultipleOpenChecks && status.draftItemCount > 0

    Column(modifier = modifier.fillMaxHeight()) {
        DineInHeader(
            session = session,
            modeLocked = modeLocked,
            connected = state.connected,
            busy = busy,
            onSelectMode = onSelectMode,
            onNewOrder = onNewOrder,
            onChangeTables = onChangeTablesClick,
            onMerge = onMergeClick,
            showClearDraft = showClearDraft,
            onClearDraft = onClearDraftClick,
            showAddOrderNote = session.orderNote.isNullOrBlank(),
            orderNoteEnabled = canMutateDraft,
            onEditOrderNoteClick = onEditOrderNoteClick,
        )

        HorizontalDivider()

        if (state.shiftClosing || state.shiftOpen == false) {
            ShiftStatusActionBanner(
                shiftClosing = state.shiftClosing,
                onGoToShift = onGoToShift,
                fullBleed = true,
            )
        }

        if (showInlineNotice && state.notice != null) {
            PosNoticeBanner(
                text = stringResource(state.notice),
                tone = PosNoticeTone.Error,
                fullBleed = true,
                onDismiss = onDismissNotice,
                dismissContentDescription = stringResource(R.string.sales_dismiss_notice),
            )
        }

        if (status.hasMultipleOpenChecks) {
            PosNoticeBanner(
                text = stringResource(R.string.dine_in_multiple_open_checks),
                tone = PosNoticeTone.Error,
                fullBleed = true,
                showWarningIcon = true,
            )
        }

        if (dineInState.sendError != null) {
            SendErrorBanner(
                message = stringResource(dineInState.sendError),
                showWithdrawButton = showWithdrawRound,
                withdrawEnabled = state.connected && !busy,
                onWithdrawClick = onWithdrawRoundClick,
            )
        }

        LazyColumn(
            contentPadding = PaddingValues(vertical = PosSpacing.xs),
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
        ) {
            if (!session.orderNote.isNullOrBlank()) {
                item(key = "order-note") {
                    OrderNoteRow(
                        note = session.orderNote,
                        enabled = canMutateDraft,
                        onEditClick = onEditOrderNoteClick,
                    )
                }
            }

            if (!status.canOrder) {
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

            if (draftItems.isEmpty() && unsubmittedAllocationEntries.isEmpty()) {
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
                items(items = draftItems, key = { "draft-${it.id}" }) { line ->
                    DraftOrderLineRow(
                        line = line,
                        estimateItem = estimateByLineId[line.id],
                        canSell = canMutateDraft,
                        canMutate = canMutateDraft,
                        onClick = { onLineClick(line) },
                        onSetQuantity = { qty -> onSetQuantity(line, qty) },
                        onRemove = { onRemoveLine(line) },
                        showDiscountControls = true,
                        discountEnabled = canMutateDraft,
                        onEditDiscount = { onEditDraftItemDiscount(line) },
                        onRemoveDiscount = { onRemoveDraftItemDiscount(line) },
                    )
                    HorizontalDivider()
                }

                if (unsubmittedAllocationEntries.isNotEmpty()) {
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
                        items = unsubmittedAllocationEntries.withIndex().toList(),
                        key = { (index, pair) -> "unsent-${pair.second.id ?: index}" },
                    ) { (_, pair) ->
                        val (check, allocation) = pair
                        AllocationLineRow(
                            allocation = allocation,
                            check = check,
                        )
                        HorizontalDivider()
                    }
                }
            }

            val showDraftEstimateSummary = draftEstimate != null &&
                draftItems.isNotEmpty() &&
                (
                    draftEstimate.discounts.any { it.amountVnd > 0L } ||
                        (draftEstimate.checkChargeVnd != null && draftEstimate.checkChargeVnd != draftEstimate.addedChargeVnd) ||
                        !nothingBilledYet
                    )
            if (showDraftEstimateSummary) {
                item(key = "draft-estimate-summary") {
                    DraftEstimateSummary(estimate = draftEstimate)
                }
            }

            // Section 2: Đã gửi bếp
            if (submittedAllocationEntries.isNotEmpty() || status.progress.total > 0 || cancellableUnits.isNotEmpty()) {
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
                            if (status.progress.total > 0) {
                                Text(
                                    text = stringResource(
                                        R.string.pending_progress,
                                        status.progress.done,
                                        status.progress.total,
                                    ),
                                    style = MaterialTheme.typography.monoBodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                        if (status.progress.total > 0) {
                            val fraction = status.progress.done.toFloat() / status.progress.total.toFloat()
                            LinearProgressIndicator(
                                progress = { fraction },
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }

                items(
                    items = submittedAllocationEntries.withIndex().toList(),
                    key = { (index, pair) -> "sent-${pair.second.id ?: index}" },
                ) { (_, pair) ->
                    val (check, allocation) = pair
                    AllocationLineRow(
                        allocation = allocation,
                        check = check,
                        showDiscountControls = !isCheckDiscountsLocked(check) &&
                            !status.hasMultipleOpenChecks,
                        discountEnabled = canMutateDraft,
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

                if (cancellableUnits.isNotEmpty()) {
                    items(
                        items = cancellableUnits,
                        key = { unit -> "cancel-unit-${unit.id}" },
                    ) { unit ->
                        CancellableUnitRow(
                            unit = unit,
                            enabled = state.connected && !busy,
                            onCancelClick = { onCancelUnitClick(unit) },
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
                if (strandedDiscount != null) {
                    StrandedDraftDiscountRow(
                        discount = strandedDiscount,
                        enabled = canMutateDraft,
                        onRemove = onRemoveStrandedDraftDiscount,
                    )
                }
                if (showBillDiscountControl) {
                    BillDiscountControlRow(
                        current = billDiscountCurrent,
                        enabled = canMutateDraft,
                        onEdit = onEditBillDiscount,
                        onRemove = onRemoveBillDiscount,
                    )
                }
                if (hasAnyCheckDiscounts) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_subtotal_label),
                        value = formatVnd(baseChargeVnd),
                        valueStyle = MaterialTheme.typography.monoBodySmall,
                    )
                    DiscountDisplayRows(lines = deductions)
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
                } else if (nothingBilledYet) {
                    PosSummaryRow(
                        label = stringResource(R.string.sales_expected_total_label),
                        value = formatVnd(addedChargeVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                        valueColor = PosTheme.status.onSuccessContainer,
                    )
                } else if (liveChecks.isNotEmpty()) {
                    PosSummaryRow(
                        label = stringResource(R.string.dine_in_owed_label),
                        value = formatVnd(owedVnd),
                        labelStyle = MaterialTheme.typography.titleMedium,
                        labelColor = MaterialTheme.colorScheme.onSurface,
                        valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                    )
                }

                DineInActions(
                    showSend = sendPlan.submit,
                    canSend = canSend,
                    sending = dineInState.sending,
                    showCollect = status.openCheck != null && !status.hasMultipleOpenChecks,
                    canCollect = canPay,
                    showCollectBlockedHint = showCollectBlockedHint,
                    showClose = status.canClose,
                    canClose = canFinish,
                    showAbandon = showAbandonTable,
                    abandonLabel = stringResource(
                        if (session.tables.isNotEmpty()) {
                            R.string.dine_in_abandon_table
                        } else {
                            R.string.dine_in_abandon_session
                        },
                    ),
                    abandonEnabled = state.connected && !busy,
                    backEnabled = !dineInState.sending,
                    onSendToBar = onSendToBar,
                    onCheckout = onCheckout,
                    onClose = onClose,
                    onAbandonTableClick = onAbandonTableClick,
                    onBackToFloor = onBackToFloor,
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
