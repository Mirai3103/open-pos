package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.shift.rules.MAX_SHIFT_AMOUNT_VND
import com.laffy.openpos.feature.shift.rules.VND_DENOMINATIONS
import com.laffy.openpos.feature.shift.rules.adjustDenominationCount
import com.laffy.openpos.feature.shift.rules.calculateDenominationTotal
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoTitleSmall

private val LEFT_DENOMINATIONS = VND_DENOMINATIONS.subList(0, 5)
private val RIGHT_DENOMINATIONS = VND_DENOMINATIONS.subList(5, VND_DENOMINATIONS.size)

/**
 * Grid for counting all 9 VND bill denominations. Expanded width uses two columns;
 * compact width stacks one row per denomination. Uses [adjustDenominationCount] so
 * totals never exceed [MAX_SHIFT_AMOUNT_VND].
 */
@Composable
fun DenominationGrid(
    counts: Map<Long, Int>,
    onCountsChange: (Map<Long, Int>) -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    val compact = rememberCompactWidth()
    val currentTotal = remember(counts) { calculateDenominationTotal(counts) }
    val hasAnyCount = remember(counts) { counts.values.any { it > 0 } }

    if (compact) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = modifier.fillMaxWidth(),
        ) {
            VND_DENOMINATIONS.forEach { denom ->
                DenominationRowFor(
                    denominationVnd = denom,
                    counts = counts,
                    currentTotal = currentTotal,
                    enabled = enabled,
                    onCountsChange = onCountsChange,
                )
            }
            ClearDenominationsButton(
                enabled = enabled && hasAnyCount,
                onClick = { onCountsChange(emptyMap()) },
            )
        }
    } else {
        Row(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = modifier.fillMaxWidth(),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.weight(1f),
            ) {
                LEFT_DENOMINATIONS.forEach { denom ->
                    DenominationRowFor(
                        denominationVnd = denom,
                        counts = counts,
                        currentTotal = currentTotal,
                        enabled = enabled,
                        onCountsChange = onCountsChange,
                    )
                }
            }

            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.weight(1f),
            ) {
                RIGHT_DENOMINATIONS.forEach { denom ->
                    DenominationRowFor(
                        denominationVnd = denom,
                        counts = counts,
                        currentTotal = currentTotal,
                        enabled = enabled,
                        onCountsChange = onCountsChange,
                    )
                }

                ClearDenominationsButton(
                    enabled = enabled && hasAnyCount,
                    onClick = { onCountsChange(emptyMap()) },
                )
            }
        }
    }
}

@Composable
private fun DenominationRowFor(
    denominationVnd: Long,
    counts: Map<Long, Int>,
    currentTotal: Long,
    enabled: Boolean,
    onCountsChange: (Map<Long, Int>) -> Unit,
    modifier: Modifier = Modifier,
) {
    val count = (counts[denominationVnd] ?: 0).coerceAtLeast(0)
    val canIncrease = count < Int.MAX_VALUE && currentTotal <= MAX_SHIFT_AMOUNT_VND - denominationVnd
    DenominationRow(
        denominationVnd = denominationVnd,
        count = count,
        canIncrease = canIncrease,
        enabled = enabled,
        onDecrease = { onCountsChange(adjustDenominationCount(counts, denominationVnd, -1)) },
        onIncrease = { onCountsChange(adjustDenominationCount(counts, denominationVnd, 1)) },
        modifier = modifier,
    )
}

@Composable
private fun ClearDenominationsButton(
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        shape = MaterialTheme.shapes.medium,
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 56.dp),
    ) {
        Text(
            text = stringResource(R.string.shift_amount_clear),
            style = MaterialTheme.typography.titleSmall,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun DenominationRow(
    denominationVnd: Long,
    count: Int,
    canIncrease: Boolean,
    enabled: Boolean,
    onDecrease: () -> Unit,
    onIncrease: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val formattedDenom = formatVnd(denominationVnd)
    val decreaseDesc = stringResource(R.string.shift_denomination_decrease, formattedDenom)
    val increaseDesc = stringResource(R.string.shift_denomination_increase, formattedDenom)
    val countDesc = stringResource(R.string.shift_denomination_count, count)
    val subtotal = formatVnd(denominationVnd * count.toLong())

    val buttonContainer = MaterialTheme.colorScheme.surfaceContainerHigh
    val buttonColors = IconButtonDefaults.filledIconButtonColors(
        containerColor = buttonContainer,
        contentColor = MaterialTheme.colorScheme.onSurface,
        disabledContainerColor = PosTheme.state.disabledContainerOf(buttonContainer),
        disabledContentColor = PosTheme.state.disabledContent,
    )

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier.fillMaxWidth(),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 56.dp)
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.xs),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(2.dp),
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = formattedDenom,
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = subtotal,
                    style = MaterialTheme.typography.monoBodySmall,
                    color = if (count > 0) {
                        MaterialTheme.colorScheme.onSurface
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            ) {
                FilledIconButton(
                    onClick = onDecrease,
                    enabled = enabled && count > 0,
                    shape = CircleShape,
                    colors = buttonColors,
                    modifier = Modifier.sizeIn(
                        minWidth = PosSpacing.touchTarget,
                        minHeight = PosSpacing.touchTarget,
                    ),
                ) {
                    Icon(
                        painter = painterResource(R.drawable.ic_remove),
                        contentDescription = decreaseDesc,
                    )
                }

                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = if (count > 0) {
                        MaterialTheme.colorScheme.secondaryContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceContainerHigh
                    },
                    contentColor = if (count > 0) {
                        MaterialTheme.colorScheme.onSecondaryContainer
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                ) {
                    Text(
                        text = count.toString(),
                        style = MaterialTheme.typography.monoTitleSmall,
                        textAlign = TextAlign.Center,
                        maxLines = 1,
                        modifier = Modifier
                            .widthIn(min = 36.dp)
                            .padding(horizontal = PosSpacing.xs, vertical = PosSpacing.xs)
                            .semantics { contentDescription = countDesc },
                    )
                }

                FilledIconButton(
                    onClick = onIncrease,
                    enabled = enabled && canIncrease,
                    shape = CircleShape,
                    colors = buttonColors,
                    modifier = Modifier.sizeIn(
                        minWidth = PosSpacing.touchTarget,
                        minHeight = PosSpacing.touchTarget,
                    ),
                ) {
                    Icon(
                        painter = painterResource(R.drawable.ic_add),
                        contentDescription = increaseDesc,
                    )
                }
            }
        }
    }
}

@Preview(showBackground = true, widthDp = 760)
@Composable
private fun DenominationGridPreview() {
    OpenPosTheme {
        DenominationGrid(
            counts = mapOf(500_000L to 2, 100_000L to 3, 20_000L to 5, 5_000L to 4),
            onCountsChange = {},
            modifier = Modifier.padding(PosSpacing.lg),
        )
    }
}

@Preview(showBackground = true, widthDp = 360)
@Composable
private fun DenominationGridCompactPreview() {
    OpenPosTheme {
        DenominationGrid(
            counts = mapOf(500_000L to 2, 100_000L to 3, 20_000L to 5, 5_000L to 4),
            onCountsChange = {},
            modifier = Modifier.padding(PosSpacing.lg),
        )
    }
}
