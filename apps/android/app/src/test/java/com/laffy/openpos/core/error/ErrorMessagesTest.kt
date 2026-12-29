package com.laffy.openpos.core.error

import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class ErrorMessagesTest {
    @Test
    fun knownCodeUsesWebWording() {
        val error = PosApiException(409, "INSUFFICIENT_CASH_TENDERED", "server text")
        assertEquals(R.string.error_insufficient_cash_tendered, messageRes(error))
    }

    @Test
    fun unknownCodeNeverShowsServerText() {
        val error = PosApiException(400, "SOMETHING_NEW", "raw server text")
        assertEquals(R.string.error_generic, messageRes(error))
    }

    @Test
    fun networkAndServerErrorsHaveTheirOwnText() {
        val network = PosApiException(null, "NETWORK_ERROR", "offline")
        val gateway = PosApiException(503, "UNAVAILABLE", "down")
        val server = PosApiException(500, "UNKNOWN_SERVER_CODE", "boom")

        assertEquals(R.string.error_network, messageRes(network))
        assertEquals(R.string.error_network, messageRes(gateway))
        assertEquals(R.string.error_server, messageRes(server))
    }

    @Test
    fun part2ErrorCodesMapToDistinctNonGenericResources() {
        val expected = mapOf(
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
        )

        val resolved = expected.map { (code, expectedResId) ->
            val resId = messageRes(PosApiException(409, code, "raw server text"))
            assertEquals("Unexpected resource mapping for $code", expectedResId, resId)
            assertNotEquals("Expected non-generic mapping for $code", R.string.error_generic, resId)
            assertNotEquals("Expected non-network mapping for $code", R.string.error_network, resId)
            assertNotEquals("Expected non-server mapping for $code", R.string.error_server, resId)
            resId
        }

        assertEquals(
            "All 18 Part 2 error codes should map to distinct string resources",
            18,
            resolved.toSet().size,
        )
    }

    @Test
    fun part3ShiftErrorCodesMapToDistinctNonGenericResources() {
        val expected = mapOf(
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
        )

        val resolved = expected.map { (code, expectedResId) ->
            val resId = messageRes(PosApiException(409, code, "raw server text"))
            assertEquals("Unexpected resource mapping for $code", expectedResId, resId)
            assertNotEquals("Expected non-generic mapping for $code", R.string.error_generic, resId)
            assertNotEquals("Expected non-network mapping for $code", R.string.error_network, resId)
            assertNotEquals("Expected non-server mapping for $code", R.string.error_server, resId)
            resId
        }

        assertEquals(
            "All 20 Part 3 shift error codes should map to distinct string resources",
            20,
            resolved.toSet().size,
        )
    }

    @Test
    fun part3AFeatureAndKdsErrorCodesMapToDistinctNonGenericResources() {
        val kdsRes = messageRes(PosApiException(409, "KDS_MODE_ACTIVE", "raw"))
        val disabledRes = messageRes(PosApiException(403, "FEATURE_DISABLED", "raw"))

        assertEquals(R.string.error_kds_mode_active, kdsRes)
        assertEquals(R.string.error_feature_disabled, disabledRes)
        assertNotEquals(kdsRes, disabledRes)
        assertNotEquals(R.string.error_generic, kdsRes)
        assertNotEquals(R.string.error_generic, disabledRes)
    }

    @Test
    fun part3BManualDiscountAndOrderNoteErrorCodesMapToDistinctNonGenericResources() {
        val expected = mapOf(
            "INVALID_ORDER_NOTE" to R.string.error_invalid_order_note,
            "DISCOUNT_ZERO_UNCONFIRMED" to R.string.error_discount_zero_unconfirmed,
            "DRAFT_DISCOUNT_CONFLICT" to R.string.error_draft_discount_conflict,
            "CHECK_DISCOUNTS_LOCKED" to R.string.error_check_discounts_locked,
            "INVALID_MANUAL_DISCOUNT" to R.string.error_invalid_manual_discount,
            "DISCOUNT_REASON_REQUIRED" to R.string.error_discount_reason_required,
            "DRAFT_DISCOUNT_TARGETS_CHECK" to R.string.error_draft_discount_targets_check,
            "DISCOUNT_WOULD_CLOSE_PENDING_BILL" to R.string.error_discount_would_close_pending_bill,
        )

        val resolved = expected.map { (code, expectedResId) ->
            val resId = messageRes(PosApiException(409, code, "raw server text"))
            assertEquals("Unexpected resource mapping for $code", expectedResId, resId)
            assertNotEquals("Expected non-generic mapping for $code", R.string.error_generic, resId)
            assertNotEquals("Expected non-network mapping for $code", R.string.error_network, resId)
            assertNotEquals("Expected non-server mapping for $code", R.string.error_server, resId)
            resId
        }

        assertEquals(
            "All 8 Part 3B error codes should map to distinct string resources",
            8,
            resolved.toSet().size,
        )
    }
}
