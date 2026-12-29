package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.MenuSize
import com.laffy.openpos.core.network.ModifierGroup
import com.laffy.openpos.core.network.ModifierOption
import com.laffy.openpos.core.network.SelectedOption
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SelectionTest {
    private val sampleGroupSugar = ModifierGroup(
        id = "group-sugar",
        name = "Muc duong",
        minSelections = 1,
        maxSelections = 1,
        defaultOptionIds = listOf("opt-sugar-100"),
        options = listOf(
            ModifierOption(id = "opt-sugar-100", name = "100% duong", surchargeVnd = 0L),
            ModifierOption(id = "opt-sugar-50", name = "50% duong", surchargeVnd = 0L),
        ),
    )

    private val sampleGroupTopping = ModifierGroup(
        id = "group-topping",
        name = "Topping",
        minSelections = 0,
        maxSelections = 2,
        defaultOptionIds = emptyList(),
        options = listOf(
            ModifierOption(id = "opt-pearl", name = "Tran chau", surchargeVnd = 5_000L),
            ModifierOption(id = "opt-jelly", name = "Thach dua", surchargeVnd = 5_000L),
            ModifierOption(id = "opt-pudding", name = "Pudding", surchargeVnd = 7_000L),
        ),
    )

    private val sampleItem = MenuItem(
        id = "item-coffee",
        name = "Ca phe sua da",
        sizes = listOf(
            MenuSize(id = "size-s", name = "Size S", priceVnd = 29_000L),
            MenuSize(id = "size-m", name = "Size M", priceVnd = 35_000L),
        ),
        modifierGroups = listOf(sampleGroupSugar, sampleGroupTopping),
    )

    @Test
    fun needsPickerWhenItemHasSizesOrModifiers() {
        val simpleItem = MenuItem(id = "item-croissant", name = "Croissant", priceVnd = 35_000L)
        val sizedOnly = MenuItem(
            id = "item-tea",
            name = "Tra dao",
            sizes = listOf(MenuSize(id = "size-regular", name = "Regular", priceVnd = 30_000L)),
        )
        val modifiersOnly = MenuItem(
            id = "item-water",
            name = "Nuoc suoi",
            modifierGroups = listOf(sampleGroupTopping),
        )

        assertFalse(needsPicker(simpleItem))
        assertTrue(needsPicker(sizedOnly))
        assertTrue(needsPicker(modifiersOnly))
        assertTrue(needsPicker(sampleItem))
    }

    @Test
    fun initialConfigPreSelectsFirstSizeAndDefaultOptions() {
        val initial = initialConfig(sampleItem)
        assertEquals("size-s", initial.sizeId)
        assertEquals(listOf("opt-sugar-100"), initial.optionIds)
        assertEquals("", initial.note)
        assertEquals(1, initial.quantity)
    }

    @Test
    fun initialConfigHandlesSimpleSizedAndDefaultlessItems() {
        val simpleItem = MenuItem(id = "item-croissant", name = "Croissant", priceVnd = 35_000L)
        val simple = initialConfig(simpleItem)
        assertNull(simple.sizeId)
        assertEquals(emptyList<String>(), simple.optionIds)
        assertEquals("", simple.note)
        assertEquals(1, simple.quantity)

        val itemWithSizes = MenuItem(
            id = "item-tea",
            name = "Tra dao",
            sizes = listOf(MenuSize(id = "size-regular", name = "Regular", priceVnd = 30_000L)),
        )
        val sized = initialConfig(itemWithSizes)
        assertEquals("size-regular", sized.sizeId)
        assertEquals(emptyList<String>(), sized.optionIds)

        val groupWithoutDefaults = ModifierGroup(
            id = "group-ice",
            name = "Da",
            minSelections = 0,
            maxSelections = 1,
            options = listOf(ModifierOption(id = "opt-ice-normal", name = "Binh thuong", surchargeVnd = 0L)),
        )
        val itemNoDefaults = MenuItem(
            id = "item-juice",
            name = "Nuoc cam",
            modifierGroups = listOf(groupWithoutDefaults),
        )
        assertEquals(emptyList<String>(), initialConfig(itemNoDefaults).optionIds)
    }

    @Test
    fun toggleOptionEnforcesRadioReplacementWhenMaxSelectionsIsOne() {
        val next = toggleOption(sampleGroupSugar, "opt-sugar-50", listOf("opt-sugar-100"))
        assertEquals(listOf("opt-sugar-50"), next)
    }

    @Test
    fun toggleOptionHandlesMultiSelectAddRemoveMaxAndOtherGroups() {
        assertEquals(
            listOf("opt-sugar-100", "opt-pearl", "opt-jelly"),
            toggleOption(sampleGroupTopping, "opt-jelly", listOf("opt-sugar-100", "opt-pearl")),
        )
        assertEquals(
            listOf("opt-sugar-100", "opt-jelly"),
            toggleOption(sampleGroupTopping, "opt-pearl", listOf("opt-sugar-100", "opt-pearl", "opt-jelly")),
        )
        assertEquals(
            listOf("opt-pearl", "opt-jelly"),
            toggleOption(sampleGroupTopping, "opt-pudding", listOf("opt-pearl", "opt-jelly")),
        )
        assertEquals(
            listOf("opt-other-group", "opt-pearl", "opt-jelly"),
            toggleOption(sampleGroupTopping, "opt-jelly", listOf("opt-other-group", "opt-pearl")),
        )
    }

    @Test
    fun isSelectionValidChecksSizeAndMinSelections() {
        assertTrue(isSelectionValid(sampleItem, PickerConfig("size-m", listOf("opt-sugar-100"), "", 1)))
        assertFalse(isSelectionValid(sampleItem, PickerConfig(null, listOf("opt-sugar-100"), "", 1)))
        assertFalse(isSelectionValid(sampleItem, PickerConfig("size-m", emptyList(), "", 1)))

        val simpleItem = MenuItem(id = "item-croissant", name = "Croissant", priceVnd = 35_000L)
        assertTrue(isSelectionValid(simpleItem, PickerConfig(null, emptyList(), "", 1)))

        val optionalGroupItem = MenuItem(
            id = "item-water",
            name = "Nuoc suoi",
            modifierGroups = listOf(sampleGroupTopping),
        )
        assertTrue(isSelectionValid(optionalGroupItem, PickerConfig(null, emptyList(), "", 1)))
    }

    @Test
    fun normalizeNoteTrimsAndTruncatesTo200CodePoints() {
        assertEquals("it da", normalizeNote("  it da  "))
        assertEquals(200, normalizeNote("a".repeat(250)).length)

        val unicodeText = "It duong, nhieu da, giao tan noi"
        assertEquals(unicodeText, normalizeNote("  $unicodeText  "))

        val dStroke = "\u0111"
        val truncatedDStroke = normalizeNote(dStroke.repeat(250))
        assertEquals(200, truncatedDStroke.codePointCount(0, truncatedDStroke.length))
        assertEquals(dStroke.repeat(200), truncatedDStroke)

        val emoji = "\u2615" // coffee
        val surrogateEmoji = "\uD83E\uDDCA" // ice cube (2 UTF-16 code units, 1 code point)
        val mixed = surrogateEmoji.repeat(250)
        val truncatedEmoji = normalizeNote(mixed)
        assertEquals(200, truncatedEmoji.codePointCount(0, truncatedEmoji.length))
        assertEquals(surrogateEmoji.repeat(200), truncatedEmoji)
        assertEquals(emoji.repeat(10), normalizeNote("  ${emoji.repeat(10)}  "))
    }

    @Test
    fun unitPriceAddsSelectedSizeAndModifierSurcharges() {
        assertEquals(
            47_000L,
            unitPrice(
                sampleItem,
                PickerConfig(
                    sizeId = "size-m",
                    optionIds = listOf("opt-sugar-100", "opt-pearl", "opt-pudding"),
                    note = "",
                    quantity = 2,
                ),
            ),
        )

        val simpleItem = MenuItem(id = "item-croissant", name = "Croissant", priceVnd = 25_000L)
        assertEquals(25_000L, unitPrice(simpleItem, PickerConfig(null, emptyList(), "", 1)))
    }

    @Test
    fun matchesDraftItemComparesIdSizeNoteAndUnorderedOptions() {
        val baseItem = DraftItem(
            id = "line-1",
            menuItemId = "cf-1",
            name = "Ca phe",
            sizeId = "sz-m",
            preparationNote = "it da",
            selectedOptions = listOf(
                SelectedOption(id = "opt-1", name = "A"),
                SelectedOption(id = "opt-2", name = "B"),
            ),
        )

        assertTrue(matchesDraftItem(baseItem, "cf-1", PickerConfig("sz-m", listOf("opt-1", "opt-2"), "it da", 1)))
        assertTrue(matchesDraftItem(baseItem, "cf-1", PickerConfig("sz-m", listOf("opt-2", "opt-1"), "it da", 1)))
        assertFalse(matchesDraftItem(baseItem, "cf-2", PickerConfig("sz-m", listOf("opt-1", "opt-2"), "it da", 1)))
        assertFalse(matchesDraftItem(baseItem, "cf-1", PickerConfig("sz-l", listOf("opt-1", "opt-2"), "it da", 1)))
        assertFalse(matchesDraftItem(baseItem, "cf-1", PickerConfig("sz-m", listOf("opt-1", "opt-2"), "nhieu da", 1)))
        assertFalse(matchesDraftItem(baseItem, "cf-1", PickerConfig("sz-m", listOf("opt-1", "opt-3"), "it da", 1)))
    }

    @Test
    fun matchesDraftItemIgnoresLinesWithManualDiscount() {
        val discounted = DraftItem(
            id = "line-discounted",
            menuItemId = "cf-1",
            name = "Ca phe",
            sizeId = "sz-m",
            preparationNote = "it da",
            selectedOptions = listOf(SelectedOption(id = "opt-1", name = "A")),
            manualDiscount = ManualDiscount(kind = "PERCENT", value = 10L, reason = "Khách quen"),
        )

        assertFalse(
            matchesDraftItem(
                discounted,
                "cf-1",
                PickerConfig("sz-m", listOf("opt-1"), "it da", 1),
            ),
        )
    }

    @Test
    fun findLostSelectionReportsOnlyNewlyUnavailableChoices() {
        val opened = MenuItem(
            id = "item-1",
            name = "Cà phê sữa",
            sizes = listOf(
                MenuSize(id = "size-s", name = "Nhỏ", priceVnd = 25_000L),
                MenuSize(id = "size-l", name = "Lớn", priceVnd = 35_000L),
            ),
            modifierGroups = listOf(
                ModifierGroup(
                    id = "group-topping",
                    name = "Topping",
                    minSelections = 0,
                    maxSelections = 3,
                    options = listOf(
                        ModifierOption(id = "opt-flan", name = "Bánh flan", surchargeVnd = 8_000L),
                        ModifierOption(id = "opt-jelly", name = "Thạch", surchargeVnd = 5_000L),
                    ),
                ),
            ),
        )
        fun without(sizeId: String, optionId: String) = opened.copy(
            sizes = opened.sizes.filter { it.id != sizeId },
            modifierGroups = opened.modifierGroups.map { group ->
                group.copy(options = group.options.filter { it.id != optionId })
            },
        )

        val stillSold = findLostSelection(
            opened = opened,
            live = without("size-s", "opt-jelly"),
            config = PickerConfig("size-l", listOf("opt-flan"), "", 1),
        )
        assertTrue(stillSold.isEmpty)
        assertNull(stillSold.sizeName)
        assertEquals(emptyList<ModifierOption>(), stillSold.options)

        val lost = findLostSelection(
            opened = opened,
            live = without("size-l", "opt-flan"),
            config = PickerConfig("size-l", listOf("opt-flan", "opt-jelly"), "", 1),
        )
        assertFalse(lost.isEmpty)
        assertEquals("Lớn", lost.sizeName)
        assertEquals(listOf(ModifierOption(id = "opt-flan", name = "Bánh flan", surchargeVnd = 8_000L)), lost.options)

        val liveWithout = without("size-l", "opt-flan")
        val alreadyGone = findLostSelection(
            opened = liveWithout,
            live = liveWithout,
            config = PickerConfig("size-l", listOf("opt-flan"), "", 1),
        )
        assertTrue(alreadyGone.isEmpty)
    }
}
