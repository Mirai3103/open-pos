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
}
