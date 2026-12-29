package com.laffy.openpos.feature.pending

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSummaryRow
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoTitleLarge

@Composable
fun CompletedSaleDialog(
    sale: CompletedSale,
    onDismiss: () -> Unit,
) {
    val totalVnd = sale.checks.sumOf { it.chargeVnd }
    val title = if (!sale.serviceNumber.isNullOrBlank()) {
        stringResource(R.string.completed_sale_title, sale.serviceNumber)
    } else {
        stringResource(R.string.completed_sale_title_plain)
    }
    val tableNames = sale.tableNames.filter { it.isNotBlank() }

    PosModalDialog(
        onDismiss = onDismiss,
        maxWidth = 420.dp,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier.padding(PosSpacing.xl),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.headlineSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    textAlign = TextAlign.Center,
                )
                if (tableNames.isNotEmpty()) {
                    Text(
                        text = stringResource(
                            R.string.completed_sale_tables,
                            tableNames.joinToString(", "),
                        ),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                }
            }

            Surface(
                shape = MaterialTheme.shapes.medium,
                color = MaterialTheme.colorScheme.surfaceContainerLowest,
                modifier = Modifier.fillMaxWidth(),
            ) {
                PosSummaryRow(
                    label = stringResource(R.string.completed_sale_total_label),
                    value = formatVnd(totalVnd),
                    labelStyle = MaterialTheme.typography.titleMedium,
                    valueStyle = MaterialTheme.typography.monoTitleLarge,
                    valueColor = PosTheme.status.onSuccessContainer,
                    modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = 14.dp),
                )
            }

            if (!sale.orderNote.isNullOrBlank()) {
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(R.string.pending_order_note_label, sale.orderNote.trim()),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
                    )
                }
            }

            PosPrimaryButton(
                text = stringResource(R.string.completed_sale_close),
                onClick = onDismiss,
                minHeight = PosSpacing.touchTarget,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
