package com.laffy.openpos.feature.auth

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.components.PosNumericKeypad
import com.laffy.openpos.ui.theme.PosSpacing

/**
 * On-screen numeric PIN pad. Always shows dots only (never entered digits),
 * backed by the shared [PosNumericKeypad] for consistent tablet styling.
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
    keyHeight: Dp = 64.dp,
    keySpacing: Dp = 10.dp,
) {
    val dotDescription = stringResource(R.string.auth_pin_dot_count, length)
    val clearDescription = stringResource(R.string.auth_pin_clear)
    val backspaceDescription = stringResource(R.string.auth_pin_backspace)
    val digitDescriptions = (0..9).map { digit -> stringResource(R.string.auth_pin_key, digit) }

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = PosSpacing.sm)
                .semantics { contentDescription = dotDescription },
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md, Alignment.CenterHorizontally),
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

        PosNumericKeypad(
            onDigit = onDigit,
            onBottomLeft = onClear,
            onBackspace = onBackspace,
            bottomLeftLabel = "C",
            backspaceContentDescription = backspaceDescription,
            digitsEnabled = enabled && length < maxLength,
            bottomLeftEnabled = enabled && length > 0,
            backspaceEnabled = enabled && length > 0,
            bottomLeftContentDescription = clearDescription,
            digitContentDescription = { digit -> digitDescriptions[digit] },
            keyHeight = keyHeight,
            keySpacing = keySpacing,
        )
    }
}

/**
 * Editable PIN entry: fixed dot row plus the shared numeric keypad. Callers own the
 * [pin] text and clear it on error; digits never leave the device.
 */
@Composable
fun PinEntryPad(
    pin: String,
    onPinChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    keyHeight: Dp = 64.dp,
    keySpacing: Dp = 10.dp,
) {
    PinPad(
        length = pin.length,
        onDigit = { digit ->
            if (pin.length < SessionManager.MAX_PIN_LENGTH) {
                onPinChange(pin + digit.toString())
            }
        },
        onBackspace = {
            if (pin.isNotEmpty()) {
                onPinChange(pin.dropLast(1))
            }
        },
        onClear = { onPinChange("") },
        enabled = enabled,
        modifier = modifier,
        keyHeight = keyHeight,
        keySpacing = keySpacing,
    )
}
