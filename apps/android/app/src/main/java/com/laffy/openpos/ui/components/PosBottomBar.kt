package com.laffy.openpos.ui.components

import androidx.annotation.DrawableRes
import androidx.annotation.StringRes
import androidx.compose.foundation.layout.RowScope
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme

/**
 * Compact-width bottom navigation with the four cashier tabs, live count badges
 * for occupied tables and pending orders, and the shift state badge.
 */
@Composable
fun PosBottomBar(
    activeTab: PosTab,
    occupiedTableCount: Int,
    pendingCount: Int,
    shiftStatus: ShiftTabStatus,
    onSelectTab: (PosTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    val shiftBadgeText = when (shiftStatus) {
        ShiftTabStatus.CLOSED -> stringResource(R.string.shift_badge_closed)
        ShiftTabStatus.CLOSING -> stringResource(R.string.shift_badge_closing)
        ShiftTabStatus.OPEN, ShiftTabStatus.UNKNOWN -> null
    }
    val shiftContentDescription = when (shiftStatus) {
        ShiftTabStatus.CLOSED -> stringResource(R.string.shift_tab_closed)
        ShiftTabStatus.CLOSING -> stringResource(R.string.shift_tab_closing)
        ShiftTabStatus.OPEN, ShiftTabStatus.UNKNOWN -> stringResource(R.string.shift_tab_label)
    }

    NavigationBar(modifier = modifier) {
        PosBottomBarItem(
            tab = PosTab.SALES,
            labelRes = R.string.sales_tab_sell,
            iconRes = R.drawable.ic_tab_sales,
            contentDescription = stringResource(R.string.sales_tab_sell),
            itemContentDescription = null,
            activeTab = activeTab,
            badgeText = null,
            onSelectTab = onSelectTab,
        )
        PosBottomBarItem(
            tab = PosTab.TABLES,
            labelRes = R.string.sales_tab_tables,
            iconRes = R.drawable.ic_tab_tables,
            contentDescription = stringResource(R.string.sales_tab_tables),
            itemContentDescription = null,
            activeTab = activeTab,
            badgeText = occupiedTableCount.takeIf { it > 0 }?.toString(),
            onSelectTab = onSelectTab,
        )
        PosBottomBarItem(
            tab = PosTab.ORDERS,
            labelRes = R.string.sales_tab_orders,
            iconRes = R.drawable.ic_tab_orders,
            contentDescription = stringResource(R.string.sales_tab_orders),
            itemContentDescription = null,
            activeTab = activeTab,
            badgeText = pendingCount.takeIf { it > 0 }?.toString(),
            onSelectTab = onSelectTab,
        )
        PosBottomBarItem(
            tab = PosTab.SHIFT,
            labelRes = R.string.nav_tab_shift,
            iconRes = R.drawable.ic_tab_shift,
            contentDescription = shiftContentDescription,
            itemContentDescription = shiftContentDescription,
            activeTab = activeTab,
            badgeText = shiftBadgeText,
            onSelectTab = onSelectTab,
        )
    }
}

@Composable
private fun RowScope.PosBottomBarItem(
    tab: PosTab,
    @StringRes labelRes: Int,
    @DrawableRes iconRes: Int,
    contentDescription: String,
    itemContentDescription: String?,
    activeTab: PosTab,
    badgeText: String?,
    onSelectTab: (PosTab) -> Unit,
) {
    NavigationBarItem(
        selected = activeTab == tab,
        onClick = { onSelectTab(tab) },
        modifier = if (itemContentDescription != null) {
            Modifier.semantics { this.contentDescription = itemContentDescription }
        } else {
            Modifier
        },
        icon = {
            BadgedBox(
                badge = {
                    if (badgeText != null) {
                        Badge {
                            Text(text = badgeText)
                        }
                    }
                },
            ) {
                Icon(
                    painter = painterResource(iconRes),
                    contentDescription = contentDescription,
                )
            }
        },
        label = {
            Text(
                text = stringResource(labelRes),
                maxLines = 1,
            )
        },
        alwaysShowLabel = true,
    )
}

@Preview(showBackground = true, widthDp = 360)
@Composable
private fun PosBottomBarPreview() {
    OpenPosTheme {
        PosBottomBar(
            activeTab = PosTab.SALES,
            occupiedTableCount = 0,
            pendingCount = 0,
            shiftStatus = ShiftTabStatus.UNKNOWN,
            onSelectTab = {},
        )
    }
}

@Preview(showBackground = true, widthDp = 360)
@Composable
private fun PosBottomBarCountsPreview() {
    OpenPosTheme {
        PosBottomBar(
            activeTab = PosTab.TABLES,
            occupiedTableCount = 12,
            pendingCount = 4,
            shiftStatus = ShiftTabStatus.OPEN,
            onSelectTab = {},
        )
    }
}

@Preview(showBackground = true, widthDp = 360)
@Composable
private fun PosBottomBarShiftClosedPreview() {
    OpenPosTheme {
        PosBottomBar(
            activeTab = PosTab.ORDERS,
            occupiedTableCount = 2,
            pendingCount = 0,
            shiftStatus = ShiftTabStatus.CLOSED,
            onSelectTab = {},
        )
    }
}

@Preview(showBackground = true, widthDp = 360)
@Composable
private fun PosBottomBarShiftClosingPreview() {
    OpenPosTheme {
        PosBottomBar(
            activeTab = PosTab.SHIFT,
            occupiedTableCount = 0,
            pendingCount = 0,
            shiftStatus = ShiftTabStatus.CLOSING,
            onSelectTab = {},
        )
    }
}
