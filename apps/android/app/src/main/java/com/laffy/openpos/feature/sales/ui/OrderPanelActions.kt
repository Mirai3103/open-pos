package com.laffy.openpos.feature.sales.ui

import androidx.compose.runtime.Immutable
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.ServiceMode

/** Grouped callbacks passed to the takeaway and dine-in order panels. */
@Immutable
class OrderPanelActions(
    val onLineClick: (DraftItem) -> Unit = {},
    val onSetQuantity: (DraftItem, Int) -> Unit = { _, _ -> },
    val onRemoveLine: (DraftItem) -> Unit = {},
    val onHold: () -> Unit = {},
    val onAbandonClick: () -> Unit = {},
    val onCheckout: () -> Unit = {},
    val onSubmit: () -> Unit = {},
    val onClose: () -> Unit = {},
    val onDismissNotice: () -> Unit = {},
    val onSelectMode: (ServiceMode) -> Unit = {},
    val onSelectPaymentMethod: (PaymentMethod) -> Unit = {},
    val onSelectTableClick: () -> Unit = {},
    val onNewOrder: () -> Unit = {},
    val onChangeTablesClick: () -> Unit = {},
    val onMergeClick: () -> Unit = {},
    val onClearDraftClick: () -> Unit = {},
    val onSendToBar: () -> Unit = {},
    val onWithdrawRoundClick: () -> Unit = {},
    val onCancelUnitClick: (PreparationUnit) -> Unit = {},
    val onAbandonTableClick: () -> Unit = {},
    val onBackToFloor: () -> Unit = {},
    val onGoToShift: () -> Unit = {},
    val onEditOrderNoteClick: () -> Unit = {},
    val onEditDraftItemDiscount: (DraftItem) -> Unit = {},
    val onRemoveDraftItemDiscount: (DraftItem) -> Unit = {},
    val onEditCommittedItemDiscount: (String, ManualDiscount?) -> Unit = { _, _ -> },
    val onRemoveCommittedItemDiscount: (String) -> Unit = {},
    val onEditBillDiscount: () -> Unit = {},
    val onRemoveBillDiscount: () -> Unit = {},
    val onRemoveStrandedDraftDiscount: () -> Unit = {},
)
