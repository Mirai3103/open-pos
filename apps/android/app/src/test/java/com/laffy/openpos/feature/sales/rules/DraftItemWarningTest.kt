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

    private val closedHints = mapOf(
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
        assertNull(lineWarning(line(available = true, reason = null), canEdit = true))
        assertNull(lineWarning(line(available = true), canEdit = true))
        assertNull(lineWarning(DraftItem(id = "l", menuItemId = "m", name = "n"), canEdit = true))
    }

    @Test
    fun mapsEveryReasonTheServerCanSend() {
        for ((reason, warning) in expected) {
            assertEquals(reason, warning, lineWarning(line(available = false, reason = reason), canEdit = true))
        }
    }

    @Test
    fun fallsBackToTemporaryStockoutWhenNoKnownReason() {
        assertEquals(fallback, lineWarning(line(available = false), canEdit = true))
        assertEquals(fallback, lineWarning(line(available = false, reason = null), canEdit = true))
        assertEquals(fallback, lineWarning(line(available = false, reason = "SOMETHING_NEW"), canEdit = true))
    }

    @Test
    fun leavesOnlyRemovalForEveryReasonWhenLineCannotBeOpened() {
        for ((reason, warning) in expected) {
            assertEquals(
                reason,
                warning.copy(hint = closedHints.getValue(reason), mustRemove = true),
                lineWarning(line(available = false, reason = reason), canEdit = false),
            )
        }
    }

    @Test
    fun coversUnavailableLineWithNoKnownReasonWhenLineCannotBeOpened() {
        assertEquals(
            fallback.copy(
                hint = R.string.line_warning_hint_closed_menu_item_unavailable,
                mustRemove = true,
            ),
            lineWarning(line(available = false), canEdit = false),
        )
    }

    @Test
    fun leavesUnmarkedLineAloneWhenLineCannotBeOpened() {
        assertNull(lineWarning(line(available = true), canEdit = false))
    }
}
