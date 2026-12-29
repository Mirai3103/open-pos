package com.laffy.openpos.feature.dinein.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.sessionTableLabel
import com.laffy.openpos.feature.sales.ui.CompactTextAction
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme

/**
 * Compact header for the dine-in right panel: segmented service-mode toggle with
 * `Đơn mới`, single-line table selector (`Bàn 1 · Đổi bàn`) + `Gộp bàn`, and the
 * `#serviceNumber · Khách dùng tại chỗ` metadata row with inline `+ Ghi chú`.
 */
@Composable
fun DineInHeader(
    session: ServiceSession,
    modeLocked: Boolean,
    connected: Boolean,
    busy: Boolean,
    onSelectMode: (ServiceMode) -> Unit,
    onNewOrder: () -> Unit,
    onChangeTables: () -> Unit,
    onMerge: () -> Unit,
    modifier: Modifier = Modifier,
    showClearDraft: Boolean = false,
    onClearDraft: () -> Unit = {},
    showAddOrderNote: Boolean = false,
    orderNoteEnabled: Boolean = false,
    onEditOrderNoteClick: () -> Unit = {},
) {
    val hasTables = session.tables.any { it.name.isNotBlank() }
    val tableLabel = sessionTableLabel(session)
    val tableActionLabel = stringResource(
        if (hasTables) R.string.dine_in_change_table else R.string.dine_in_select_table,
    )
    val number = session.serviceNumber?.takeIf { it.isNotBlank() } ?: "—"
    val rawSubtitle = stringResource(R.string.dine_in_subtitle, number)
    val subtitle = buildAnnotatedString {
        val token = "#$number"
        val idx = rawSubtitle.indexOf(token)
        if (idx >= 0) {
            append(rawSubtitle.substring(0, idx))
            withStyle(SpanStyle(fontFamily = JetBrainsMono)) {
                append(token)
            }
            append(rawSubtitle.substring(idx + token.length))
        } else {
            append(rawSubtitle)
        }
    }
    val tableControlsEnabled = connected && !busy

    Column(
        verticalArrangement = Arrangement.spacedBy(6.dp),
        modifier = modifier
            .fillMaxWidth()
            .padding(
                start = PosSpacing.md,
                end = PosSpacing.sm,
                top = PosSpacing.sm,
                bottom = 6.dp,
            ),
    ) {
        ServiceModeSwitch(
            mode = ServiceMode.DINE_IN,
            locked = modeLocked,
            enabled = tableControlsEnabled,
            onSelectMode = onSelectMode,
            trailing = {
                CompactTextAction(
                    text = stringResource(R.string.sales_action_new_order),
                    onClick = onNewOrder,
                    enabled = !busy,
                )
            },
        )

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .padding(end = PosSpacing.xs),
        ) {
            Surface(
                shape = MaterialTheme.shapes.small,
                color = MaterialTheme.colorScheme.surfaceContainerLowest,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                modifier = Modifier
                    .weight(1f)
                    .clip(MaterialTheme.shapes.small)
                    .clickable(
                        enabled = tableControlsEnabled,
                        role = Role.Button,
                        onClick = onChangeTables,
                    ),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.sm, vertical = 7.dp),
                ) {
                    Text(
                        text = tableLabel,
                        style = MaterialTheme.typography.labelLarge,
                        color = if (tableControlsEnabled) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            PosTheme.state.disabledContent
                        },
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = tableActionLabel,
                        style = MaterialTheme.typography.labelSmall,
                        color = if (tableControlsEnabled) {
                            MaterialTheme.colorScheme.primary
                        } else {
                            PosTheme.state.disabledContent
                        },
                        maxLines = 1,
                    )
                }
            }

            Surface(
                shape = MaterialTheme.shapes.small,
                color = MaterialTheme.colorScheme.surfaceContainerLowest,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                modifier = Modifier
                    .clip(MaterialTheme.shapes.small)
                    .clickable(
                        enabled = tableControlsEnabled,
                        role = Role.Button,
                        onClick = onMerge,
                    ),
            ) {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp),
                ) {
                    Text(
                        text = stringResource(R.string.dine_in_merge),
                        style = MaterialTheme.typography.labelLarge,
                        color = if (tableControlsEnabled) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            PosTheme.state.disabledContent
                        },
                        maxLines = 1,
                    )
                }
            }

            if (showClearDraft) {
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    border = BorderStroke(
                        1.dp,
                        if (tableControlsEnabled) {
                            MaterialTheme.colorScheme.error
                        } else {
                            MaterialTheme.colorScheme.outlineVariant
                        },
                    ),
                    modifier = Modifier
                        .clip(MaterialTheme.shapes.small)
                        .clickable(
                            enabled = tableControlsEnabled,
                            role = Role.Button,
                            onClick = onClearDraft,
                        ),
                ) {
                    Box(
                        contentAlignment = Alignment.Center,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp),
                    ) {
                        Text(
                            text = stringResource(R.string.dine_in_clear_draft_action),
                            style = MaterialTheme.typography.labelLarge,
                            color = if (tableControlsEnabled) {
                                MaterialTheme.colorScheme.error
                            } else {
                                PosTheme.state.disabledContent
                            },
                            maxLines = 1,
                        )
                    }
                }
            }
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .weight(1f)
                    .padding(start = PosSpacing.xs),
            )
            if (showAddOrderNote) {
                CompactTextAction(
                    text = stringResource(R.string.order_note_add),
                    onClick = onEditOrderNoteClick,
                    enabled = orderNoteEnabled,
                )
            }
        }
    }
}
