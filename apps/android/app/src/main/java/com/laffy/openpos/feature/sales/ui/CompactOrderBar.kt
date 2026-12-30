package com.laffy.openpos.feature.sales.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.sales.rules.CompactOrderSummary
import com.laffy.openpos.feature.sales.rules.CompactOrderTitleKind
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoTitleMedium

/**
 * Persistent compact-width summary bar showing the active order title, item count,
 * main total and a button to open the full order sheet.
 */
@Composable
fun CompactOrderBar(
    summary: CompactOrderSummary,
    onOpenOrder: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val title = when (summary.titleKind) {
        CompactOrderTitleKind.NEW_ORDER -> stringResource(R.string.order_bar_new)
        CompactOrderTitleKind.TAKEAWAY -> stringResource(R.string.sales_order_takeaway)
        CompactOrderTitleKind.SERVICE_NUMBER ->
            stringResource(R.string.sales_order_number, summary.serviceNumber.orEmpty())
        CompactOrderTitleKind.DINE_IN_NO_TABLE -> stringResource(R.string.dine_in_no_table)
        CompactOrderTitleKind.TABLE -> summary.tableLabel.orEmpty()
    }
    val itemCountText = stringResource(R.string.sales_order_item_count, summary.itemCount)
    val detailText = if (summary.unbilledDraftVnd > 0L) {
        itemCountText + " · " + stringResource(
            R.string.order_bar_draft_extra,
            formatVnd(summary.unbilledDraftVnd),
        )
    } else {
        itemCountText
    }

    Surface(
        color = MaterialTheme.colorScheme.surfaceContainer,
        modifier = modifier.fillMaxWidth(),
    ) {
        Column {
            HorizontalDivider()
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(PosSpacing.md),
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = title,
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = detailText,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Text(
                    text = formatVnd(summary.mainTotalVnd),
                    style = MaterialTheme.typography.monoTitleMedium,
                    maxLines = 1,
                )
                FilledTonalButton(
                    onClick = onOpenOrder,
                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                    contentPadding = PaddingValues(horizontal = PosSpacing.md),
                ) {
                    Text(text = stringResource(R.string.order_bar_open))
                }
            }
        }
    }
}

@Preview(name = "Compact empty new order", showBackground = true, widthDp = 360)
@Composable
private fun CompactOrderBarNewPreview() {
    OpenPosTheme {
        CompactOrderBar(
            summary = CompactOrderSummary(
                titleKind = CompactOrderTitleKind.NEW_ORDER,
                serviceNumber = null,
                tableLabel = null,
                itemCount = 0,
                mainTotalVnd = 0L,
                unbilledDraftVnd = 0L,
            ),
            onOpenOrder = {},
        )
    }
}

@Preview(name = "Compact takeaway", showBackground = true, widthDp = 360)
@Composable
private fun CompactOrderBarTakeawayPreview() {
    OpenPosTheme {
        CompactOrderBar(
            summary = CompactOrderSummary(
                titleKind = CompactOrderTitleKind.TAKEAWAY,
                serviceNumber = null,
                tableLabel = null,
                itemCount = 3,
                mainTotalVnd = 166_000L,
                unbilledDraftVnd = 0L,
            ),
            onOpenOrder = {},
        )
    }
}

@Preview(name = "Compact table with draft", showBackground = true, widthDp = 360)
@Composable
private fun CompactOrderBarTableDraftPreview() {
    OpenPosTheme {
        CompactOrderBar(
            summary = CompactOrderSummary(
                titleKind = CompactOrderTitleKind.TABLE,
                serviceNumber = null,
                tableLabel = "Bàn 1",
                itemCount = 4,
                mainTotalVnd = 120_000L,
                unbilledDraftVnd = 40_000L,
            ),
            onOpenOrder = {},
        )
    }
}
