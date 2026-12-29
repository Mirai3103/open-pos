package com.laffy.openpos.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/**
 * Status roles Material 3 does not name (success, warning, info).
 * A `*Container` fills a banner or chip; `on*Container` is also the strong status colour
 * for text or icons drawn on a neutral surface.
 */
@Immutable
data class PosStatusColors(
    val successContainer: Color,
    val onSuccessContainer: Color,
    val warningContainer: Color,
    val onWarningContainer: Color,
    val infoContainer: Color,
    val onInfoContainer: Color,
)

/**
 * Disabled and scrim surfaces derived from the active [ColorScheme] so every control uses
 * one opacity instead of a local `copy(alpha = …)`.
 */
@Immutable
data class PosStateColors(
    val disabledContent: Color,
    val disabledContainer: Color,
    val scrim: Color,
) {
    /** Disabled fill for a control whose idle container is [base]. */
    fun disabledContainerOf(base: Color): Color = base.copy(alpha = DISABLED_CONTAINER_ALPHA)

    companion object {
        const val DISABLED_CONTENT_ALPHA = 0.38f
        const val DISABLED_CONTAINER_ALPHA = 0.6f
        const val SCRIM_ALPHA = 0.4f

        fun from(scheme: ColorScheme): PosStateColors = PosStateColors(
            disabledContent = scheme.onSurface.copy(alpha = DISABLED_CONTENT_ALPHA),
            disabledContainer = scheme.surfaceContainerLowest.copy(alpha = DISABLED_CONTAINER_ALPHA),
            scrim = scheme.scrim.copy(alpha = SCRIM_ALPHA),
        )
    }
}

/**
 * High-contrast optical colours for QR matrices (always black modules on a pure white
 * quiet zone regardless of Light/Dark theme so camera scanners decode reliably).
 */
@Immutable
data class PosQrColors(
    val foreground: Color,
    val background: Color,
)

private val OpticalQrColors = PosQrColors(
    foreground = Color(0xFF000000),
    background = Color(0xFFFFFFFF),
)

private val LightStatusColors = PosStatusColors(
    successContainer = Color(0xFFD7EFDC),
    onSuccessContainer = Color(0xFF1B5E20),
    warningContainer = Color(0xFFFFE7C2),
    onWarningContainer = Color(0xFF7A4A00),
    infoContainer = Color(0xFFD6E8F5),
    onInfoContainer = Color(0xFF0B4A6F),
)

private val DarkStatusColors = PosStatusColors(
    successContainer = Color(0xFF1E3A24),
    onSuccessContainer = Color(0xFF9BD4A6),
    warningContainer = Color(0xFF3A2A10),
    onWarningContainer = Color(0xFFF2C14E),
    infoContainer = Color(0xFF12262F),
    onInfoContainer = Color(0xFF8FBFDD),
)

internal fun posStatusColors(darkTheme: Boolean): PosStatusColors =
    if (darkTheme) DarkStatusColors else LightStatusColors

internal val LocalPosStatusColors = staticCompositionLocalOf { LightStatusColors }

internal val LocalPosStateColors = staticCompositionLocalOf {
    PosStateColors(
        disabledContent = Color.Unspecified,
        disabledContainer = Color.Unspecified,
        scrim = Color.Unspecified,
    )
}

/** Accessors for POS theme roles outside [androidx.compose.material3.MaterialTheme]. */
object PosTheme {
    val status: PosStatusColors
        @Composable @ReadOnlyComposable get() = LocalPosStatusColors.current

    val state: PosStateColors
        @Composable @ReadOnlyComposable get() = LocalPosStateColors.current

    val qr: PosQrColors = OpticalQrColors
}
