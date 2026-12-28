package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoTitleMedium
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale

private val SHIFT_SHORT_TIMESTAMP_FORMATTER: DateTimeFormatter =
    DateTimeFormatter.ofPattern("HH:mm dd/MM", Locale.ROOT)

private const val PLACEHOLDER_DASH = "—"

/**
 * Active `OPEN` shift workspace. Enforces the blind-count boundary by showing only
 * shift identity, opener metadata, drawer movement actions, and reconciliation entry
 * without disclosing opening float, expected cash, movement totals, or revenue.
 */
@Composable
fun OpenShiftView(
    shift: CurrentShift,
    connected: Boolean,
    busy: Boolean,
    onPayInClick: () -> Unit,
    onPayOutClick: () -> Unit,
    onStartReconciliationClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val shortShiftId = shift.id.take(8)
    val openedAtText = remember(shift.openedAt) { formatShiftShortTimestamp(shift.openedAt) }
    val openerName = shift.opener?.displayName?.takeIf { it.isNotBlank() } ?: PLACEHOLDER_DASH
    val openerCode = shift.opener?.loginCode?.takeIf { it.isNotBlank() }
    val actionsEnabled = connected && !busy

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
                .widthIn(max = 960.dp)
                .fillMaxWidth(),
        ) {
            Surface(
                shape = MaterialTheme.shapes.large,
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(PosSpacing.xl),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Surface(
                            shape = MaterialTheme.shapes.small,
                            color = PosTheme.status.successContainer,
                            contentColor = PosTheme.status.onSuccessContainer,
                        ) {
                            Text(
                                text = stringResource(R.string.shift_status_open),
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

                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        OpenShiftInfoTile(
                            label = stringResource(R.string.shift_opener_label),
                            value = openerName,
                            secondaryValue = openerCode,
                            valueIsMono = false,
                            modifier = Modifier.weight(1f),
                        )
                        OpenShiftInfoTile(
                            label = stringResource(R.string.shift_opened_at_label),
                            value = openedAtText,
                            secondaryValue = null,
                            valueIsMono = true,
                            modifier = Modifier.weight(1f),
                        )
                    }

                    HorizontalDivider()

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        FilledTonalButton(
                            onClick = onPayInClick,
                            enabled = actionsEnabled,
                            modifier = Modifier
                                .widthIn(min = 140.dp)
                                .heightIn(min = 56.dp),
                        ) {
                            Text(
                                text = stringResource(R.string.shift_action_pay_in),
                                style = MaterialTheme.typography.titleMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }

                        OutlinedButton(
                            onClick = onPayOutClick,
                            enabled = actionsEnabled,
                            modifier = Modifier
                                .widthIn(min = 140.dp)
                                .heightIn(min = 56.dp),
                        ) {
                            Text(
                                text = stringResource(R.string.shift_action_pay_out),
                                style = MaterialTheme.typography.titleMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }

                        PosPrimaryButton(
                            text = stringResource(R.string.shift_action_start_reconciliation),
                            onClick = onStartReconciliationClick,
                            enabled = actionsEnabled,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }

            PosNoticeBanner(
                title = stringResource(R.string.shift_blind_notice_title),
                body = stringResource(R.string.shift_blind_notice_body),
                tone = PosNoticeTone.Info,
                showWarningIcon = false,
            )
        }
    }
}

@Composable
private fun OpenShiftInfoTile(
    label: String,
    value: String,
    secondaryValue: String?,
    valueIsMono: Boolean,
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
                text = value,
                style = if (valueIsMono) {
                    MaterialTheme.typography.monoTitleMedium
                } else {
                    MaterialTheme.typography.titleMedium
                },
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (!secondaryValue.isNullOrBlank()) {
                Text(
                    text = secondaryValue,
                    style = MaterialTheme.typography.monoBodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

internal fun formatShiftShortTimestamp(
    iso: String?,
    zoneId: ZoneId = ZoneId.systemDefault(),
): String {
    if (iso.isNullOrBlank()) return PLACEHOLDER_DASH
    return try {
        OffsetDateTime.parse(iso).atZoneSameInstant(zoneId).format(SHIFT_SHORT_TIMESTAMP_FORMATTER)
    } catch (_: DateTimeParseException) {
        iso
    }
}

@Preview(showBackground = true, widthDp = 960, heightDp = 600)
@Composable
private fun OpenShiftViewPreview() {
    OpenPosTheme {
        OpenShiftView(
            shift = CurrentShift(
                id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                state = "OPEN",
                openedAt = "2026-12-28T08:00:00+07:00",
                opener = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
            ),
            connected = true,
            busy = false,
            onPayInClick = {},
            onPayOutClick = {},
            onStartReconciliationClick = {},
        )
    }
}
