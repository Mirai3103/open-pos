package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.R
import com.laffy.openpos.core.network.ChargeAdjustment
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.CheckDiscount
import com.laffy.openpos.core.network.CheckDiscountShare
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.EstimateItem
import com.laffy.openpos.core.network.SelectedOption
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DiscountsTest {
    @Test
    fun itemDiscountsAndSumMatchOnlyPositiveItemScopedSharesForAllocation() {
        val check = Check(
            id = "c-1",
            discounts = listOf(
                CheckDiscount(
                    id = "d-1",
                    promotionName = "Giảm buổi sáng",
                    scope = "ITEM",
                    source = "AUTO",
                    amountVnd = 10_000L,
                    allocations = listOf(
                        CheckDiscountShare("a-1", 4_000L),
                        CheckDiscountShare("a-1", 1_000L),
                        CheckDiscountShare("a-2", 5_000L),
                    ),
                ),
                CheckDiscount(
                    id = "d-2",
                    promotionName = "   ",
                    scope = "ITEM",
                    source = "MANUAL",
                    amountVnd = 3_000L,
                    allocations = listOf(CheckDiscountShare("a-1", 3_000L)),
                ),
                CheckDiscount(
                    id = "d-3",
                    promotionName = "Giảm bill",
                    scope = "BILL",
                    source = "MANUAL",
                    amountVnd = 5_000L,
                    allocations = listOf(CheckDiscountShare("a-1", 5_000L)),
                ),
                CheckDiscount(
                    id = "d-4",
                    promotionName = "Không áp dụng",
                    scope = "ITEM",
                    source = "AUTO",
                    amountVnd = 0L,
                    allocations = listOf(CheckDiscountShare("a-1", 0L)),
                ),
            ),
        )

        val expected = listOf(
            DiscountDisplayLine(label = "Giảm buổi sáng", labelRes = null, amountVnd = 5_000L),
            DiscountDisplayLine(label = null, labelRes = R.string.sales_discount_default, amountVnd = 3_000L),
        )
        assertEquals(expected, itemDiscounts(check, "a-1"))
        assertEquals(8_000L, itemDiscountVnd(check, "a-1"))
        assertEquals(emptyList<DiscountDisplayLine>(), itemDiscounts(null, "a-1"))
        assertEquals(0L, itemDiscountVnd(null, "a-1"))
    }

    @Test
    fun summaryDeductionsOrdersAutoManualBillAndAdjustmentsAndFiltersNonPositive() {
        val check1 = Check(
            id = "c-1",
            discounts = listOf(
                CheckDiscount(id = "d-auto-1", promotionName = "KM1", scope = "ITEM", source = "AUTO", amountVnd = 5_000L),
                CheckDiscount(id = "d-man-1", promotionName = " Khách quen ", scope = "ITEM", source = "MANUAL", amountVnd = 4_000L),
                CheckDiscount(id = "d-man-blank", promotionName = "   ", scope = "ITEM", source = "MANUAL", amountVnd = 2_000L),
                CheckDiscount(id = "d-bill-1", promotionName = "Voucher 10%", scope = "BILL", source = "MANUAL", amountVnd = 10_000L),
                CheckDiscount(id = "d-bill-zero", promotionName = "Zero", scope = "BILL", source = "MANUAL", amountVnd = 0L),
            ),
            chargeAdjustments = listOf(
                ChargeAdjustment(id = "adj-w", kind = "WITHDRAWAL", amountVnd = 7_000L),
                ChargeAdjustment(id = "adj-c", kind = "CANCELLATION", amountVnd = 3_000L),
            ),
        )
        val check2 = Check(
            id = "c-2",
            discounts = listOf(
                CheckDiscount(id = "d-auto-2", promotionName = "KM2", scope = "ITEM", source = "PROMOTION", amountVnd = 3_000L),
                CheckDiscount(id = "d-man-2", promotionName = "Khách quen", scope = "ITEM", source = "MANUAL", amountVnd = 6_000L),
                CheckDiscount(id = "d-bill-blank", promotionName = "", scope = "BILL", source = "AUTO", amountVnd = 5_000L),
            ),
            chargeAdjustments = listOf(
                ChargeAdjustment(id = "adj-comp", kind = "COMP", amountVnd = 12_000L),
                ChargeAdjustment(id = "adj-c-2", kind = "CANCELLATION", amountVnd = 2_000L),
            ),
        )

        val expected = listOf(
            DiscountDisplayLine(label = null, labelRes = R.string.sales_discount_item_auto, amountVnd = 8_000L),
            DiscountDisplayLine(label = "Khách quen", labelRes = null, amountVnd = 10_000L),
            DiscountDisplayLine(label = null, labelRes = R.string.sales_discount_manual_item_default, amountVnd = 2_000L),
            DiscountDisplayLine(label = "Voucher 10%", labelRes = null, amountVnd = 10_000L),
            DiscountDisplayLine(label = null, labelRes = R.string.sales_discount_default, amountVnd = 5_000L),
            DiscountDisplayLine(
                label = null,
                labelRes = R.string.sales_adjustment_cancellation,
                amountVnd = 5_000L,
                isAdjustment = true,
            ),
            DiscountDisplayLine(
                label = null,
                labelRes = R.string.sales_adjustment_comp,
                amountVnd = 12_000L,
                isAdjustment = true,
            ),
            DiscountDisplayLine(
                label = null,
                labelRes = R.string.sales_adjustment_withdrawal,
                amountVnd = 7_000L,
                isAdjustment = true,
            ),
        )

        assertEquals(expected, summaryDeductions(listOf(check1, check2)))
        assertEquals(emptyList<DiscountDisplayLine>(), summaryDeductions(emptyList()))
    }

    @Test
    fun checkHasDiscountsRequiresPositiveDiscountAmount() {
        assertFalse(checkHasDiscounts(null))
        assertFalse(checkHasDiscounts(Check(id = "c-1")))
        assertFalse(checkHasDiscounts(Check(id = "c-1", discounts = listOf(CheckDiscount(id = "d-1", amountVnd = 0L)))))
        assertTrue(checkHasDiscounts(Check(id = "c-1", discounts = listOf(CheckDiscount(id = "d-1", amountVnd = 1L)))))
    }

    @Test
    fun isEstimateFreshForLineIncludesAutoAndManualDiscounts() {
        val line = DraftItem(
            id = "line-1",
            menuItemId = "item-1",
            name = "Cà phê sữa",
            priceVnd = 30_000L,
            quantity = 2,
            selectedOptions = listOf(SelectedOption(id = "opt-1", name = "Trân châu", surchargeVnd = 5_000L)),
        )
        // fallbackLineTotal = (30_000 + 5_000) * 2 = 70_000
        assertFalse(isEstimateFreshForLine(line, null))
        assertTrue(
            isEstimateFreshForLine(
                line,
                EstimateItem(draftItemId = "line-1", netVnd = 50_000L, discountVnd = 10_000L, manualDiscountVnd = 10_000L),
            ),
        )
        assertFalse(
            isEstimateFreshForLine(
                line,
                EstimateItem(draftItemId = "line-1", netVnd = 50_000L, discountVnd = 10_000L, manualDiscountVnd = 0L),
            ),
        )
    }
}
