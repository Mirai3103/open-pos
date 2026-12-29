package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.R
import com.laffy.openpos.core.network.DraftItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DraftItemWarningTest {
    private val expected = mapOf(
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
        "MENU_ITEM_UNAVAILABLE" to LineWarning(
            badge = R.string.line_warning_badge_menu_item_unavailable,
            hint = null,
            mustRemove = false,
        ),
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

    private val fallback = LineWarning(
        badge = R.string.line_warning_badge_menu_item_unavailable,
        hint = null,
        mustRemove = false,
    )

    private fun line(available: Boolean = true, reason: String? = null) = DraftItem(
        id = "line-1",
        menuItemId = "item-1",
        name = "Cà phê sữa",
        available = available,
        unavailableReason = reason,
    )

    @Test
    fun returnsNoWarningForOrderableLine() {
        assertNull(lineWarning(line(available = true, reason = null)))
        assertNull(lineWarning(line(available = true)))
        assertNull(lineWarning(DraftItem(id = "l", menuItemId = "m", name = "n")))
    }

    @Test
    fun mapsEveryReasonTheServerCanSend() {
        for ((reason, warning) in expected) {
            assertEquals(reason, warning, lineWarning(line(available = false, reason = reason)))
        }
    }

    @Test
    fun fallsBackToTemporaryStockoutWhenNoKnownReason() {
        assertEquals(fallback, lineWarning(line(available = false)))
        assertEquals(fallback, lineWarning(line(available = false, reason = null)))
        assertEquals(fallback, lineWarning(line(available = false, reason = "SOMETHING_NEW")))
    }
}
