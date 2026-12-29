package com.laffy.openpos.feature.tables.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.feature.tables.rules.FloorTable
import com.laffy.openpos.feature.tables.rules.TableCardState
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoLabelLarge

/**
 * Floor grid card displaying table status, optional secondary unavailable marker when an
 * occupied table is turned off, and occupant service numbers in monospace.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TableCard(
    table: FloorTable,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val isTappable = enabled && table.state != TableCardState.UNAVAILABLE
    val (chipBg, chipFg, statusLabel) = when (table.state) {
        TableCardState.FREE -> Triple(
            PosTheme.status.successContainer,
            PosTheme.status.onSuccessContainer,
            stringResource(R.string.tables_status_free),
        )
        TableCardState.OCCUPIED -> Triple(
            PosTheme.status.infoContainer,
            PosTheme.status.onInfoContainer,
            stringResource(R.string.tables_status_occupied),
        )
        TableCardState.UNAVAILABLE -> Triple(
            MaterialTheme.colorScheme.surfaceContainerHighest,
            MaterialTheme.colorScheme.onSurfaceVariant,
            stringResource(R.string.tables_status_unavailable),
        )
    }
    val containerColor = when {
        table.state == TableCardState.UNAVAILABLE -> MaterialTheme.colorScheme.surfaceContainer
        table.state == TableCardState.FREE && !enabled -> MaterialTheme.colorScheme.surfaceContainer
        else -> MaterialTheme.colorScheme.surfaceContainerLowest
    }
    val borderColor = when (table.state) {
        TableCardState.OCCUPIED -> PosTheme.status.onInfoContainer
        TableCardState.FREE -> if (enabled) {
            MaterialTheme.colorScheme.outline
        } else {
            MaterialTheme.colorScheme.outlineVariant
        }
        TableCardState.UNAVAILABLE -> MaterialTheme.colorScheme.outlineVariant
    }
    val isFreeDisabled = table.state == TableCardState.FREE && !enabled
    val titleColor = when {
        table.state == TableCardState.UNAVAILABLE -> MaterialTheme.colorScheme.onSurfaceVariant
        isFreeDisabled -> PosTheme.state.disabledContent
        else -> MaterialTheme.colorScheme.onSurface
    }

    Surface(
        onClick = onClick,
        enabled = isTappable,
        shape = MaterialTheme.shapes.large,
        color = containerColor,
        contentColor = titleColor,
        border = BorderStroke(
            width = if (table.state == TableCardState.OCCUPIED) 1.5.dp else 1.dp,
            color = borderColor,
        ),
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 136.dp),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.lg),
        ) {
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = table.name,
                    style = MaterialTheme.typography.titleMedium,
                    color = titleColor,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                StatusChip(
                    label = statusLabel,
                    containerColor = chipBg,
                    contentColor = chipFg,
                    modifier = if (isFreeDisabled) Modifier.alpha(0.55f) else Modifier,
                )
            }

            if (table.state == TableCardState.OCCUPIED && !table.available) {
                StatusChip(
                    label = stringResource(R.string.tables_status_unavailable),
                    containerColor = PosTheme.status.warningContainer,
                    contentColor = PosTheme.status.onWarningContainer,
                )
            }

            Spacer(modifier = Modifier.weight(1f))

            if (table.occupants.isNotEmpty()) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    table.occupants.forEach { occupant ->
                        val tag = if (occupant.serviceNumber.isNotBlank()) {
                            stringResource(R.string.pending_order_number, occupant.serviceNumber)
                        } else {
                            stringResource(R.string.pending_order_number_blank)
                        }
                        Surface(
                            shape = MaterialTheme.shapes.small,
                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                            contentColor = MaterialTheme.colorScheme.onSurface,
                        ) {
                            Text(
                                text = tag,
                                style = MaterialTheme.typography.monoLabelLarge,
                                maxLines = 1,
                                modifier = Modifier.padding(
                                    horizontal = PosSpacing.sm,
                                    vertical = PosSpacing.xs,
                                ),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun StatusChip(
    label: String,
    containerColor: androidx.compose.ui.graphics.Color,
    contentColor: androidx.compose.ui.graphics.Color,
    modifier: Modifier = Modifier,
) {
    Surface(
        shape = MaterialTheme.shapes.small,
        color = containerColor,
        contentColor = contentColor,
        modifier = modifier,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
        )
    }
}
