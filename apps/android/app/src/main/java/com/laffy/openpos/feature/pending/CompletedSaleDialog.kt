package com.laffy.openpos.feature.pending

import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.JetBrainsMono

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

    PosModalDialog(
        onDismiss = onDismiss,
        maxWidth = 420.dp,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(16.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            modifier = Modifier.padding(24.dp),
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.headlineSmall,
                color = MaterialTheme.colorScheme.onSurface,
                textAlign = TextAlign.Center,
            )

            Surface(
                shape = MaterialTheme.shapes.medium,
                color = MaterialTheme.colorScheme.surfaceContainerLowest,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                ) {
                    Text(
                        text = stringResource(R.string.completed_sale_total_label),
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = formatVnd(totalVnd),
                        style = MaterialTheme.typography.titleLarge.copy(fontFamily = JetBrainsMono),
                        color = MaterialTheme.colorScheme.primary,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }

            PosPrimaryButton(
                text = stringResource(R.string.completed_sale_close),
                onClick = onDismiss,
                minHeight = 48.dp,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
