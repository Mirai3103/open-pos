package com.laffy.openpos.feature.shift.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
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
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.ShiftDiscrepancy
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.feature.shift.rules.DiscrepancyDimension
import com.laffy.openpos.feature.shift.rules.DiscrepancyReason
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodyMedium
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale

private val SHIFT_TIMESTAMP_FORMATTER: DateTimeFormatter =
    DateTimeFormatter.ofPattern("HH:mm dd/MM/yyyy", Locale.ROOT)

private const val PLACEHOLDER_DASH = "—"

/**
 * Handover summary dialog shown immediately after a sales shift is closed.
 * Displays shift metadata, expected vs. observed vs. difference for all 3 reconciliation
 * dimensions, and any recorded discrepancy reasons and notes.
 */
@Composable
fun ClosedShiftSummaryDialog(
    detail: ClosedShiftDetail,
    onDismiss: () -> Unit,
) {
    val compact = rememberCompactWidth()
    val shortShiftId = detail.id.take(8)
    val subtitle = if (shortShiftId.isNotBlank()) {
        stringResource(R.string.shift_closed_summary_subtitle, shortShiftId)
    } else {
        null
    }
    val hasDiscrepancy = detail.hasDiscrepancy || detail.discrepancies.isNotEmpty()
    val openedAtText = remember(detail.openedAt) { formatShiftTimestamp(detail.openedAt) }
    val closedAtText = remember(detail.closedAt) { formatShiftTimestamp(detail.closedAt) }

    PosInTreeDialog(
        onDismiss = onDismiss,
        maxWidth = 720.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(R.string.shift_closed_summary_title),
                subtitle = subtitle,
                onClose = onDismiss,
            )
            HorizontalDivider()

            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
            ) {
                PosNoticeBanner(
                    text = stringResource(
                        if (hasDiscrepancy) {
                            R.string.shift_closed_summary_discrepancy_badge
                        } else {
                            R.string.shift_closed_summary_exact_badge
                        },
                    ),
                    tone = if (hasDiscrepancy) PosNoticeTone.Warning else PosNoticeTone.Success,
                    showWarningIcon = hasDiscrepancy,
                )

                MetadataGrid(
                    openedAtText = openedAtText,
                    opener = detail.opener,
                    closedAtText = closedAtText,
                    closer = detail.closer,
                    approver = detail.approver,
                    openingFloatVnd = detail.openingFloatVnd,
                    compact = compact,
                )

                ReconciliationTable(detail = detail, compact = compact)

                if (detail.discrepancies.isNotEmpty()) {
                    DiscrepanciesSection(discrepancies = detail.discrepancies)
                }
            }

            PosDialogFooter(divider = true) {
                PosPrimaryButton(
                    text = stringResource(R.string.shift_closed_summary_done),
                    onClick = onDismiss,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

@Composable
private fun MetadataGrid(
    openedAtText: String,
    opener: ShiftStaffSummary?,
    closedAtText: String,
    closer: ShiftStaffSummary?,
    approver: ShiftStaffSummary?,
    openingFloatVnd: Long,
    compact: Boolean,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (compact) {
            MetadataCard(
                label = stringResource(R.string.shift_opened_at_label),
                primaryValue = openedAtText,
                secondaryValue = opener?.displayName?.takeIf { it.isNotBlank() },
                primaryIsMono = true,
                secondaryIsMono = false,
                modifier = Modifier.fillMaxWidth(),
            )
            MetadataCard(
                label = stringResource(R.string.shift_closed_at_label),
                primaryValue = closedAtText,
                secondaryValue = closer?.displayName?.takeIf { it.isNotBlank() },
                primaryIsMono = true,
                secondaryIsMono = false,
                modifier = Modifier.fillMaxWidth(),
            )
            MetadataCard(
                label = stringResource(R.string.shift_closing_opening_float),
                primaryValue = formatVnd(openingFloatVnd),
                secondaryValue = null,
                primaryIsMono = true,
                secondaryIsMono = false,
                modifier = Modifier.fillMaxWidth(),
            )
            if (approver != null) {
                MetadataCard(
                    label = stringResource(R.string.shift_approver_label),
                    primaryValue = approver.displayName.ifBlank { PLACEHOLDER_DASH },
                    secondaryValue = approver.loginCode.takeIf { it.isNotBlank() },
                    primaryIsMono = false,
                    secondaryIsMono = true,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        } else {
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                MetadataCard(
                    label = stringResource(R.string.shift_opened_at_label),
                    primaryValue = openedAtText,
                    secondaryValue = opener?.displayName?.takeIf { it.isNotBlank() },
                    primaryIsMono = true,
                    secondaryIsMono = false,
                    modifier = Modifier.weight(1f),
                )
                MetadataCard(
                    label = stringResource(R.string.shift_closed_at_label),
                    primaryValue = closedAtText,
                    secondaryValue = closer?.displayName?.takeIf { it.isNotBlank() },
                    primaryIsMono = true,
                    secondaryIsMono = false,
                    modifier = Modifier.weight(1f),
                )
            }

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                MetadataCard(
                    label = stringResource(R.string.shift_closing_opening_float),
                    primaryValue = formatVnd(openingFloatVnd),
                    secondaryValue = null,
                    primaryIsMono = true,
                    secondaryIsMono = false,
                    modifier = Modifier.weight(1f),
                )
                if (approver != null) {
                    MetadataCard(
                        label = stringResource(R.string.shift_approver_label),
                        primaryValue = approver.displayName.ifBlank { PLACEHOLDER_DASH },
                        secondaryValue = approver.loginCode.takeIf { it.isNotBlank() },
                        primaryIsMono = false,
                        secondaryIsMono = true,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}

@Composable
private fun MetadataCard(
    label: String,
    primaryValue: String,
    secondaryValue: String?,
    primaryIsMono: Boolean,
    secondaryIsMono: Boolean,
    modifier: Modifier = Modifier,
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
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = primaryValue,
                style = if (primaryIsMono) {
                    MaterialTheme.typography.monoTitleMedium
                } else {
                    MaterialTheme.typography.titleSmall
                },
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (!secondaryValue.isNullOrBlank()) {
                Text(
                    text = secondaryValue,
                    style = if (secondaryIsMono) {
                        MaterialTheme.typography.monoBodySmall
                    } else {
                        MaterialTheme.typography.bodySmall
                    },
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun ReconciliationTable(
    detail: ClosedShiftDetail,
    compact: Boolean,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            if (!compact) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
                ) {
                    Text(
                        text = stringResource(R.string.shift_closed_summary_dimension_column),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.weight(1.3f),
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
                }
                HorizontalDivider()
            }
            DimensionSummaryRow(
                label = stringResource(R.string.shift_dimension_cash),
                expectedVnd = detail.expectedCashVnd,
                observedVnd = detail.observedCashVnd,
                differenceVnd = detail.cashDifferenceVnd,
                compact = compact,
            )
            HorizontalDivider()
            DimensionSummaryRow(
                label = stringResource(R.string.shift_dimension_manual_qr_received),
                expectedVnd = detail.expectedManualQrReceivedVnd,
                observedVnd = detail.observedManualQrReceivedVnd,
                differenceVnd = detail.manualQrReceivedDifferenceVnd,
                compact = compact,
            )
            HorizontalDivider()
            DimensionSummaryRow(
                label = stringResource(R.string.shift_dimension_manual_qr_refunded),
                expectedVnd = detail.expectedManualQrRefundedVnd,
                observedVnd = detail.observedManualQrRefundedVnd,
                differenceVnd = detail.manualQrRefundedDifferenceVnd,
                compact = compact,
            )
        }
    }
}

@Composable
private fun DimensionSummaryRow(
    label: String,
    expectedVnd: Long,
    observedVnd: Long,
    differenceVnd: Long,
    compact: Boolean = false,
) {
    val differenceColor = if (differenceVnd == 0L) {
        PosTheme.status.onSuccessContainer
    } else {
        PosTheme.status.onWarningContainer
    }

    if (compact) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.md),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurface,
            )
            CompactSummaryLine(
                label = stringResource(R.string.shift_closing_expected_label),
                value = formatVnd(expectedVnd),
            )
            CompactSummaryLine(
                label = stringResource(R.string.shift_closing_observed_label),
                value = formatVnd(observedVnd),
            )
            CompactSummaryLine(
                label = stringResource(R.string.shift_closing_difference_label),
                value = formatSignedVnd(differenceVnd),
                valueColor = differenceColor,
            )
        }
    } else {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.md),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1.3f),
            )
            Text(
                text = formatVnd(expectedVnd),
                style = MaterialTheme.typography.monoBodyMedium,
                color = MaterialTheme.colorScheme.onSurface,
                textAlign = TextAlign.End,
                maxLines = 1,
                modifier = Modifier.weight(1f),
            )
            Text(
                text = formatVnd(observedVnd),
                style = MaterialTheme.typography.monoBodyMedium,
                color = MaterialTheme.colorScheme.onSurface,
                textAlign = TextAlign.End,
                maxLines = 1,
                modifier = Modifier.weight(1f),
            )
            Text(
                text = formatSignedVnd(differenceVnd),
                style = MaterialTheme.typography.monoTitleSmall,
                color = differenceColor,
                textAlign = TextAlign.End,
                maxLines = 1,
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun CompactSummaryLine(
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
private fun DiscrepanciesSection(discrepancies: List<ShiftDiscrepancy>) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = stringResource(R.string.shift_closed_summary_discrepancies_title),
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onSurface,
        )

        discrepancies.forEach { item ->
            val dimensionLabel = shiftDimensionLabelRes(item.dimension)?.let { stringResource(it) }
                ?: item.dimension
            val reasonLabel = shiftDiscrepancyReasonLabelRes(item.reason)?.let { stringResource(it) }
                ?: item.reason

            Surface(
                shape = MaterialTheme.shapes.medium,
                color = PosTheme.status.warningContainer,
                contentColor = PosTheme.status.onWarningContainer,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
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
                            text = dimensionLabel,
                            style = MaterialTheme.typography.titleSmall,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            text = formatSignedVnd(item.differenceVnd),
                            style = MaterialTheme.typography.monoTitleSmall,
                            maxLines = 1,
                        )
                    }
                    Text(
                        text = reasonLabel,
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    if (!item.note.isNullOrBlank()) {
                        Text(
                            text = item.note.trim(),
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                }
            }
        }
    }
}

internal fun formatSignedVnd(amountVnd: Long): String = when {
    amountVnd > 0L -> "+${formatVnd(amountVnd)}"
    else -> formatVnd(amountVnd)
}

internal fun formatShiftTimestamp(iso: String?, zoneId: ZoneId = ZoneId.systemDefault()): String {
    if (iso.isNullOrBlank()) return PLACEHOLDER_DASH
    return try {
        OffsetDateTime.parse(iso).atZoneSameInstant(zoneId).format(SHIFT_TIMESTAMP_FORMATTER)
    } catch (_: DateTimeParseException) {
        iso
    }
}

@StringRes
internal fun shiftDimensionLabelRes(dimension: String): Int? = when (dimension) {
    DiscrepancyDimension.CASH.name -> R.string.shift_dimension_cash
    DiscrepancyDimension.MANUAL_QR_RECEIVED.name -> R.string.shift_dimension_manual_qr_received
    DiscrepancyDimension.MANUAL_QR_REFUNDED.name -> R.string.shift_dimension_manual_qr_refunded
    else -> null
}

@StringRes
internal fun shiftDiscrepancyReasonLabelRes(reason: String): Int? = when (reason) {
    DiscrepancyReason.CASH_COUNT_DIFFERENCE.name ->
        R.string.shift_discrepancy_reason_cash_count_difference
    DiscrepancyReason.QR_OBSERVATION_DIFFERENCE.name ->
        R.string.shift_discrepancy_reason_qr_observation_difference
    DiscrepancyReason.UNEXPLAINED.name ->
        R.string.shift_discrepancy_reason_unexplained
    DiscrepancyReason.OTHER.name ->
        R.string.shift_discrepancy_reason_other
    else -> null
}

@Preview(showBackground = true, widthDp = 820, heightDp = 640)
@Composable
private fun ClosedShiftSummaryDialogPreview() {
    OpenPosTheme {
        ClosedShiftSummaryDialog(
            detail = ClosedShiftDetail(
                id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                opener = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
                closer = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
                approver = ShiftStaffSummary("m1", "Trần Quản Lý", "QL01"),
                openedAt = "2026-12-28T08:00:00+07:00",
                closedAt = "2026-12-28T16:30:00+07:00",
                openingFloatVnd = 1_000_000L,
                expectedCashVnd = 2_450_000L,
                observedCashVnd = 2_440_000L,
                cashDifferenceVnd = -10_000L,
                expectedManualQrReceivedVnd = 850_000L,
                observedManualQrReceivedVnd = 850_000L,
                manualQrReceivedDifferenceVnd = 0L,
                expectedManualQrRefundedVnd = 0L,
                observedManualQrRefundedVnd = 0L,
                manualQrRefundedDifferenceVnd = 0L,
                hasDiscrepancy = true,
                discrepancies = listOf(
                    ShiftDiscrepancy(
                        dimension = "CASH",
                        expectedVnd = 2_450_000L,
                        observedVnd = 2_440_000L,
                        differenceVnd = -10_000L,
                        reason = "OTHER",
                        note = "Thiếu tiền lẻ thối khách",
                    ),
                ),
            ),
            onDismiss = {},
        )
    }
}

@Preview(showBackground = true, widthDp = 360, heightDp = 720)
@Composable
private fun ClosedShiftSummaryDialogCompactPreview() {
    OpenPosTheme {
        ClosedShiftSummaryDialog(
            detail = ClosedShiftDetail(
                id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                opener = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
                closer = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
                approver = ShiftStaffSummary("m1", "Trần Quản Lý", "QL01"),
                openedAt = "2026-12-28T08:00:00+07:00",
                closedAt = "2026-12-28T16:30:00+07:00",
                openingFloatVnd = 1_000_000L,
                expectedCashVnd = 2_450_000L,
                observedCashVnd = 2_440_000L,
                cashDifferenceVnd = -10_000L,
                expectedManualQrReceivedVnd = 850_000L,
                observedManualQrReceivedVnd = 850_000L,
                manualQrReceivedDifferenceVnd = 0L,
                expectedManualQrRefundedVnd = 0L,
                observedManualQrRefundedVnd = 0L,
                manualQrRefundedDifferenceVnd = 0L,
                hasDiscrepancy = true,
                discrepancies = listOf(
                    ShiftDiscrepancy(
                        dimension = "CASH",
                        expectedVnd = 2_450_000L,
                        observedVnd = 2_440_000L,
                        differenceVnd = -10_000L,
                        reason = "OTHER",
                        note = "Thiếu tiền lẻ thối khách",
                    ),
                ),
            ),
            onDismiss = {},
        )
    }
}
