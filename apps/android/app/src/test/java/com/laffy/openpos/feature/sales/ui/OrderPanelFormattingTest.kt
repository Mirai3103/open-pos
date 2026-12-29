package com.laffy.openpos.feature.sales.ui

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.UnitModifier
import org.junit.Assert.assertEquals
import org.junit.Test

class OrderPanelFormattingTest {
    @Test
    fun formatAllocationChoiceSummaryIncludesSizeAndModifiers() {
        val allocation = Allocation(
            id = "a-1",
            name = "Bạc xỉu",
            sizeName = "Size M",
            modifiers = listOf(
                UnitModifier(optionName = "50% đường"),
                UnitModifier(optionName = "  Kem phô mai  "),
                UnitModifier(optionName = "   "),
            ),
        )
        assertEquals("Size M, 50% đường, Kem phô mai", formatAllocationChoiceSummary(allocation))
    }

    @Test
    fun formatAllocationChoiceSummaryHandlesModifiersOnlySizeOnlyAndEmpty() {
        assertEquals(
            "Ít đường, Trân châu",
            formatAllocationChoiceSummary(
                Allocation(
                    name = "Trà sữa",
                    sizeName = null,
                    modifiers = listOf(
                        UnitModifier(optionName = "Ít đường"),
                        UnitModifier(optionName = "Trân châu"),
                    ),
                ),
            ),
        )
        assertEquals(
            "Size L",
            formatAllocationChoiceSummary(Allocation(name = "Cà phê sữa đá", sizeName = "Size L")),
        )
        assertEquals(
            "",
            formatAllocationChoiceSummary(Allocation(name = "Cà phê đen nóng")),
        )
    }
}
