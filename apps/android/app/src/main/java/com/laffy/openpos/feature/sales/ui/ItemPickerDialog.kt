package com.laffy.openpos.feature.sales.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.ModifierGroup
import com.laffy.openpos.core.network.ModifierOption
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.LostSelection
import com.laffy.openpos.feature.sales.rules.MAX_PREPARATION_NOTE_LENGTH
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.findLostSelection
import com.laffy.openpos.feature.sales.rules.initialConfig
import com.laffy.openpos.feature.sales.rules.isSelectionValid
import com.laffy.openpos.feature.sales.rules.normalizeNote
import com.laffy.openpos.feature.sales.rules.toggleOption
import com.laffy.openpos.feature.sales.rules.unitPrice
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosQuantityStepper
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.monoLabelMedium
import com.laffy.openpos.ui.theme.monoTitleMedium

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ItemPickerDialog(
    opened: MenuItem,
    live: MenuItem?,
    edit: DraftLineEdit?,
    enabled: Boolean,
    onConfirm: (PickerConfig) -> Unit,
    onDismiss: () -> Unit,
    @StringRes errorMessageRes: Int? = null,
    submitting: Boolean = false,
) {
    var config by remember(opened.id, edit) {
        mutableStateOf(edit?.prefill ?: initialConfig(opened))
    }

    val compact = rememberCompactWidth()
    val displayItem = live ?: opened
    val isItemGone = live == null
    val lost = remember(opened, live, config) {
        if (live != null) {
            findLostSelection(opened, live, config)
        } else {
            LostSelection(sizeName = null, options = emptyList())
        }
    }
    val priceSource = if (live != null && lost.isEmpty) live else opened
    val itemUnitPrice = remember(priceSource, config) { unitPrice(priceSource, config) }
    val lineTotal = itemUnitPrice * config.quantity
    val isValid = !isItemGone &&
        lost.isEmpty &&
        isSelectionValid(live, config)
    val canConfirm = enabled && !submitting && isValid
    val actionLabel = stringResource(
        if (edit != null) R.string.picker_confirm_edit else R.string.picker_confirm_add,
    )
    val totalFormatted = formatVnd(lineTotal)

    PosInTreeDialog(
        onDismiss = onDismiss,
        dismissEnabled = !submitting,
        maxWidth = 680.dp,
        maxHeight = 720.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = displayItem.name,
                onClose = onDismiss,
                closeEnabled = !submitting,
                closeContentDescription = stringResource(R.string.picker_close),
            )

            // Scrollable options body
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.sm),
            ) {
                if (displayItem.sizes.isNotEmpty()) {
                    Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
                        SectionHeader(
                            title = stringResource(R.string.picker_size_label),
                            ruleText = stringResource(R.string.picker_required_one),
                        )
                        val maxSizeColumns = if (compact) 2 else 3
                        val sizeColumns = minOf(maxSizeColumns, maxOf(1, displayItem.sizes.size))
                        displayItem.sizes.chunked(sizeColumns).forEach { rowSizes ->
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                rowSizes.forEach { size ->
                                    val isSelected = config.sizeId == size.id
                                    PosChoiceTile(
                                        selected = isSelected,
                                        enabled = enabled && !submitting && !isItemGone,
                                        role = Role.RadioButton,
                                        onClick = { config = config.copy(sizeId = size.id) },
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Column(
                                            horizontalAlignment = Alignment.CenterHorizontally,
                                            verticalArrangement = Arrangement.spacedBy(2.dp),
                                        ) {
                                            Text(
                                                text = size.name,
                                                style = MaterialTheme.typography.titleSmall,
                                                textAlign = TextAlign.Center,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                            Text(
                                                text = formatVnd(size.priceVnd),
                                                style = MaterialTheme.typography.monoLabelMedium,
                                                color = if (isSelected) {
                                                    MaterialTheme.colorScheme.onPrimary
                                                } else {
                                                    MaterialTheme.colorScheme.onSurfaceVariant
                                                },
                                                maxLines = 1,
                                            )
                                        }
                                    }
                                }
                                repeat(sizeColumns - rowSizes.size) {
                                    Spacer(modifier = Modifier.weight(1f))
                                }
                            }
                        }
                    }
                }

                displayItem.modifierGroups.forEach { group ->
                    ModifierGroupSection(
                        group = group,
                        selectedIds = config.optionIds,
                        enabled = enabled && !submitting && !isItemGone,
                        compact = compact,
                        onOptionClick = { optionId ->
                            config = config.copy(
                                optionIds = toggleOption(group, optionId, config.optionIds),
                            )
                        },
                    )
                }

                // Preparation note with code-point counter
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    val codePoints = config.note.codePointCount(0, config.note.length)
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = stringResource(R.string.picker_note_label),
                            style = MaterialTheme.typography.titleSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        Text(
                            text = stringResource(
                                R.string.picker_note_counter,
                                codePoints,
                                MAX_PREPARATION_NOTE_LENGTH,
                            ),
                            style = MaterialTheme.typography.monoLabelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    PosOutlinedTextField(
                        value = config.note,
                        onValueChange = { next ->
                            config = config.copy(note = clampCodePoints(next, MAX_PREPARATION_NOTE_LENGTH))
                        },
                        enabled = enabled && !submitting && !isItemGone,
                        placeholder = {
                            Text(stringResource(R.string.picker_note_placeholder))
                        },
                    )
                }
            }

            // Notices outside the scroll area so cashiers always see why confirm is blocked
            if (edit != null) {
                DroppedSelectionNotice(edit = edit)
            }
            PickerStockNotice(
                soldOut = isItemGone,
                lost = lost,
                onDropOptions = {
                    val lostIds = lost.options.map { it.id }.toSet()
                    config = config.copy(
                        optionIds = config.optionIds.filterNot { it in lostIds },
                    )
                },
            )
            if (errorMessageRes != null) {
                PosNoticeBanner(
                    text = stringResource(errorMessageRes),
                    tone = PosNoticeTone.Error,
                    modifier = Modifier.padding(horizontal = PosSpacing.xl, vertical = PosSpacing.xs),
                )
            }

            // Fixed footer: quantity stepper + confirm button
            PosDialogFooter {
                val stepperEnabled = enabled && !submitting && !isItemGone
                val onDecrease = {
                    config = config.copy(quantity = maxOf(1, config.quantity - 1))
                }
                val onIncrease = {
                    config = config.copy(quantity = minOf(9999, config.quantity + 1))
                }
                val onConfirmClick = {
                    if (canConfirm) {
                        onConfirm(config.copy(note = normalizeNote(config.note)))
                    }
                }
                if (compact) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            PosQuantityStepper(
                                quantity = config.quantity,
                                onDecrease = onDecrease,
                                onIncrease = onIncrease,
                                enabled = stepperEnabled,
                                minQuantity = 1,
                                maxQuantity = 9999,
                                buttonContainerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
                            )
                            Text(
                                text = totalFormatted,
                                style = MaterialTheme.typography.monoTitleMedium,
                                maxLines = 1,
                            )
                        }
                        PosPrimaryButton(
                            text = actionLabel,
                            onClick = onConfirmClick,
                            enabled = canConfirm,
                            loading = submitting,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                } else {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        PosQuantityStepper(
                            quantity = config.quantity,
                            onDecrease = onDecrease,
                            onIncrease = onIncrease,
                            enabled = stepperEnabled,
                            minQuantity = 1,
                            maxQuantity = 9999,
                            buttonContainerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
                        )

                        PosPrimaryButton(
                            onClick = onConfirmClick,
                            enabled = canConfirm,
                            loading = submitting,
                            modifier = Modifier.weight(1f),
                        ) {
                            Text(
                                text = buildAnnotatedString {
                                    append("$actionLabel, ")
                                    withStyle(SpanStyle(fontFamily = JetBrainsMono)) {
                                        append(totalFormatted)
                                    }
                                },
                                style = MaterialTheme.typography.titleMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SectionHeader(
    title: String,
    ruleText: String,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = title,
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurface,
            modifier = Modifier.weight(1f),
        )
        Text(
            text = ruleText,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ModifierGroupSection(
    group: ModifierGroup,
    selectedIds: List<String>,
    enabled: Boolean,
    compact: Boolean,
    onOptionClick: (String) -> Unit,
) {
    val ruleText = when {
        group.minSelections > 0 && group.maxSelections == 1 ->
            stringResource(R.string.picker_required_one)
        group.minSelections > 0 ->
            stringResource(R.string.picker_required_range, group.minSelections, group.maxSelections)
        else ->
            stringResource(R.string.picker_optional_max, group.maxSelections)
    }
    val hasSurcharge = group.options.any { it.surchargeVnd > 0L }
    val columns = when {
        !hasSurcharge && group.options.size in 1..4 -> group.options.size
        else -> minOf(3, maxOf(1, group.options.size))
    }
    val chipRole = if (group.maxSelections == 1) Role.RadioButton else Role.Checkbox

    Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
        SectionHeader(
            title = group.name,
            ruleText = ruleText,
        )
        if (compact) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                group.options.forEach { option ->
                    ModifierOptionTile(
                        option = option,
                        selected = option.id in selectedIds,
                        enabled = enabled,
                        role = chipRole,
                        onClick = { onOptionClick(option.id) },
                        modifier = Modifier.widthIn(min = PosSpacing.touchTarget),
                    )
                }
            }
        } else {
            group.options.chunked(columns).forEach { rowOptions ->
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    rowOptions.forEach { option ->
                        ModifierOptionTile(
                            option = option,
                            selected = option.id in selectedIds,
                            enabled = enabled,
                            role = chipRole,
                            onClick = { onOptionClick(option.id) },
                            modifier = Modifier.weight(1f),
                        )
                    }
                    repeat(columns - rowOptions.size) {
                        Spacer(modifier = Modifier.weight(1f))
                    }
                }
            }
        }
    }
}

@Composable
private fun ModifierOptionTile(
    option: ModifierOption,
    selected: Boolean,
    enabled: Boolean,
    role: Role,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    PosChoiceTile(
        selected = selected,
        enabled = enabled,
        role = role,
        onClick = onClick,
        modifier = modifier,
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                text = option.name,
                style = MaterialTheme.typography.titleSmall,
                textAlign = TextAlign.Center,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (option.surchargeVnd > 0L) {
                Text(
                    text = stringResource(
                        R.string.picker_surcharge_plus,
                        formatVnd(option.surchargeVnd),
                    ),
                    style = MaterialTheme.typography.monoLabelMedium,
                    color = if (selected) {
                        MaterialTheme.colorScheme.onPrimary
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun PickerStockNotice(
    soldOut: Boolean,
    lost: LostSelection,
    onDropOptions: () -> Unit,
) {
    if (!soldOut && lost.isEmpty) return

    PosNoticeBanner(
        tone = PosNoticeTone.Error,
        modifier = Modifier.padding(horizontal = PosSpacing.xl, vertical = PosSpacing.xs),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
        ) {
            if (soldOut) {
                Text(
                    text = stringResource(R.string.picker_stock_item_gone),
                    style = MaterialTheme.typography.bodySmall,
                )
            } else {
                lost.sizeName?.let { sizeName ->
                    Text(
                        text = stringResource(R.string.picker_stock_size_gone, sizeName),
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
                if (lost.options.isNotEmpty()) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = stringResource(
                                R.string.picker_stock_options_gone,
                                lost.options.joinToString(", ") { it.name },
                            ),
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.weight(1f),
                        )
                        OutlinedButton(
                            onClick = onDropOptions,
                            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(stringResource(R.string.picker_drop_options))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun DroppedSelectionNotice(edit: DraftLineEdit) {
    if (edit.gone.isEmpty() && edit.temporary.isEmpty()) return

    PosNoticeBanner(
        tone = PosNoticeTone.Warning,
        modifier = Modifier.padding(horizontal = PosSpacing.xl, vertical = PosSpacing.xs),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
        ) {
            if (edit.gone.isNotEmpty()) {
                Text(
                    text = stringResource(R.string.picker_dropped_gone, quoteNames(edit.gone)),
                    style = MaterialTheme.typography.bodySmall,
                )
            }
            if (edit.temporary.isNotEmpty()) {
                Text(
                    text = stringResource(
                        R.string.picker_dropped_temporary,
                        quoteNames(edit.temporary),
                    ),
                    style = MaterialTheme.typography.bodySmall,
                )
            }
        }
    }
}

private fun quoteNames(names: List<String>): String =
    names.joinToString(", ") { "“$it”" }

private fun clampCodePoints(text: String, maxCodePoints: Int): String {
    val count = text.codePointCount(0, text.length)
    return if (count > maxCodePoints) {
        text.substring(0, text.offsetByCodePoints(0, maxCodePoints))
    } else {
        text
    }
}
