package com.laffy.openpos.feature.dinein.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import com.laffy.openpos.R
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.sessionTableLabel
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.PosSpacing

/**
 * Header for the dine-in right panel: service-mode switch with `Đơn mới`,
 * table selection/change control showing [sessionTableLabel], merge action,
 * and the `#serviceNumber · Khách dùng tại chỗ` subtitle.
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

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = modifier
            .fillMaxWidth()
            .padding(
                start = PosSpacing.md,
                end = PosSpacing.sm,
                top = PosSpacing.sm,
                bottom = PosSpacing.sm,
            ),
    ) {
        ServiceModeSwitch(
            mode = ServiceMode.DINE_IN,
            locked = modeLocked,
            enabled = connected && !busy,
            onSelectMode = onSelectMode,
            trailing = {
                TextButton(
                    onClick = onNewOrder,
                    enabled = !busy,
                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(
                        text = stringResource(R.string.sales_action_new_order),
                        maxLines = 1,
                    )
                }
            },
        )

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.fillMaxWidth(),
        ) {
            OutlinedButton(
                onClick = onChangeTables,
                enabled = connected && !busy,
                contentPadding = PaddingValues(horizontal = PosSpacing.md, vertical = PosSpacing.xs),
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = PosSpacing.touchTarget),
            ) {
                Column(
                    horizontalAlignment = Alignment.Start,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = tableLabel,
                        style = MaterialTheme.typography.titleSmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = tableActionLabel,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            OutlinedButton(
                onClick = onMerge,
                enabled = connected && !busy,
                contentPadding = PaddingValues(horizontal = PosSpacing.md, vertical = PosSpacing.xs),
                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(R.string.dine_in_merge),
                    maxLines = 1,
                )
            }
        }

        Text(
            text = subtitle,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
