package com.laffy.openpos.feature.discount.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.feature.sales.rules.MAX_MANUAL_DISCOUNT_REASON_LENGTH
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.rules.ManualDiscountScope
import com.laffy.openpos.feature.sales.rules.ManualDiscountValidation
import com.laffy.openpos.feature.sales.rules.QUICK_PERCENT_PRESETS
import com.laffy.openpos.feature.sales.rules.validateManualDiscount
import com.laffy.openpos.feature.sales.rules.validateManualDiscountValue
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoLabelMedium
import com.laffy.openpos.ui.theme.monoTitleMedium

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ManualDiscountDialog(
    scope: ManualDiscountScope,
    current: ManualDiscount?,
    busy: Boolean,
    @StringRes errorRes: Int?,
    onSubmit: (kind: ManualDiscountKind, value: Long, reason: String) -> Unit,
    onRemove: () -> Unit,
    onDismiss: () -> Unit,
) {
    var kind by remember {
        mutableStateOf(
            ManualDiscountKind.entries.firstOrNull { it.wireValue == current?.kind }
                ?: ManualDiscountKind.PERCENT,
        )
    }
    var rawValue by remember { mutableStateOf(current?.value?.toString().orEmpty()) }
    var reason by remember { mutableStateOf(current?.reason.orEmpty()) }
    var touched by remember { mutableStateOf(false) }

    val compact = rememberCompactWidth()
    val validation = validateManualDiscount(kind = kind, rawValue = rawValue, reason = reason)
    val valueErrorRes = validateManualDiscountValue(kind = kind, rawValue = rawValue)
    val reasonCodePoints = reason.codePointCount(0, reason.length)
    val reasonOverLimit = reasonCodePoints > MAX_MANUAL_DISCOUNT_REASON_LENGTH
    val invalidErrorRes = (validation as? ManualDiscountValidation.Invalid)?.errorRes
    val isReasonError = invalidErrorRes == R.string.manual_discount_error_reason_required ||
        invalidErrorRes == R.string.manual_discount_error_reason_too_long
    val isValueError = (rawValue.isNotBlank() && valueErrorRes != null) ||
        (invalidErrorRes != null && !isReasonError)
    val inlineErrorRes = when {
        touched && rawValue.isNotBlank() && valueErrorRes != null -> valueErrorRes
        touched && invalidErrorRes != null -> invalidErrorRes
        else -> null
    }

    val titleRes = when (scope) {
        ManualDiscountScope.BILL -> R.string.manual_discount_title_bill
        ManualDiscountScope.ITEM -> R.string.manual_discount_title_item
    }
    val valueLabelRes = when (kind) {
        ManualDiscountKind.PERCENT -> R.string.manual_discount_value_label_percent
        ManualDiscountKind.FIXED -> R.string.manual_discount_value_label_fixed
    }
    val valuePlaceholderRes = when (kind) {
        ManualDiscountKind.PERCENT -> R.string.manual_discount_value_placeholder_percent
        ManualDiscountKind.FIXED -> R.string.manual_discount_value_placeholder_fixed
    }

    PosModalDialog(
        onDismiss = { if (!busy) onDismiss() },
        maxWidth = 440.dp,
        dismissOnBackPress = !busy,
        dismissOnClickOutside = !busy,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(titleRes),
                onClose = { if (!busy) onDismiss() },
                closeEnabled = !busy,
            )

            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier
                    .weight(1f, fill = false)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.sm),
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    PosChoiceTile(
                        selected = kind == ManualDiscountKind.PERCENT,
                        enabled = !busy,
                        role = Role.RadioButton,
                        minHeight = PosSpacing.touchTarget,
                        onClick = {
                            if (kind != ManualDiscountKind.PERCENT) {
                                kind = ManualDiscountKind.PERCENT
                                rawValue = ""
                                touched = false
                            }
                        },
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = stringResource(R.string.manual_discount_kind_percent),
                            style = MaterialTheme.typography.titleSmall,
                            maxLines = 1,
                        )
                    }
                    PosChoiceTile(
                        selected = kind == ManualDiscountKind.FIXED,
                        enabled = !busy,
                        role = Role.RadioButton,
                        minHeight = PosSpacing.touchTarget,
                        onClick = {
                            if (kind != ManualDiscountKind.FIXED) {
                                kind = ManualDiscountKind.FIXED
                                rawValue = ""
                                touched = false
                            }
                        },
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = stringResource(R.string.manual_discount_kind_fixed),
                            style = MaterialTheme.typography.titleSmall,
                            maxLines = 1,
                        )
                    }
                }

                if (kind == ManualDiscountKind.PERCENT) {
                    if (compact) {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            for (preset in QUICK_PERCENT_PRESETS) {
                                PosChoiceTile(
                                    selected = rawValue.trim() == preset.toString(),
                                    enabled = !busy,
                                    role = Role.RadioButton,
                                    minHeight = PosSpacing.touchTarget,
                                    onClick = {
                                        rawValue = preset.toString()
                                        touched = true
                                    },
                                    modifier = Modifier.widthIn(min = PosSpacing.touchTarget),
                                ) {
                                    Text(
                                        text = stringResource(R.string.manual_discount_percent_chip, preset),
                                        style = MaterialTheme.typography.monoLabelMedium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                            }
                        }
                    } else {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            for (preset in QUICK_PERCENT_PRESETS) {
                                PosChoiceTile(
                                    selected = rawValue.trim() == preset.toString(),
                                    enabled = !busy,
                                    role = Role.RadioButton,
                                    minHeight = PosSpacing.touchTarget,
                                    onClick = {
                                        rawValue = preset.toString()
                                        touched = true
                                    },
                                    modifier = Modifier.weight(1f),
                                ) {
                                    Text(
                                        text = stringResource(R.string.manual_discount_percent_chip, preset),
                                        style = MaterialTheme.typography.monoLabelMedium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                            }
                        }
                    }
                }

                PosOutlinedTextField(
                    value = rawValue,
                    onValueChange = {
                        rawValue = it
                        touched = true
                    },
                    enabled = !busy,
                    singleLine = true,
                    isError = touched && isValueError,
                    textStyle = MaterialTheme.typography.monoTitleMedium,
                    label = { Text(stringResource(valueLabelRes)) },
                    placeholder = { Text(stringResource(valuePlaceholderRes)) },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                )

                Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                    PosOutlinedTextField(
                        value = reason,
                        onValueChange = {
                            reason = it
                            touched = true
                        },
                        enabled = !busy,
                        singleLine = false,
                        isError = (touched && isReasonError) || reasonOverLimit,
                        label = { Text(stringResource(R.string.manual_discount_reason_label)) },
                        placeholder = { Text(stringResource(R.string.manual_discount_reason_placeholder)) },
                    )
                    Row(
                        horizontalArrangement = Arrangement.End,
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = stringResource(
                                R.string.picker_note_counter,
                                reasonCodePoints,
                                MAX_MANUAL_DISCOUNT_REASON_LENGTH,
                            ),
                            style = MaterialTheme.typography.monoLabelMedium,
                            color = if (reasonOverLimit) {
                                MaterialTheme.colorScheme.error
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                        )
                    }
                }

                if (inlineErrorRes != null) {
                    Text(
                        text = stringResource(inlineErrorRes),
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
                    if (compact) {
                        Column(
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            ManualDiscountCancelButton(
                                busy = busy,
                                onDismiss = onDismiss,
                                modifier = Modifier.fillMaxWidth(),
                            )
                            ManualDiscountApplyButton(
                                busy = busy,
                                kind = kind,
                                validation = validation,
                                onSubmit = onSubmit,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    } else {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            ManualDiscountCancelButton(
                                busy = busy,
                                onDismiss = onDismiss,
                                modifier = Modifier.weight(1f),
                            )
                            ManualDiscountApplyButton(
                                busy = busy,
                                kind = kind,
                                validation = validation,
                                onSubmit = onSubmit,
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }

                    if (current != null) {
                        OutlinedButton(
                            onClick = onRemove,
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
                                text = stringResource(R.string.manual_discount_remove),
                                maxLines = 1,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ManualDiscountCancelButton(
    busy: Boolean,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
) {
    OutlinedButton(
        onClick = onDismiss,
        enabled = !busy,
        modifier = modifier.heightIn(min = PosSpacing.touchTarget),
    ) {
        Text(
            text = stringResource(R.string.manual_discount_close),
            maxLines = 1,
        )
    }
}

@Composable
private fun ManualDiscountApplyButton(
    busy: Boolean,
    kind: ManualDiscountKind,
    validation: ManualDiscountValidation,
    onSubmit: (kind: ManualDiscountKind, value: Long, reason: String) -> Unit,
    modifier: Modifier = Modifier,
) {
    PosPrimaryButton(
        text = stringResource(R.string.manual_discount_apply),
        loadingText = stringResource(R.string.manual_discount_saving),
        loading = busy,
        enabled = validation is ManualDiscountValidation.Valid && !busy,
        minHeight = PosSpacing.touchTarget,
        onClick = {
            if (validation is ManualDiscountValidation.Valid) {
                onSubmit(kind, validation.value, validation.reason)
            }
        },
        modifier = modifier,
    )
}
