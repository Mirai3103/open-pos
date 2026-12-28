package com.laffy.openpos.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R

enum class PosNoticeTone { Error, Warning, Success }

/**
 * Shared container for error, warning, and status banners across screens and dialogs.
 */
@Composable
fun PosNoticeBanner(
    tone: PosNoticeTone,
    modifier: Modifier = Modifier,
    fullBleed: Boolean = false,
    shape: Shape = if (fullBleed) RectangleShape else MaterialTheme.shapes.medium,
    content: @Composable () -> Unit,
) {
    val (container, onContainer) = when (tone) {
        PosNoticeTone.Error ->
            MaterialTheme.colorScheme.errorContainer to MaterialTheme.colorScheme.onErrorContainer
        PosNoticeTone.Warning ->
            MaterialTheme.colorScheme.tertiaryContainer to MaterialTheme.colorScheme.onTertiaryContainer
        PosNoticeTone.Success ->
            MaterialTheme.colorScheme.primaryContainer to MaterialTheme.colorScheme.onPrimaryContainer
    }
    Surface(
        color = container,
        contentColor = onContainer,
        shape = shape,
        modifier = modifier.fillMaxWidth(),
        content = content,
    )
}

/**
 * Single-message convenience overload for [PosNoticeBanner], with optional warning icon
 * and optional dismiss action.
 */
@Composable
fun PosNoticeBanner(
    text: String,
    modifier: Modifier = Modifier,
    tone: PosNoticeTone = PosNoticeTone.Error,
    fullBleed: Boolean = false,
    showWarningIcon: Boolean = false,
    onDismiss: (() -> Unit)? = null,
    dismissContentDescription: String? = null,
) {
    PosNoticeBanner(
        tone = tone,
        fullBleed = fullBleed,
        modifier = modifier,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.padding(
                start = 16.dp,
                end = if (onDismiss != null) 4.dp else 16.dp,
                top = if (onDismiss != null) 4.dp else 10.dp,
                bottom = if (onDismiss != null) 4.dp else 10.dp,
            ),
        ) {
            if (showWarningIcon) {
                Icon(
                    painter = painterResource(R.drawable.ic_warning),
                    contentDescription = null,
                    modifier = Modifier.size(20.dp),
                )
            }
            Text(
                text = text,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.Medium,
                modifier = Modifier
                    .weight(1f)
                    .padding(vertical = if (onDismiss != null) 4.dp else 0.dp),
            )
            if (onDismiss != null) {
                IconButton(
                    onClick = onDismiss,
                    modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp),
                ) {
                    Icon(
                        painter = painterResource(R.drawable.ic_close),
                        contentDescription = dismissContentDescription,
                        modifier = Modifier.size(18.dp),
                    )
                }
            }
        }
    }
}
