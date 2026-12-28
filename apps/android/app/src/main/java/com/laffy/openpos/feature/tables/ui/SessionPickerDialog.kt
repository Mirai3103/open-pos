package com.laffy.openpos.feature.tables.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.feature.tables.rules.FloorTable
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoTitleMedium

/**
 * Dialog shown when an occupied table holds two or more active dine-in sessions.
 */
@Composable
fun SessionPickerDialog(
    table: FloorTable,
    canOpenNew: Boolean,
    onPickSession: (String) -> Unit,
    onOpenNew: () -> Unit,
    onDismiss: () -> Unit,
) {
    PosModalDialog(
        onDismiss = onDismiss,
        maxWidth = 440.dp,
        maxHeight = 560.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(
                    R.string.tables_picker_title,
                    table.name,
                    table.occupants.size,
                ),
                onClose = onDismiss,
            )

            HorizontalDivider()

            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
            ) {
                table.occupants.forEach { occupant ->
                    val label = if (occupant.serviceNumber.isNotBlank()) {
                        stringResource(R.string.pending_order_number, occupant.serviceNumber)
                    } else {
                        stringResource(R.string.pending_order_number_blank)
                    }
                    OutlinedButton(
                        onClick = { onPickSession(occupant.sessionId) },
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = PosSpacing.touchTarget),
                    ) {
                        Text(
                            text = label,
                            style = MaterialTheme.typography.monoTitleMedium,
                            maxLines = 1,
                        )
                    }
                }
            }

            if (canOpenNew && table.available) {
                PosDialogFooter(divider = true) {
                    PosPrimaryButton(
                        text = stringResource(R.string.tables_picker_open_new),
                        onClick = onOpenNew,
                        minHeight = PosSpacing.touchTarget,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        }
    }
}
