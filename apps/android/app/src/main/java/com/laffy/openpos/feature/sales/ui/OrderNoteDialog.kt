package com.laffy.openpos.feature.sales.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.feature.sales.rules.MAX_ORDER_NOTE_LENGTH
import com.laffy.openpos.feature.sales.rules.OrderNoteValidation
import com.laffy.openpos.feature.sales.rules.validateOrderNote
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoLabelMedium

@Composable
fun OrderNoteDialog(
    initialNote: String,
    busy: Boolean,
    @StringRes errorRes: Int?,
    onSave: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    var note by remember { mutableStateOf(initialNote) }
    val codePoints = note.codePointCount(0, note.length)
    val overLimit = codePoints > MAX_ORDER_NOTE_LENGTH
    val validation = validateOrderNote(note)
    val initialTrimmed = initialNote.trim()

    PosModalDialog(
        onDismiss = { if (!busy) onDismiss() },
        maxWidth = 440.dp,
        dismissOnBackPress = !busy,
        dismissOnClickOutside = !busy,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(R.string.order_note_title),
                onClose = { if (!busy) onDismiss() },
                closeEnabled = !busy,
            )

            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .weight(1f, fill = false)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.sm),
            ) {
                PosOutlinedTextField(
                    value = note,
                    onValueChange = { note = it },
                    enabled = !busy,
                    singleLine = false,
                    isError = overLimit || validation is OrderNoteValidation.Invalid,
                    placeholder = { Text(stringResource(R.string.order_note_placeholder)) },
                )

                Row(
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(
                            R.string.picker_note_counter,
                            codePoints,
                            MAX_ORDER_NOTE_LENGTH,
                        ),
                        style = MaterialTheme.typography.monoLabelMedium,
                        color = if (overLimit) {
                            MaterialTheme.colorScheme.error
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        },
                    )
                }

                if (validation is OrderNoteValidation.Invalid) {
                    Text(
                        text = stringResource(validation.errorRes),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }

                if (errorRes != null) {
                    PosNoticeBanner(
                        text = stringResource(errorRes),
                        tone = PosNoticeTone.Error,
                    )
                }
            }

            PosDialogFooter(divider = true) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        OutlinedButton(
                            onClick = onDismiss,
                            enabled = !busy,
                            modifier = Modifier
                                .weight(1f)
                                .heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(
                                text = stringResource(R.string.order_note_cancel),
                                maxLines = 1,
                            )
                        }
                        PosPrimaryButton(
                            text = stringResource(R.string.order_note_save),
                            loading = busy,
                            enabled = validation is OrderNoteValidation.Valid && !busy,
                            minHeight = PosSpacing.touchTarget,
                            onClick = {
                                if (validation is OrderNoteValidation.Valid) {
                                    if (validation.note == initialTrimmed) {
                                        onDismiss()
                                    } else {
                                        onSave(validation.note)
                                    }
                                }
                            },
                            modifier = Modifier.weight(1f),
                        )
                    }

                    if (initialTrimmed.isNotEmpty()) {
                        OutlinedButton(
                            onClick = { onSave("") },
                            enabled = !busy,
                            colors = ButtonDefaults.outlinedButtonColors(
                                contentColor = MaterialTheme.colorScheme.error,
                            ),
                            border = BorderStroke(
                                1.dp,
                                if (!busy) {
                                    MaterialTheme.colorScheme.error
                                } else {
                                    MaterialTheme.colorScheme.outlineVariant
                                },
                            ),
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(
                                text = stringResource(R.string.order_note_clear),
                                maxLines = 1,
                            )
                        }
                    }
                }
            }
        }
    }
}
