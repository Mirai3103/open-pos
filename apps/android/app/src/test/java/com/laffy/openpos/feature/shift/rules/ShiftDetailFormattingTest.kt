package com.laffy.openpos.feature.shift.rules

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.ZoneId

class ShiftDetailFormattingTest {
    @Test
    fun formatShiftPlaceLabelObeysTakeawayTablesAndDineInWithoutTableRules() {
        assertEquals(
            "Mang về",
            formatShiftPlaceLabel("TAKEAWAY", listOf("Bàn 1"), "Mang về", "Tại chỗ"),
        )
        assertEquals(
            "Bàn 1, Bàn 2",
            formatShiftPlaceLabel("DINE_IN", listOf(" Bàn 1 ", "", "Bàn 2"), "Mang về", "Tại chỗ"),
        )
        assertEquals(
            "Tại chỗ",
            formatShiftPlaceLabel("DINE_IN", emptyList(), "Mang về", "Tại chỗ"),
        )
        assertEquals(
            "—",
            formatShiftPlaceLabel(null, emptyList(), "Mang về", "Tại chỗ"),
        )
    }

    @Test
    fun formatOrderNumberNormalizesHashPrefixAndBlankFallback() {
        assertEquals("#S00012", formatOrderNumber("S00012"))
        assertEquals("#S00012", formatOrderNumber("#S00012"))
        assertEquals("#—", formatOrderNumber("   "))
        assertEquals("#—", formatOrderNumber(null))
    }

    @Test
    fun formatMovementReasonTextHandlesOtherAndOptionalNote() {
        assertEquals(
            "Bổ sung tiền thối lẻ",
            formatMovementReasonText("Bổ sung tiền thối lẻ", "ADD_CHANGE_FUND", null),
        )
        assertEquals(
            "Bổ sung tiền thối lẻ (Tiền 10k)",
            formatMovementReasonText("Bổ sung tiền thối lẻ", "ADD_CHANGE_FUND", " Tiền 10k "),
        )
        assertEquals(
            "Mua đá viên",
            formatMovementReasonText("Lý do khác", "OTHER", "Mua đá viên"),
        )
        assertEquals(
            "Lý do khác",
            formatMovementReasonText("Lý do khác", "OTHER", "   "),
        )
    }

    @Test
    fun formatShiftTimeOnlyFormatsInTargetTimezoneAndHandlesBlank() {
        val vn = ZoneId.of("Asia/Ho_Chi_Minh")
        assertEquals("09:15", formatShiftTimeOnly("2026-12-29T02:15:00Z", vn))
        assertEquals("—", formatShiftTimeOnly(null, vn))
        assertEquals("bad", formatShiftTimeOnly("bad", vn))
    }
}
