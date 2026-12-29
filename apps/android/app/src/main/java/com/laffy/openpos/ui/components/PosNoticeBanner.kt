package com.laffy.openpos.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme

enum class PosNoticeTone { Error, Warning, Success, Info }

@Composable
private fun PosNoticeTone.containerColors(): Pair<Color, Color> = when (this) {
    PosNoticeTone.Error ->
        MaterialTheme.colorScheme.errorContainer to MaterialTheme.colorScheme.onErrorContainer
    PosNoticeTone.Warning ->
        PosTheme.status.warningContainer to PosTheme.status.onWarningContainer
    PosNoticeTone.Success ->
        PosTheme.status.successContainer to PosTheme.status.onSuccessContainer
    PosNoticeTone.Info ->
        PosTheme.status.infoContainer to PosTheme.status.onInfoContainer
}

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
    val (container, onContainer) = tone.containerColors()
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
 * and optional dismiss action. [dismissContentDescription] is required whenever
 * [onDismiss] is set so the close button is never unlabelled.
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
    if (onDismiss != null) {
        require(!dismissContentDescription.isNullOrBlank()) {
            "PosNoticeBanner with onDismiss requires dismissContentDescription"
        }
    }
    PosNoticeBanner(
        tone = tone,
        fullBleed = fullBleed,
        modifier = modifier,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.padding(
                start = PosSpacing.lg,
                end = if (onDismiss != null) PosSpacing.xs else PosSpacing.lg,
                top = if (onDismiss != null) PosSpacing.xs else PosSpacing.sm,
                bottom = if (onDismiss != null) PosSpacing.xs else PosSpacing.sm,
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
                modifier = Modifier
                    .weight(1f)
                    .padding(vertical = if (onDismiss != null) PosSpacing.xs else 0.dp),
            )
            if (onDismiss != null) {
                IconButton(
                    onClick = onDismiss,
                    modifier = Modifier.sizeIn(
                        minWidth = PosSpacing.touchTarget,
                        minHeight = PosSpacing.touchTarget,
                    ),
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

/**
 * Headline banner with a title, optional body, optional trailing action, and an
 * optional warning icon.
 */
@Composable
fun PosNoticeBanner(
    title: String,
    body: String?,
    modifier: Modifier = Modifier,
    tone: PosNoticeTone = PosNoticeTone.Error,
    fullBleed: Boolean = false,
    showWarningIcon: Boolean = true,
    action: (@Composable () -> Unit)? = null,
) {
    PosNoticeBanner(
        tone = tone,
        fullBleed = fullBleed,
        modifier = modifier,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                if (showWarningIcon) {
                    Icon(
                        painter = painterResource(R.drawable.ic_warning),
                        contentDescription = null,
                        modifier = Modifier.size(20.dp),
                    )
                }
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleSmall,
                    modifier = Modifier.weight(1f),
                )
            }
            if (!body.isNullOrBlank()) {
                Text(
                    text = body,
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
            if (action != null) {
                action()
            }
        }
    }
}

@Preview(showBackground = true, widthDp = 320)
@Composable
private fun PosNoticeBannerPreview() {
    OpenPosTheme {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.padding(PosSpacing.lg),
        ) {
            PosNoticeBanner(text = "Mất kết nối máy chủ.", showWarningIcon = true)
            PosNoticeBanner(text = "Đơn đang chờ gửi bếp.", tone = PosNoticeTone.Warning)
            PosNoticeBanner(text = "Đã gửi bếp.", tone = PosNoticeTone.Success)
            PosNoticeBanner(text = "Bàn 1 đã gộp vào Bàn 2.", tone = PosNoticeTone.Info)
            PosNoticeBanner(
                title = "Ca bán hàng chưa mở",
                body = "Vui lòng mở ca trên trang quản trị.",
            )
        }
    }
}
