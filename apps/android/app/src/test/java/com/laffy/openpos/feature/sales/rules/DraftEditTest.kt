package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.MenuSize
import com.laffy.openpos.core.network.ModifierGroup
import com.laffy.openpos.core.network.ModifierOption
import com.laffy.openpos.core.network.SelectedOption
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class DraftEditTest {
    private val menuItem = MenuItem(
        id = "item-1",
        name = "Cà phê sữa",
        sizes = listOf(MenuSize(id = "size-m", name = "Vừa", priceVnd = 30_000L)),
        modifierGroups = listOf(
            ModifierGroup(
                id = "group-sugar",
                name = "Mức đường",
                minSelections = 1,
                maxSelections = 1,
                options = listOf(ModifierOption(id = "sugar-70", name = "70% đường")),
            ),
            ModifierGroup(
                id = "group-topping",
                name = "Topping",
                minSelections = 0,
                maxSelections = 2,
                options = listOf(ModifierOption(id = "flan", name = "Flan")),
            ),
        ),
    )

    private val line = DraftItem(
        id = "line-1",
        menuItemId = "item-1",
        name = "Cà phê sữa",
        sizeId = "size-m",
        sizeName = "Vừa",
        quantity = 2,
        preparationNote = "ít đá",
        selectedOptions = listOf(
            SelectedOption(id = "sugar-100", name = "100% đường"),
            SelectedOption(id = "flan", name = "Flan"),
            SelectedOption(id = "pearl", name = "Trân châu", temporarilyUnavailable = true),
        ),
    )

    @Test
    fun opensWithOnlyWhatTheMenuStillOffersAndNamesTheRest() {
        val edit = openDraftLine(menuItem, line)

        assertEquals(
            PickerConfig(
                sizeId = "size-m",
                optionIds = listOf("flan"),
                note = "ít đá",
                quantity = 2,
            ),
            edit.prefill,
        )
        assertEquals(listOf("100% đường"), edit.gone)
        assertEquals(listOf("Trân châu"), edit.temporary)
        assertFalse(isSelectionValid(menuItem, edit.prefill))
    }

    @Test
    fun remembersWhatTheLineStillHolds() {
        assertEquals(listOf("sugar-100", "flan", "pearl"), openDraftLine(menuItem, line).stored.optionIds)
    }

    @Test
    fun leavesSizeUnchosenWhenLineSizeIsNotOffered() {
        val retired = openDraftLine(menuItem, line.copy(sizeId = "size-l", sizeName = "Lớn"))
        assertEquals(null, retired.prefill.sizeId)
        assertEquals("size-l", retired.stored.sizeId)
        assertEquals(listOf("Lớn", "100% đường"), retired.gone)

        val soldOut = openDraftLine(
            menuItem,
            line.copy(sizeId = "size-l", sizeName = "Lớn", sizeTemporarilyUnavailable = true),
        )
        assertEquals(listOf("Lớn", "Trân châu"), soldOut.temporary)
    }

    @Test
    fun dropsNothingFromALineTheMenuStillOffersInFull() {
        val edit = openDraftLine(menuItem, line.copy(selectedOptions = listOf(SelectedOption(id = "flan", name = "Flan"))))
        assertEquals(emptyList<String>(), edit.gone)
        assertEquals(emptyList<String>(), edit.temporary)
        assertEquals(edit.stored, edit.prefill)
    }

    @Test
    fun sendsCleanedSelectionWhenStaffChangeNothingElse() {
        val edit = openDraftLine(
            menuItem,
            line.copy(selectedOptions = listOf(SelectedOption(id = "pearl", name = "Trân châu", temporarilyUnavailable = true))),
        )
        assertEquals(listOf(LineChange.Modifiers(emptyList())), lineChanges(edit.stored, edit.prefill))
    }

    @Test
    fun replacesRetiredOptionWithChosenOption() {
        val edit = openDraftLine(menuItem, line)
        val changes = lineChanges(edit.stored, edit.stored.copy(optionIds = listOf("flan", "sugar-70")))
        assertEquals(listOf(LineChange.Modifiers(listOf("flan", "sugar-70"))), changes)
    }

    @Test
    fun clearsDroppedSizeWhenItemIsNoLongerSoldBySize() {
        val unsized = menuItem.copy(sizes = emptyList())
        val edit = openDraftLine(unsized, line.copy(selectedOptions = emptyList()))
        assertEquals(listOf(LineChange.Size(null)), lineChanges(edit.stored, edit.stored.copy(sizeId = null)))
    }

    @Test
    fun emitsEachChangedAttributeWithSizeLast() {
        val edit = openDraftLine(menuItem, line)
        val changes = lineChanges(
            edit.stored,
            PickerConfig(
                sizeId = "size-l",
                optionIds = listOf("sugar-70"),
                note = "",
                quantity = 3,
            ),
        )
        assertEquals(
            listOf(
                LineChange.Quantity(3),
                LineChange.Modifiers(listOf("sugar-70")),
                LineChange.Note(""),
                LineChange.Size("size-l"),
            ),
            changes,
        )
    }

    @Test
    fun detectsNoChangesWhenOptionsOnlyDifferInOrder() {
        val stored = PickerConfig("sz-m", listOf("opt-1", "opt-2"), "it da", 2)
        val reordered = PickerConfig("sz-m", listOf("opt-2", "opt-1"), "it da", 2)
        assertEquals(emptyList<LineChange>(), lineChanges(stored, reordered))
    }

    @Test
    fun detectsIndividualQuantityModifierNoteAndSizeChanges() {
        val stored = PickerConfig("sz-m", listOf("opt-1", "opt-2"), "it da", 2)
        assertEquals(listOf(LineChange.Quantity(3)), lineChanges(stored, stored.copy(quantity = 3)))
        assertEquals(
            listOf(LineChange.Modifiers(listOf("opt-1", "opt-2", "opt-3"))),
            lineChanges(stored, stored.copy(optionIds = listOf("opt-1", "opt-2", "opt-3"))),
        )
        assertEquals(
            listOf(LineChange.Modifiers(listOf("opt-1"))),
            lineChanges(stored, stored.copy(optionIds = listOf("opt-1"))),
        )
        assertEquals(
            listOf(LineChange.Modifiers(listOf("opt-1", "opt-4"))),
            lineChanges(stored, stored.copy(optionIds = listOf("opt-1", "opt-4"))),
        )
        assertEquals(
            listOf(LineChange.Note("khong duong")),
            lineChanges(stored, stored.copy(note = "khong duong")),
        )
        assertEquals(
            listOf(LineChange.Size("sz-l")),
            lineChanges(stored, stored.copy(sizeId = "sz-l")),
        )
    }
}
