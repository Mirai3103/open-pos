package com.laffy.openpos.feature.dinein.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.command.newRequestId
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.tables.rules.FloorTable
import com.laffy.openpos.feature.tables.rules.toggleSelection
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoLabelSmall

/**
 * Dialog for assigning or changing tables on an active dine-in session. Shows the
 * session's held tables plus all currently available tables, displaying any other
 * occupants' `#serviceNumber`. Retains one retryable UUIDv7 request id per opening
 * and selection set.
 */
@Composable
fun ChangeTablesDialog(
    session: ServiceSession,
    tables: List<FloorTable>,
    busy: Boolean,
    @StringRes errorRes: Int?,
    onSave: (tableIds: List<String>, requestId: String) -> Unit,
    onDismiss: () -> Unit,
    requestIdResetKey: Int = 0,
) {
    val heldIds = remember(session.id, session.tables) {
        session.tables.map { it.id }.filter { it.isNotBlank() }
    }
    val selectableTables = remember(tables, heldIds) {
        tables.filter { table -> table.available || table.id in heldIds }
    }
    var selected by remember(session.id) { mutableStateOf(heldIds) }
    val effectiveSelected = remember(selected, selectableTables) {
        selected.filter { id -> selectableTables.any { it.id == id } }
    }
    val selectionKey = remember(effectiveSelected) { effectiveSelected.sorted() }
    val requestId = remember(session.id, selectionKey, requestIdResetKey) { newRequestId() }

    val titleRes = if (heldIds.isNotEmpty()) {
        R.string.dine_in_change_table
    } else {
        R.string.dine_in_select_table
    }

    PosModalDialog(
        onDismiss = onDismiss,
        dismissOnBackPress = !busy,
        dismissOnClickOutside = !busy,
        maxWidth = 600.dp,
        maxHeight = 640.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(titleRes),
                subtitle = stringResource(R.string.change_tables_subtitle),
                onClose = onDismiss,
                closeEnabled = !busy,
            )

            HorizontalDivider()

            if (errorRes != null) {
                PosNoticeBanner(
                    text = stringResource(errorRes),
                    tone = PosNoticeTone.Error,
                    showWarningIcon = true,
                    modifier = Modifier.padding(
                        start = PosSpacing.xl,
                        end = PosSpacing.xl,
                        top = PosSpacing.md,
                    ),
                )
            }

            if (selectableTables.isEmpty()) {
                Text(
                    text = stringResource(R.string.tables_empty),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(PosSpacing.xl),
                )
            } else {
                LazyVerticalGrid(
                    columns = GridCells.Adaptive(minSize = 140.dp),
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    contentPadding = PaddingValues(
                        horizontal = PosSpacing.xl,
                        vertical = PosSpacing.lg,
                    ),
                    modifier = Modifier
                        .weight(1f, fill = false)
                        .fillMaxWidth(),
                ) {
                    items(items = selectableTables, key = { it.id }) { table ->
                        val isSelected = table.id in effectiveSelected
                        val otherOccupants = table.occupants.filter { it.sessionId != session.id }
                        PosChoiceTile(
                            selected = isSelected,
                            enabled = !busy,
                            role = Role.Checkbox,
                            minHeight = 56.dp,
                            onClick = {
                                selected = toggleSelection(effectiveSelected, table.id)
                            },
                        ) {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                            ) {
                                Text(
                                    text = table.name,
                                    style = MaterialTheme.typography.titleSmall,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                if (otherOccupants.isNotEmpty()) {
                                    val tags = otherOccupants.joinToString(", ") { occupant ->
                                        if (occupant.serviceNumber.isNotBlank()) {
                                            "#${occupant.serviceNumber}"
                                        } else {
                                            "#—"
                                        }
                                    }
                                    Text(
                                        text = tags,
                                        style = MaterialTheme.typography.monoLabelSmall,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            PosDialogFooter(divider = true) {
                PosPrimaryButton(
                    text = stringResource(R.string.change_tables_save),
                    loading = busy,
                    enabled = !busy && effectiveSelected.isNotEmpty(),
                    onClick = { onSave(effectiveSelected, requestId) },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}
