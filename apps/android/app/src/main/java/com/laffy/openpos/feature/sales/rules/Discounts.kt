package com.laffy.openpos.feature.sales.rules

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.EstimateItem

private const val DISCOUNT_SCOPE_ITEM = "ITEM"
private const val DISCOUNT_SCOPE_BILL = "BILL"
private const val DISCOUNT_SOURCE_MANUAL = "MANUAL"

private const val ADJUSTMENT_KIND_CANCELLATION = "CANCELLATION"
private const val ADJUSTMENT_KIND_COMP = "COMP"
private const val ADJUSTMENT_KIND_WITHDRAWAL = "WITHDRAWAL"

data class DiscountDisplayLine(
    val label: String? = null,
    @StringRes val labelRes: Int? = null,
    val amountVnd: Long,
    val isAdjustment: Boolean = false,
)

fun itemDiscounts(check: Check?, allocationId: String): List<DiscountDisplayLine> {
    val lines = mutableListOf<DiscountDisplayLine>()
    for (discount in check?.discounts.orEmpty()) {
        if (discount.scope != DISCOUNT_SCOPE_ITEM) continue
        val sum = discount.allocations
            .filter { it.chargeAllocationId == allocationId }
            .sumOf { it.amountVnd }
        if (sum > 0L) {
            lines.add(
                DiscountDisplayLine(
                    label = discount.promotionName.takeIf { it.isNotBlank() },
                    labelRes = if (discount.promotionName.isBlank()) R.string.sales_discount_default else null,
                    amountVnd = sum,
                ),
            )
        }
    }
    return lines
}

fun itemDiscountVnd(check: Check?, allocationId: String): Long {
    return itemDiscounts(check, allocationId).sumOf { it.amountVnd }
}

fun summaryDeductions(checks: List<Check>): List<DiscountDisplayLine> {
    var autoItemSum = 0L
    val manualItemGroups = LinkedHashMap<String, Long>()
    val billLines = mutableListOf<DiscountDisplayLine>()
    var cancellationSum = 0L
    var compSum = 0L
    var withdrawalSum = 0L

    for (check in checks) {
        for (discount in check.discounts) {
            if (discount.amountVnd <= 0L) continue
            when {
                discount.scope == DISCOUNT_SCOPE_ITEM && discount.source != DISCOUNT_SOURCE_MANUAL -> {
                    autoItemSum += discount.amountVnd
                }
                discount.scope == DISCOUNT_SCOPE_ITEM && discount.source == DISCOUNT_SOURCE_MANUAL -> {
                    val key = discount.promotionName.trim()
                    manualItemGroups[key] = (manualItemGroups[key] ?: 0L) + discount.amountVnd
                }
                discount.scope == DISCOUNT_SCOPE_BILL -> {
                    billLines.add(
                        DiscountDisplayLine(
                            label = discount.promotionName.takeIf { it.isNotBlank() },
                            labelRes = if (discount.promotionName.isBlank()) R.string.sales_discount_default else null,
                            amountVnd = discount.amountVnd,
                        ),
                    )
                }
            }
        }
        for (adjustment in check.chargeAdjustments) {
            if (adjustment.amountVnd <= 0L) continue
            when (adjustment.kind) {
                ADJUSTMENT_KIND_CANCELLATION -> cancellationSum += adjustment.amountVnd
                ADJUSTMENT_KIND_COMP -> compSum += adjustment.amountVnd
                ADJUSTMENT_KIND_WITHDRAWAL -> withdrawalSum += adjustment.amountVnd
            }
        }
    }

    val result = mutableListOf<DiscountDisplayLine>()
    if (autoItemSum > 0L) {
        result.add(DiscountDisplayLine(labelRes = R.string.sales_discount_item_auto, amountVnd = autoItemSum))
    }
    for ((key, amount) in manualItemGroups) {
        if (amount <= 0L) continue
        result.add(
            DiscountDisplayLine(
                label = key.takeIf { it.isNotBlank() },
                labelRes = if (key.isBlank()) R.string.sales_discount_manual_item_default else null,
                amountVnd = amount,
            ),
        )
    }
    result.addAll(billLines)
    if (cancellationSum > 0L) {
        result.add(
            DiscountDisplayLine(
                labelRes = R.string.sales_adjustment_cancellation,
                amountVnd = cancellationSum,
                isAdjustment = true,
            ),
        )
    }
    if (compSum > 0L) {
        result.add(
            DiscountDisplayLine(
                labelRes = R.string.sales_adjustment_comp,
                amountVnd = compSum,
                isAdjustment = true,
            ),
        )
    }
    if (withdrawalSum > 0L) {
        result.add(
            DiscountDisplayLine(
                labelRes = R.string.sales_adjustment_withdrawal,
                amountVnd = withdrawalSum,
                isAdjustment = true,
            ),
        )
    }
    return result
}

fun checkHasDiscounts(check: Check?): Boolean {
    return check?.discounts.orEmpty().any { it.amountVnd > 0L }
}

fun isEstimateFreshForLine(line: DraftItem, estimateItem: EstimateItem?): Boolean {
    if (estimateItem == null) return false
    val fallbackLineTotal = ((line.priceVnd ?: 0L) + line.selectedOptions.sumOf { it.surchargeVnd }) *
        maxOf(1, line.quantity)
    return (estimateItem.netVnd + estimateItem.discountVnd + estimateItem.manualDiscountVnd) == fallbackLineTotal
}
