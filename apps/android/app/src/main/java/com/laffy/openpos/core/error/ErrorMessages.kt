package com.laffy.openpos.core.error

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import java.io.IOException

private val ERROR_CODE_RESOURCES: Map<String, Int> = mapOf(
    "UNAUTHORIZED" to R.string.error_unauthorized,
    "FORBIDDEN" to R.string.error_forbidden,
    "BAD_REQUEST" to R.string.error_bad_request,
    "NOT_FOUND" to R.string.error_not_found,
    "CONFLICT" to R.string.error_conflict,
    "TOO_MANY_REQUESTS" to R.string.error_too_many_requests,
    "INTERNAL_ERROR" to R.string.error_internal_error,
    "EMPTY_RESPONSE" to R.string.error_empty_response,
    "OPEN_SALES_SHIFT_REQUIRED" to R.string.error_open_sales_shift_required,
    "SERVICE_SESSION_NOT_FOUND" to R.string.error_service_session_not_found,
    "SERVICE_SESSION_ALREADY_CLOSED" to R.string.error_service_session_already_closed,
    "EDITABLE_DRAFT_NOT_FOUND" to R.string.error_editable_draft_not_found,
    "DRAFT_ITEM_NOT_FOUND" to R.string.error_draft_item_not_found,
    "MENU_ITEM_NOT_FOUND" to R.string.error_menu_item_not_found,
    "MENU_ITEM_UNAVAILABLE" to R.string.error_menu_item_unavailable,
    "MENU_ITEM_RETIRED" to R.string.error_menu_item_retired,
    "SIZE_NOT_FOUND" to R.string.error_size_not_found,
    "SIZE_UNAVAILABLE" to R.string.error_size_unavailable,
    "SIZE_RETIRED" to R.string.error_size_retired,
    "MODIFIER_OPTION_NOT_FOUND" to R.string.error_modifier_option_not_found,
    "MODIFIER_OPTION_UNAVAILABLE" to R.string.error_modifier_option_unavailable,
    "MODIFIER_OPTION_RETIRED" to R.string.error_modifier_option_retired,
    "MODIFIER_GROUP_RETIRED" to R.string.error_modifier_group_retired,
    "MODIFIER_GROUP_UNAVAILABLE" to R.string.error_modifier_group_unavailable,
    "INVALID_PREPARATION_NOTE" to R.string.error_invalid_preparation_note,
    "INVALID_QUANTITY" to R.string.error_invalid_quantity,
    "EMPTY_DRAFT" to R.string.error_empty_draft,
    "COMMIT_MENU_ITEM_UNAVAILABLE" to R.string.error_commit_menu_item_unavailable,
    "COMMIT_MENU_ITEM_RETIRED" to R.string.error_commit_menu_item_retired,
    "COMMIT_SIZE_REQUIRED" to R.string.error_commit_size_required,
    "COMMIT_SIZE_INVALID" to R.string.error_commit_size_invalid,
    "COMMIT_SIZE_UNAVAILABLE" to R.string.error_commit_size_unavailable,
    "COMMIT_SIZE_RETIRED" to R.string.error_commit_size_retired,
    "COMMIT_MODIFIER_OPTION_INVALID" to R.string.error_commit_modifier_option_invalid,
    "COMMIT_MODIFIER_OPTION_UNAVAILABLE" to R.string.error_commit_modifier_option_unavailable,
    "COMMIT_MODIFIER_OPTION_RETIRED" to R.string.error_commit_modifier_option_retired,
    "COMMIT_MODIFIER_GROUP_INVALID" to R.string.error_commit_modifier_group_invalid,
    "COMMIT_MODIFIER_GROUP_RETIRED" to R.string.error_commit_modifier_group_retired,
    "CHECK_NOT_FOUND" to R.string.error_check_not_found,
    "CHECK_NOT_OPEN" to R.string.error_check_not_open,
    "CHECK_HAS_PAYMENT" to R.string.error_check_has_payment,
    "PAYMENT_EXCEEDS_CHECK_BALANCE" to R.string.error_payment_exceeds_check_balance,
    "INSUFFICIENT_CASH_TENDERED" to R.string.error_insufficient_cash_tendered,
    "REQUEST_CONFLICT" to R.string.error_request_conflict,
    "NOTHING_TO_SUBMIT" to R.string.error_nothing_to_submit,
    "CHECK_NOT_SETTLED_FOR_SUBMISSION" to R.string.error_check_not_settled_for_submission,
    "UNFULFILLED_PREPARATION_FOR_CLOSURE" to R.string.error_unfulfilled_preparation_for_closure,
    "UNSUBMITTED_WORK_FOR_CLOSURE" to R.string.error_unsubmitted_work_for_closure,
    "CHECK_NOT_SETTLED_FOR_CLOSURE" to R.string.error_check_not_settled_for_closure,
    "ORDER_REQUIRED_FOR_CLOSURE" to R.string.error_order_required_for_closure,
    "PENDING_REFUND_FOR_CLOSURE" to R.string.error_pending_refund_for_closure,
    "INVALID_STORED_RESULT" to R.string.error_invalid_stored_result,
    "TABLE_NOT_FOUND" to R.string.error_table_not_found,
    "DINE_IN_TABLE_SELECTION_DUPLICATE" to R.string.error_dine_in_table_selection_duplicate,
    "DINE_IN_TABLE_NOT_FOUND" to R.string.error_dine_in_table_not_found,
    "DINE_IN_TABLE_UNAVAILABLE" to R.string.error_dine_in_table_unavailable,
    "TAKEAWAY_TABLE_ASSIGNMENT_NOT_AVAILABLE" to R.string.error_takeaway_table_assignment_not_available,
    "SERVICE_MODE_LOCKED" to R.string.error_service_mode_locked,
    "NEW_ORDER_DRAFT_NOT_AVAILABLE" to R.string.error_new_order_draft_not_available,
    "NOTHING_TO_WITHDRAW" to R.string.error_nothing_to_withdraw,
    "SESSION_MERGE_SAME_SESSION" to R.string.error_session_merge_same_session,
    "SESSION_MERGE_DINE_IN_ONLY" to R.string.error_session_merge_dine_in_only,
    "SESSION_MERGE_DRAFT_PENDING" to R.string.error_session_merge_draft_pending,
    "SESSION_MERGE_ROUND_UNSUBMITTED" to R.string.error_session_merge_round_unsubmitted,
    "SESSION_MERGE_RECOVERY_PENDING" to R.string.error_session_merge_recovery_pending,
    "SESSION_MERGE_OPEN_CHECK_PAID" to R.string.error_session_merge_open_check_paid,
    "MANUAL_QR_RECEIPT_CONFIRMATION_REQUIRED" to R.string.error_manual_qr_receipt_confirmation_required,
    "PREPARATION_UNIT_NOT_FOUND" to R.string.error_preparation_unit_not_found,
    "INVALID_TRANSITION" to R.string.error_invalid_transition,
    "INVALID_PREPARATION_REASON" to R.string.error_invalid_preparation_reason,
    "SALES_SHIFT_ALREADY_OPEN" to R.string.error_sales_shift_already_open,
    "SALES_SHIFT_ALREADY_CLOSING" to R.string.error_sales_shift_already_closing,
    "SALES_SHIFT_ALREADY_CLOSED" to R.string.error_sales_shift_already_closed,
    "SALES_SHIFT_NOT_FOUND" to R.string.error_sales_shift_not_found,
    "SHIFT_RECONCILIATION_NOT_STARTED" to R.string.error_shift_reconciliation_not_started,
    "SHIFT_UNSETTLED_CHECK" to R.string.error_shift_unsettled_check,
    "SHIFT_PENDING_REFUND" to R.string.error_shift_pending_refund,
    "SHIFT_UNRESOLVED_CORRECTION" to R.string.error_shift_unresolved_correction,
    "SHIFT_AWAITING_SUBMISSION" to R.string.error_shift_awaiting_submission,
    "SHIFT_ACTIVE_SERVICE_SESSION" to R.string.error_shift_active_service_session,
    "SHIFT_RECONCILIATION_STALE" to R.string.error_shift_reconciliation_stale,
    "SHIFT_RECONCILIATION_SOURCE_CHANGED" to R.string.error_shift_reconciliation_source_changed,
    "SHIFT_CASH_RECOUNT_REQUIRED" to R.string.error_shift_cash_recount_required,
    "SHIFT_QR_RECHECK_REQUIRED" to R.string.error_shift_qr_recheck_required,
    "SHIFT_DISCREPANCY_REASON_REQUIRED" to R.string.error_shift_discrepancy_reason_required,
    "SHIFT_DISCREPANCY_REASON_UNEXPECTED" to R.string.error_shift_discrepancy_reason_unexpected,
    "SHIFT_RECONCILIATION_ATTEMPT_NOT_FOUND" to R.string.error_shift_reconciliation_attempt_not_found,
    "SHIFT_RECONCILIATION_CALCULATION_FAILED" to R.string.error_shift_reconciliation_calculation_failed,
    "MANAGER_APPROVAL_UNAVAILABLE" to R.string.error_manager_approval_unavailable,
    "INVALID_INPUT" to R.string.error_invalid_input,
    "KDS_MODE_ACTIVE" to R.string.error_kds_mode_active,
    "FEATURE_DISABLED" to R.string.error_feature_disabled,
)

/** Maps API and transport errors to Vietnamese string resources without exposing raw server text. */
@StringRes
fun messageRes(error: Throwable): Int = when (error) {
    is PosApiException -> {
        ERROR_CODE_RESOURCES[error.code] ?: when {
            error.code == "NETWORK_ERROR" || error.isOutcomeUnknown -> R.string.error_network
            error.statusCode != null && error.statusCode >= 500 -> R.string.error_server
            else -> R.string.error_generic
        }
    }
    is IOException -> R.string.error_network
    else -> R.string.error_generic
}
