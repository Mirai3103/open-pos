package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.MenuSize
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MenuSearchTest {
    @Test
    fun stripsDiacriticsAndDStroke() {
        assertEquals("bac xiu da", normalizeVietnamese("  Bạc  Xỉu Đá "))
        assertEquals("ca phe sua da", normalizeVietnamese("Cà phê Sữa Đá"))
        assertEquals("tra dao cam sa", normalizeVietnamese("Trà Đào Cam Sả"))
    }

    @Test
    fun handlesComplexVietnameseDiacriticsAndDWithStroke() {
        assertEquals("am thuc", normalizeVietnamese("Ẩm thực"))
        assertEquals("le hoi", normalizeVietnamese("Lễ hội"))
        assertEquals("ot hiem", normalizeVietnamese("Ớt hiểm"))
        assertEquals("vuc tham", normalizeVietnamese("Vực thẳm"))
        assertEquals("da nang", normalizeVietnamese("Đà Nẵng"))
        assertEquals("duong", normalizeVietnamese("đường"))
    }

    @Test
    fun handlesIrregularWhitespaceAndEmptyInput() {
        assertEquals("ca phe sua da", normalizeVietnamese("   Cà   phê    sữa   đá   "))
        assertEquals("", normalizeVietnamese(""))
    }

    @Test
    fun extractsFirstLetterAcronymInLowercase() {
        assertEquals("cfsd", getAcronym("Cà phê sữa đá"))
        assertEquals("bx", getAcronym("Bạc xỉu"))
        assertEquals("tdcs", getAcronym("Trà đào cam sả"))
    }

    @Test
    fun handlesCafeConventionForCaPheItems() {
        assertEquals("cf", getAcronym("Cà phê"))
        assertEquals("cfd", getAcronym("Cà phê đen"))
        assertEquals("cfdd", getAcronym("Cà phê đen đá"))
        assertEquals("cfm", getAcronym("Cà phê muối"))
    }

    @Test
    fun handlesAcronymWithPunctuationAndEdgeCases() {
        assertEquals("cbt", getAcronym("Croissant (bơ tỏi)"))
        assertEquals("tstc", getAcronym("Trà sữa - Trân châu"))
        assertEquals("mln", getAcronym("Matcha Latte / Nóng"))
        assertEquals("", getAcronym(""))
        assertEquals("", getAcronym("   "))
        assertEquals("", getAcronym("---"))
    }

    @Test
    fun matchesWithoutDiacriticsAndByCafeAcronym() {
        assertTrue(matchesSearch("ca phe sua", "Cà phê sữa đá"))
        assertTrue(matchesSearch("cfsd", "Cà phê sữa đá"))
        assertFalse(matchesSearch("tra", "Cà phê sữa đá"))
    }

    @Test
    fun matchesExactSubstringInNormalizedItemName() {
        assertTrue(matchesSearch("ca phe", "Cà phê Đen"))
        assertTrue(matchesSearch("den", "Cà phê Đen"))
        assertTrue(matchesSearch("ĐEN", "Cà phê Đen"))
    }

    @Test
    fun matchesAcronymAndDirectInitialAcronym() {
        assertTrue(matchesSearch("cfsd", "Cà phê sữa đá"))
        assertTrue(matchesSearch("bx", "Bạc xỉu đá"))
        assertTrue(matchesSearch("tdcs", "Trà đào cam sả"))
        assertTrue(matchesSearch("cpsd", "Cà phê sữa đá"))
    }

    @Test
    fun matchesCategoryNameEmptyQueryAndPunctuation() {
        assertTrue(matchesSearch("banh", "Croissant bơ tỏi", "Bánh ngọt"))
        assertTrue(matchesSearch("bn", "Croissant bơ tỏi", "Bánh ngọt"))

        assertTrue(matchesSearch("", "Bất kỳ món nào"))
        assertTrue(matchesSearch("   ", "Bất kỳ món nào"))

        assertTrue(matchesSearch("  cfsd  ", "Cà phê sữa đá"))
        assertTrue(matchesSearch("croissant bo toi", "Croissant (bơ tỏi)"))
        assertTrue(matchesSearch("tra sua", "Trà sữa - Trân châu"))

        assertFalse(matchesSearch("matcha", "Cà phê sữa đá", "Cà phê"))
        assertFalse(matchesSearch("tdcs", "Bạc xỉu", "Cà phê"))
    }

    private val menu = listOf(
        MenuCategory(
            id = "cat-coffee",
            name = "Cà phê",
            items = listOf(
                MenuItem(id = "item-cfsd", name = "Cà phê sữa đá", priceVnd = 29_000L),
                MenuItem(id = "item-bx", name = "Bạc xỉu", priceVnd = 32_000L),
            ),
        ),
        MenuCategory(
            id = "cat-milktea",
            name = "Trà sữa",
            items = listOf(
                MenuItem(id = "item-tstc", name = "Trà sữa trân châu", priceVnd = 35_000L),
            ),
        ),
    )

    @Test
    fun searchCoversTheWholeMenuWhateverCategoryIsSelected() {
        val items = visibleItems(menu, categoryId = "cat-milktea", query = "cfsd")
        assertEquals(listOf("Cà phê sữa đá"), items.map { it.name })
    }

    @Test
    fun blankQueryShowsTheSelectedCategory() {
        val items = visibleItems(menu, categoryId = "cat-milktea", query = "   ")
        assertEquals(listOf("Trà sữa trân châu"), items.map { it.name })
    }

    @Test
    fun selectedCategoryThatLeftTheMenuFallsBackToTheFirst() {
        val items = visibleItems(menu, categoryId = "cat-removed", query = "")
        assertEquals(listOf("Cà phê sữa đá", "Bạc xỉu"), items.map { it.name })
    }

    @Test
    fun startingPriceUsesLowestPositiveSizePriceOrBasePrice() {
        assertEquals(35_000L, startingPrice(MenuItem(id = "1", name = "Croissant", priceVnd = 35_000L)))
        assertEquals(
            25_000L,
            startingPrice(
                MenuItem(
                    id = "2",
                    name = "Cà phê",
                    sizes = listOf(
                        MenuSize(id = "m", name = "M", priceVnd = 35_000L),
                        MenuSize(id = "s", name = "S", priceVnd = 25_000L),
                        MenuSize(id = "l", name = "L", priceVnd = 42_000L),
                    ),
                ),
            ),
        )
        assertEquals(0L, startingPrice(MenuItem(id = "3", name = "Unknown")))
        assertEquals(
            30_000L,
            startingPrice(
                MenuItem(
                    id = "4",
                    name = "Trà",
                    priceVnd = 30_000L,
                    sizes = listOf(MenuSize(id = "s", name = "S", priceVnd = 0L)),
                ),
            ),
        )
    }
}
