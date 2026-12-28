package com.laffy.openpos.feature.sales.rules

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.network.DraftItem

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
    "MODIFIER_GROUP_RETIRED" to LineWarning(
        badge = R.string.line_warning_badge_modifier_group_retired,
        hint = R.string.line_warning_hint_modifier_group_retired,
        mustRemove = true,
    ),
    "MODIFIER_GROUP_UNAVAILABLE" to LineWarning(
        badge = R.string.line_warning_badge_modifier_group_unavailable,
        hint = R.string.line_warning_hint_modifier_group_unavailable,
        mustRemove = false,
    ),
    "MENU_ITEM_RETIRED" to LineWarning(
        badge = R.string.line_warning_badge_menu_item_retired,
        hint = R.string.line_warning_hint_menu_item_retired,
        mustRemove = true,
    ),
    "MENU_ITEM_UNAVAILABLE" to OUT_OF_STOCK,
    "SIZE_RETIRED" to LineWarning(
        badge = R.string.line_warning_badge_size_retired,
        hint = R.string.line_warning_hint_size_retired,
        mustRemove = false,
    ),
    "SIZE_UNAVAILABLE" to LineWarning(
        badge = R.string.line_warning_badge_size_unavailable,
        hint = R.string.line_warning_hint_size_unavailable,
        mustRemove = false,
    ),
    "MODIFIER_OPTION_RETIRED" to LineWarning(
        badge = R.string.line_warning_badge_modifier_option_retired,
        hint = R.string.line_warning_hint_modifier_option_retired,
        mustRemove = false,
    ),
    "MODIFIER_OPTION_UNAVAILABLE" to LineWarning(
        badge = R.string.line_warning_badge_modifier_option_unavailable,
        hint = R.string.line_warning_hint_modifier_option_unavailable,
        mustRemove = false,
    ),
    "MODIFIER_OPTION_INVALID" to LineWarning(
        badge = R.string.line_warning_badge_modifier_option_invalid,
        hint = R.string.line_warning_hint_modifier_option_invalid,
        mustRemove = false,
    ),
)

private val CLOSED_HINTS: Map<String, Int> = mapOf(
    "MODIFIER_GROUP_RETIRED" to R.string.line_warning_hint_modifier_group_retired,
    "MODIFIER_GROUP_UNAVAILABLE" to R.string.line_warning_hint_modifier_group_unavailable,
    "MENU_ITEM_RETIRED" to R.string.line_warning_hint_menu_item_retired,
    "MENU_ITEM_UNAVAILABLE" to R.string.line_warning_hint_closed_menu_item_unavailable,
    "SIZE_RETIRED" to R.string.line_warning_hint_closed_size_retired,
    "SIZE_UNAVAILABLE" to R.string.line_warning_hint_closed_size_unavailable,
    "MODIFIER_OPTION_RETIRED" to R.string.line_warning_hint_closed_modifier_option_retired,
    "MODIFIER_OPTION_UNAVAILABLE" to R.string.line_warning_hint_closed_modifier_option_unavailable,
    "MODIFIER_OPTION_INVALID" to R.string.line_warning_hint_closed_modifier_option_invalid,
)

fun lineWarning(line: DraftItem, canEdit: Boolean = true): LineWarning? {
    val reason = line.unavailableReason?.takeIf { it.isNotEmpty() }
    if (line.available && reason == null) return null
    val warning = reason?.let { WARNINGS[it] } ?: OUT_OF_STOCK
    if (canEdit) return warning
    val closedHint = reason?.let { CLOSED_HINTS[it] } ?: R.string.line_warning_hint_closed_menu_item_unavailable
    return warning.copy(hint = closedHint, mustRemove = true)
}
