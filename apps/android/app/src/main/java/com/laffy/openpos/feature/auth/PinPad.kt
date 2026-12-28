package com.laffy.openpos.feature.auth

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.JetBrainsMono

/**
 * On-screen numeric PIN pad. Always shows dots only (never entered digits),
 * with 64dp+ touch targets for POS tablet ergonomics.
 */
@Composable
fun PinPad(
    length: Int,
    onDigit: (Int) -> Unit,
    onBackspace: () -> Unit,
    onClear: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    maxLength: Int = SessionManager.MAX_PIN_LENGTH,
) {
    val dotDescription = stringResource(R.string.auth_pin_dot_count, length)
    val clearDescription = stringResource(R.string.auth_pin_clear)
    val backspaceDescription = stringResource(R.string.auth_pin_backspace)

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = 8.dp)
                .semantics { contentDescription = dotDescription },
            horizontalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterHorizontally),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            repeat(maxLength) { index ->
                val filled = index < length
                Box(
                    modifier = Modifier
                        .size(16.dp)
                        .clip(CircleShape)
                        .then(
                            if (filled) {
                                Modifier.background(MaterialTheme.colorScheme.primary)
                            } else {
                                Modifier.border(
                                    width = 1.5.dp,
                                    color = MaterialTheme.colorScheme.outline,
                                    shape = CircleShape,
                                )
                            },
                        ),
                )
            }
        }

        val digitRows = listOf(
            listOf(1, 2, 3),
            listOf(4, 5, 6),
            listOf(7, 8, 9),
        )
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            for (row in digitRows) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    for (digit in row) {
                        DigitKey(
                            digit = digit,
                            enabled = enabled && length < maxLength,
                            onClick = { onDigit(digit) },
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                OutlinedButton(
                    onClick = onClear,
                    enabled = enabled && length > 0,
                    shape = MaterialTheme.shapes.medium,
                    modifier = Modifier
                        .weight(1f)
                        .widthIn(min = MIN_KEY_SIZE)
                        .heightIn(min = MIN_KEY_SIZE)
                        .semantics { contentDescription = clearDescription },
                ) {
                    Text(
                        text = "C",
                        style = MaterialTheme.typography.titleLarge.copy(fontFamily = JetBrainsMono),
                    )
                }

                DigitKey(
                    digit = 0,
                    enabled = enabled && length < maxLength,
                    onClick = { onDigit(0) },
                    modifier = Modifier.weight(1f),
                )

                OutlinedButton(
                    onClick = onBackspace,
                    enabled = enabled && length > 0,
                    shape = MaterialTheme.shapes.medium,
                    modifier = Modifier
                        .weight(1f)
                        .widthIn(min = MIN_KEY_SIZE)
                        .heightIn(min = MIN_KEY_SIZE)
                        .semantics { contentDescription = backspaceDescription },
                ) {
                    BackspaceGlyph(modifier = Modifier.size(24.dp))
                }
            }
        }
    }
}

@Composable
private fun DigitKey(
    digit: Int,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val label = stringResource(R.string.auth_pin_key, digit)
    FilledTonalButton(
        onClick = onClick,
        enabled = enabled,
        shape = MaterialTheme.shapes.medium,
        modifier = modifier
            .widthIn(min = MIN_KEY_SIZE)
            .heightIn(min = MIN_KEY_SIZE)
            .semantics { contentDescription = label },
    ) {
        Text(
            text = digit.toString(),
            style = MaterialTheme.typography.headlineSmall.copy(fontFamily = JetBrainsMono),
        )
    }
}

@Composable
private fun BackspaceGlyph(modifier: Modifier = Modifier) {
    val color = LocalContentColor.current
    Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height
        val stroke = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)
        val outline = Path().apply {
            moveTo(w * 0.34f, h * 0.22f)
            lineTo(w * 0.90f, h * 0.22f)
            lineTo(w * 0.90f, h * 0.78f)
            lineTo(w * 0.34f, h * 0.78f)
            lineTo(w * 0.10f, h * 0.50f)
            close()
        }
        drawPath(path = outline, color = color, style = stroke)
        drawLine(
            color = color,
            start = Offset(w * 0.48f, h * 0.38f),
            end = Offset(w * 0.72f, h * 0.62f),
            strokeWidth = stroke.width,
            cap = StrokeCap.Round,
        )
        drawLine(
            color = color,
            start = Offset(w * 0.72f, h * 0.38f),
            end = Offset(w * 0.48f, h * 0.62f),
            strokeWidth = stroke.width,
            cap = StrokeCap.Round,
        )
    }
}

private val MIN_KEY_SIZE = 64.dp
