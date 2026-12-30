package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.CashCountAttempt
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.QrObservationAttempt
import com.laffy.openpos.core.network.ReconciliationDimension
import com.laffy.openpos.core.network.ReconciliationPreview
import com.laffy.openpos.core.network.ShiftReconciliation
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.feature.shift.rules.CloseReadiness
import com.laffy.openpos.feature.shift.rules.DiscrepancyDimension
import com.laffy.openpos.feature.shift.rules.evaluateCloseReadiness
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodyMedium
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall

private const val PLACEHOLDER_DASH = "—"

/**
 * Closing reconciliation workspace displayed while a shift is in `CLOSING` state.
 * Shows frozen system KPI metrics, the 3-dimension expected vs. observed comparison
 * table, recount/QR actions, and the close-shift entry point.
 */
@Composable
fun ClosingReconciliationView(
    shift: CurrentShift,
    reconciliation: ShiftReconciliation,
    connected: Boolean,
    busy: Boolean,
    onRecountCashClick: () -> Unit,
    onUpdateQrClick: () -> Unit,
    onCloseShiftClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val readiness = remember(reconciliation) { evaluateCloseReadiness(reconciliation) }
    val startedAtText = remember(reconciliation.startedAt) {
        formatShiftTimestamp(reconciliation.startedAt)
    }
    val orderedDimensions = remember(reconciliation) {
        val byDimension = reconciliation.preview.dimensions.associateBy { it.dimension }
        DiscrepancyDimension.entries.map { key ->
            byDimension[key.name] ?: ReconciliationDimension(
                dimension = key.name,
                expectedVnd = when (key) {
                    DiscrepancyDimension.CASH -> reconciliation.expectedCashVnd
                    DiscrepancyDimension.MANUAL_QR_RECEIVED -> reconciliation.expectedManualQrReceivedVnd
                    DiscrepancyDimension.MANUAL_QR_REFUNDED -> reconciliation.manualQrRefundVnd
                },
                observedVnd = null,
                differenceVnd = null,
                recheckRequired = false,
            )
        }
    }

    val actionsEnabled = connected && !busy
    val compact = rememberCompactWidth()
    val closeButtonText = stringResource(
        if (reconciliation.preview.canClose) {
            R.string.shift_closing_close_exact_action
        } else {
            R.string.shift_closing_close_discrepancy_action
        },
    )

    Box(
        contentAlignment = Alignment.TopCenter,
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(PosSpacing.xl),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
            modifier = Modifier
                .widthIn(max = 1040.dp)
                .fillMaxWidth(),
        ) {
            ClosingHeaderCard(
                shortShiftId = shift.id.take(8),
                startedAtText = startedAtText,
                starterName = reconciliation.starter?.displayName?.takeIf { it.isNotBlank() },
                closeButtonText = closeButtonText,
                isExactClose = reconciliation.preview.canClose,
                closeEnabled = actionsEnabled,
                compact = compact,
                onCloseShiftClick = onCloseShiftClick,
            )

            ReadinessGuidanceBanner(readiness = readiness)

            FrozenKpiGrid(
                reconciliation = reconciliation,
                compact = compact,
            )

            ComparisonCard(
                cashCountAttempts = reconciliation.cashCounts.size,
                qrObservationAttempts = reconciliation.qrObservations.size,
                dimensions = orderedDimensions,
                readiness = readiness,
                actionsEnabled = actionsEnabled,
                compact = compact,
                onRecountCashClick = onRecountCashClick,
                onUpdateQrClick = onUpdateQrClick,
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ClosingHeaderCard(
    shortShiftId: String,
    startedAtText: String,
    starterName: String?,
    closeButtonText: String,
    isExactClose: Boolean,
    closeEnabled: Boolean,
    compact: Boolean,
    onCloseShiftClick: () -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (compact) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(PosSpacing.xl),
            ) {
                ClosingHeaderInfo(
                    shortShiftId = shortShiftId,
                    startedAtText = startedAtText,
                    starterName = starterName,
                    modifier = Modifier.fillMaxWidth(),
                )
                ClosingCloseButton(
                    closeButtonText = closeButtonText,
                    isExactClose = isExactClose,
                    closeEnabled = closeEnabled,
                    compact = true,
                    onCloseShiftClick = onCloseShiftClick,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        } else {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(PosSpacing.xl),
            ) {
                ClosingHeaderInfo(
                    shortShiftId = shortShiftId,
                    startedAtText = startedAtText,
                    starterName = starterName,
                    modifier = Modifier.weight(1f),
                )
                ClosingCloseButton(
                    closeButtonText = closeButtonText,
                    isExactClose = isExactClose,
                    closeEnabled = closeEnabled,
                    compact = false,
                    onCloseShiftClick = onCloseShiftClick,
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ClosingHeaderInfo(
    shortShiftId: String,
    startedAtText: String,
    starterName: String?,
    modifier: Modifier = Modifier,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = modifier,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
        ) {
            Surface(
                shape = MaterialTheme.shapes.small,
                color = PosTheme.status.warningContainer,
                contentColor = PosTheme.status.onWarningContainer,
            ) {
                Text(
                    text = stringResource(R.string.shift_status_closing),
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                    modifier = Modifier.padding(
                        horizontal = PosSpacing.md,
                        vertical = PosSpacing.xs,
                    ),
                )
            }
            if (shortShiftId.isNotBlank()) {
                Text(
                    text = stringResource(R.string.shift_id_short, shortShiftId),
                    style = MaterialTheme.typography.monoTitleMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }

        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        ) {
            Text(
                text = "${stringResource(R.string.shift_started_at_label)}: $startedAtText",
                style = MaterialTheme.typography.monoBodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (!starterName.isNullOrBlank()) {
                Text(
                    text = "${stringResource(R.string.shift_starter_label)}: $starterName",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun ClosingCloseButton(
    closeButtonText: String,
    isExactClose: Boolean,
    closeEnabled: Boolean,
    compact: Boolean,
    onCloseShiftClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    if (isExactClose) {
        if (compact) {
            PosPrimaryButton(
                onClick = onCloseShiftClick,
                enabled = closeEnabled,
                minHeight = 52.dp,
                modifier = modifier,
            ) {
                Text(
                    text = closeButtonText,
                    style = MaterialTheme.typography.titleMedium,
                    textAlign = TextAlign.Center,
                )
            }
        } else {
            PosPrimaryButton(
                text = closeButtonText,
                onClick = onCloseShiftClick,
                enabled = closeEnabled,
                modifier = modifier,
            )
        }
    } else {
        FilledTonalButton(
            onClick = onCloseShiftClick,
            enabled = closeEnabled,
            colors = ButtonDefaults.filledTonalButtonColors(
                containerColor = PosTheme.status.warningContainer,
                contentColor = PosTheme.status.onWarningContainer,
            ),
            modifier = modifier.heightIn(min = if (compact) 52.dp else 56.dp),
        ) {
            if (compact) {
                Text(
                    text = closeButtonText,
                    style = MaterialTheme.typography.titleMedium,
                    textAlign = TextAlign.Center,
                )
            } else {
                Text(
                    text = closeButtonText,
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun ReadinessGuidanceBanner(readiness: CloseReadiness) {
    val hintRes = when {
        readiness.missingCashCount -> R.string.shift_close_missing_cash_hint
        readiness.missingQrObservation -> R.string.shift_closing_waiting_qr_hint
        readiness.needsCashRecount || readiness.needsQrRecheck -> R.string.shift_closing_waiting_recheck_hint
        else -> null
    }
    if (hintRes != null) {
        PosNoticeBanner(
            text = stringResource(hintRes),
            tone = PosNoticeTone.Warning,
            showWarningIcon = true,
        )
    }
}

@Composable
private fun FrozenKpiGrid(
    reconciliation: ShiftReconciliation,
    compact: Boolean,
    modifier: Modifier = Modifier,
) {
    val openingFloatLabel = stringResource(R.string.shift_closing_opening_float)
    val payInLabel = stringResource(R.string.shift_closing_kpi_pay_in)
    val payOutLabel = stringResource(R.string.shift_closing_kpi_pay_out)
    val qrSystemLabel = stringResource(R.string.shift_closing_kpi_qr_system)
    val openingFloatValue = formatVnd(reconciliation.openingFloatVnd)
    val payInValue = if (reconciliation.payInVnd > 0L) {
        "+${formatVnd(reconciliation.payInVnd)}"
    } else {
        formatVnd(0L)
    }
    val payOutValue = if (reconciliation.payOutVnd > 0L) {
        "-${formatVnd(reconciliation.payOutVnd)}"
    } else {
        formatVnd(0L)
    }
    val qrSystemValue = formatVnd(reconciliation.expectedManualQrReceivedVnd)
    val payInColor = PosTheme.status.onSuccessContainer
    val payOutColor = MaterialTheme.colorScheme.error

    if (compact) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = modifier.fillMaxWidth(),
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min),
            ) {
                FrozenKpiCard(
                    label = openingFloatLabel,
                    valueText = openingFloatValue,
                    compact = true,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
                FrozenKpiCard(
                    label = payInLabel,
                    valueText = payInValue,
                    valueColor = payInColor,
                    compact = true,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
            }
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min),
            ) {
                FrozenKpiCard(
                    label = payOutLabel,
                    valueText = payOutValue,
                    valueColor = payOutColor,
                    compact = true,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
                FrozenKpiCard(
                    label = qrSystemLabel,
                    valueText = qrSystemValue,
                    compact = true,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
            }
        }
    } else {
        Row(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = modifier.fillMaxWidth(),
        ) {
            FrozenKpiCard(
                label = openingFloatLabel,
                valueText = openingFloatValue,
                modifier = Modifier.weight(1f),
            )
            FrozenKpiCard(
                label = payInLabel,
                valueText = payInValue,
                valueColor = payInColor,
                modifier = Modifier.weight(1f),
            )
            FrozenKpiCard(
                label = payOutLabel,
                valueText = payOutValue,
                valueColor = payOutColor,
                modifier = Modifier.weight(1f),
            )
            FrozenKpiCard(
                label = qrSystemLabel,
                valueText = qrSystemValue,
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun FrozenKpiCard(
    label: String,
    valueText: String,
    modifier: Modifier = Modifier,
    valueColor: Color = MaterialTheme.colorScheme.onSurface,
    compact: Boolean = false,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (compact) {
                Text(
                    text = valueText,
                    style = MaterialTheme.typography.monoTitleMedium,
                    color = valueColor,
                    maxLines = 2,
                )
            } else {
                Text(
                    text = valueText,
                    style = MaterialTheme.typography.monoTitleMedium,
                    color = valueColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun ComparisonCard(
    cashCountAttempts: Int,
    qrObservationAttempts: Int,
    dimensions: List<ReconciliationDimension>,
    readiness: CloseReadiness,
    actionsEnabled: Boolean,
    compact: Boolean,
    onRecountCashClick: () -> Unit,
    onUpdateQrClick: () -> Unit,
) {
    val emphasizeCash = readiness.missingCashCount || readiness.needsCashRecount
    val emphasizeQr = readiness.missingQrObservation || readiness.needsQrRecheck

    Surface(
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            if (compact) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    ) {
                        ComparisonHeaderTexts(
                            cashCountAttempts = cashCountAttempts,
                            qrObservationAttempts = qrObservationAttempts,
                        )
                    }
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        ComparisonActionButton(
                            label = stringResource(R.string.shift_closing_cash_recount_button),
                            emphasized = emphasizeCash,
                            enabled = actionsEnabled,
                            compact = true,
                            onClick = onRecountCashClick,
                            modifier = Modifier.weight(1f),
                        )
                        ComparisonActionButton(
                            label = stringResource(R.string.shift_closing_qr_update_button),
                            emphasized = emphasizeQr,
                            enabled = actionsEnabled,
                            compact = true,
                            onClick = onUpdateQrClick,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        modifier = Modifier.weight(1f),
                    ) {
                        ComparisonHeaderTexts(
                            cashCountAttempts = cashCountAttempts,
                            qrObservationAttempts = qrObservationAttempts,
                        )
                    }

                    Row(horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
                        ComparisonActionButton(
                            label = stringResource(R.string.shift_closing_cash_recount_button),
                            emphasized = emphasizeCash,
                            enabled = actionsEnabled,
                            onClick = onRecountCashClick,
                        )
                        ComparisonActionButton(
                            label = stringResource(R.string.shift_closing_qr_update_button),
                            emphasized = emphasizeQr,
                            enabled = actionsEnabled,
                            onClick = onUpdateQrClick,
                        )
                    }
                }
            }

            if (!compact) {
                HorizontalDivider()
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.sm),
                ) {
                    Text(
                        text = stringResource(R.string.shift_closed_summary_dimension_column),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.weight(1.4f),
                    )
                    Text(
                        text = stringResource(R.string.shift_closing_expected_label),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.End,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = stringResource(R.string.shift_closing_observed_label),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.End,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = stringResource(R.string.shift_closing_difference_label),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.End,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = stringResource(R.string.shift_closing_status_column),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.End,
                        modifier = Modifier.weight(0.9f),
                    )
                }
            }

            dimensions.forEach { dim ->
                HorizontalDivider()
                ComparisonDimensionRow(
                    dimension = dim,
                    showRecheckHint = shouldShowRecheckHint(dim, readiness),
                    compact = compact,
                )
            }
        }
    }
}

@Composable
private fun ComparisonHeaderTexts(
    cashCountAttempts: Int,
    qrObservationAttempts: Int,
) {
    Text(
        text = stringResource(R.string.shift_closing_comparison_title),
        style = MaterialTheme.typography.titleMedium,
        color = MaterialTheme.colorScheme.onSurface,
    )
    Text(
        text = stringResource(
            R.string.shift_closing_attempts_summary,
            cashCountAttempts,
            qrObservationAttempts,
        ),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
private fun ComparisonActionButton(
    label: String,
    emphasized: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    compact: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val buttonModifier = modifier.heightIn(min = PosSpacing.touchTarget)
    val contentPadding = if (compact) {
        PaddingValues(horizontal = PosSpacing.sm, vertical = PosSpacing.xs)
    } else {
        ButtonDefaults.ContentPadding
    }
    if (emphasized) {
        FilledTonalButton(
            onClick = onClick,
            enabled = enabled,
            contentPadding = contentPadding,
            modifier = buttonModifier,
        ) {
            ComparisonActionLabel(label = label, compact = compact)
        }
    } else {
        OutlinedButton(
            onClick = onClick,
            enabled = enabled,
            contentPadding = contentPadding,
            modifier = buttonModifier,
        ) {
            ComparisonActionLabel(label = label, compact = compact)
        }
    }
}

@Composable
private fun ComparisonActionLabel(label: String, compact: Boolean) {
    if (compact) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelLarge,
            textAlign = TextAlign.Center,
        )
    } else {
        Text(
            text = label,
            style = MaterialTheme.typography.labelLarge,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun ComparisonDimensionRow(
    dimension: ReconciliationDimension,
    showRecheckHint: Boolean,
    compact: Boolean = false,
) {
    val label = shiftDimensionLabelRes(dimension.dimension)?.let { stringResource(it) }
        ?: dimension.dimension
    val observed = dimension.observedVnd
    val difference = dimension.differenceVnd

    if (compact) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.md),
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                if (showRecheckHint) {
                    Text(
                        text = stringResource(R.string.shift_closing_recheck_hint),
                        style = MaterialTheme.typography.bodySmall,
                        color = PosTheme.status.onWarningContainer,
                    )
                }
            }

            CompactComparisonLine(
                label = stringResource(R.string.shift_closing_expected_label),
                value = formatVnd(dimension.expectedVnd),
            )
            CompactComparisonLine(
                label = stringResource(R.string.shift_closing_observed_label),
                value = if (observed != null) formatVnd(observed) else PLACEHOLDER_DASH,
            )
            CompactComparisonLine(
                label = stringResource(R.string.shift_closing_difference_label),
                value = if (observed != null && difference != null) {
                    formatSignedVnd(difference)
                } else {
                    PLACEHOLDER_DASH
                },
                valueColor = when {
                    observed == null || difference == null -> MaterialTheme.colorScheme.onSurfaceVariant
                    difference == 0L -> PosTheme.status.onSuccessContainer
                    else -> PosTheme.status.onWarningContainer
                },
            )

            Row(
                horizontalArrangement = Arrangement.End,
                modifier = Modifier.fillMaxWidth(),
            ) {
                DimensionStatusPill(observedVnd = observed, differenceVnd = difference)
            }
        }
    } else {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.md),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                modifier = Modifier.weight(1.4f),
            ) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (showRecheckHint) {
                    Text(
                        text = stringResource(R.string.shift_closing_recheck_hint),
                        style = MaterialTheme.typography.bodySmall,
                        color = PosTheme.status.onWarningContainer,
                    )
                }
            }

            Text(
                text = formatVnd(dimension.expectedVnd),
                style = MaterialTheme.typography.monoBodyMedium,
                color = MaterialTheme.colorScheme.onSurface,
                textAlign = TextAlign.End,
                maxLines = 1,
                modifier = Modifier.weight(1f),
            )

            if (observed != null) {
                Text(
                    text = formatVnd(observed),
                    style = MaterialTheme.typography.monoBodyMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    textAlign = TextAlign.End,
                    maxLines = 1,
                    modifier = Modifier.weight(1f),
                )
            } else {
                Text(
                    text = stringResource(R.string.shift_closing_not_recorded),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.End,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
            }

            if (observed != null && difference != null) {
                Text(
                    text = formatSignedVnd(difference),
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = if (difference == 0L) {
                        PosTheme.status.onSuccessContainer
                    } else {
                        PosTheme.status.onWarningContainer
                    },
                    textAlign = TextAlign.End,
                    maxLines = 1,
                    modifier = Modifier.weight(1f),
                )
            } else {
                Text(
                    text = PLACEHOLDER_DASH,
                    style = MaterialTheme.typography.monoBodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.End,
                    maxLines = 1,
                    modifier = Modifier.weight(1f),
                )
            }

            Box(
                contentAlignment = Alignment.CenterEnd,
                modifier = Modifier.weight(0.9f),
            ) {
                DimensionStatusPill(observedVnd = observed, differenceVnd = difference)
            }
        }
    }
}

@Composable
private fun CompactComparisonLine(
    label: String,
    value: String,
    valueColor: Color = MaterialTheme.colorScheme.onSurface,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.weight(1f),
        )
        Text(
            text = value,
            style = MaterialTheme.typography.monoBodyMedium,
            color = valueColor,
            textAlign = TextAlign.End,
            maxLines = 1,
        )
    }
}

@Composable
private fun DimensionStatusPill(
    observedVnd: Long?,
    differenceVnd: Long?,
) {
    val (labelRes, container, onContainer) = when {
        observedVnd == null || differenceVnd == null -> Triple(
            R.string.shift_closing_status_unverified,
            MaterialTheme.colorScheme.surfaceContainerHighest,
            MaterialTheme.colorScheme.onSurfaceVariant,
        )
        differenceVnd == 0L -> Triple(
            R.string.shift_closing_difference_exact,
            PosTheme.status.successContainer,
            PosTheme.status.onSuccessContainer,
        )
        else -> Triple(
            R.string.shift_closing_status_mismatch,
            PosTheme.status.warningContainer,
            PosTheme.status.onWarningContainer,
        )
    }

    Surface(
        shape = MaterialTheme.shapes.small,
        color = container,
        contentColor = onContainer,
    ) {
        Text(
            text = stringResource(labelRes),
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
        )
    }
}

internal fun shouldShowRecheckHint(
    dimension: ReconciliationDimension,
    readiness: CloseReadiness,
): Boolean {
    val hasDiff = (dimension.differenceVnd ?: 0L) != 0L
    if (!hasDiff) return false
    return when (dimension.dimension) {
        DiscrepancyDimension.CASH.name -> readiness.needsCashRecount
        DiscrepancyDimension.MANUAL_QR_RECEIVED.name,
        DiscrepancyDimension.MANUAL_QR_REFUNDED.name,
        -> readiness.needsQrRecheck
        else -> false
    }
}

@Preview(showBackground = true, widthDp = 1080, heightDp = 720)
@Composable
private fun ClosingReconciliationViewPreview() {
    OpenPosTheme { ClosingReconciliationPreviewContent() }
}

@Preview(showBackground = true, widthDp = 360, heightDp = 900)
@Composable
private fun CompactClosingReconciliationViewPreview() {
    OpenPosTheme { ClosingReconciliationPreviewContent() }
}

@Composable
private fun ClosingReconciliationPreviewContent() {
    OpenPosTheme {
        val reconciliation = ShiftReconciliation(
            id = "rec-1",
            starter = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
            startedAt = "2026-12-28T16:15:00+07:00",
            openingFloatVnd = 1_000_000L,
            payInVnd = 200_000L,
            payOutVnd = 100_000L,
            expectedCashVnd = 2_450_000L,
            expectedManualQrReceivedVnd = 850_000L,
            manualQrRefundVnd = 0L,
            cashCounts = listOf(CashCountAttempt("cc-1", 1, 2_440_000L)),
            qrObservations = listOf(QrObservationAttempt("qr-1", 1, 850_000L, 0L)),
            preview = ReconciliationPreview(
                dimensions = listOf(
                    ReconciliationDimension("CASH", 2_450_000L, 2_440_000L, -10_000L, recheckRequired = true),
                    ReconciliationDimension("MANUAL_QR_RECEIVED", 850_000L, 850_000L, 0L, recheckRequired = false),
                    ReconciliationDimension("MANUAL_QR_REFUNDED", 0L, 0L, 0L, recheckRequired = false),
                ),
                canClose = false,
            ),
        )
        ClosingReconciliationView(
            shift = CurrentShift(
                id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                state = "CLOSING",
                openedAt = "2026-12-28T08:00:00+07:00",
                opener = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
                reconciliation = reconciliation,
            ),
            reconciliation = reconciliation,
            connected = true,
            busy = false,
            onRecountCashClick = {},
            onUpdateQrClick = {},
            onCloseShiftClick = {},
        )
    }
}
