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
    val reconciliation: ShiftReconciliation? = null,
)

@Serializable
data class SalesShiftOpened(
    val id: String,
    val state: String,
    @SerialName("opened_at") val openedAt: String? = null,
    val opener: ShiftStaffSummary? = null,
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0L,
)

@Serializable
data class CashMovement(
    val id: String,
    @SerialName("sales_shift_id") val salesShiftId: String,
    val method: String,
    @SerialName("amount_vnd") val amountVnd: Long,
    val reason: String,
    val note: String? = null,
    val initiator: ShiftStaffSummary? = null,
    val approver: ShiftStaffSummary? = null,
    @SerialName("occurred_at") val occurredAt: String? = null,
)

@Serializable
data class CashMovementResult(
    val movement: CashMovement,
)

@Serializable
data class CashCountAttempt(
    val id: String,
    val sequence: Int,
    @SerialName("counted_cash_vnd") val countedCashVnd: Long,
    @SerialName("counted_by") val countedBy: ShiftStaffSummary? = null,
    @SerialName("counted_at") val countedAt: String? = null,
)

@Serializable
data class CashCountResult(
    @SerialName("cash_count") val cashCount: CashCountAttempt,
    val preview: ReconciliationPreview,
)

@Serializable
data class QrObservationAttempt(
    val id: String,
    val sequence: Int,
    @SerialName("observed_received_vnd") val observedReceivedVnd: Long,
    @SerialName("observed_refunded_vnd") val observedRefundedVnd: Long,
    @SerialName("observed_by") val observedBy: ShiftStaffSummary? = null,
    @SerialName("observed_at") val observedAt: String? = null,
)

@Serializable
data class QrObservationResult(
    @SerialName("qr_observation") val qrObservation: QrObservationAttempt,
    val preview: ReconciliationPreview,
)

@Serializable
data class ReconciliationDimension(
    val dimension: String,
    @SerialName("expected_vnd") val expectedVnd: Long = 0L,
    @SerialName("observed_vnd") val observedVnd: Long? = null,
    @SerialName("difference_vnd") val differenceVnd: Long? = null,
    @SerialName("recheck_required") val recheckRequired: Boolean = false,
)

@Serializable
data class ReconciliationPreview(
    val dimensions: List<ReconciliationDimension> = emptyList(),
    @SerialName("can_close") val canClose: Boolean = false,
)

@Serializable
data class ShiftReconciliation(
    val id: String,
    val starter: ShiftStaffSummary? = null,
    @SerialName("started_at") val startedAt: String? = null,
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0L,
    @SerialName("pay_in_vnd") val payInVnd: Long = 0L,
    @SerialName("pay_out_vnd") val payOutVnd: Long = 0L,
    @SerialName("cash_payment_vnd") val cashPaymentVnd: Long = 0L,
    @SerialName("cash_payment_void_vnd") val cashPaymentVoidVnd: Long = 0L,
    @SerialName("cash_refund_vnd") val cashRefundVnd: Long = 0L,
    @SerialName("expected_cash_vnd") val expectedCashVnd: Long = 0L,
    @SerialName("manual_qr_payment_vnd") val manualQrPaymentVnd: Long = 0L,
    @SerialName("manual_qr_payment_void_vnd") val manualQrPaymentVoidVnd: Long = 0L,
    @SerialName("expected_manual_qr_received_vnd") val expectedManualQrReceivedVnd: Long = 0L,
    @SerialName("manual_qr_refund_vnd") val manualQrRefundVnd: Long = 0L,
    @SerialName("pending_manual_qr_refund_vnd") val pendingManualQrRefundVnd: Long = 0L,
    @SerialName("pending_refund_vnd") val pendingRefundVnd: Long = 0L,
    @SerialName("unresolved_post_sale_adjustment_vnd") val unresolvedPostSaleAdjustmentVnd: Long = 0L,
    @SerialName("cash_counts") val cashCounts: List<CashCountAttempt> = emptyList(),
    @SerialName("qr_observations") val qrObservations: List<QrObservationAttempt> = emptyList(),
    val preview: ReconciliationPreview = ReconciliationPreview(),
)

@Serializable
data class ShiftDiscrepancyInput(
    val dimension: String,
    val reason: String,
    val note: String? = null,
)

@Serializable
data class ShiftDiscrepancy(
    val dimension: String,
    @SerialName("expected_vnd") val expectedVnd: Long = 0L,
    @SerialName("observed_vnd") val observedVnd: Long = 0L,
    @SerialName("difference_vnd") val differenceVnd: Long = 0L,
    val reason: String,
    val note: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
)

@Serializable
data class ClosedShiftDetail(
    val id: String,
    val opener: ShiftStaffSummary? = null,
    val closer: ShiftStaffSummary? = null,
    val starter: ShiftStaffSummary? = null,
    val approver: ShiftStaffSummary? = null,
    @SerialName("opened_at") val openedAt: String? = null,
    @SerialName("closed_at") val closedAt: String? = null,
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0L,
    @SerialName("pay_in_vnd") val payInVnd: Long = 0L,
    @SerialName("pay_out_vnd") val payOutVnd: Long = 0L,
    @SerialName("expected_cash_vnd") val expectedCashVnd: Long = 0L,
    @SerialName("observed_cash_vnd") val observedCashVnd: Long = 0L,
    @SerialName("cash_difference_vnd") val cashDifferenceVnd: Long = 0L,
    @SerialName("expected_manual_qr_received_vnd") val expectedManualQrReceivedVnd: Long = 0L,
    @SerialName("observed_manual_qr_received_vnd") val observedManualQrReceivedVnd: Long = 0L,
    @SerialName("manual_qr_received_difference_vnd") val manualQrReceivedDifferenceVnd: Long = 0L,
    @SerialName("expected_manual_qr_refunded_vnd") val expectedManualQrRefundedVnd: Long = 0L,
    @SerialName("observed_manual_qr_refunded_vnd") val observedManualQrRefundedVnd: Long = 0L,
    @SerialName("manual_qr_refunded_difference_vnd") val manualQrRefundedDifferenceVnd: Long = 0L,
    @SerialName("has_discrepancy") val hasDiscrepancy: Boolean = false,
    val discrepancies: List<ShiftDiscrepancy> = emptyList(),
)

@Serializable
data class ShiftDetailHeader(
    val id: String,
    val state: String,
    @SerialName("opened_at") val openedAt: String? = null,
    @SerialName("closed_at") val closedAt: String? = null,
    val opener: ShiftStaffSummary? = null,
    val closer: ShiftStaffSummary? = null,
    val approver: ShiftStaffSummary? = null,
)

@Serializable
data class ShiftDetailSalesSummary(
    @SerialName("completed_sales_count") val completedSalesCount: Long = 0,
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("gross_sales_vnd") val grossSalesVnd: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("comp_vnd") val compVnd: Long = 0,
    @SerialName("prior_shift_comp_vnd") val priorShiftCompVnd: Long = 0,
    @SerialName("cancelled_vnd") val cancelledVnd: Long = 0,
    @SerialName("refunded_vnd") val refundedVnd: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
    @SerialName("average_order_value_vnd") val averageOrderValueVnd: Long? = null,
    @SerialName("cancelled_units") val cancelledUnits: Long = 0,
    @SerialName("wasted_units") val wastedUnits: Long = 0,
    @SerialName("remake_units") val remakeUnits: Long = 0,
)

@Serializable
data class ShiftDetailDrawer(
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0,
    @SerialName("pay_in_vnd") val payInVnd: Long = 0,
    @SerialName("pay_out_vnd") val payOutVnd: Long = 0,
    @SerialName("cash_payment_vnd") val cashPaymentVnd: Long = 0,
    @SerialName("cash_payment_void_vnd") val cashPaymentVoidVnd: Long = 0,
    @SerialName("cash_refund_vnd") val cashRefundVnd: Long = 0,
    @SerialName("expected_cash_vnd") val expectedCashVnd: Long = 0,
    @SerialName("observed_cash_vnd") val observedCashVnd: Long? = null,
    @SerialName("cash_difference_vnd") val cashDifferenceVnd: Long? = null,
    @SerialName("manual_qr_payment_vnd") val manualQrPaymentVnd: Long = 0,
    @SerialName("manual_qr_payment_void_vnd") val manualQrPaymentVoidVnd: Long = 0,
    @SerialName("expected_manual_qr_received_vnd") val expectedManualQrReceivedVnd: Long = 0,
    @SerialName("observed_manual_qr_received_vnd") val observedManualQrReceivedVnd: Long? = null,
    @SerialName("manual_qr_received_difference_vnd") val manualQrReceivedDifferenceVnd: Long? = null,
    @SerialName("manual_qr_refund_vnd") val manualQrRefundVnd: Long = 0,
    @SerialName("observed_manual_qr_refunded_vnd") val observedManualQrRefundedVnd: Long? = null,
    @SerialName("manual_qr_refunded_difference_vnd") val manualQrRefundedDifferenceVnd: Long? = null,
)

@Serializable
data class ShiftPaymentMethodBreakdown(
    val method: String = "",
    @SerialName("received_vnd") val receivedVnd: Long = 0,
    @SerialName("received_count") val receivedCount: Long = 0,
    @SerialName("refunded_vnd") val refundedVnd: Long = 0,
    @SerialName("refunded_count") val refundedCount: Long = 0,
    @SerialName("net_collected_vnd") val netCollectedVnd: Long = 0,
    @SerialName("share_pct") val sharePct: Double? = null,
)

@Serializable
data class ShiftServiceModeBreakdown(
    @SerialName("service_mode") val serviceMode: String = "",
    @SerialName("sales_count") val salesCount: Long = 0,
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
    @SerialName("average_order_value_vnd") val averageOrderValueVnd: Long? = null,
    @SerialName("share_pct") val sharePct: Double? = null,
)

@Serializable
data class ShiftCategoryItemRow(
    @SerialName("item_name") val itemName: String = "",
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("gross_revenue_vnd") val grossRevenueVnd: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("comp_vnd") val compVnd: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
)

@Serializable
data class ShiftCategoryBreakdown(
    @SerialName("category_name") val categoryName: String = "",
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("gross_revenue_vnd") val grossRevenueVnd: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("comp_vnd") val compVnd: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
    @SerialName("share_pct") val sharePct: Double? = null,
    val items: List<ShiftCategoryItemRow> = emptyList(),
)

@Serializable
data class ShiftPromotionRow(
    @SerialName("promotion_id") val promotionId: String = "",
    @SerialName("promotion_name") val promotionName: String = "",
    @SerialName("bill_count") val billCount: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
)

@Serializable
data class ShiftPromotionsSummary(
    val promotions: List<ShiftPromotionRow> = emptyList(),
    @SerialName("no_promotion_sales_count") val noPromotionSalesCount: Long = 0,
    @SerialName("no_promotion_net_revenue_vnd") val noPromotionNetRevenueVnd: Long = 0,
)

@Serializable
data class ShiftManualDiscountStaffRow(
    @SerialName("staff_identity_id") val staffIdentityId: String = "",
    @SerialName("display_name") val displayName: String = "",
    @SerialName("bill_count") val billCount: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
)

@Serializable
data class ShiftDetailCashMovement(
    val id: String = "",
    @SerialName("occurred_at") val occurredAt: String? = null,
    val method: String = "",
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String = "",
    val note: String? = null,
    @SerialName("initiated_by") val initiatedBy: ShiftStaffSummary? = null,
    @SerialName("approved_by") val approvedBy: ShiftStaffSummary? = null,
)

@Serializable
data class ShiftDetailOrderRow(
    @SerialName("completed_sale_id") val completedSaleId: String = "",
    @SerialName("service_session_id") val serviceSessionId: String = "",
    @SerialName("service_number") val serviceNumber: String = "",
    @SerialName("service_mode") val serviceMode: String = "",
    @SerialName("table_names") val tableNames: List<String> = emptyList(),
    @SerialName("net_total_vnd") val netTotalVnd: Long = 0,
    @SerialName("post_sale_comp_vnd") val postSaleCompVnd: Long = 0,
    @SerialName("payment_methods") val paymentMethods: List<String> = emptyList(),
    @SerialName("completed_at") val completedAt: String? = null,
)

@Serializable
data class ShiftUnpaidItemRow(
    @SerialName("item_name") val itemName: String = "",
    @SerialName("size_name") val sizeName: String? = null,
    val quantity: Long = 0,
    @SerialName("line_total_vnd") val lineTotalVnd: Long = 0,
)

@Serializable
data class ShiftUnpaidSessionRow(
    @SerialName("service_session_id") val serviceSessionId: String = "",
    @SerialName("service_number") val serviceNumber: String = "",
    @SerialName("service_mode") val serviceMode: String = "",
    @SerialName("table_names") val tableNames: List<String> = emptyList(),
    @SerialName("opened_at") val openedAt: String? = null,
    @SerialName("unpaid_total_vnd") val unpaidTotalVnd: Long = 0,
    @SerialName("items_count") val itemsCount: Long = 0,
    val items: List<ShiftUnpaidItemRow> = emptyList(),
)

@Serializable
data class ShiftUnpaidSummary(
    @SerialName("sessions_count") val sessionsCount: Long = 0,
    @SerialName("items_count") val itemsCount: Long = 0,
    @SerialName("unpaid_total_vnd") val unpaidTotalVnd: Long = 0,
    val sessions: List<ShiftUnpaidSessionRow> = emptyList(),
)

@Serializable
data class ShiftDetail(
    val shift: ShiftDetailHeader,
    @SerialName("sales_summary") val salesSummary: ShiftDetailSalesSummary = ShiftDetailSalesSummary(),
    val drawer: ShiftDetailDrawer = ShiftDetailDrawer(),
    @SerialName("payment_methods") val paymentMethods: List<ShiftPaymentMethodBreakdown> = emptyList(),
    @SerialName("service_modes") val serviceModes: List<ShiftServiceModeBreakdown> = emptyList(),
    val categories: List<ShiftCategoryBreakdown> = emptyList(),
    val promotions: ShiftPromotionsSummary = ShiftPromotionsSummary(),
    @SerialName("manual_discounts") val manualDiscounts: List<ShiftManualDiscountStaffRow> = emptyList(),
    @SerialName("cash_movements") val cashMovements: List<ShiftDetailCashMovement> = emptyList(),
    val orders: List<ShiftDetailOrderRow> = emptyList(),
    val unpaid: ShiftUnpaidSummary = ShiftUnpaidSummary(),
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
    @SerialName("order_note") val orderNote: String? = null,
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
data class ManualDiscount(
    val kind: String,
    val value: Long,
    val reason: String,
)

@Serializable
data class Draft(
    val id: String? = null,
    val state: String? = null,
    @SerialName("check_target") val checkTarget: String? = null,
    @SerialName("manual_discount") val manualDiscount: ManualDiscount? = null,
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
    @SerialName("manual_discount") val manualDiscount: ManualDiscount? = null,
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
    val source: String? = null,
)

@Serializable
data class EstimateItem(
    @SerialName("draft_item_id") val draftItemId: String,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("manual_discount_vnd") val manualDiscountVnd: Long = 0,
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
    @SerialName("discounts_locked") val discountsLocked: Boolean = false,
    @SerialName("manual_discount") val manualDiscount: ManualDiscount? = null,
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
    val source: String = "",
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
    val reason: String? = null,
    val note: String? = null,
)

@Serializable
data class UnitModifier(
    @SerialName("group_name") val groupName: String = "",
    @SerialName("option_name") val optionName: String = "",
)

@Serializable
data class Allocation(
    val id: String? = null,
    val name: String,
    @SerialName("committed_quantity") val committedQuantity: Int? = null,
    @SerialName("allocated_quantity") val allocatedQuantity: Int? = null,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    @SerialName("size_name") val sizeName: String? = null,
    @SerialName("preparation_note") val preparationNote: String? = null,
    val modifiers: List<UnitModifier> = emptyList(),
    val submitted: Boolean = false,
    val withdrawn: Boolean = false,
    @SerialName("committed_item_id") val committedItemId: String? = null,
    @SerialName("manual_discount") val manualDiscount: ManualDiscount? = null,
)

@Serializable
data class PaymentVoid(
    val id: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String? = null,
    val note: String? = null,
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
    @SerialName("transaction_reference") val transactionReference: String? = null,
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
    val modifiers: List<UnitModifier> = emptyList(),
    @SerialName("preparation_note") val preparationNote: String? = null,
    val priority: String? = null,
    @SerialName("station_name") val stationName: String? = null,
)

@Serializable
data class FulfillUnitOutcome(
    @SerialName("preparation_unit_id") val preparationUnitId: String,
    val status: String,
    val code: String? = null,
)

@Serializable
data class FulfillUnitsResult(
    val outcomes: List<FulfillUnitOutcome> = emptyList(),
)

@Serializable
data class PostSaleComp(
    val id: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String? = null,
    val note: String? = null,
    @SerialName("occurred_at") val occurredAt: String? = null,
)

@Serializable
data class PostSaleCorrection(
    val adjustment: ChargeAdjustment,
    val comp: PostSaleComp,
    val refunds: List<Refund> = emptyList(),
    @SerialName("outstanding_refund_vnd") val outstandingRefundVnd: Long = 0,
)

@Serializable
data class CompletedSale(
    val id: String? = null,
    @SerialName("service_session_id") val serviceSessionId: String? = null,
    @SerialName("service_number") val serviceNumber: String? = null,
    @SerialName("service_mode") val serviceMode: String? = null,
    val state: String? = null,
    @SerialName("order_note") val orderNote: String? = null,
    @SerialName("service_session_opened_at") val serviceSessionOpenedAt: String? = null,
    @SerialName("completed_by_display_name") val completedByName: String? = null,
    @SerialName("completed_at") val completedAt: String? = null,
    val checks: List<CompletedSaleCheck> = emptyList(),
    @SerialName("table_names") val tableNames: List<String> = emptyList(),
    @SerialName("post_sale_corrections") val postSaleCorrections: List<PostSaleCorrection> = emptyList(),
)

@Serializable
data class CompletedSaleCheck(
    val id: String,
    val state: String? = null,
    @SerialName("charge_vnd") val chargeVnd: Long = 0,
    @SerialName("base_charge_vnd") val baseChargeVnd: Long? = null,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    val discounts: List<CheckDiscount> = emptyList(),
    @SerialName("total_applied_vnd") val totalAppliedVnd: Long = 0,
    @SerialName("total_voided_vnd") val totalVoidedVnd: Long = 0,
    @SerialName("total_refunded_vnd") val totalRefundedVnd: Long = 0,
    @SerialName("effective_received_vnd") val effectiveReceivedVnd: Long = 0,
    @SerialName("balance_vnd") val balanceVnd: Long = 0,
    @SerialName("pending_refund_vnd") val pendingRefundVnd: Long = 0,
    val allocations: List<Allocation> = emptyList(),
    val payments: List<Payment> = emptyList(),
    @SerialName("charge_adjustments") val chargeAdjustments: List<ChargeAdjustment> = emptyList(),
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
