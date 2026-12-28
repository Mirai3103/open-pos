package com.laffy.openpos.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialExpressiveTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.MotionScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember

/**
 * Material 3 Expressive defaults: [MaterialExpressiveTheme] without a color scheme
 * uses `expressiveLightColorScheme()`; dark mode uses the default `darkColorScheme()`.
 * Project design tokens are not applied yet. Typography uses the bundled UI font.
 */
@Composable
fun OpenPosTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    MaterialExpressiveTheme(
        colorScheme = if (darkTheme) darkColorScheme() else null,
        motionScheme = MotionScheme.expressive(),
        typography = OpenPosTypography,
    ) {
        val scheme = MaterialTheme.colorScheme
        val stateColors = remember(scheme) { PosStateColors.from(scheme) }
        CompositionLocalProvider(
            LocalPosStatusColors provides posStatusColors(darkTheme),
            LocalPosStateColors provides stateColors,
            content = content,
        )
    }
}
