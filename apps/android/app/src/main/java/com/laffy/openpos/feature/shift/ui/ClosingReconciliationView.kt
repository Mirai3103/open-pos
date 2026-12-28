package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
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
                onCloseShiftClick = onCloseShiftClick,
            )

            ReadinessGuidanceBanner(readiness = readiness)

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier.fillMaxWidth(),
            ) {
                FrozenKpiCard(
                    label = stringResource(R.string.shift_closing_opening_float),
                    valueText = formatVnd(reconciliation.openingFloatVnd),
                    modifier = Modifier.weight(1f),
                )
                FrozenKpiCard(
                    label = stringResource(R.string.shift_closing_kpi_pay_in),
                    valueText = if (reconciliation.payInVnd > 0L) {
                        "+${formatVnd(reconciliation.payInVnd)}"
                    } else {
                        formatVnd(0L)
                    },
                    valueColor = PosTheme.status.onSuccessContainer,
                    modifier = Modifier.weight(1f),
                )
                FrozenKpiCard(
                    label = stringResource(R.string.shift_closing_kpi_pay_out),
                    valueText = if (reconciliation.payOutVnd > 0L) {
                        "-${formatVnd(reconciliation.payOutVnd)}"
                    } else {
                        formatVnd(0L)
                    },
                    valueColor = MaterialTheme.colorScheme.error,
                    modifier = Modifier.weight(1f),
                )
                FrozenKpiCard(
                    label = stringResource(R.string.shift_closing_kpi_qr_system),
                    valueText = formatVnd(reconciliation.expectedManualQrReceivedVnd),
                    modifier = Modifier.weight(1f),
                )
            }

            ComparisonCard(
                cashCountAttempts = reconciliation.cashCounts.size,
                qrObservationAttempts = reconciliation.qrObservations.size,
                dimensions = orderedDimensions,
                readiness = readiness,
                actionsEnabled = actionsEnabled,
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
    onCloseShiftClick: () -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.lg),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.xl),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.weight(1f),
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

            if (isExactClose) {
                PosPrimaryButton(
                    text = closeButtonText,
                    onClick = onCloseShiftClick,
                    enabled = closeEnabled,
                )
            } else {
                FilledTonalButton(
                    onClick = onCloseShiftClick,
                    enabled = closeEnabled,
                    colors = ButtonDefaults.filledTonalButtonColors(
                        containerColor = PosTheme.status.warningContainer,
                        contentColor = PosTheme.status.onWarningContainer,
                    ),
                    modifier = Modifier.heightIn(min = 56.dp),
                ) {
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
private fun FrozenKpiCard(
    label: String,
    valueText: String,
    modifier: Modifier = Modifier,
    valueColor: Color = MaterialTheme.colorScheme.onSurface,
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

@Composable
private fun ComparisonCard(
    cashCountAttempts: Int,
    qrObservationAttempts: Int,
    dimensions: List<ReconciliationDimension>,
    readiness: CloseReadiness,
    actionsEnabled: Boolean,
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

            dimensions.forEach { dim ->
                HorizontalDivider()
                ComparisonDimensionRow(
                    dimension = dim,
                    showRecheckHint = shouldShowRecheckHint(dim, readiness),
                )
            }
        }
    }
}

@Composable
private fun ComparisonActionButton(
    label: String,
    emphasized: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
) {
    if (emphasized) {
        FilledTonalButton(
            onClick = onClick,
            enabled = enabled,
            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelLarge,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    } else {
        OutlinedButton(
            onClick = onClick,
            enabled = enabled,
            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelLarge,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun ComparisonDimensionRow(
    dimension: ReconciliationDimension,
    showRecheckHint: Boolean,
) {
    val label = shiftDimensionLabelRes(dimension.dimension)?.let { stringResource(it) }
        ?: dimension.dimension
    val observed = dimension.observedVnd
    val difference = dimension.differenceVnd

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
