package com.laffy.openpos.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing

enum class PosTab { SALES, TABLES, ORDERS, SHIFT }

enum class ShiftTabStatus { UNKNOWN, CLOSED, OPEN, CLOSING }

/**
 * Shared 64dp top navigation bar for the cashier workspace (`Bán hàng`, `Bàn`,
 * `Đơn chờ`, and `Ca làm việc`), active staff name, and lock action.
 */
@Composable
fun PosTopBar(
    activeTab: PosTab,
    occupiedTableCount: Int,
    pendingCount: Int,
    staffName: String,
    onSelectTab: (PosTab) -> Unit,
    onLock: () -> Unit,
    modifier: Modifier = Modifier,
    shiftStatus: ShiftTabStatus = ShiftTabStatus.UNKNOWN,
) {
    val tablesLabel = if (occupiedTableCount > 0) {
        stringResource(R.string.sales_tab_tables_count, occupiedTableCount)
    } else {
        stringResource(R.string.sales_tab_tables)
    }
    val ordersLabel = if (pendingCount > 0) {
        stringResource(R.string.sales_tab_orders_count, pendingCount)
    } else {
        stringResource(R.string.sales_tab_orders)
    }
    val shiftLabel = when (shiftStatus) {
        ShiftTabStatus.CLOSED -> stringResource(R.string.shift_tab_closed)
        ShiftTabStatus.CLOSING -> stringResource(R.string.shift_tab_closing)
        ShiftTabStatus.OPEN, ShiftTabStatus.UNKNOWN -> stringResource(R.string.shift_tab_label)
    }

    Surface(
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = modifier
            .fillMaxWidth()
            .height(64.dp),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = PosSpacing.lg),
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.selectableGroup(),
            ) {
                TopBarTabPill(
                    label = stringResource(R.string.sales_tab_sell),
                    selected = activeTab == PosTab.SALES,
                    onClick = { onSelectTab(PosTab.SALES) },
                )
                TopBarTabPill(
                    label = tablesLabel,
                    selected = activeTab == PosTab.TABLES,
                    onClick = { onSelectTab(PosTab.TABLES) },
                )
                TopBarTabPill(
                    label = ordersLabel,
                    selected = activeTab == PosTab.ORDERS,
                    onClick = { onSelectTab(PosTab.ORDERS) },
                )
                TopBarTabPill(
                    label = shiftLabel,
                    selected = activeTab == PosTab.SHIFT,
                    onClick = { onSelectTab(PosTab.SHIFT) },
                )
            }
            Spacer(modifier = Modifier.width(PosSpacing.md))
            Box(
                contentAlignment = Alignment.CenterEnd,
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = staffName,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 220.dp),
                )
            }
            Spacer(modifier = Modifier.width(PosSpacing.sm))
            TextButton(
                onClick = onLock,
                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(R.string.auth_lock_button),
                    maxLines = 1,
                )
            }
        }
    }
}

/**
 * Compact-width top bar showing only the active staff name and lock action;
 * tab switching lives in [PosBottomBar].
 */
@Composable
fun PosCompactTopBar(
    staffName: String,
    onLock: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = modifier
            .fillMaxWidth()
            .height(56.dp),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = PosSpacing.lg, end = PosSpacing.sm),
        ) {
            Text(
                text = staffName,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            TextButton(
                onClick = onLock,
                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(R.string.auth_lock_button),
                    maxLines = 1,
                )
            }
        }
    }
}

@Preview(showBackground = true, widthDp = 360)
@Composable
private fun PosCompactTopBarPreview() {
    OpenPosTheme {
        PosCompactTopBar(
            staffName = "Nguyễn Thị Thu Ngân Quầy Chính",
            onLock = {},
        )
    }
}

@Composable
private fun TopBarTabPill(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    Surface(
        selected = selected,
        onClick = onClick,
        shape = CircleShape,
        color = if (selected) {
            MaterialTheme.colorScheme.secondaryContainer
        } else {
            MaterialTheme.colorScheme.surfaceContainer
        },
        contentColor = if (selected) {
            MaterialTheme.colorScheme.onSecondaryContainer
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant
        },
        modifier = Modifier
            .heightIn(min = PosSpacing.touchTarget)
            .semantics { role = Role.Tab },
    ) {
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier.padding(horizontal = PosSpacing.lg),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Preview(showBackground = true, widthDp = 960)
@Composable
private fun PosTopBarPreview() {
    OpenPosTheme {
        PosTopBar(
            activeTab = PosTab.SALES,
            occupiedTableCount = 3,
            pendingCount = 4,
            staffName = "Nguyễn Thu Ngân",
            onSelectTab = {},
            onLock = {},
            shiftStatus = ShiftTabStatus.OPEN,
        )
    }
}

@Preview(showBackground = true, widthDp = 800)
@Composable
private fun PosTopBarNarrowLandscapePreview() {
    OpenPosTheme {
        PosTopBar(
            activeTab = PosTab.SHIFT,
            occupiedTableCount = 12,
            pendingCount = 12,
            staffName = "Nguyễn Thị Thu Ngân Quầy Chính",
            onSelectTab = {},
            onLock = {},
            shiftStatus = ShiftTabStatus.CLOSED,
        )
    }
}

@Preview(showBackground = true, widthDp = 960)
@Composable
private fun PosTopBarShiftClosingPreview() {
    OpenPosTheme {
        PosTopBar(
            activeTab = PosTab.SHIFT,
            occupiedTableCount = 0,
            pendingCount = 0,
            staffName = "Nguyễn Thu Ngân",
            onSelectTab = {},
            onLock = {},
            shiftStatus = ShiftTabStatus.CLOSING,
        )
    }
}
