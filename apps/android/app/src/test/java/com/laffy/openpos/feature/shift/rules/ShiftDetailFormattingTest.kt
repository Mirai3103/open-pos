package com.laffy.openpos.feature.shift.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.CompletedSaleCheck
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

    @Test
    fun visibleCompletedSaleChecksOmitsEmptyMergedSourceShells() {
        val active = CompletedSaleCheck(
            id = "chk-1",
            baseChargeVnd = 179_000L,
            chargeVnd = 179_000L,
            allocations = listOf(Allocation(id = "a-1", name = "Cà phê dừa", amountVnd = 39_000L)),
        )
        val emptyShell1 = CompletedSaleCheck(id = "chk-2", baseChargeVnd = 0L, chargeVnd = 0L)
        val emptyShell2 = CompletedSaleCheck(
            id = "chk-3",
            baseChargeVnd = 0L,
            chargeVnd = 0L,
            allocations = listOf(Allocation(id = "a-w", name = "Withdrawn", withdrawn = true)),
        )

        assertEquals(
            listOf(active),
            visibleCompletedSaleChecks(listOf(active, emptyShell1, emptyShell2)),
        )
        assertEquals(
            listOf(emptyShell1),
            visibleCompletedSaleChecks(listOf(emptyShell1)),
        )
        assertEquals(
            listOf(emptyShell1, emptyShell2),
            visibleCompletedSaleChecks(listOf(emptyShell1, emptyShell2)),
        )
    }
}
