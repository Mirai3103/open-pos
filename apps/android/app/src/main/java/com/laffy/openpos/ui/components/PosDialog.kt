package com.laffy.openpos.ui.components

import android.view.Window
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme

/** Forwards touches inside window-backed dialogs to the session activity tracker. */
val LocalUserActivity = staticCompositionLocalOf<() -> Unit> { {} }

/**
 * Modal scrim shared by in-tree dialogs and sheets. Uses the theme scrim opacity so
 * every overlay darkens the workspace the same way.
 */
@Composable
fun PosScrim(
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    dismissEnabled: Boolean = true,
    contentDescription: String? = null,
) {
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(PosTheme.state.scrim)
            .then(
                if (contentDescription != null) {
                    Modifier.semantics { this.contentDescription = contentDescription }
                } else {
                    Modifier
                },
            )
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = { if (dismissEnabled) onDismiss() },
            ),
    )
}

/**
 * Dialog surface shared by [PosInTreeDialog], [PosModalDialog] and sheets: same shape,
 * container colour, elevation and width cap order.
 */
@Composable
fun PosDialogSurface(
    modifier: Modifier = Modifier,
    maxWidth: Dp = 560.dp,
    minWidth: Dp = Dp.Unspecified,
    maxHeight: Dp = Dp.Unspecified,
    content: @Composable () -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.extraLarge,
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        shadowElevation = 6.dp,
        modifier = modifier
            .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg)
            .then(if (minWidth != Dp.Unspecified) Modifier.widthIn(min = minWidth) else Modifier)
            .widthIn(max = maxWidth)
            .fillMaxWidth()
            .then(if (maxHeight != Dp.Unspecified) Modifier.heightIn(max = maxHeight) else Modifier),
        content = content,
    )
}

/**
 * In-tree modal overlay that sits below [com.laffy.openpos.app.OrientationGuard]'s
 * portrait cover and [com.laffy.openpos.feature.auth.LockScreen] while preserving
 * inner state across orientation changes.
 */
@Composable
fun PosInTreeDialog(
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    dismissEnabled: Boolean = true,
    minWidth: Dp = 280.dp,
    maxWidth: Dp = 680.dp,
    maxHeight: Dp = 720.dp,
    content: @Composable () -> Unit,
) {
    BackHandler(enabled = true) {
        if (dismissEnabled) onDismiss()
    }

    Box(modifier = modifier.fillMaxSize()) {
        PosScrim(onDismiss = onDismiss, dismissEnabled = dismissEnabled)
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier
                .fillMaxSize()
                .windowInsetsPadding(WindowInsets.safeDrawing),
        ) {
            PosDialogSurface(
                maxWidth = maxWidth,
                minWidth = minWidth,
                maxHeight = maxHeight,
                modifier = Modifier.pointerInput(Unit) { detectTapGestures {} },
            ) {
                content()
            }
        }
    }
}

/**
 * Window-backed modal dialog sharing the same surface hierarchy and width-cap order
 * as [PosInTreeDialog].
 */
@Composable
fun PosModalDialog(
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    dismissOnBackPress: Boolean = true,
    dismissOnClickOutside: Boolean = true,
    maxWidth: Dp = 560.dp,
    maxHeight: Dp = Dp.Unspecified,
    content: @Composable () -> Unit,
) {
    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            dismissOnBackPress = dismissOnBackPress,
            dismissOnClickOutside = dismissOnClickOutside,
        ),
    ) {
        val dialogWindow = (LocalView.current.parent as? DialogWindowProvider)?.window
        SideEffect {
            dialogWindow?.hideSystemBars()
        }
        val onUserActivity = LocalUserActivity.current
        PosDialogSurface(
            maxWidth = maxWidth,
            maxHeight = maxHeight,
            modifier = modifier.pointerInput(onUserActivity) {
                awaitPointerEventScope {
                    while (true) {
                        val event = awaitPointerEvent()
                        if (event.type == PointerEventType.Press) {
                            onUserActivity()
                        }
                    }
                }
            },
        ) {
            content()
        }
    }
}

/**
 * Standard dialog/sheet header with title, optional subtitle, and a 48dp+ close action.
 */
@Composable
fun PosDialogHeader(
    title: String,
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    closeEnabled: Boolean = true,
    closeContentDescription: String = stringResource(R.string.picker_close),
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = modifier
            .fillMaxWidth()
            .padding(
                start = PosSpacing.xl,
                end = PosSpacing.md,
                top = PosSpacing.md,
                bottom = PosSpacing.sm,
            ),
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                style = MaterialTheme.typography.headlineSmall,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (!subtitle.isNullOrBlank()) {
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        IconButton(
            onClick = onClose,
            enabled = closeEnabled,
            modifier = Modifier.sizeIn(minWidth = PosSpacing.touchTarget, minHeight = PosSpacing.touchTarget),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_close),
                contentDescription = closeContentDescription,
            )
        }
    }
}

/** Fixed footer row for dialogs and sheets, optionally separated by a divider. */
@Composable
fun PosDialogFooter(
    modifier: Modifier = Modifier,
    divider: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(modifier = modifier.fillMaxWidth()) {
        if (divider) {
            HorizontalDivider()
        }
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
            content = content,
        )
    }
}

/** Destructive or neutral confirmation dialog with a cancel and a confirm action. */
@Composable
fun PosConfirmDialog(
    title: String,
    confirmText: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    dismissText: String? = null,
    destructive: Boolean = false,
    maxWidth: Dp = 420.dp,
) {
    PosInTreeDialog(onDismiss = onDismiss, modifier = modifier, maxWidth = maxWidth) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xl),
            modifier = Modifier.padding(PosSpacing.xl),
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.headlineSmall,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md, Alignment.End),
                modifier = Modifier.fillMaxWidth(),
            ) {
                if (dismissText != null) {
                    TextButton(
                        onClick = onDismiss,
                        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                    ) {
                        Text(dismissText)
                    }
                }
                Button(
                    onClick = onConfirm,
                    colors = if (destructive) {
                        ButtonDefaults.buttonColors(
                            containerColor = MaterialTheme.colorScheme.error,
                            contentColor = MaterialTheme.colorScheme.onError,
                        )
                    } else {
                        ButtonDefaults.buttonColors()
                    },
                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(confirmText)
                }
            }
        }
    }
}

/**
 * Elevated card surface for centered setup/auth flows (Connect, Sign-In, Lock, Checking).
 * Uses explicit M3 surface container role without `tonalElevation` to prevent child tinting.
 */
@Composable
fun PosCenteredCard(
    maxWidth: Dp,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    Surface(
        modifier = modifier
            .widthIn(max = maxWidth)
            .fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        content = content,
    )
}

/**
 * Hides status and navigation bars in sticky-immersive mode (like a fullscreen game/kiosk).
 * Swiping from an edge transiently reveals system bars without resizing app content.
 */
fun Window.hideSystemBars() {
    WindowCompat.getInsetsController(this, decorView).apply {
        systemBarsBehavior =
            WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        hide(WindowInsetsCompat.Type.systemBars())
    }
}

@Preview(showBackground = true, widthDp = 480)
@Composable
private fun PosDialogHeaderPreview() {
    OpenPosTheme {
        Surface(
            shape = MaterialTheme.shapes.extraLarge,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            modifier = Modifier.width(420.dp),
        ) {
            Column {
                PosDialogHeader(
                    title = "Đơn #A12",
                    subtitle = "3 sẵn sàng hoàn tất",
                    onClose = {},
                )
                HorizontalDivider()
                PosDialogFooter(divider = false) {
                    Text("Nội dung", style = MaterialTheme.typography.bodyMedium)
                }
            }
        }
    }
}
