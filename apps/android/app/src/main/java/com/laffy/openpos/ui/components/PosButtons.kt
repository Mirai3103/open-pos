package com.laffy.openpos.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing

/**
 * Primary POS action button with built-in loading indicator tinted with [LocalContentColor].
 */
@Composable
fun PosPrimaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    loading: Boolean = false,
    loadingText: String = text,
    minHeight: Dp = 56.dp,
) {
    PosPrimaryButton(
        onClick = onClick,
        enabled = enabled && !loading,
        loading = loading,
        minHeight = minHeight,
        modifier = modifier,
    ) {
        Text(
            text = if (loading) loadingText else text,
            style = MaterialTheme.typography.titleMedium,
            maxLines = 1,
        )
    }
}

/**
 * Custom-content overload for [PosPrimaryButton] (e.g. mixed UI + monospace total text).
 */
@Composable
fun PosPrimaryButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    loading: Boolean = false,
    minHeight: Dp = 56.dp,
    content: @Composable RowScope.() -> Unit,
) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.heightIn(min = minHeight),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
        ) {
            if (loading) {
                CircularProgressIndicator(
                    modifier = Modifier.size(18.dp),
                    strokeWidth = 2.dp,
                    color = LocalContentColor.current,
                )
                Spacer(modifier = Modifier.width(PosSpacing.sm))
            }
            content()
        }
    }
}

@Preview(showBackground = true, widthDp = 320)
@Composable
private fun PosPrimaryButtonPreview() {
    OpenPosTheme {
        Row(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.padding(PosSpacing.lg),
        ) {
            PosPrimaryButton(
                text = "Thu tiền",
                onClick = {},
                modifier = Modifier.weight(1f),
            )
            PosPrimaryButton(
                text = "Thu tiền",
                onClick = {},
                loading = true,
                modifier = Modifier.weight(1f),
            )
        }
    }
}
