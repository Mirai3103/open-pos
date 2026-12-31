package com.laffy.openpos.feature.discount

import androidx.annotation.StringRes
import com.laffy.openpos.feature.sales.rules.ManualDiscountScope

sealed interface ManualDiscountTarget {
    val sessionId: String
    val scope: ManualDiscountScope

    data class DraftItem(override val sessionId: String, val itemId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.ITEM
    }

    data class DraftBill(override val sessionId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.BILL
    }

    data class CommittedItem(override val sessionId: String, val committedItemId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.ITEM
    }

    data class CheckBill(override val sessionId: String, val checkId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.BILL
    }
}

sealed interface ManualDiscountOutcome {
    data object Applied : ManualDiscountOutcome
    data class NeedsZeroConfirm(val discountAmountVnd: Long) : ManualDiscountOutcome
    data class Failed(@StringRes val errorRes: Int) : ManualDiscountOutcome
}
