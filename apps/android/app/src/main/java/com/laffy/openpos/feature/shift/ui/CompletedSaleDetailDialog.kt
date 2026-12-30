package com.laffy.openpos.feature.shift.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.ChargeAdjustment
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CompletedSaleCheck
import com.laffy.openpos.core.network.Payment
import com.laffy.openpos.core.network.PostSaleCorrection
import com.laffy.openpos.core.network.Refund
import com.laffy.openpos.feature.shift.rules.formatOrderNumber
import com.laffy.openpos.feature.shift.rules.formatShiftPlaceLabel
import com.laffy.openpos.feature.shift.rules.visibleCompletedSaleChecks
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSummaryRow
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodyMedium
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoLabelSmall
import com.laffy.openpos.ui.theme.monoTitleSmall
import kotlinx.coroutines.CancellationException

private const val PLACEHOLDER_DASH = "—"
private const val DISCOUNT_SCOPE_ITEM = "ITEM"
private const val ADJUSTMENT_KIND_COMP = "COMP"
private const val ADJUSTMENT_KIND_CANCELLATION = "CANCELLATION"
private const val ADJUSTMENT_KIND_WITHDRAWAL = "WITHDRAWAL"
private const val REFUND_STATE_COMPLETED = "COMPLETED"

private data class SaleItemDiscountShare(
    val label: String?,
    val amountVnd: Long,
)

/**
 * Strictly read-only completed sale detail dialog for inspecting orders from an active shift.
 *
 * Exposes no refund, comp, void, audit, or print controls; the footer contains only **Đóng**.
 */
@Composable
fun CompletedSaleDetailDialog(
    completedSaleId: String,
    loadSale: suspend (String) -> CompletedSale,
    onDismiss: () -> Unit,
) {
    var sale by remember(completedSaleId) { mutableStateOf<CompletedSale?>(null) }
    var loading by remember(completedSaleId) { mutableStateOf(true) }
    var errorRes by remember(completedSaleId) { mutableStateOf<Int?>(null) }
    var reloadTick by remember(completedSaleId) { mutableIntStateOf(0) }
    val currentLoadSale by rememberUpdatedState(loadSale)

    LaunchedEffect(completedSaleId, reloadTick) {
        loading = true
        errorRes = null
        try {
            val loaded = currentLoadSale(completedSaleId)
            sale = loaded
            loading = false
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            errorRes = messageRes(e)
            loading = false
        }
    }

    val dineInLabel = stringResource(R.string.shift_service_mode_dine_in)
    val takeawayLabel = stringResource(R.string.shift_service_mode_takeaway)
    val loadedSale = sale

    val headerTitle = if (loadedSale != null) {
        stringResource(R.string.sale_detail_title, formatOrderNumber(loadedSale.serviceNumber))
    } else {
        stringResource(R.string.sale_detail_title_plain)
    }
    val headerSubtitle = loadedSale?.let {
        val placeLabel = formatShiftPlaceLabel(
            serviceMode = it.serviceMode,
            tableNames = it.tableNames,
            takeawayLabel = takeawayLabel,
            dineInLabel = dineInLabel,
        )
        val completedAt = formatShiftShortTimestamp(it.completedAt)
        "$placeLabel · $completedAt"
    }

    PosInTreeDialog(
        onDismiss = onDismiss,
        maxWidth = 680.dp,
        maxHeight = 760.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = headerTitle,
                subtitle = headerSubtitle,
                onClose = onDismiss,
            )
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

            val currentErrorRes = errorRes
            when {
                loading && loadedSale == null -> {
                    SaleDetailLoadingState()
                }
                currentErrorRes != null && loadedSale == null -> {
                    SaleDetailErrorState(
                        errorRes = currentErrorRes,
                        onRetry = { reloadTick++ },
                    )
                }
                loadedSale != null -> {
                    SaleDetailLoadedBody(
                        sale = loadedSale,
                        modifier = Modifier
                            .weight(1f, fill = false)
                            .fillMaxWidth(),
                    )
                }
                else -> {
                    SaleDetailLoadingState()
                }
            }

            PosDialogFooter(divider = true) {
                PosPrimaryButton(
                    text = stringResource(R.string.sale_detail_close),
                    onClick = onDismiss,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

@Composable
private fun SaleDetailLoadingState() {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.md, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 240.dp)
            .padding(PosSpacing.xxl),
    ) {
        CircularProgressIndicator()
        Text(
            text = stringResource(R.string.sale_detail_loading),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun SaleDetailErrorState(
    errorRes: Int,
    onRetry: () -> Unit,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 200.dp)
            .padding(PosSpacing.xl),
    ) {
        PosNoticeBanner(
            title = stringResource(errorRes),
            body = null,
            tone = PosNoticeTone.Error,
            showWarningIcon = true,
            action = {
                OutlinedButton(
                    onClick = onRetry,
                    colors = ButtonDefaults.outlinedButtonColors(
                        contentColor = MaterialTheme.colorScheme.onErrorContainer,
                    ),
                    border = BorderStroke(
                        1.dp,
                        MaterialTheme.colorScheme.onErrorContainer.copy(alpha = 0.5f),
                    ),
                    modifier = Modifier
                        .padding(top = PosSpacing.xs)
                        .heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(
                        text = stringResource(R.string.shift_retry),
                        style = MaterialTheme.typography.labelLarge,
                        maxLines = 1,
                    )
                }
            },
        )
    }
}

@Composable
private fun SaleDetailLoadedBody(
    sale: CompletedSale,
    modifier: Modifier = Modifier,
) {
    val compact = rememberCompactWidth()
    val cashierName = sale.completedByName?.trim()?.takeIf { it.isNotEmpty() } ?: PLACEHOLDER_DASH
    val completedAt = remember(sale.completedAt) { formatShiftShortTimestamp(sale.completedAt) }
    val trimmedNote = sale.orderNote?.trim().orEmpty()

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
        modifier = modifier
            .verticalScroll(rememberScrollState())
            .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
    ) {
        Surface(
            shape = MaterialTheme.shapes.medium,
            color = MaterialTheme.colorScheme.surfaceContainerLowest,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            modifier = Modifier.fillMaxWidth(),
        ) {
            if (compact) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                ) {
                    Text(
                        text = stringResource(R.string.sale_detail_cashier, cashierName),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = stringResource(R.string.sale_detail_completed_at, completedAt),
                        style = MaterialTheme.typography.monoBodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                ) {
                    Text(
                        text = stringResource(R.string.sale_detail_cashier, cashierName),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = stringResource(R.string.sale_detail_completed_at, completedAt),
                        style = MaterialTheme.typography.monoBodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
            }
        }

        if (trimmedNote.isNotEmpty()) {
            PosNoticeBanner(
                text = stringResource(R.string.pending_order_note_label, trimmedNote),
                tone = PosNoticeTone.Warning,
            )
        }

        val visibleChecks = remember(sale.checks) { visibleCompletedSaleChecks(sale.checks) }
        visibleChecks.forEachIndexed { index, check ->
            SaleDetailCheckCard(
                check = check,
                checkNumber = index + 1,
                showHeading = visibleChecks.size > 1,
            )
        }

        if (sale.postSaleCorrections.isNotEmpty()) {
            SaleDetailCorrectionsCard(corrections = sale.postSaleCorrections)
        }
    }
}

@Composable
private fun SaleDetailCheckCard(
    check: CompletedSaleCheck,
    checkNumber: Int,
    showHeading: Boolean,
) {
    val visibleAllocations = remember(check.allocations) {
        check.allocations.filter { !it.withdrawn }
    }
    val subtotalVnd = check.baseChargeVnd ?: visibleAllocations.sumOf { it.amountVnd }
    val positiveDiscounts = remember(check.discounts) {
        check.discounts.filter { it.amountVnd > 0L }
    }
    val positiveAdjustments = remember(check.chargeAdjustments) {
        check.chargeAdjustments.filter { it.amountVnd > 0L }
    }

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.lg),
        ) {
            if (showHeading) {
                Text(
                    text = stringResource(R.string.sale_detail_check_heading, checkNumber),
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }

            if (visibleAllocations.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
                    SaleDetailSectionTitle(stringResource(R.string.sale_detail_items_section))
                    visibleAllocations.forEach { allocation ->
                        val itemDiscounts = remember(check.discounts, allocation.id) {
                            completedSaleItemDiscounts(check, allocation.id)
                        }
                        SaleDetailAllocationRow(
                            allocation = allocation,
                            discounts = itemDiscounts,
                        )
                    }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }

            Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                SaleDetailSectionTitle(stringResource(R.string.sale_detail_summary_section))
                PosSummaryRow(
                    label = stringResource(R.string.sales_subtotal_label),
                    value = formatVnd(subtotalVnd),
                    labelStyle = MaterialTheme.typography.bodyMedium,
                    valueStyle = MaterialTheme.typography.monoBodyMedium,
                )
                positiveDiscounts.forEach { discount ->
                    val label = discount.promotionName.trim().takeIf { it.isNotEmpty() }
                        ?: stringResource(R.string.sales_discount_default)
                    PosSummaryRow(
                        label = label,
                        value = "-${formatVnd(discount.amountVnd)}",
                        labelStyle = MaterialTheme.typography.bodyMedium,
                        valueStyle = MaterialTheme.typography.monoBodyMedium,
                        valueColor = PosTheme.status.onSuccessContainer,
                    )
                }
                positiveAdjustments.forEach { adjustment ->
                    SaleDetailAdjustmentSummaryRow(adjustment = adjustment)
                }
                HorizontalDivider(
                    color = MaterialTheme.colorScheme.outlineVariant,
                    modifier = Modifier.padding(vertical = PosSpacing.xs),
                )
                PosSummaryRow(
                    label = stringResource(R.string.sale_detail_final_total),
                    value = formatVnd(check.chargeVnd),
                    labelStyle = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
                    valueStyle = MaterialTheme.typography.monoTitleSmall.copy(fontWeight = FontWeight.SemiBold),
                    labelColor = MaterialTheme.colorScheme.onSurface,
                    valueColor = MaterialTheme.colorScheme.onSurface,
                )
            }

            if (check.payments.isNotEmpty()) {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
                    SaleDetailSectionTitle(stringResource(R.string.sale_detail_payments_section))
                    check.payments.forEach { payment ->
                        SaleDetailPaymentRow(payment = payment)
                    }
                }
            }

            if (check.refunds.isNotEmpty()) {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
                    SaleDetailSectionTitle(stringResource(R.string.sale_detail_refunds_section))
                    check.refunds.forEach { refund ->
                        SaleDetailRefundRow(refund = refund)
                    }
                }
            }
        }
    }
}

@Composable
private fun SaleDetailAllocationRow(
    allocation: Allocation,
    discounts: List<SaleItemDiscountShare>,
) {
    val qty = allocation.allocatedQuantity ?: allocation.committedQuantity ?: 0
    val sizeLabel = allocation.sizeName?.trim()?.takeIf { it.isNotEmpty() }
    val modifierText = remember(allocation.modifiers) {
        allocation.modifiers
            .map { it.optionName.trim() }
            .filter { it.isNotEmpty() }
            .joinToString(", ")
    }
    val prepNote = allocation.preparationNote?.trim()?.takeIf { it.isNotEmpty() }
    val compact = rememberCompactWidth()

    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        if (compact) {
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = "${qty}×",
                    style = MaterialTheme.typography.monoBodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
                SaleDetailAllocationDetails(
                    name = allocation.name,
                    sizeLabel = sizeLabel,
                    modifierText = modifierText,
                    prepNote = prepNote,
                    modifier = Modifier.weight(1f),
                )
            }
            Text(
                text = formatVnd(allocation.amountVnd),
                style = MaterialTheme.typography.monoTitleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                modifier = Modifier.align(Alignment.End),
            )
        } else {
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = "${qty}×",
                    style = MaterialTheme.typography.monoBodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
                SaleDetailAllocationDetails(
                    name = allocation.name,
                    sizeLabel = sizeLabel,
                    modifierText = modifierText,
                    prepNote = prepNote,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    text = formatVnd(allocation.amountVnd),
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                )
            }
        }

        discounts.forEach { share ->
            val label = share.label ?: stringResource(R.string.sales_discount_default)
            PosSummaryRow(
                label = label,
                value = "-${formatVnd(share.amountVnd)}",
                labelStyle = MaterialTheme.typography.labelSmall,
                valueStyle = MaterialTheme.typography.monoLabelSmall,
                labelColor = MaterialTheme.colorScheme.onSurfaceVariant,
                valueColor = PosTheme.status.onSuccessContainer,
                modifier = Modifier.padding(start = PosSpacing.xl),
            )
        }
    }
}

@Composable
private fun SaleDetailAllocationDetails(
    name: String,
    sizeLabel: String?,
    modifierText: String,
    prepNote: String?,
    modifier: Modifier = Modifier,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(2.dp),
        modifier = modifier,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        ) {
            Text(
                text = name,
                style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.Medium),
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false),
            )
            if (sizeLabel != null) {
                Text(
                    text = sizeLabel,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
            }
        }
        if (modifierText.isNotEmpty()) {
            Text(
                text = modifierText,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (prepNote != null) {
            Text(
                text = prepNote,
                style = MaterialTheme.typography.bodySmall,
                color = PosTheme.status.onWarningContainer,
            )
        }
    }
}

@Composable
private fun SaleDetailAdjustmentSummaryRow(adjustment: ChargeAdjustment) {
    val label = when (adjustment.kind) {
        ADJUSTMENT_KIND_COMP -> stringResource(R.string.sale_detail_comp_label)
        ADJUSTMENT_KIND_CANCELLATION -> stringResource(R.string.sales_adjustment_cancellation)
        ADJUSTMENT_KIND_WITHDRAWAL -> stringResource(R.string.sales_adjustment_withdrawal)
        else -> adjustment.kind.ifBlank { stringResource(R.string.sale_detail_comp_label) }
    }
    val detailText = formatCompReasonNote(
        reason = adjustment.reason,
        note = adjustment.note,
        translateCompReason = adjustment.kind == ADJUSTMENT_KIND_COMP,
    )

    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        PosSummaryRow(
            label = label,
            value = "-${formatVnd(adjustment.amountVnd)}",
            labelStyle = MaterialTheme.typography.bodyMedium,
            valueStyle = MaterialTheme.typography.monoBodyMedium,
            valueColor = PosTheme.status.onWarningContainer,
        )
        if (detailText.isNotEmpty()) {
            Text(
                text = detailText,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun SaleDetailPaymentRow(payment: Payment) {
    val voidInfo = payment.void
    val isVoided = voidInfo != null
    val methodLabel = shiftPaymentMethodLabelRes(payment.method)?.let { stringResource(it) }
        ?: payment.method?.takeIf { it.isNotBlank() }
        ?: PLACEHOLDER_DASH
    val txRef = payment.transactionReference?.trim()?.takeIf { it.isNotEmpty() }

    Surface(
        shape = MaterialTheme.shapes.small,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(2.dp),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .alpha(if (isVoided) 0.6f else 1f),
            ) {
                Text(
                    text = methodLabel,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        textDecoration = if (isVoided) TextDecoration.LineThrough else TextDecoration.None,
                    ),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    text = formatVnd(payment.appliedAmountVnd),
                    style = MaterialTheme.typography.monoTitleSmall.copy(
                        textDecoration = if (isVoided) TextDecoration.LineThrough else TextDecoration.None,
                    ),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                )
            }
            if (txRef != null) {
                Text(
                    text = stringResource(R.string.sale_detail_tx_ref, txRef),
                    style = MaterialTheme.typography.monoLabelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (voidInfo != null) {
                val voidReason = formatVoidReason(voidInfo.reason)
                val voidNote = voidInfo.note?.trim()?.takeIf { it.isNotEmpty() }
                val line = listOfNotNull(
                    stringResource(R.string.sale_detail_payment_voided),
                    voidReason.takeIf { it.isNotEmpty() },
                    voidNote,
                ).joinToString(" · ")
                Text(
                    text = line,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            }
        }
    }
}

@Composable
private fun SaleDetailRefundRow(refund: Refund) {
    val isCompleted = refund.completion != null || refund.state == REFUND_STATE_COMPLETED
    val methodLabel = shiftPaymentMethodLabelRes(refund.method)?.let { stringResource(it) }
        ?: refund.method?.takeIf { it.isNotBlank() }
        ?: PLACEHOLDER_DASH
    val statusLabel = stringResource(
        if (isCompleted) R.string.sale_detail_refund_completed else R.string.sale_detail_refund_pending,
    )
    val reasonLabel = formatRefundReason(refund.reason)
    val metaLine = listOfNotNull(
        statusLabel,
        reasonLabel.takeIf { it.isNotEmpty() },
    ).joinToString(" · ")
    val txRef = refund.completion?.transactionReference?.trim()?.takeIf { it.isNotEmpty() }

    Surface(
        shape = MaterialTheme.shapes.small,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(2.dp),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = stringResource(R.string.sale_detail_refund_row, methodLabel),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    text = formatVnd(refund.amountVnd),
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                )
            }
            Text(
                text = metaLine,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (txRef != null) {
                Text(
                    text = stringResource(R.string.sale_detail_tx_ref, txRef),
                    style = MaterialTheme.typography.monoLabelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun SaleDetailCorrectionsCard(corrections: List<PostSaleCorrection>) {
    // A single post-sale refund can allocate across multiple comps, so deduplicate by ID.
    val uniqueRefunds = remember(corrections) {
        LinkedHashMap<String, Refund>().apply {
            corrections.forEachIndexed { correctionIndex, correction ->
                correction.refunds.forEachIndexed { refundIndex, refund ->
                    val key = refund.id?.takeIf { it.isNotBlank() }
                        ?: "post-sale-refund-$correctionIndex-$refundIndex"
                    put(key, refund)
                }
            }
        }
    }

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.lg),
        ) {
            SaleDetailSectionTitle(stringResource(R.string.sale_detail_corrections_section))

            corrections.forEach { correction ->
                // Backend emits post-sale comp reason/note on correction.comp (not adjustment).
                val reasonNote = formatCompReasonNote(
                    reason = correction.comp.reason,
                    note = correction.comp.note,
                    translateCompReason = true,
                )
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = stringResource(R.string.sale_detail_comp_label),
                                style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.Medium),
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier.weight(1f),
                            )
                            Text(
                                text = formatVnd(correction.comp.amountVnd),
                                style = MaterialTheme.typography.monoTitleSmall,
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                            )
                        }
                        if (reasonNote.isNotEmpty()) {
                            Text(
                                text = reasonNote,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }

            uniqueRefunds.values.forEach { refund ->
                SaleDetailRefundRow(refund = refund)
            }

            corrections.forEach { correction ->
                if (correction.outstandingRefundVnd > 0L) {
                    PosNoticeBanner(
                        text = stringResource(
                            R.string.sale_detail_outstanding_refund,
                            formatVnd(correction.outstandingRefundVnd),
                        ),
                        tone = PosNoticeTone.Warning,
                    )
                }
            }
        }
    }
}

@Composable
private fun SaleDetailSectionTitle(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.labelLarge,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

private fun completedSaleItemDiscounts(
    check: CompletedSaleCheck,
    allocationId: String?,
): List<SaleItemDiscountShare> {
    if (allocationId.isNullOrBlank()) return emptyList()
    return check.discounts.mapNotNull { discount ->
        if (discount.scope != DISCOUNT_SCOPE_ITEM) return@mapNotNull null
        val shareSum = discount.allocations
            .filter { it.chargeAllocationId == allocationId }
            .sumOf { it.amountVnd }
        if (shareSum <= 0L) {
            null
        } else {
            SaleItemDiscountShare(
                label = discount.promotionName.trim().takeIf { it.isNotEmpty() },
                amountVnd = shareSum,
            )
        }
    }
}

@Composable
private fun formatCompReasonNote(
    reason: String?,
    note: String?,
    translateCompReason: Boolean,
): String {
    val reasonText = if (translateCompReason) {
        formatCompReason(reason)
    } else {
        reason?.trim().orEmpty()
    }
    val noteText = note?.trim().orEmpty()
    return listOfNotNull(
        reasonText.takeIf { it.isNotEmpty() },
        noteText.takeIf { it.isNotEmpty() },
    ).joinToString(" · ")
}

@Composable
private fun formatCompReason(code: String?): String =
    reasonLabel(code, compReasonLabelRes(code))

@Composable
private fun formatRefundReason(code: String?): String =
    reasonLabel(code, refundReasonLabelRes(code))

@Composable
private fun formatVoidReason(code: String?): String =
    reasonLabel(code, voidReasonLabelRes(code))

@Composable
private fun reasonLabel(code: String?, @StringRes labelRes: Int?): String {
    val trimmed = code?.trim().orEmpty()
    if (trimmed.isEmpty()) return ""
    return labelRes?.let { stringResource(it) } ?: trimmed
}

@StringRes
private fun compReasonLabelRes(code: String?): Int? = when (code?.trim()) {
    "CAFE_ERROR" -> R.string.sale_detail_reason_cafe_error
    "QUALITY_FAILURE" -> R.string.sale_detail_comp_reason_quality_failure
    "SERVICE_RECOVERY" -> R.string.sale_detail_comp_reason_service_recovery
    "OTHER" -> R.string.sale_detail_reason_other
    else -> null
}

@StringRes
private fun refundReasonLabelRes(code: String?): Int? = when (code?.trim()) {
    "CUSTOMER_REQUEST" -> R.string.sale_detail_refund_reason_customer_request
    "ITEM_UNAVAILABLE" -> R.string.sale_detail_refund_reason_item_unavailable
    "CAFE_ERROR" -> R.string.sale_detail_reason_cafe_error
    "OTHER" -> R.string.sale_detail_reason_other
    else -> null
}

@StringRes
private fun voidReasonLabelRes(code: String?): Int? = when (code?.trim()) {
    "DUPLICATE_PAYMENT" -> R.string.sale_detail_void_reason_duplicate_payment
    "WRONG_AMOUNT" -> R.string.sale_detail_void_reason_wrong_amount
    "WRONG_METHOD" -> R.string.sale_detail_void_reason_wrong_method
    "PAYMENT_RECORDED_IN_ERROR" -> R.string.sale_detail_void_reason_recorded_in_error
    "OTHER" -> R.string.sale_detail_reason_other
    else -> null
}
