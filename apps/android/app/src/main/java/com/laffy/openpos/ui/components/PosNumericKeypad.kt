package com.laffy.openpos.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoHeadlineSmall

private val DIGIT_ROWS = listOf(
    listOf(1, 2, 3),
    listOf(4, 5, 6),
    listOf(7, 8, 9),
)

/**
 * Shared 3x4 POS numeric keypad used by both PIN entry and cash tender dialogs.
 * Renders crisp `surfaceContainerLowest` keys with `JetBrainsMono` numerals and
 * 64dp+ touch targets for tablet ergonomics.
 */
@Composable
fun PosNumericKeypad(
    onDigit: (Int) -> Unit,
    onBottomLeft: () -> Unit,
    onBackspace: () -> Unit,
    bottomLeftLabel: String,
    backspaceContentDescription: String,
    modifier: Modifier = Modifier,
    digitsEnabled: Boolean = true,
    bottomLeftEnabled: Boolean = digitsEnabled,
    backspaceEnabled: Boolean = digitsEnabled,
    bottomLeftContentDescription: String? = null,
    digitContentDescription: ((Int) -> String)? = null,
    keyHeight: Dp = 64.dp,
    keySpacing: Dp = PosSpacing.sm,
) {
    val keyColors = ButtonDefaults.filledTonalButtonColors(
        containerColor = MaterialTheme.colorScheme.surfaceContainerLowest,
        contentColor = MaterialTheme.colorScheme.onSurface,
        disabledContainerColor = PosTheme.state.disabledContainer,
        disabledContentColor = PosTheme.state.disabledContent,
    )

    Column(
        verticalArrangement = Arrangement.spacedBy(keySpacing),
        modifier = modifier.fillMaxWidth(),
    ) {
        DIGIT_ROWS.forEach { row ->
            Row(
                horizontalArrangement = Arrangement.spacedBy(keySpacing),
                modifier = Modifier.fillMaxWidth(),
            ) {
                row.forEach { digit ->
                    KeypadDigitButton(
                        digit = digit,
                        enabled = digitsEnabled,
                        contentDescription = digitContentDescription?.invoke(digit),
                        keyHeight = keyHeight,
                        colors = keyColors,
                        onClick = { onDigit(digit) },
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
        Row(
            horizontalArrangement = Arrangement.spacedBy(keySpacing),
            modifier = Modifier.fillMaxWidth(),
        ) {
            val bottomLeftModifier = Modifier
                .weight(1f)
                .widthIn(min = MIN_KEY_WIDTH)
                .heightIn(min = keyHeight)
                .let { base ->
                    if (bottomLeftContentDescription != null) {
                        base.semantics { contentDescription = bottomLeftContentDescription }
                    } else {
                        base
                    }
                }
            FilledTonalButton(
                onClick = onBottomLeft,
                enabled = bottomLeftEnabled,
                colors = keyColors,
                shape = MaterialTheme.shapes.large,
                modifier = bottomLeftModifier,
            ) {
                Text(
                    text = bottomLeftLabel,
                    style = MaterialTheme.typography.monoHeadlineSmall,
                    maxLines = 1,
                )
            }

            KeypadDigitButton(
                digit = 0,
                enabled = digitsEnabled,
                contentDescription = digitContentDescription?.invoke(0),
                keyHeight = keyHeight,
                colors = keyColors,
                onClick = { onDigit(0) },
                modifier = Modifier.weight(1f),
            )

            FilledTonalButton(
                onClick = onBackspace,
                enabled = backspaceEnabled,
                colors = keyColors,
                shape = MaterialTheme.shapes.large,
                modifier = Modifier
                    .weight(1f)
                    .widthIn(min = MIN_KEY_WIDTH)
                    .heightIn(min = keyHeight)
                    .semantics { contentDescription = backspaceContentDescription },
            ) {
                Icon(
                    painter = painterResource(R.drawable.ic_backspace),
                    contentDescription = null,
                    modifier = Modifier.size(24.dp),
                )
            }
        }
    }
}

@Composable
private fun KeypadDigitButton(
    digit: Int,
    enabled: Boolean,
    contentDescription: String?,
    keyHeight: Dp,
    colors: androidx.compose.material3.ButtonColors,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val keyModifier = modifier
        .widthIn(min = MIN_KEY_WIDTH)
        .heightIn(min = keyHeight)
        .let { base ->
            if (contentDescription != null) {
                base.semantics { this.contentDescription = contentDescription }
            } else {
                base
            }
        }
    FilledTonalButton(
        onClick = onClick,
        enabled = enabled,
        colors = colors,
        shape = MaterialTheme.shapes.large,
        modifier = keyModifier,
    ) {
        Text(
            text = digit.toString(),
            style = MaterialTheme.typography.monoHeadlineSmall,
            maxLines = 1,
        )
    }
}

private val MIN_KEY_WIDTH = 64.dp

@Preview(showBackground = true, widthDp = 280)
@Composable
private fun PosNumericKeypadPreview() {
    OpenPosTheme {
        PosNumericKeypad(
            onDigit = {},
            onBottomLeft = {},
            onBackspace = {},
            bottomLeftLabel = "000",
            backspaceContentDescription = "Xóa một số",
            modifier = Modifier.padding(PosSpacing.lg),
        )
    }
}
