package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.shift.rules.appendShiftAmountDigit
import com.laffy.openpos.feature.shift.rules.appendTripleZero
import com.laffy.openpos.feature.shift.rules.calculateDenominationTotal
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosNumericKeypad
import com.laffy.openpos.ui.components.PosSummaryRow
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoHeadlineLarge
import com.laffy.openpos.ui.theme.monoHeadlineSmall
import com.laffy.openpos.ui.theme.monoTitleSmall

enum class CashInputMode { DENOMINATION, DIRECT }

/**
 * Dual-mode VND cash amount editor supporting bill denomination counting and direct
 * numeric keypad entry, with an always-visible total strip.
 */
@Composable
fun CashAmountEditor(
    mode: CashInputMode,
    onModeChange: (CashInputMode) -> Unit,
    directAmountVnd: Long,
    onDirectAmountChange: (Long) -> Unit,
    counts: Map<Long, Int>,
    onCountsChange: (Map<Long, Int>) -> Unit,
    totalLabel: String,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    quickPresets: List<Long> = emptyList(),
    showTotalBanner: Boolean = true,
) {
    val compact = rememberCompactWidth()
    val safeDirectAmount = directAmountVnd.coerceAtLeast(0L)
    val effectiveTotal = when (mode) {
        CashInputMode.DENOMINATION -> calculateDenominationTotal(counts)
        CashInputMode.DIRECT -> safeDirectAmount
    }

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = modifier.fillMaxWidth(),
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.fillMaxWidth(),
        ) {
            CashInputModeTile(
                label = stringResource(R.string.shift_amount_mode_denominations),
                selected = mode == CashInputMode.DENOMINATION,
                enabled = enabled,
                onClick = { onModeChange(CashInputMode.DENOMINATION) },
                modifier = Modifier.weight(1f),
            )
            CashInputModeTile(
                label = stringResource(R.string.shift_amount_mode_direct),
                selected = mode == CashInputMode.DIRECT,
                enabled = enabled,
                onClick = { onModeChange(CashInputMode.DIRECT) },
                modifier = Modifier.weight(1f),
            )
        }

        when (mode) {
            CashInputMode.DENOMINATION -> {
                DenominationGrid(
                    counts = counts,
                    onCountsChange = onCountsChange,
                    enabled = enabled,
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            CashInputMode.DIRECT -> {
                if (compact) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        DirectAmountForm(
                            totalLabel = totalLabel,
                            amountVnd = safeDirectAmount,
                            enabled = enabled,
                            quickPresets = quickPresets,
                            onAmountChange = onDirectAmountChange,
                            compact = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        DirectAmountKeypad(
                            amountVnd = safeDirectAmount,
                            enabled = enabled,
                            onAmountChange = onDirectAmountChange,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                } else {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                        verticalAlignment = Alignment.Top,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        DirectAmountForm(
                            totalLabel = totalLabel,
                            amountVnd = safeDirectAmount,
                            enabled = enabled,
                            quickPresets = quickPresets,
                            onAmountChange = onDirectAmountChange,
                            compact = false,
                            modifier = Modifier.weight(1f),
                        )
                        DirectAmountKeypad(
                            amountVnd = safeDirectAmount,
                            enabled = enabled,
                            onAmountChange = onDirectAmountChange,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
        }

        if (showTotalBanner) {
            Surface(
                shape = MaterialTheme.shapes.medium,
                color = PosTheme.status.successContainer,
                contentColor = PosTheme.status.onSuccessContainer,
                modifier = Modifier.fillMaxWidth(),
            ) {
                PosSummaryRow(
                    label = totalLabel,
                    value = formatVnd(effectiveTotal),
                    labelStyle = MaterialTheme.typography.titleMedium,
                    valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                    labelColor = PosTheme.status.onSuccessContainer,
                    valueColor = PosTheme.status.onSuccessContainer,
                    modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                )
            }
        }
    }
}

@Composable
private fun DirectAmountForm(
    totalLabel: String,
    amountVnd: Long,
    enabled: Boolean,
    quickPresets: List<Long>,
    onAmountChange: (Long) -> Unit,
    compact: Boolean,
    modifier: Modifier = Modifier,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = modifier,
    ) {
        Surface(
            shape = MaterialTheme.shapes.medium,
            color = MaterialTheme.colorScheme.surfaceContainerLowest,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(PosSpacing.lg),
            ) {
                Text(
                    text = totalLabel,
                    style = MaterialTheme.typography.labelLarge,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (compact) {
                    Text(
                        text = formatVnd(amountVnd),
                        style = MaterialTheme.typography.monoHeadlineLarge,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 2,
                    )
                } else {
                    Text(
                        text = formatVnd(amountVnd),
                        style = MaterialTheme.typography.monoHeadlineLarge,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                OutlinedButton(
                    onClick = { onAmountChange(0L) },
                    enabled = enabled && amountVnd > 0L,
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(
                        text = stringResource(R.string.shift_amount_clear),
                        style = MaterialTheme.typography.titleSmall,
                        maxLines = 1,
                    )
                }
            }
        }

        if (quickPresets.isNotEmpty()) {
            QuickPresetGrid(
                presets = quickPresets,
                selectedAmountVnd = amountVnd,
                enabled = enabled,
                onSelect = onAmountChange,
            )
        }
    }
}

@Composable
private fun DirectAmountKeypad(
    amountVnd: Long,
    enabled: Boolean,
    onAmountChange: (Long) -> Unit,
    modifier: Modifier = Modifier,
) {
    PosNumericKeypad(
        onDigit = { digit ->
            onAmountChange(appendShiftAmountDigit(amountVnd, digit))
        },
        onBottomLeft = {
            onAmountChange(appendTripleZero(amountVnd))
        },
        onBackspace = {
            onAmountChange(amountVnd / 10L)
        },
        bottomLeftLabel = "000",
        backspaceContentDescription = stringResource(R.string.shift_amount_backspace),
        digitsEnabled = enabled,
        bottomLeftEnabled = enabled && amountVnd > 0L,
        backspaceEnabled = enabled && amountVnd > 0L,
        keyHeight = 56.dp,
        keySpacing = PosSpacing.sm,
        modifier = modifier,
    )
}

@Composable
private fun CashInputModeTile(
    label: String,
    selected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    PosChoiceTile(
        selected = selected,
        enabled = enabled,
        role = Role.RadioButton,
        minHeight = PosSpacing.touchTarget,
        onClick = onClick,
        modifier = modifier,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.titleSmall,
            color = if (!enabled && !selected) {
                PosTheme.state.disabledContent
            } else {
                MaterialTheme.colorScheme.let { if (selected) it.onPrimary else it.onSurface }
            },
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun QuickPresetGrid(
    presets: List<Long>,
    selectedAmountVnd: Long,
    enabled: Boolean,
    onSelect: (Long) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
        presets.chunked(2).forEach { rowPresets ->
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                rowPresets.forEach { preset ->
                    PosChoiceTile(
                        selected = selectedAmountVnd == preset,
                        enabled = enabled,
                        role = Role.RadioButton,
                        minHeight = PosSpacing.touchTarget,
                        onClick = { onSelect(preset) },
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = formatVnd(preset),
                            style = MaterialTheme.typography.monoTitleSmall,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                if (rowPresets.size == 1) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

@Preview(showBackground = true, widthDp = 760)
@Composable
private fun CashAmountEditorDirectPreview() {
    OpenPosTheme {
        CashAmountEditor(
            mode = CashInputMode.DIRECT,
            onModeChange = {},
            directAmountVnd = 1_000_000L,
            onDirectAmountChange = {},
            counts = emptyMap(),
            onCountsChange = {},
            totalLabel = stringResource(R.string.shift_open_float_label),
            quickPresets = listOf(0L, 500_000L, 1_000_000L, 2_000_000L),
            modifier = Modifier.padding(PosSpacing.lg),
        )
    }
}

@Preview(showBackground = true, widthDp = 360)
@Composable
private fun CashAmountEditorCompactPreview() {
    OpenPosTheme {
        CashAmountEditor(
            mode = CashInputMode.DIRECT,
            onModeChange = {},
            directAmountVnd = 1_000_000L,
            onDirectAmountChange = {},
            counts = emptyMap(),
            onCountsChange = {},
            totalLabel = stringResource(R.string.shift_open_float_label),
            quickPresets = listOf(0L, 500_000L, 1_000_000L, 2_000_000L),
            modifier = Modifier.padding(PosSpacing.lg),
        )
    }
}
