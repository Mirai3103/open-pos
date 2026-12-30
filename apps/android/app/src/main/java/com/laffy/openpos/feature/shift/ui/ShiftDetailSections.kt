package com.laffy.openpos.feature.shift.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.ShiftCategoryBreakdown
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailCashMovement
import com.laffy.openpos.core.network.ShiftDetailOrderRow
import com.laffy.openpos.core.network.ShiftManualDiscountStaffRow
import com.laffy.openpos.core.network.ShiftPaymentMethodBreakdown
import com.laffy.openpos.core.network.ShiftPromotionsSummary
import com.laffy.openpos.core.network.ShiftServiceModeBreakdown
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.core.network.ShiftUnpaidSessionRow
import com.laffy.openpos.core.network.ShiftUnpaidSummary
import com.laffy.openpos.feature.shift.rules.CashMovementMethod
import com.laffy.openpos.feature.shift.rules.CashMovementReason
import com.laffy.openpos.feature.shift.rules.formatMovementReasonText
import com.laffy.openpos.feature.shift.rules.formatOrderNumber
import com.laffy.openpos.feature.shift.rules.formatShiftPlaceLabel
import com.laffy.openpos.feature.shift.rules.formatShiftTimeOnly
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodyMedium
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoLabelSmall
import com.laffy.openpos.ui.theme.monoTitleLarge
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall

private const val PLACEHOLDER_DASH = "—"
private const val PAYMENT_METHOD_CASH = "CASH"
private const val PAYMENT_METHOD_MANUAL_QR = "MANUAL_QR"
private const val SERVICE_MODE_DINE_IN = "DINE_IN"
private const val SERVICE_MODE_TAKEAWAY = "TAKEAWAY"
private val KPI_FIVE_COLUMN_MIN_WIDTH = 820.dp
private val CATEGORY_QTY_COL_WIDTH = 56.dp
private val CATEGORY_REVENUE_COL_WIDTH = 128.dp

fun shiftStaffDisplayName(staff: ShiftStaffSummary?): String =
    staff?.displayName?.trim()?.takeIf { it.isNotEmpty() } ?: PLACEHOLDER_DASH

@StringRes
fun shiftPaymentMethodLabelRes(method: String?): Int? = when (method) {
    PAYMENT_METHOD_CASH -> R.string.shift_payment_method_cash
    PAYMENT_METHOD_MANUAL_QR -> R.string.shift_payment_method_manual_qr
    else -> null
}

@StringRes
fun shiftServiceModeLabelRes(mode: String?): Int? = when (mode) {
    SERVICE_MODE_DINE_IN -> R.string.shift_service_mode_dine_in
    SERVICE_MODE_TAKEAWAY -> R.string.shift_service_mode_takeaway
    else -> null
}

@StringRes
fun shiftMovementReasonLabelRes(reason: String?): Int? = when (reason) {
    CashMovementReason.ADD_CHANGE_FUND.name -> R.string.shift_cash_movement_reason_add_change_fund
    CashMovementReason.REMOVE_EXCESS_FLOAT.name -> R.string.shift_cash_movement_reason_remove_excess_float
    CashMovementReason.SAFE_DROP.name -> R.string.shift_cash_movement_reason_safe_drop
    CashMovementReason.OTHER.name -> R.string.shift_cash_movement_reason_other
    else -> null
}

/**
 * Scrollable list of completed orders in an active shift.
 *
 * Uses [LazyColumn]; callers must provide a bounded height (for example `Modifier.weight(1f)`)
 * and must not nest this inside a `verticalScroll` container.
 */
@Composable
fun ShiftOrdersList(
    orders: List<ShiftDetailOrderRow>,
    onOrderClick: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    if (orders.isEmpty()) {
        ShiftEmptyStateMessage(
            text = stringResource(R.string.shift_orders_empty),
            modifier = modifier,
        )
        return
    }

    val dineInLabel = stringResource(R.string.shift_service_mode_dine_in)
    val takeawayLabel = stringResource(R.string.shift_service_mode_takeaway)

    LazyColumn(modifier = modifier) {
        itemsIndexed(
            items = orders,
            key = { index, order ->
                order.completedSaleId.takeIf { it.isNotBlank() } ?: "order-$index-${order.serviceNumber}"
            },
        ) { index, order ->
            ShiftOrderRow(
                order = order,
                dineInLabel = dineInLabel,
                takeawayLabel = takeawayLabel,
                onClick = { onOrderClick(order.completedSaleId) },
            )
            if (index < orders.lastIndex) {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ShiftOrderRow(
    order: ShiftDetailOrderRow,
    dineInLabel: String,
    takeawayLabel: String,
    onClick: () -> Unit,
) {
    val placeLabel = formatShiftPlaceLabel(
        serviceMode = order.serviceMode,
        tableNames = order.tableNames,
        takeawayLabel = takeawayLabel,
        dineInLabel = dineInLabel,
    )
    val completedTime = remember(order.completedAt) { formatShiftTimeOnly(order.completedAt) }
    val modeLabel = shiftServiceModeLabelRes(order.serviceMode)?.let { stringResource(it) }
    val distinctMethods = remember(order.paymentMethods) {
        order.paymentMethods.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
    }
    val canOpen = order.completedSaleId.isNotBlank()
    val compact = rememberCompactWidth()
    val rowModifier = Modifier
        .fillMaxWidth()
        .heightIn(min = 60.dp)
        .clickable(enabled = canOpen, onClick = onClick)
        .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md)

    if (compact) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = rowModifier,
        ) {
            ShiftOrderHeading(
                orderNumber = formatOrderNumber(order.serviceNumber),
                modeLabel = modeLabel,
                serviceMode = order.serviceMode,
                placeLabel = placeLabel,
                completedTime = completedTime,
                modifier = Modifier.fillMaxWidth(),
            )

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier.weight(1f),
                ) {
                    ShiftOrderMethodBadges(methods = distinctMethods)
                }
                Text(
                    text = formatVnd(order.netTotalVnd),
                    style = MaterialTheme.typography.monoTitleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                )
            }

            if (order.postSaleCompVnd > 0L) {
                Text(
                    text = stringResource(
                        R.string.shift_orders_post_sale_comp,
                        formatVnd(order.postSaleCompVnd),
                    ),
                    style = MaterialTheme.typography.monoLabelSmall,
                    color = PosTheme.status.onWarningContainer,
                    textAlign = TextAlign.End,
                    maxLines = 1,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    } else {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = rowModifier,
        ) {
            ShiftOrderHeading(
                orderNumber = formatOrderNumber(order.serviceNumber),
                modeLabel = modeLabel,
                serviceMode = order.serviceMode,
                placeLabel = placeLabel,
                completedTime = completedTime,
                modifier = Modifier.weight(1f),
            )

            Column(
                horizontalAlignment = Alignment.End,
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                ) {
                    ShiftOrderMethodBadges(methods = distinctMethods)
                    Text(
                        text = formatVnd(order.netTotalVnd),
                        style = MaterialTheme.typography.monoTitleMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                    )
                }
                if (order.postSaleCompVnd > 0L) {
                    Text(
                        text = stringResource(
                            R.string.shift_orders_post_sale_comp,
                            formatVnd(order.postSaleCompVnd),
                        ),
                        style = MaterialTheme.typography.monoLabelSmall,
                        color = PosTheme.status.onWarningContainer,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}

@Composable
private fun ShiftOrderHeading(
    orderNumber: String,
    modeLabel: String?,
    serviceMode: String?,
    placeLabel: String,
    completedTime: String,
    modifier: Modifier = Modifier,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        modifier = modifier,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        ) {
            if (!modeLabel.isNullOrBlank()) {
                val isTakeaway = serviceMode == SERVICE_MODE_TAKEAWAY
                ShiftPillBadge(
                    text = modeLabel,
                    containerColor = if (isTakeaway) {
                        PosTheme.status.infoContainer
                    } else {
                        MaterialTheme.colorScheme.secondaryContainer
                    },
                    contentColor = if (isTakeaway) {
                        PosTheme.status.onInfoContainer
                    } else {
                        MaterialTheme.colorScheme.onSecondaryContainer
                    },
                )
            }
            Text(
                text = orderNumber,
                style = MaterialTheme.typography.monoTitleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        ) {
            Text(
                text = placeLabel,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false),
            )
            Text(
                text = "·",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = completedTime,
                style = MaterialTheme.typography.monoBodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
            )
        }
    }
}

@Composable
private fun ShiftOrderMethodBadges(methods: List<String>) {
    methods.forEach { method ->
        val label = shiftPaymentMethodLabelRes(method)?.let { stringResource(it) } ?: method
        ShiftPillBadge(
            text = label,
            containerColor = MaterialTheme.colorScheme.surfaceContainerHigh,
            contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/**
 * Scrollable list of mid-shift cash drawer movements, optionally filtered by [filterMethod]
 * (`"PAY_IN"` or `"PAY_OUT"`).
 *
 * Uses [LazyColumn]; callers must provide a bounded height (for example `Modifier.weight(1f)`)
 * and must not nest this inside a `verticalScroll` container.
 */
@Composable
fun ShiftCashMovementsList(
    movements: List<ShiftDetailCashMovement>,
    filterMethod: String? = null,
    modifier: Modifier = Modifier,
) {
    val visible = remember(movements, filterMethod) {
        if (filterMethod == null) movements else movements.filter { it.method == filterMethod }
    }

    if (visible.isEmpty()) {
        ShiftEmptyStateMessage(
            text = stringResource(R.string.shift_movements_empty),
            modifier = modifier,
        )
        return
    }

    LazyColumn(modifier = modifier) {
        itemsIndexed(
            items = visible,
            key = { index, movement ->
                movement.id.takeIf { it.isNotBlank() } ?: "movement-$index-${movement.occurredAt.orEmpty()}"
            },
        ) { index, movement ->
            ShiftCashMovementRow(movement = movement)
            if (index < visible.lastIndex) {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }
        }
    }
}

@Composable
private fun ShiftCashMovementRow(movement: ShiftDetailCashMovement) {
    val isPayIn = movement.method == CashMovementMethod.PAY_IN.name
    val badgeRes = if (isPayIn) {
        R.string.shift_movement_pay_in_badge
    } else {
        R.string.shift_movement_pay_out_badge
    }
    val baseReason = shiftMovementReasonLabelRes(movement.reason)?.let { stringResource(it) }
        ?: movement.reason
    val reasonText = formatMovementReasonText(
        baseLabel = baseReason,
        reasonCode = movement.reason,
        note = movement.note,
    )
    val occurredTime = remember(movement.occurredAt) { formatShiftTimeOnly(movement.occurredAt) }
    val signedAmount = if (isPayIn) movement.amountVnd else -movement.amountVnd

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 64.dp)
            .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
    ) {
        ShiftPillBadge(
            text = stringResource(badgeRes),
            containerColor = if (isPayIn) {
                PosTheme.status.successContainer
            } else {
                MaterialTheme.colorScheme.errorContainer
            },
            contentColor = if (isPayIn) {
                PosTheme.status.onSuccessContainer
            } else {
                MaterialTheme.colorScheme.onErrorContainer
            },
        )

        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.weight(1f),
        ) {
            Text(
                text = reasonText,
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = stringResource(
                    R.string.shift_movement_actors,
                    shiftStaffDisplayName(movement.initiatedBy),
                    shiftStaffDisplayName(movement.approvedBy),
                ),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }

        Column(
            horizontalAlignment = Alignment.End,
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        ) {
            Text(
                text = formatSignedVnd(signedAmount),
                style = MaterialTheme.typography.monoTitleMedium,
                color = if (isPayIn) {
                    PosTheme.status.onSuccessContainer
                } else {
                    MaterialTheme.colorScheme.error
                },
                maxLines = 1,
            )
            Text(
                text = occurredTime,
                style = MaterialTheme.typography.monoBodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
            )
        }
    }
}

/**
 * Two-section KPI summary grid for `ShiftDetailDialog`'s overview view:
 * revenue/opening tiles (2×3) and activity/drawer tiles (5 across on wide screens, 3+2 narrower).
 */
@Composable
fun ShiftDetailKpiGrid(
    detail: ShiftDetail,
    onSelectPayIn: () -> Unit,
    onSelectPayOut: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val compact = rememberCompactWidth()
    val sales = detail.salesSummary
    val drawer = detail.drawer
    val onSurface = MaterialTheme.colorScheme.onSurface
    val emphasizedValueColor = MaterialTheme.colorScheme.onPrimaryContainer
    val revenueItems = listOf(
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_opening),
            value = formatVnd(drawer.openingFloatVnd),
            valueColor = onSurface,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_gross),
            value = formatVnd(sales.grossSalesVnd),
            valueColor = onSurface,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_discount),
            value = formatVnd(sales.discountVnd),
            valueColor = onSurface,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_comp),
            value = formatVnd(sales.compVnd),
            hint = if (sales.priorShiftCompVnd > 0L) {
                stringResource(
                    R.string.shift_detail_kpi_prior_comp_hint,
                    formatVnd(sales.priorShiftCompVnd),
                )
            } else {
                null
            },
            valueColor = onSurface,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_refund),
            value = formatVnd(sales.refundedVnd),
            hint = if (sales.cancelledVnd > 0L) {
                stringResource(
                    R.string.shift_detail_kpi_cancelled_hint,
                    formatVnd(sales.cancelledVnd),
                )
            } else {
                null
            },
            valueColor = onSurface,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_net),
            value = formatVnd(sales.netRevenueVnd),
            emphasized = true,
            valueColor = emphasizedValueColor,
        ),
    )
    val activityItems = listOf(
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_sales_count),
            value = sales.completedSalesCount.toString(),
            valueColor = onSurface,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_aov),
            value = sales.averageOrderValueVnd?.let(::formatVnd) ?: PLACEHOLDER_DASH,
            valueColor = onSurface,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_pay_in),
            value = formatVnd(drawer.payInVnd),
            valueColor = PosTheme.status.onSuccessContainer,
            onClick = onSelectPayIn,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_pay_out),
            value = formatVnd(drawer.payOutVnd),
            valueColor = MaterialTheme.colorScheme.error,
            onClick = onSelectPayOut,
        ),
        ShiftKpiItem(
            label = stringResource(R.string.shift_detail_kpi_drawer),
            value = formatVnd(drawer.expectedCashVnd),
            hint = stringResource(R.string.shift_detail_kpi_expected_hint),
            emphasized = true,
            valueColor = emphasizedValueColor,
        ),
    )

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = modifier.fillMaxWidth(),
    ) {
        if (compact) {
            (revenueItems + activityItems).chunked(2).forEach { rowItems ->
                ShiftKpiRow(items = rowItems, compact = true)
            }
        } else {
            revenueItems.chunked(3).forEach { rowItems ->
                ShiftKpiRow(items = rowItems, compact = false)
            }
            BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                val useSingleRow = maxWidth >= KPI_FIVE_COLUMN_MIN_WIDTH
                if (useSingleRow) {
                    ShiftKpiRow(items = activityItems, compact = false)
                } else {
                    activityItems.chunked(3).forEach { rowItems ->
                        ShiftKpiRow(items = rowItems, compact = false)
                    }
                }
            }
        }
    }
}

private data class ShiftKpiItem(
    val label: String,
    val value: String,
    val valueColor: Color,
    val hint: String? = null,
    val emphasized: Boolean = false,
    val onClick: (() -> Unit)? = null,
)

@Composable
private fun ShiftKpiRow(
    items: List<ShiftKpiItem>,
    compact: Boolean,
) {
    Row(
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier
            .fillMaxWidth()
            .height(IntrinsicSize.Min),
    ) {
        items.forEach { item ->
            ShiftKpiTile(
                label = item.label,
                value = item.value,
                hint = item.hint,
                emphasized = item.emphasized,
                valueColor = item.valueColor,
                onClick = item.onClick,
                compact = compact,
                modifier = Modifier
                    .weight(1f)
                    .fillMaxHeight(),
            )
        }
    }
}

@Composable
private fun ShiftKpiTile(
    label: String,
    value: String,
    modifier: Modifier = Modifier,
    hint: String? = null,
    emphasized: Boolean = false,
    valueColor: Color = if (emphasized) {
        MaterialTheme.colorScheme.onPrimaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    },
    onClick: (() -> Unit)? = null,
    compact: Boolean = false,
) {
    val containerColor = if (emphasized) {
        MaterialTheme.colorScheme.primaryContainer
    } else {
        MaterialTheme.colorScheme.surfaceContainerLowest
    }
    val borderColor = if (emphasized) {
        MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
    } else {
        MaterialTheme.colorScheme.outlineVariant
    }
    val labelColor = if (emphasized) {
        MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }

    val tileModifier = modifier.heightIn(min = PosSpacing.touchTarget)
    val tileShape = MaterialTheme.shapes.medium
    val tileBorder = BorderStroke(1.dp, borderColor)

    if (onClick != null) {
        Surface(
            onClick = onClick,
            shape = tileShape,
            color = containerColor,
            border = tileBorder,
            modifier = tileModifier,
        ) {
            ShiftKpiTileContent(
                label = label,
                value = value,
                hint = hint,
                labelColor = labelColor,
                valueColor = valueColor,
                showChevron = true,
                compact = compact,
            )
        }
    } else {
        Surface(
            shape = tileShape,
            color = containerColor,
            border = tileBorder,
            modifier = tileModifier,
        ) {
            ShiftKpiTileContent(
                label = label,
                value = value,
                hint = hint,
                labelColor = labelColor,
                valueColor = valueColor,
                showChevron = false,
                compact = compact,
            )
        }
    }
}

@Composable
private fun ShiftKpiTileContent(
    label: String,
    value: String,
    hint: String?,
    labelColor: Color,
    valueColor: Color,
    showChevron: Boolean,
    compact: Boolean,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium,
                color = labelColor,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            if (showChevron) {
                Icon(
                    painter = painterResource(R.drawable.ic_chevron_right),
                    contentDescription = null,
                    tint = labelColor,
                    modifier = Modifier.size(18.dp),
                )
            }
        }
        if (compact) {
            Text(
                text = value,
                style = MaterialTheme.typography.monoTitleMedium,
                color = valueColor,
                maxLines = 2,
            )
        } else {
            Text(
                text = value,
                style = MaterialTheme.typography.monoTitleMedium,
                color = valueColor,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (!hint.isNullOrBlank()) {
            if (compact) {
                Text(
                    text = hint,
                    style = MaterialTheme.typography.monoLabelSmall,
                    color = labelColor,
                    maxLines = 2,
                )
            } else {
                Text(
                    text = hint,
                    style = MaterialTheme.typography.monoLabelSmall,
                    color = labelColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
fun ShiftPaymentMethodsCard(
    paymentMethods: List<ShiftPaymentMethodBreakdown>,
    modifier: Modifier = Modifier,
) {
    ShiftSectionCard(
        title = stringResource(R.string.shift_detail_payment_methods_title),
        modifier = modifier,
    ) {
        if (paymentMethods.isEmpty()) {
            Text(
                text = PLACEHOLDER_DASH,
                style = MaterialTheme.typography.monoBodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            paymentMethods.forEachIndexed { index, item ->
                val methodLabel = shiftPaymentMethodLabelRes(item.method)?.let { stringResource(it) }
                    ?: item.method
                Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = stringResource(
                                R.string.shift_detail_payment_method_row,
                                methodLabel,
                                item.receivedCount,
                            ),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            text = formatVnd(item.netCollectedVnd),
                            style = MaterialTheme.typography.monoTitleSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                        )
                    }
                    if (item.refundedCount > 0L) {
                        Text(
                            text = stringResource(
                                R.string.shift_detail_payment_refund_hint,
                                item.refundedCount,
                                formatVnd(item.refundedVnd),
                            ),
                            style = MaterialTheme.typography.monoLabelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                        )
                    }
                }
                if (index < paymentMethods.lastIndex) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                }
            }
        }
    }
}

@Composable
fun ShiftCategoriesTable(
    categories: List<ShiftCategoryBreakdown>,
    modifier: Modifier = Modifier,
) {
    var collapsedCategories by remember { mutableStateOf<Set<String>>(emptySet()) }
    val compact = rememberCompactWidth()

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            Text(
                text = stringResource(R.string.shift_detail_categories_title),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
            )
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

            if (categories.isEmpty()) {
                Text(
                    text = stringResource(R.string.shift_detail_categories_empty),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(PosSpacing.lg),
                )
                return@Column
            }

            if (!compact) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
                ) {
                    Text(
                        text = stringResource(R.string.shift_detail_categories_col_name),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = stringResource(R.string.shift_detail_categories_col_qty),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.End,
                        modifier = Modifier.width(CATEGORY_QTY_COL_WIDTH),
                    )
                    Text(
                        text = stringResource(R.string.shift_detail_categories_col_revenue),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.End,
                        modifier = Modifier.width(CATEGORY_REVENUE_COL_WIDTH),
                    )
                }
            }

            categories.forEach { category ->
                val isExpanded = category.categoryName !in collapsedCategories
                val onToggleCategory = {
                    collapsedCategories = if (isExpanded) {
                        collapsedCategories + category.categoryName
                    } else {
                        collapsedCategories - category.categoryName
                    }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

                if (compact) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(MaterialTheme.colorScheme.surfaceContainerLow)
                            .heightIn(min = PosSpacing.touchTarget)
                            .clickable(onClick = onToggleCategory)
                            .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Icon(
                                painter = painterResource(R.drawable.ic_chevron_right),
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier
                                    .size(20.dp)
                                    .graphicsLayer { rotationZ = if (isExpanded) 90f else 0f },
                            )
                            Text(
                                text = category.categoryName.ifBlank { PLACEHOLDER_DASH },
                                style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                        }
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = "${stringResource(R.string.shift_detail_categories_col_qty)}: ${category.unitsSold}",
                                style = MaterialTheme.typography.monoBodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                modifier = Modifier.weight(1f),
                            )
                            Text(
                                text = formatVnd(category.netRevenueVnd),
                                style = MaterialTheme.typography.monoTitleSmall,
                                color = MaterialTheme.colorScheme.onSurface,
                                textAlign = TextAlign.End,
                                maxLines = 1,
                            )
                        }
                    }
                } else {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(MaterialTheme.colorScheme.surfaceContainerLow)
                            .heightIn(min = PosSpacing.touchTarget)
                            .clickable(onClick = onToggleCategory)
                            .padding(
                                start = PosSpacing.md,
                                end = PosSpacing.lg,
                                top = PosSpacing.sm,
                                bottom = PosSpacing.sm,
                            ),
                    ) {
                        Icon(
                            painter = painterResource(R.drawable.ic_chevron_right),
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier
                                .size(20.dp)
                                .graphicsLayer { rotationZ = if (isExpanded) 90f else 0f },
                        )
                        Text(
                            text = category.categoryName.ifBlank { PLACEHOLDER_DASH },
                            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold),
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            text = category.unitsSold.toString(),
                            style = MaterialTheme.typography.monoTitleSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                            textAlign = TextAlign.End,
                            maxLines = 1,
                            modifier = Modifier.width(CATEGORY_QTY_COL_WIDTH),
                        )
                        Text(
                            text = formatVnd(category.netRevenueVnd),
                            style = MaterialTheme.typography.monoTitleSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                            textAlign = TextAlign.End,
                            maxLines = 1,
                            modifier = Modifier.width(CATEGORY_REVENUE_COL_WIDTH),
                        )
                    }
                }

                if (isExpanded) {
                    category.items.forEach { item ->
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                        if (compact) {
                            Column(
                                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(
                                        start = PosSpacing.xl,
                                        end = PosSpacing.lg,
                                        top = PosSpacing.sm,
                                        bottom = PosSpacing.sm,
                                    ),
                            ) {
                                Text(
                                    text = item.itemName.ifBlank { PLACEHOLDER_DASH },
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Text(
                                        text = "${stringResource(R.string.shift_detail_categories_col_qty)}: ${item.unitsSold}",
                                        style = MaterialTheme.typography.monoBodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Text(
                                        text = formatVnd(item.netRevenueVnd),
                                        style = MaterialTheme.typography.monoBodyMedium,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        textAlign = TextAlign.End,
                                        maxLines = 1,
                                    )
                                }
                            }
                        } else {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(
                                        start = PosSpacing.xl + PosSpacing.md,
                                        end = PosSpacing.lg,
                                        top = PosSpacing.sm,
                                        bottom = PosSpacing.sm,
                                    ),
                            ) {
                                Text(
                                    text = item.itemName.ifBlank { PLACEHOLDER_DASH },
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f),
                                )
                                Text(
                                    text = item.unitsSold.toString(),
                                    style = MaterialTheme.typography.monoBodyMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    textAlign = TextAlign.End,
                                    maxLines = 1,
                                    modifier = Modifier.width(CATEGORY_QTY_COL_WIDTH),
                                )
                                Text(
                                    text = formatVnd(item.netRevenueVnd),
                                    style = MaterialTheme.typography.monoBodyMedium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    textAlign = TextAlign.End,
                                    maxLines = 1,
                                    modifier = Modifier.width(CATEGORY_REVENUE_COL_WIDTH),
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun ShiftServiceModesCard(
    serviceModes: List<ShiftServiceModeBreakdown>,
    modifier: Modifier = Modifier,
) {
    ShiftSectionCard(
        title = stringResource(R.string.shift_detail_service_modes_title),
        modifier = modifier,
    ) {
        if (serviceModes.isEmpty()) {
            Text(
                text = PLACEHOLDER_DASH,
                style = MaterialTheme.typography.monoBodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            serviceModes.forEachIndexed { index, mode ->
                val modeLabel = shiftServiceModeLabelRes(mode.serviceMode)?.let { stringResource(it) }
                    ?: mode.serviceMode
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(
                            R.string.shift_detail_service_mode_row,
                            modeLabel,
                            mode.salesCount,
                        ),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = formatVnd(mode.netRevenueVnd),
                        style = MaterialTheme.typography.monoTitleSmall,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                    )
                }
                if (index < serviceModes.lastIndex) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                }
            }
        }
    }
}

@Composable
fun ShiftPromotionsCard(
    promotions: ShiftPromotionsSummary,
    modifier: Modifier = Modifier,
) {
    ShiftSectionCard(
        title = stringResource(R.string.shift_detail_promotions_title),
        modifier = modifier,
    ) {
        promotions.promotions.forEach { promo ->
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                    modifier = Modifier.weight(1f),
                ) {
                    Text(
                        text = promo.promotionName.ifBlank { PLACEHOLDER_DASH },
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = stringResource(R.string.shift_detail_bill_count, promo.billCount),
                        style = MaterialTheme.typography.monoLabelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
                Text(
                    text = formatDiscountVnd(promo.discountVnd),
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = PosTheme.status.onSuccessContainer,
                    maxLines = 1,
                )
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(2.dp),
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = stringResource(R.string.shift_detail_promotions_none),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = stringResource(R.string.shift_detail_bill_count, promotions.noPromotionSalesCount),
                    style = MaterialTheme.typography.monoLabelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
            }
            Text(
                text = formatVnd(promotions.noPromotionNetRevenueVnd),
                style = MaterialTheme.typography.monoTitleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
            )
        }
    }
}

@Composable
fun ShiftManualDiscountsCard(
    manualDiscounts: List<ShiftManualDiscountStaffRow>,
    modifier: Modifier = Modifier,
) {
    if (manualDiscounts.isEmpty()) return

    ShiftSectionCard(
        title = stringResource(R.string.shift_detail_manual_discounts_title),
        modifier = modifier,
    ) {
        manualDiscounts.forEachIndexed { index, row ->
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                    modifier = Modifier.weight(1f),
                ) {
                    Text(
                        text = row.displayName.ifBlank { PLACEHOLDER_DASH },
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = stringResource(R.string.shift_detail_bill_count, row.billCount),
                        style = MaterialTheme.typography.monoLabelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }
                Text(
                    text = formatDiscountVnd(row.discountVnd),
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = PosTheme.status.onWarningContainer,
                    maxLines = 1,
                )
            }
            if (index < manualDiscounts.lastIndex) {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }
        }
    }
}

/**
 * Scrollable drill-down panel listing active sessions with unpaid committed items.
 *
 * Uses [LazyColumn]; callers must provide a bounded height (for example `Modifier.weight(1f)`)
 * and must not nest this inside a `verticalScroll` container.
 */
@Composable
fun ShiftUnpaidPanel(
    unpaid: ShiftUnpaidSummary,
    onEnterSession: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    if (unpaid.sessions.isEmpty()) {
        ShiftEmptyStateMessage(
            text = stringResource(R.string.shift_detail_unpaid_empty),
            modifier = modifier,
        )
        return
    }

    val dineInLabel = stringResource(R.string.shift_service_mode_dine_in)
    val takeawayLabel = stringResource(R.string.shift_service_mode_takeaway)

    LazyColumn(
        contentPadding = PaddingValues(PosSpacing.lg),
        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = modifier,
    ) {
        itemsIndexed(
            items = unpaid.sessions,
            key = { index, session ->
                session.serviceSessionId.takeIf { it.isNotBlank() } ?: "unpaid-$index-${session.serviceNumber}"
            },
        ) { _, session ->
            ShiftUnpaidSessionCard(
                session = session,
                dineInLabel = dineInLabel,
                takeawayLabel = takeawayLabel,
                onEnterSession = { onEnterSession(session.serviceSessionId) },
            )
        }
    }
}

@Composable
private fun ShiftUnpaidSessionCard(
    session: ShiftUnpaidSessionRow,
    dineInLabel: String,
    takeawayLabel: String,
    onEnterSession: () -> Unit,
) {
    val placeLabel = formatShiftPlaceLabel(
        serviceMode = session.serviceMode,
        tableNames = session.tableNames,
        takeawayLabel = takeawayLabel,
        dineInLabel = dineInLabel,
    )
    val openedTime = remember(session.openedAt) { formatShiftTimeOnly(session.openedAt) }
    val compact = rememberCompactWidth()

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
            if (compact) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = formatOrderNumber(session.serviceNumber),
                            style = MaterialTheme.typography.monoTitleMedium,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                        )
                        Text(
                            text = placeLabel,
                            style = MaterialTheme.typography.titleSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                    }
                    Text(
                        text = stringResource(R.string.shift_detail_unpaid_opened_at, openedTime),
                        style = MaterialTheme.typography.monoBodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                    Text(
                        text = formatVnd(session.unpaidTotalVnd),
                        style = MaterialTheme.typography.monoTitleLarge,
                        color = MaterialTheme.colorScheme.onSurface,
                        textAlign = TextAlign.End,
                        maxLines = 1,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        modifier = Modifier.weight(1f),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        ) {
                            Text(
                                text = formatOrderNumber(session.serviceNumber),
                                style = MaterialTheme.typography.monoTitleMedium,
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                            )
                            Text(
                                text = placeLabel,
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Text(
                            text = stringResource(R.string.shift_detail_unpaid_opened_at, openedTime),
                            style = MaterialTheme.typography.monoBodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                        )
                    }

                    Text(
                        text = formatVnd(session.unpaidTotalVnd),
                        style = MaterialTheme.typography.monoTitleLarge,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                    )
                }
            }

            if (session.items.isNotEmpty()) {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                    session.items.forEach { item ->
                        val sizeSuffix = item.sizeName?.trim()?.takeIf { it.isNotEmpty() }
                            ?.let { " ($it)" }
                            .orEmpty()
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = "${item.quantity}× ${item.itemName}$sizeSuffix",
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                            Text(
                                text = formatVnd(item.lineTotalVnd),
                                style = MaterialTheme.typography.monoBodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                            )
                        }
                    }
                }
            }

            Row(
                horizontalArrangement = Arrangement.End,
                modifier = Modifier.fillMaxWidth(),
            ) {
                FilledTonalButton(
                    onClick = onEnterSession,
                    enabled = session.serviceSessionId.isNotBlank(),
                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(
                        text = stringResource(R.string.shift_detail_unpaid_open_session),
                        style = MaterialTheme.typography.labelLarge,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}

@Composable
private fun ShiftSectionCard(
    title: String,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.lg),
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurface,
            )
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            content()
        }
    }
}

@Composable
private fun ShiftPillBadge(
    text: String,
    containerColor: Color,
    contentColor: Color,
) {
    Surface(
        shape = MaterialTheme.shapes.small,
        color = containerColor,
        contentColor = contentColor,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = 2.dp),
        )
    }
}

private fun formatDiscountVnd(amount: Long): String =
    if (amount > 0L) "-${formatVnd(amount)}" else formatVnd(amount)

@Composable
private fun ShiftEmptyStateMessage(
    text: String,
    modifier: Modifier = Modifier,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier
            .fillMaxWidth()
            .padding(PosSpacing.xl),
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
    }
}
