package com.laffy.openpos.core.network

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class HealthStatus(
    val status: String,
    val database: String,
    val version: String,
    val time: String,
)

data class NewDraftItem(
    val menuItemId: String,
    val sizeId: String?,
    val optionIds: List<String>,
    val note: String,
)

@Serializable
data class StaffProfile(
    val id: String,
    @SerialName("display_name") val displayName: String,
    @SerialName("login_code") val loginCode: String,
    val enabled: Boolean = true,
    val roles: List<String> = emptyList(),
    val capabilities: List<String> = emptyList(),
)

@Serializable
data class SignInResult(
    val token: String,
    val staff: StaffProfile,
)

@Serializable
data class AuthSession(
    val state: String,
    @SerialName("staff_id") val staffId: String? = null,
    @SerialName("display_name") val displayName: String? = null,
    @SerialName("login_code") val loginCode: String? = null,
    val roles: List<String> = emptyList(),
    val capabilities: List<String> = emptyList(),
    val workspace: String? = null,
)

@Serializable
data class ShiftStaffSummary(
    val id: String,
    @SerialName("display_name") val displayName: String,
    @SerialName("login_code") val loginCode: String,
)

@Serializable
data class CurrentShift(
    val id: String,
    val state: String,
    @SerialName("opened_at") val openedAt: String? = null,
    val opener: ShiftStaffSummary? = null,
)

@Serializable
data class MenuCategory(
    val id: String,
    val name: String,
    val icon: String? = null,
    val items: List<MenuItem> = emptyList(),
)

@Serializable
data class MenuItem(
    val id: String,
    val name: String,
    @SerialName("category_id") val categoryId: String? = null,
    val code: String? = null,
    val badge: String? = null,
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("price_vnd") val priceVnd: Long? = null,
    val sizes: List<MenuSize> = emptyList(),
    @SerialName("modifier_groups") val modifierGroups: List<ModifierGroup> = emptyList(),
)

@Serializable
data class MenuSize(
    val id: String,
    val name: String,
    @SerialName("price_vnd") val priceVnd: Long = 0,
)

@Serializable
data class ModifierGroup(
    val id: String,
    val name: String,
    @SerialName("min_selections") val minSelections: Int = 0,
    @SerialName("max_selections") val maxSelections: Int = 0,
    @SerialName("default_option_ids") val defaultOptionIds: List<String> = emptyList(),
    val options: List<ModifierOption> = emptyList(),
)

@Serializable
data class ModifierOption(
    val id: String,
    val name: String,
    @SerialName("surcharge_vnd") val surchargeVnd: Long = 0,
)

@Serializable
internal data class SellableMenuResponse(
    val categories: List<MenuCategory> = emptyList(),
)

@Serializable
data class TableOccupant(
    @SerialName("service_session_id") val serviceSessionId: String,
    @SerialName("service_number") val serviceNumber: String = "",
)

@Serializable
data class TableOverviewRow(
    val id: String,
    val name: String,
    val available: Boolean = true,
    @SerialName("current_service_sessions") val currentServiceSessions: List<TableOccupant> = emptyList(),
)

@Serializable
data class VietQrBeneficiary(
    @SerialName("bank_bin") val bankBin: String,
    @SerialName("bank_short_name") val bankShortName: String = "",
    @SerialName("account_number") val accountNumber: String,
    @SerialName("account_name") val accountName: String = "",
)

@Serializable
data class StoreProfile(
    @SerialName("store_name") val storeName: String,
    val address: String = "",
    val hotline: String = "",
    @SerialName("transfer_prefix") val transferPrefix: String = "",
    val vietqr: VietQrBeneficiary? = null,
)

@Serializable
data class ServiceSession(
    val id: String,
    @SerialName("service_number") val serviceNumber: String? = null,
    @SerialName("service_mode") val serviceMode: String? = null,
    val state: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("merged_into_service_session_id") val mergedInto: String? = null,
    @SerialName("sales_shift_id") val salesShiftId: String? = null,
    @SerialName("awaiting_submission") val awaitingSubmission: Boolean = false,
    @SerialName("awaiting_submission_committed_item_ids")
    val awaitingSubmissionCommittedItemIds: List<String> = emptyList(),
    val draft: Draft? = null,
    val checks: List<Check> = emptyList(),
    val orders: List<Order> = emptyList(),
    @SerialName("preparation_units") val preparationUnits: List<PreparationUnit> = emptyList(),
    val tables: List<SessionTable> = emptyList(),
)

@Serializable
data class SessionTable(
    val id: String,
    val name: String,
)

@Serializable
data class Draft(
    val id: String? = null,
    val state: String? = null,
    @SerialName("check_target") val checkTarget: String? = null,
    val items: List<DraftItem> = emptyList(),
    val estimate: Estimate? = null,
)

@Serializable
data class DraftItem(
    val id: String,
    @SerialName("menu_item_id") val menuItemId: String,
    val name: String,
    @SerialName("size_id") val sizeId: String? = null,
    @SerialName("size_name") val sizeName: String? = null,
    @SerialName("size_temporarily_unavailable") val sizeTemporarilyUnavailable: Boolean = false,
    @SerialName("price_vnd") val priceVnd: Long? = null,
    val quantity: Int = 0,
    @SerialName("preparation_note") val preparationNote: String? = null,
    @SerialName("selected_modifier_options") val selectedOptions: List<SelectedOption> = emptyList(),
    val available: Boolean = true,
    @SerialName("unavailable_reason") val unavailableReason: String? = null,
)

@Serializable
data class SelectedOption(
    val id: String,
    @SerialName("group_id") val groupId: String? = null,
    @SerialName("group_name") val groupName: String? = null,
    val name: String,
    @SerialName("surcharge_vnd") val surchargeVnd: Long = 0,
    @SerialName("temporarily_unavailable") val temporarilyUnavailable: Boolean = false,
)

@Serializable
data class Estimate(
    @SerialName("draft_subtotal_vnd") val draftSubtotalVnd: Long = 0,
    @SerialName("added_charge_vnd") val addedChargeVnd: Long = 0,
    @SerialName("check_charge_vnd") val checkChargeVnd: Long? = null,
    val discounts: List<Discount> = emptyList(),
    val items: List<EstimateItem> = emptyList(),
)

@Serializable
data class Discount(
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    @SerialName("promotion_name") val promotionName: String? = null,
    val scope: String? = null,
)

@Serializable
data class EstimateItem(
    @SerialName("draft_item_id") val draftItemId: String,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("net_vnd") val netVnd: Long = 0,
)

@Serializable
data class Check(
    val id: String,
    val state: String? = null,
    @SerialName("merged_into_check_id") val mergedInto: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("balance_vnd") val balanceVnd: Long = 0,
    @SerialName("charge_vnd") val chargeVnd: Long = 0,
    @SerialName("base_charge_vnd") val baseChargeVnd: Long? = null,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("total_applied_vnd") val totalAppliedVnd: Long = 0,
    @SerialName("total_refunded_vnd") val totalRefundedVnd: Long = 0,
    @SerialName("total_voided_vnd") val totalVoidedVnd: Long = 0,
    @SerialName("effective_received_vnd") val effectiveReceivedVnd: Long = 0,
    @SerialName("pending_refund_vnd") val pendingRefundVnd: Long = 0,
    @SerialName("transfer_reference") val transferReference: String? = null,
    val allocations: List<Allocation> = emptyList(),
    val payments: List<Payment> = emptyList(),
    val refunds: List<Refund> = emptyList(),
    val discounts: List<CheckDiscount> = emptyList(),
    @SerialName("charge_adjustments") val chargeAdjustments: List<ChargeAdjustment> = emptyList(),
)

@Serializable
data class CheckDiscountShare(
    @SerialName("charge_allocation_id") val chargeAllocationId: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
)

@Serializable
data class CheckDiscount(
    val id: String,
    @SerialName("promotion_name") val promotionName: String = "",
    val scope: String = "",
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val allocations: List<CheckDiscountShare> = emptyList(),
)

@Serializable
data class ChargeAdjustment(
    val id: String,
    val kind: String = "",
    val scope: String = "",
    @SerialName("charge_allocation_id") val chargeAllocationId: String? = null,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
)

@Serializable
data class Allocation(
    val id: String? = null,
    val name: String,
    @SerialName("allocated_quantity") val allocatedQuantity: Int? = null,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    @SerialName("size_name") val sizeName: String? = null,
    @SerialName("preparation_note") val preparationNote: String? = null,
    val submitted: Boolean = false,
    val withdrawn: Boolean = false,
    @SerialName("committed_item_id") val committedItemId: String? = null,
)

@Serializable
data class PaymentVoid(
    val id: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String? = null,
)

@Serializable
data class Payment(
    val id: String? = null,
    val method: String? = null,
    @SerialName("received_at") val receivedAt: String? = null,
    @SerialName("applied_amount_vnd") val appliedAmountVnd: Long = 0,
    @SerialName("cash_tendered_vnd") val cashTenderedVnd: Long? = null,
    @SerialName("change_due_vnd") val changeDueVnd: Long? = null,
    @SerialName("transaction_reference") val transactionReference: String? = null,
    val void: PaymentVoid? = null,
)

@Serializable
data class RefundCompletion(
    val id: String,
    @SerialName("completed_at") val completedAt: String? = null,
)

@Serializable
data class Refund(
    val id: String? = null,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val method: String? = null,
    val state: String? = null,
    val reason: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
    val completion: RefundCompletion? = null,
)

@Serializable
data class Order(
    val id: String,
    @SerialName("order_draft_id") val orderDraftId: String? = null,
    @SerialName("submitted_at") val submittedAt: String? = null,
    val items: List<OrderItem> = emptyList(),
)

@Serializable
data class OrderItem(
    val id: String,
    @SerialName("committed_item_id") val committedItemId: String? = null,
)

@Serializable
data class PreparationUnit(
    val id: String,
    val state: String? = null,
    @SerialName("item_name") val itemName: String? = null,
    @SerialName("size_name") val sizeName: String? = null,
    @SerialName("unit_number") val unitNumber: Int? = null,
    @SerialName("order_item_id") val orderItemId: String? = null,
)

@Serializable
data class CompletedSale(
    val id: String? = null,
    @SerialName("service_session_id") val serviceSessionId: String? = null,
    @SerialName("service_number") val serviceNumber: String? = null,
    @SerialName("service_mode") val serviceMode: String? = null,
    val state: String? = null,
    @SerialName("completed_at") val completedAt: String? = null,
    val checks: List<CompletedSaleCheck> = emptyList(),
    @SerialName("table_names") val tableNames: List<String> = emptyList(),
)

@Serializable
data class CompletedSaleCheck(
    val id: String,
    val state: String? = null,
    @SerialName("charge_vnd") val chargeVnd: Long = 0,
    @SerialName("base_charge_vnd") val baseChargeVnd: Long? = null,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("effective_received_vnd") val effectiveReceivedVnd: Long = 0,
    @SerialName("balance_vnd") val balanceVnd: Long = 0,
    @SerialName("pending_refund_vnd") val pendingRefundVnd: Long = 0,
    val allocations: List<Allocation> = emptyList(),
    val payments: List<Payment> = emptyList(),
    val refunds: List<Refund> = emptyList(),
)

@Serializable
data class ChangeSignal(
    val cursor: String = "",
    val topics: List<String> = emptyList(),
    val reset: Boolean = false,
)

@Serializable
internal data class ApiEnvelopeError(
    val code: String = "UNKNOWN",
    val message: String = "",
)

@Serializable
internal data class ApiEnvelope<T>(
    val success: Boolean = false,
    val data: T? = null,
    val error: ApiEnvelopeError? = null,
)
