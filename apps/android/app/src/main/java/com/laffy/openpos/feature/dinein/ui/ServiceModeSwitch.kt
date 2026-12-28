package com.laffy.openpos.feature.dinein.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import com.laffy.openpos.R
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme

/**
 * Two-segment toggle between dine-in (`Tại chỗ`) and takeaway (`Mang về`), with an
 * optional trailing slot for `Hủy đơn` (takeaway) or `Đơn mới` (dine-in). When [locked],
 * the opposite segment is disabled and a concise explanation is shown below.
 */
@Composable
fun ServiceModeSwitch(
    mode: ServiceMode,
    locked: Boolean,
    enabled: Boolean,
    onSelectMode: (ServiceMode) -> Unit,
    modifier: Modifier = Modifier,
    trailing: (@Composable () -> Unit)? = null,
) {
    val dineInSelected = mode == ServiceMode.DINE_IN
    val takeawaySelected = mode == ServiceMode.TAKEAWAY
    val dineInEnabled = enabled && (!locked || dineInSelected)
    val takeawayEnabled = enabled && (!locked || takeawaySelected)

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        modifier = modifier.fillMaxWidth(),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                modifier = Modifier.weight(1f),
            ) {
                ModeSegmentTile(
                    label = stringResource(R.string.mode_dine_in),
                    selected = dineInSelected,
                    enabled = dineInEnabled,
                    onClick = {
                        if (!locked && !dineInSelected) onSelectMode(ServiceMode.DINE_IN)
                    },
                    modifier = Modifier.weight(1f),
                )
                ModeSegmentTile(
                    label = stringResource(R.string.mode_takeaway),
                    selected = takeawaySelected,
                    enabled = takeawayEnabled,
                    onClick = {
                        if (!locked && !takeawaySelected) onSelectMode(ServiceMode.TAKEAWAY)
                    },
                    modifier = Modifier.weight(1f),
                )
            }
            if (trailing != null) {
                trailing()
            }
        }
        if (locked) {
            Text(
                text = stringResource(R.string.mode_locked_hint),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun ModeSegmentTile(
    label: String,
    selected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    PosChoiceTile(
        selected = selected,
        enabled = enabled,
        role = Role.RadioButton,
        minHeight = PosSpacing.touchTarget,
        onClick = onClick,
        modifier = modifier,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelLarge,
            color = if (!enabled && !selected) {
                PosTheme.state.disabledContent
            } else {
                MaterialTheme.colorScheme.let { if (selected) it.onPrimary else it.onSurface }
            },
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
