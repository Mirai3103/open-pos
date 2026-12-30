package com.laffy.openpos.feature.sales.rules

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.ServerErrorCodes

data class LineWarning(
    @StringRes val badge: Int,
    @StringRes val hint: Int?,
    val mustRemove: Boolean,
)

private val OUT_OF_STOCK = LineWarning(
    badge = R.string.line_warning_badge_menu_item_unavailable,
    hint = null,
    mustRemove = false,
)

private val WARNINGS: Map<String, LineWarning> = mapOf(
    ServerErrorCodes.MODIFIER_GROUP_RETIRED to LineWarning(
        badge = R.string.line_warning_badge_modifier_group_retired,
        hint = R.string.line_warning_hint_modifier_group_retired,
        mustRemove = true,
    ),
    ServerErrorCodes.MODIFIER_GROUP_UNAVAILABLE to LineWarning(
        badge = R.string.line_warning_badge_modifier_group_unavailable,
        hint = R.string.line_warning_hint_modifier_group_unavailable,
        mustRemove = false,
    ),
    ServerErrorCodes.MENU_ITEM_RETIRED to LineWarning(
        badge = R.string.line_warning_badge_menu_item_retired,
        hint = R.string.line_warning_hint_menu_item_retired,
        mustRemove = true,
    ),
    ServerErrorCodes.MENU_ITEM_UNAVAILABLE to OUT_OF_STOCK,
    ServerErrorCodes.SIZE_RETIRED to LineWarning(
        badge = R.string.line_warning_badge_size_retired,
        hint = R.string.line_warning_hint_size_retired,
        mustRemove = false,
    ),
    ServerErrorCodes.SIZE_UNAVAILABLE to LineWarning(
        badge = R.string.line_warning_badge_size_unavailable,
        hint = R.string.line_warning_hint_size_unavailable,
        mustRemove = false,
    ),
    ServerErrorCodes.MODIFIER_OPTION_RETIRED to LineWarning(
        badge = R.string.line_warning_badge_modifier_option_retired,
        hint = R.string.line_warning_hint_modifier_option_retired,
        mustRemove = false,
    ),
    ServerErrorCodes.MODIFIER_OPTION_UNAVAILABLE to LineWarning(
        badge = R.string.line_warning_badge_modifier_option_unavailable,
        hint = R.string.line_warning_hint_modifier_option_unavailable,
        mustRemove = false,
    ),
    ServerErrorCodes.MODIFIER_OPTION_INVALID to LineWarning(
        badge = R.string.line_warning_badge_modifier_option_invalid,
        hint = R.string.line_warning_hint_modifier_option_invalid,
        mustRemove = false,
    ),
)

fun lineWarning(line: DraftItem): LineWarning? {
    val reason = line.unavailableReason?.takeIf { it.isNotEmpty() }
    if (line.available && reason == null) return null
    return reason?.let { WARNINGS[it] } ?: OUT_OF_STOCK
}
