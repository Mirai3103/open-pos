package com.laffy.openpos.core.error

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import java.io.IOException

private val ERROR_CODE_RESOURCES: Map<String, Int> = mapOf(
    ServerErrorCodes.UNAUTHORIZED to R.string.error_unauthorized,
    ServerErrorCodes.FORBIDDEN to R.string.error_forbidden,
    ServerErrorCodes.BAD_REQUEST to R.string.error_bad_request,
    ServerErrorCodes.NOT_FOUND to R.string.error_not_found,
    ServerErrorCodes.CONFLICT to R.string.error_conflict,
    ServerErrorCodes.TOO_MANY_REQUESTS to R.string.error_too_many_requests,
    ServerErrorCodes.INTERNAL_ERROR to R.string.error_internal_error,
    ServerErrorCodes.EMPTY_RESPONSE to R.string.error_empty_response,
    ServerErrorCodes.OPEN_SALES_SHIFT_REQUIRED to R.string.error_open_sales_shift_required,
    ServerErrorCodes.SERVICE_SESSION_NOT_FOUND to R.string.error_service_session_not_found,
    ServerErrorCodes.SERVICE_SESSION_ALREADY_CLOSED to R.string.error_service_session_already_closed,
    ServerErrorCodes.EDITABLE_DRAFT_NOT_FOUND to R.string.error_editable_draft_not_found,
    ServerErrorCodes.DRAFT_ITEM_NOT_FOUND to R.string.error_draft_item_not_found,
    ServerErrorCodes.MENU_ITEM_NOT_FOUND to R.string.error_menu_item_not_found,
    ServerErrorCodes.MENU_ITEM_UNAVAILABLE to R.string.error_menu_item_unavailable,
    ServerErrorCodes.MENU_ITEM_RETIRED to R.string.error_menu_item_retired,
    ServerErrorCodes.SIZE_NOT_FOUND to R.string.error_size_not_found,
    ServerErrorCodes.SIZE_UNAVAILABLE to R.string.error_size_unavailable,
    ServerErrorCodes.SIZE_RETIRED to R.string.error_size_retired,
    ServerErrorCodes.MODIFIER_OPTION_NOT_FOUND to R.string.error_modifier_option_not_found,
    ServerErrorCodes.MODIFIER_OPTION_UNAVAILABLE to R.string.error_modifier_option_unavailable,
    ServerErrorCodes.MODIFIER_OPTION_RETIRED to R.string.error_modifier_option_retired,
    ServerErrorCodes.MODIFIER_GROUP_RETIRED to R.string.error_modifier_group_retired,
    ServerErrorCodes.MODIFIER_GROUP_UNAVAILABLE to R.string.error_modifier_group_unavailable,
    ServerErrorCodes.INVALID_PREPARATION_NOTE to R.string.error_invalid_preparation_note,
    ServerErrorCodes.INVALID_QUANTITY to R.string.error_invalid_quantity,
    ServerErrorCodes.EMPTY_DRAFT to R.string.error_empty_draft,
    ServerErrorCodes.COMMIT_MENU_ITEM_UNAVAILABLE to R.string.error_commit_menu_item_unavailable,
    ServerErrorCodes.COMMIT_MENU_ITEM_RETIRED to R.string.error_commit_menu_item_retired,
    ServerErrorCodes.COMMIT_SIZE_REQUIRED to R.string.error_commit_size_required,
    ServerErrorCodes.COMMIT_SIZE_INVALID to R.string.error_commit_size_invalid,
    ServerErrorCodes.COMMIT_SIZE_UNAVAILABLE to R.string.error_commit_size_unavailable,
    ServerErrorCodes.COMMIT_SIZE_RETIRED to R.string.error_commit_size_retired,
    ServerErrorCodes.COMMIT_MODIFIER_OPTION_INVALID to R.string.error_commit_modifier_option_invalid,
    ServerErrorCodes.COMMIT_MODIFIER_OPTION_UNAVAILABLE to R.string.error_commit_modifier_option_unavailable,
    ServerErrorCodes.COMMIT_MODIFIER_OPTION_RETIRED to R.string.error_commit_modifier_option_retired,
    ServerErrorCodes.COMMIT_MODIFIER_GROUP_INVALID to R.string.error_commit_modifier_group_invalid,
    ServerErrorCodes.COMMIT_MODIFIER_GROUP_RETIRED to R.string.error_commit_modifier_group_retired,
    ServerErrorCodes.CHECK_NOT_FOUND to R.string.error_check_not_found,
    ServerErrorCodes.CHECK_NOT_OPEN to R.string.error_check_not_open,
    ServerErrorCodes.CHECK_HAS_PAYMENT to R.string.error_check_has_payment,
    ServerErrorCodes.PAYMENT_EXCEEDS_CHECK_BALANCE to R.string.error_payment_exceeds_check_balance,
    ServerErrorCodes.INSUFFICIENT_CASH_TENDERED to R.string.error_insufficient_cash_tendered,
    ServerErrorCodes.REQUEST_CONFLICT to R.string.error_request_conflict,
    ServerErrorCodes.NOTHING_TO_SUBMIT to R.string.error_nothing_to_submit,
    ServerErrorCodes.CHECK_NOT_SETTLED_FOR_SUBMISSION to R.string.error_check_not_settled_for_submission,
    ServerErrorCodes.UNFULFILLED_PREPARATION_FOR_CLOSURE to R.string.error_unfulfilled_preparation_for_closure,
    ServerErrorCodes.UNSUBMITTED_WORK_FOR_CLOSURE to R.string.error_unsubmitted_work_for_closure,
    ServerErrorCodes.CHECK_NOT_SETTLED_FOR_CLOSURE to R.string.error_check_not_settled_for_closure,
    ServerErrorCodes.ORDER_REQUIRED_FOR_CLOSURE to R.string.error_order_required_for_closure,
    ServerErrorCodes.PENDING_REFUND_FOR_CLOSURE to R.string.error_pending_refund_for_closure,
    ServerErrorCodes.INVALID_STORED_RESULT to R.string.error_invalid_stored_result,
    ServerErrorCodes.TABLE_NOT_FOUND to R.string.error_table_not_found,
    ServerErrorCodes.DINE_IN_TABLE_SELECTION_DUPLICATE to R.string.error_dine_in_table_selection_duplicate,
    ServerErrorCodes.DINE_IN_TABLE_NOT_FOUND to R.string.error_dine_in_table_not_found,
    ServerErrorCodes.DINE_IN_TABLE_UNAVAILABLE to R.string.error_dine_in_table_unavailable,
    ServerErrorCodes.TAKEAWAY_TABLE_ASSIGNMENT_NOT_AVAILABLE to R.string.error_takeaway_table_assignment_not_available,
    ServerErrorCodes.SERVICE_MODE_LOCKED to R.string.error_service_mode_locked,
    ServerErrorCodes.NEW_ORDER_DRAFT_NOT_AVAILABLE to R.string.error_new_order_draft_not_available,
    ServerErrorCodes.NOTHING_TO_WITHDRAW to R.string.error_nothing_to_withdraw,
    ServerErrorCodes.SESSION_MERGE_SAME_SESSION to R.string.error_session_merge_same_session,
    ServerErrorCodes.SESSION_MERGE_DINE_IN_ONLY to R.string.error_session_merge_dine_in_only,
    ServerErrorCodes.SESSION_MERGE_DRAFT_PENDING to R.string.error_session_merge_draft_pending,
    ServerErrorCodes.SESSION_MERGE_ROUND_UNSUBMITTED to R.string.error_session_merge_round_unsubmitted,
    ServerErrorCodes.SESSION_MERGE_RECOVERY_PENDING to R.string.error_session_merge_recovery_pending,
    ServerErrorCodes.SESSION_MERGE_OPEN_CHECK_PAID to R.string.error_session_merge_open_check_paid,
    ServerErrorCodes.MANUAL_QR_RECEIPT_CONFIRMATION_REQUIRED to R.string.error_manual_qr_receipt_confirmation_required,
    ServerErrorCodes.PREPARATION_UNIT_NOT_FOUND to R.string.error_preparation_unit_not_found,
    ServerErrorCodes.INVALID_TRANSITION to R.string.error_invalid_transition,
    ServerErrorCodes.INVALID_PREPARATION_REASON to R.string.error_invalid_preparation_reason,
    ServerErrorCodes.SALES_SHIFT_ALREADY_OPEN to R.string.error_sales_shift_already_open,
    ServerErrorCodes.SALES_SHIFT_ALREADY_CLOSING to R.string.error_sales_shift_already_closing,
    ServerErrorCodes.SALES_SHIFT_ALREADY_CLOSED to R.string.error_sales_shift_already_closed,
    ServerErrorCodes.SALES_SHIFT_NOT_FOUND to R.string.error_sales_shift_not_found,
    ServerErrorCodes.SHIFT_RECONCILIATION_NOT_STARTED to R.string.error_shift_reconciliation_not_started,
    ServerErrorCodes.SHIFT_UNSETTLED_CHECK to R.string.error_shift_unsettled_check,
    ServerErrorCodes.SHIFT_PENDING_REFUND to R.string.error_shift_pending_refund,
    ServerErrorCodes.SHIFT_UNRESOLVED_CORRECTION to R.string.error_shift_unresolved_correction,
    ServerErrorCodes.SHIFT_AWAITING_SUBMISSION to R.string.error_shift_awaiting_submission,
    ServerErrorCodes.SHIFT_ACTIVE_SERVICE_SESSION to R.string.error_shift_active_service_session,
    ServerErrorCodes.SHIFT_RECONCILIATION_STALE to R.string.error_shift_reconciliation_stale,
    ServerErrorCodes.SHIFT_RECONCILIATION_SOURCE_CHANGED to R.string.error_shift_reconciliation_source_changed,
    ServerErrorCodes.SHIFT_CASH_RECOUNT_REQUIRED to R.string.error_shift_cash_recount_required,
    ServerErrorCodes.SHIFT_QR_RECHECK_REQUIRED to R.string.error_shift_qr_recheck_required,
    ServerErrorCodes.SHIFT_DISCREPANCY_REASON_REQUIRED to R.string.error_shift_discrepancy_reason_required,
    ServerErrorCodes.SHIFT_DISCREPANCY_REASON_UNEXPECTED to R.string.error_shift_discrepancy_reason_unexpected,
    ServerErrorCodes.SHIFT_RECONCILIATION_ATTEMPT_NOT_FOUND to R.string.error_shift_reconciliation_attempt_not_found,
    ServerErrorCodes.SHIFT_RECONCILIATION_CALCULATION_FAILED to R.string.error_shift_reconciliation_calculation_failed,
    ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE to R.string.error_manager_approval_unavailable,
    ServerErrorCodes.INVALID_INPUT to R.string.error_invalid_input,
    ServerErrorCodes.KDS_MODE_ACTIVE to R.string.error_kds_mode_active,
    ServerErrorCodes.FEATURE_DISABLED to R.string.error_feature_disabled,
    ServerErrorCodes.INVALID_ORDER_NOTE to R.string.error_invalid_order_note,
    ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED to R.string.error_discount_zero_unconfirmed,
    ServerErrorCodes.DRAFT_DISCOUNT_CONFLICT to R.string.error_draft_discount_conflict,
    ServerErrorCodes.CHECK_DISCOUNTS_LOCKED to R.string.error_check_discounts_locked,
    ServerErrorCodes.INVALID_MANUAL_DISCOUNT to R.string.error_invalid_manual_discount,
    ServerErrorCodes.DISCOUNT_REASON_REQUIRED to R.string.error_discount_reason_required,
    ServerErrorCodes.DRAFT_DISCOUNT_TARGETS_CHECK to R.string.error_draft_discount_targets_check,
    ServerErrorCodes.DISCOUNT_WOULD_CLOSE_PENDING_BILL to R.string.error_discount_would_close_pending_bill,
)

/** Maps API and transport errors to Vietnamese string resources without exposing raw server text. */
@StringRes
fun messageRes(error: Throwable): Int = when (error) {
    is PosApiException -> {
        ERROR_CODE_RESOURCES[error.code] ?: when {
            error.code == ServerErrorCodes.NETWORK_ERROR || error.isOutcomeUnknown -> R.string.error_network
            error.statusCode != null && error.statusCode >= 500 -> R.string.error_server
            else -> R.string.error_generic
        }
    }
    is IOException -> R.string.error_network
    else -> R.string.error_generic
}
