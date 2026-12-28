package com.laffy.openpos.feature.dinein.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LocalContentColor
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
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.feature.sales.rules.CANCEL_UNIT_NOTE_MAX_LENGTH
import com.laffy.openpos.feature.sales.rules.CANCEL_UNIT_REASONS
import com.laffy.openpos.feature.sales.rules.CANCEL_UNIT_REASON_OTHER
import com.laffy.openpos.feature.sales.rules.DEFAULT_CANCEL_UNIT_REASON
import com.laffy.openpos.feature.sales.rules.canConfirmCancelUnit
import com.laffy.openpos.feature.sales.rules.withdrawNoteLength
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoLabelSmall

/**
 * Dialog for cancelling a single queued preparation unit that has already been sent
 * to the bar. Displays the unit name (and size when present), reason radio tiles,
 * and a required note field when `OTHER` is chosen.
 */
@Composable
fun CancelUnitDialog(
    unit: PreparationUnit,
    busy: Boolean,
    @StringRes errorRes: Int?,
    onConfirm: (reason: String, note: String?) -> Unit,
    onDismiss: () -> Unit,
) {
    var reason by remember(unit.id) { mutableStateOf(DEFAULT_CANCEL_UNIT_REASON) }
    var note by remember(unit.id) { mutableStateOf("") }
    val isOther = reason == CANCEL_UNIT_REASON_OTHER
    val noteLength = withdrawNoteLength(note)
    val canConfirm = !busy && canConfirmCancelUnit(reason, note)
    val unitSubtitle = remember(unit.itemName, unit.sizeName) {
        buildList {
            unit.itemName?.takeIf { it.isNotBlank() }?.let(::add)
            unit.sizeName?.takeIf { it.isNotBlank() }?.let(::add)
        }.joinToString(" · ").takeIf { it.isNotEmpty() }
    }

    PosModalDialog(
        onDismiss = onDismiss,
        dismissOnBackPress = !busy,
        dismissOnClickOutside = !busy,
        maxWidth = 520.dp,
        maxHeight = 680.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(R.string.cancel_unit_title),
                subtitle = unitSubtitle,
                onClose = onDismiss,
                closeEnabled = !busy,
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
                if (errorRes != null) {
                    PosNoticeBanner(
                        text = stringResource(errorRes),
                        tone = PosNoticeTone.Error,
                        showWarningIcon = true,
                    )
                }

                CANCEL_UNIT_REASONS.forEach { option ->
                    val labelRes = cancelUnitReasonLabelRes(option.value)
                    val label = if (labelRes != null) stringResource(labelRes) else option.label
                    PosChoiceTile(
                        selected = reason == option.value,
                        enabled = !busy,
                        role = Role.RadioButton,
                        minHeight = PosSpacing.touchTarget,
                        onClick = { reason = option.value },
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = label,
                            style = MaterialTheme.typography.titleSmall,
                            textAlign = TextAlign.Start,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }

                if (isOther) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = PosSpacing.xs),
                    ) {
                        PosOutlinedTextField(
                            value = note,
                            onValueChange = { note = it },
                            enabled = !busy,
                            singleLine = false,
                            isError = noteLength > CANCEL_UNIT_NOTE_MAX_LENGTH,
                            placeholder = { Text(stringResource(R.string.cancel_unit_note_placeholder)) },
                        )
                        Text(
                            text = stringResource(
                                R.string.picker_note_counter,
                                noteLength,
                                CANCEL_UNIT_NOTE_MAX_LENGTH,
                            ),
                            style = MaterialTheme.typography.monoLabelSmall,
                            color = if (noteLength > CANCEL_UNIT_NOTE_MAX_LENGTH) {
                                MaterialTheme.colorScheme.error
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            modifier = Modifier.align(Alignment.End),
                        )
                    }
                }
            }

            PosDialogFooter(divider = true) {
                Button(
                    onClick = {
                        val trimmedNote = if (isOther) note.trim() else null
                        onConfirm(reason, trimmedNote)
                    },
                    enabled = canConfirm,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError,
                    ),
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 56.dp),
                ) {
                    if (busy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(18.dp),
                            strokeWidth = 2.dp,
                            color = LocalContentColor.current,
                        )
                        Spacer(modifier = Modifier.width(PosSpacing.sm))
                    }
                    Text(
                        text = stringResource(R.string.cancel_unit_confirm),
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}

@StringRes
private fun cancelUnitReasonLabelRes(code: String): Int? = when (code) {
    "CUSTOMER_REQUEST" -> R.string.cancel_unit_reason_customer_request
    "ORDER_ENTRY_ERROR" -> R.string.cancel_unit_reason_order_entry_error
    "ITEM_UNAVAILABLE" -> R.string.cancel_unit_reason_item_unavailable
    CANCEL_UNIT_REASON_OTHER -> R.string.cancel_unit_reason_other
    else -> null
}
