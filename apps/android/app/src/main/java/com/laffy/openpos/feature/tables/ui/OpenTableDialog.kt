package com.laffy.openpos.feature.tables.ui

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
import com.laffy.openpos.feature.tables.rules.FloorTable
import com.laffy.openpos.feature.tables.rules.TableCardState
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
 * Dialog for opening a new dine-in session on one or more tables. Holds a single retryable
 * UUIDv7 request id per dialog opening (reset when [requestIdResetKey] changes after a 409).
 */
@Composable
fun OpenTableDialog(
    initialTableId: String,
    tables: List<FloorTable>,
    busy: Boolean,
    @StringRes errorRes: Int?,
    onConfirm: (tableIds: List<String>, requestId: String) -> Unit,
    onDismiss: () -> Unit,
    requestIdResetKey: Int = 0,
) {
    // Keep the initially tapped table selectable even when opening a shared session on an
    // occupied-but-available table from SessionPickerDialog.
    val selectableTables = remember(tables, initialTableId) {
        tables.filter { table ->
            table.available && (table.id == initialTableId || table.state == TableCardState.FREE)
        }
    }
    var selectedIds by remember(initialTableId) { mutableStateOf(listOf(initialTableId)) }
    val effectiveSelectedIds = remember(selectedIds, selectableTables) {
        selectedIds.filter { id -> selectableTables.any { it.id == id } }
    }
    val selectionKey = remember(effectiveSelectedIds) { effectiveSelectedIds.sorted() }
    val requestId = remember(initialTableId, selectionKey, requestIdResetKey) { newRequestId() }

    PosModalDialog(
        onDismiss = onDismiss,
        dismissOnBackPress = !busy,
        dismissOnClickOutside = !busy,
        maxWidth = 600.dp,
        maxHeight = 640.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(R.string.tables_open_title),
                subtitle = stringResource(R.string.tables_open_subtitle),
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
                        val isSelected = table.id in effectiveSelectedIds
                        PosChoiceTile(
                            selected = isSelected,
                            enabled = !busy,
                            role = Role.Checkbox,
                            minHeight = 56.dp,
                            onClick = {
                                selectedIds = toggleSelection(effectiveSelectedIds, table.id)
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
                                if (table.occupants.isNotEmpty()) {
                                    val tags = table.occupants.joinToString(", ") { occupant ->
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
                    text = stringResource(R.string.tables_open_confirm, effectiveSelectedIds.size),
                    loading = busy,
                    enabled = !busy && effectiveSelectedIds.isNotEmpty(),
                    onClick = { onConfirm(effectiveSelectedIds, requestId) },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}
