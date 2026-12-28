package com.laffy.openpos.feature.sales.ui

import androidx.activity.compose.BackHandler
import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.ModifierGroup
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
import com.laffy.openpos.ui.theme.JetBrainsMono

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

    // In-tree overlay so LockScreen and OrientationGuard's PortraitCover sit above it
    // while keeping selected size/options/note alive across rotation.
    BackHandler(enabled = true) { if (!submitting) onDismiss() }

    Box(modifier = Modifier.fillMaxSize()) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(MaterialTheme.colorScheme.scrim.copy(alpha = 0.32f))
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = { if (!submitting) onDismiss() },
                ),
        )
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier
                .fillMaxSize()
                .windowInsetsPadding(WindowInsets.safeDrawing),
        ) {
            Surface(
                shape = MaterialTheme.shapes.extraLarge,
                color = MaterialTheme.colorScheme.surfaceContainerHigh,
                tonalElevation = 6.dp,
                shadowElevation = 6.dp,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 24.dp, vertical = 16.dp)
                    .widthIn(max = 680.dp)
                    .heightIn(max = 720.dp)
                    .pointerInput(Unit) { detectTapGestures {} },
            ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                // Header
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 20.dp, end = 8.dp, top = 12.dp, bottom = 12.dp),
                ) {
                    Surface(
                        color = MaterialTheme.colorScheme.primaryContainer,
                        contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                        shape = MaterialTheme.shapes.medium,
                        modifier = Modifier.size(40.dp),
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(
                                painter = painterResource(R.drawable.ic_cup),
                                contentDescription = null,
                                modifier = Modifier.size(22.dp),
                            )
                        }
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = displayItem.name,
                            style = MaterialTheme.typography.titleLarge,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = stringResource(R.string.picker_subtitle),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    IconButton(
                        onClick = onDismiss,
                        enabled = !submitting,
                        modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp),
                    ) {
                        Icon(
                            painter = painterResource(R.drawable.ic_close),
                            contentDescription = stringResource(R.string.picker_close),
                        )
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

                // Scrollable options body
                Column(
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                    modifier = Modifier
                        .weight(1f, fill = false)
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 20.dp, vertical = 16.dp),
                ) {
                    if (displayItem.sizes.isNotEmpty()) {
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            SectionHeader(
                                title = stringResource(R.string.picker_size_label),
                                required = true,
                                ruleText = stringResource(R.string.picker_required_one),
                            )
                            displayItem.sizes.chunked(3).forEach { rowSizes ->
                                Row(
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    rowSizes.forEach { size ->
                                        val isSelected = config.sizeId == size.id
                                        ChoiceChipCard(
                                            selected = isSelected,
                                            enabled = enabled && !submitting && !isItemGone,
                                            onClick = { config = config.copy(sizeId = size.id) },
                                            modifier = Modifier.weight(1f),
                                        ) {
                                            Column(
                                                horizontalAlignment = Alignment.CenterHorizontally,
                                                verticalArrangement = Arrangement.spacedBy(2.dp),
                                            ) {
                                                Text(
                                                    text = size.name,
                                                    style = MaterialTheme.typography.labelLarge,
                                                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                )
                                                Text(
                                                    text = formatVnd(size.priceVnd),
                                                    style = MaterialTheme.typography.labelSmall.copy(
                                                        fontFamily = JetBrainsMono,
                                                    ),
                                                )
                                            }
                                        }
                                    }
                                    repeat(3 - rowSizes.size) {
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
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                text = stringResource(
                                    R.string.picker_note_counter,
                                    codePoints,
                                    MAX_PREPARATION_NOTE_LENGTH,
                                ),
                                style = MaterialTheme.typography.labelMedium.copy(fontFamily = JetBrainsMono),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        OutlinedTextField(
                            value = config.note,
                            onValueChange = { next ->
                                config = config.copy(note = clampCodePoints(next, MAX_PREPARATION_NOTE_LENGTH))
                            },
                            singleLine = true,
                            enabled = enabled && !submitting && !isItemGone,
                            placeholder = {
                                Text(stringResource(R.string.picker_note_placeholder))
                            },
                            shape = MaterialTheme.shapes.medium,
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 48.dp),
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
                    Surface(
                        color = MaterialTheme.colorScheme.errorContainer,
                        contentColor = MaterialTheme.colorScheme.onErrorContainer,
                        shape = MaterialTheme.shapes.medium,
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp, vertical = 4.dp),
                    ) {
                        Text(
                            text = stringResource(errorMessageRes),
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                        )
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

                // Fixed footer: quantity stepper + confirm button
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 20.dp, vertical = 14.dp),
                ) {
                    QuantityStepper(
                        quantity = config.quantity,
                        onDecrease = {
                            config = config.copy(quantity = maxOf(1, config.quantity - 1))
                        },
                        onIncrease = {
                            config = config.copy(quantity = minOf(9999, config.quantity + 1))
                        },
                        enabled = enabled && !submitting && !isItemGone,
                        minQuantity = 1,
                        maxQuantity = 9999,
                    )

                    Button(
                        onClick = {
                            if (canConfirm) {
                                onConfirm(config.copy(note = normalizeNote(config.note)))
                            }
                        },
                        enabled = canConfirm,
                        modifier = Modifier
                            .weight(1f)
                            .heightIn(min = 48.dp),
                    ) {
                        if (submitting) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(18.dp),
                                strokeWidth = 2.dp,
                                color = LocalContentColor.current,
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                        }
                        Text(
                            text = buildAnnotatedString {
                                append("$actionLabel, ")
                                withStyle(SpanStyle(fontFamily = JetBrainsMono)) {
                                    append(totalFormatted)
                                }
                            },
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
    required: Boolean,
    ruleText: String,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = if (required) "$title *" else title,
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = ruleText,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun ModifierGroupSection(
    group: ModifierGroup,
    selectedIds: List<String>,
    enabled: Boolean,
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

    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        SectionHeader(
            title = group.name,
            required = group.minSelections > 0,
            ruleText = ruleText,
        )
        group.options.chunked(2).forEach { rowOptions ->
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth(),
            ) {
                rowOptions.forEach { option ->
                    val isSelected = option.id in selectedIds
                    ChoiceChipCard(
                        selected = isSelected,
                        enabled = enabled,
                        onClick = { onOptionClick(option.id) },
                        modifier = Modifier.weight(1f),
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = option.name,
                                style = MaterialTheme.typography.labelLarge,
                                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                            if (option.surchargeVnd > 0L) {
                                Text(
                                    text = stringResource(
                                        R.string.picker_surcharge_plus,
                                        formatVnd(option.surchargeVnd),
                                    ),
                                    style = MaterialTheme.typography.labelMedium.copy(
                                        fontFamily = JetBrainsMono,
                                    ),
                                    modifier = Modifier.padding(start = 6.dp),
                                )
                            }
                        }
                    }
                }
                if (rowOptions.size == 1) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun ChoiceChipCard(
    selected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = if (selected) {
            MaterialTheme.colorScheme.primaryContainer
        } else {
            MaterialTheme.colorScheme.surface
        },
        contentColor = if (selected) {
            MaterialTheme.colorScheme.onPrimaryContainer
        } else {
            MaterialTheme.colorScheme.onSurface
        },
        border = BorderStroke(
            width = if (selected) 2.dp else 1.dp,
            color = if (selected) {
                MaterialTheme.colorScheme.primary
            } else {
                MaterialTheme.colorScheme.outlineVariant
            },
        ),
        modifier = modifier
            .heightIn(min = 48.dp)
            .semantics(mergeDescendants = true) {}
            .selectable(
                selected = selected,
                enabled = enabled,
                role = Role.Checkbox,
                onClick = onClick,
            ),
    ) {
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
        ) {
            content()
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

    Surface(
        color = MaterialTheme.colorScheme.errorContainer,
        contentColor = MaterialTheme.colorScheme.onErrorContainer,
        shape = MaterialTheme.shapes.medium,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 20.dp, vertical = 6.dp),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
        ) {
            if (soldOut) {
                Text(
                    text = stringResource(R.string.picker_stock_item_gone),
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                )
            } else {
                lost.sizeName?.let { sizeName ->
                    Text(
                        text = stringResource(R.string.picker_stock_size_gone, sizeName),
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
                if (lost.options.isNotEmpty()) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = stringResource(
                                R.string.picker_stock_options_gone,
                                lost.options.joinToString(", ") { it.name },
                            ),
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier.weight(1f),
                        )
                        OutlinedButton(
                            onClick = onDropOptions,
                            modifier = Modifier.heightIn(min = 48.dp),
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

    Surface(
        color = MaterialTheme.colorScheme.tertiaryContainer,
        contentColor = MaterialTheme.colorScheme.onTertiaryContainer,
        shape = MaterialTheme.shapes.medium,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 20.dp, vertical = 6.dp),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(4.dp),
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
        ) {
            if (edit.gone.isNotEmpty()) {
                Text(
                    text = stringResource(R.string.picker_dropped_gone, quoteNames(edit.gone)),
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                )
            }
            if (edit.temporary.isNotEmpty()) {
                Text(
                    text = stringResource(
                        R.string.picker_dropped_temporary,
                        quoteNames(edit.temporary),
                    ),
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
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
