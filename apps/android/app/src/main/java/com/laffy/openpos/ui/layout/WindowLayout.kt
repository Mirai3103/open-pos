package com.laffy.openpos.ui.layout

import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalConfiguration

const val COMPACT_WIDTH_BREAKPOINT_DP = 600

fun isCompactWidth(widthDp: Int): Boolean = widthDp < COMPACT_WIDTH_BREAKPOINT_DP

@Composable
fun rememberCompactWidth(): Boolean =
    isCompactWidth(LocalConfiguration.current.screenWidthDp)
