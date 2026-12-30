package com.laffy.openpos.core.network

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.net.InetSocketAddress

class PosApiClientTest {
    private lateinit var server: HttpServer

    private data class RecordedRequest(
        val method: String,
        val path: String,
        val authHeader: String?,
        val body: String,
        val query: String? = null,
    )

    @Before
    fun startServer() {
        server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
    }

    @After
    fun stopServer() {
        server.stop(0)
    }

    private fun serve(path: String, code: Int, body: String) {
        server.createContext(path) { exchange ->
            val bytes = body.encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(code, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.start()
    }

    private fun serveCapture(
        path: String,
        code: Int,
        body: String,
    ): MutableList<RecordedRequest> {
        val captured = mutableListOf<RecordedRequest>()
        server.createContext(path) { exchange ->
            val requestBody = exchange.requestBody.readBytes().decodeToString()
            captured += RecordedRequest(
                method = exchange.requestMethod,
                path = exchange.requestURI.rawPath,
                authHeader = exchange.requestHeaders.getFirst("Authorization"),
                body = requestBody,
                query = exchange.requestURI.rawQuery,
            )
            val bytes = body.encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(code, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.start()
        return captured
    }

    private fun baseUrl(): String = "http://127.0.0.1:${server.address.port}"

    private fun authenticatedClient(): PosApiClient = PosApiClient(
        baseUrl = baseUrl(),
        token = { "tok-123" },
    )

    @Test
    fun healthParsesResponseAndIgnoresUnknownFields() {
        serve(
            "/health",
            200,
            """{"status":"healthy","database":"up","version":"1.2.3","time":"2026-12-28T00:00:00Z","extra":"ignored"}""",
        )
        val client = PosApiClient("${baseUrl()}/")

        val health = runBlocking { client.health() }

        assertEquals("healthy", health.status)
        assertEquals("up", health.database)
        assertEquals("1.2.3", health.version)
        assertEquals("2026-12-28T00:00:00Z", health.time)
    }

    @Test
    fun healthThrowsPosApiExceptionOnHttpError() {
        serve("/health", 503, """{"status":"unhealthy","database":"down"}""")
        val client = PosApiClient(baseUrl())

        val error = assertThrows(PosApiException::class.java) {
            runBlocking { client.health() }
        }
        assertEquals(503, error.statusCode)
    }

    @Test
    fun healthThrowsPosApiExceptionOnMalformedJson() {
        serve("/health", 200, "not json")
        val client = PosApiClient(baseUrl())

        val error = assertThrows(PosApiException::class.java) {
            runBlocking { client.health() }
        }
        assertTrue(error.message.orEmpty().contains("unexpected response body"))
    }

    @Test
    fun tablesOverviewParsesTablesAndOccupants() {
        val captured = serveCapture(
            "/api/v1/tables/overview",
            200,
            """
            {
              "success": true,
              "data": [
                {
                  "id": "tbl-1",
                  "name": "Bàn 1",
                  "available": true,
                  "current_service_sessions": [
                    {"service_session_id": "sess-1", "service_number": "A001"}
                  ]
                },
                {
                  "id": "tbl-2",
                  "name": "Bàn 2",
                  "available": false,
                  "current_service_sessions": []
                }
              ]
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val rows = runBlocking { client.tablesOverview() }

        assertEquals(1, captured.size)
        assertEquals("GET", captured[0].method)
        assertEquals("/api/v1/tables/overview", captured[0].path)
        assertEquals("Bearer tok-123", captured[0].authHeader)
        assertEquals(2, rows.size)
        assertEquals("tbl-1", rows[0].id)
        assertEquals("Bàn 1", rows[0].name)
        assertTrue(rows[0].available)
        assertEquals(1, rows[0].currentServiceSessions.size)
        assertEquals("sess-1", rows[0].currentServiceSessions[0].serviceSessionId)
        assertEquals("A001", rows[0].currentServiceSessions[0].serviceNumber)
        assertEquals("tbl-2", rows[1].id)
        assertFalse(rows[1].available)
        assertTrue(rows[1].currentServiceSessions.isEmpty())
    }

    @Test
    fun storeProfileParsesVietQrBeneficiary() {
        val captured = serveCapture(
            "/api/v1/store/profile",
            200,
            """
            {
              "success": true,
              "data": {
                "store_name": "Cà Phê Sáng",
                "address": "123 Lê Lợi",
                "hotline": "0901234567",
                "transfer_prefix": "CFS",
                "vietqr": {
                  "bank_bin": "970436",
                  "bank_short_name": "Vietcombank",
                  "account_number": "0123456789",
                  "account_name": "NGUYEN VAN A"
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val profile = runBlocking { client.storeProfile() }

        assertEquals(1, captured.size)
        assertEquals("GET", captured[0].method)
        assertEquals("/api/v1/store/profile", captured[0].path)
        assertEquals("Cà Phê Sáng", profile.storeName)
        assertEquals("123 Lê Lợi", profile.address)
        assertEquals("0901234567", profile.hotline)
        assertEquals("CFS", profile.transferPrefix)
        assertEquals("970436", profile.vietqr?.bankBin)
        assertEquals("Vietcombank", profile.vietqr?.bankShortName)
        assertEquals("0123456789", profile.vietqr?.accountNumber)
        assertEquals("NGUYEN VAN A", profile.vietqr?.accountName)
    }

    @Test
    fun storeProfileAllowsNullVietQr() {
        serveCapture(
            "/api/v1/store/profile",
            200,
            """{"success":true,"data":{"store_name":"Quán Nhỏ","vietqr":null}}""",
        )
        val client = authenticatedClient()

        val profile = runBlocking { client.storeProfile() }

        assertEquals("Quán Nhỏ", profile.storeName)
        assertNull(profile.vietqr)
    }

    @Test
    fun startDineInSendsTableIdsIncludingEmptyArrayAndParsesExtendedSessionDtos() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/dine-in",
            201,
            """
            {
              "success": true,
              "data": {
                "id": "sess-10",
                "service_number": "B010",
                "service_mode": "DINE_IN",
                "state": "ACTIVE",
                "tables": [{"id": "tbl-1", "name": "Bàn 1"}],
                "checks": [
                  {
                    "id": "chk-1",
                    "state": "OPEN",
                    "charge_vnd": 45000,
                    "discount_vnd": 5000,
                    "discounts": [
                      {
                        "id": "disc-1",
                        "promotion_name": "Giảm 10%",
                        "scope": "ITEM",
                        "amount_vnd": 5000,
                        "allocations": [
                          {"charge_allocation_id": "alloc-1", "amount_vnd": 5000}
                        ]
                      }
                    ],
                    "charge_adjustments": [
                      {
                        "id": "adj-1",
                        "kind": "CANCELLATION",
                        "scope": "LIVE",
                        "charge_allocation_id": "alloc-1",
                        "amount_vnd": 25000
                      }
                    ],
                    "allocations": [
                      {
                        "id": "alloc-1",
                        "committed_item_id": "ci-1",
                        "name": "Cà phê sữa",
                        "allocated_quantity": 2,
                        "amount_vnd": 50000,
                        "submitted": true
                      }
                    ],
                    "payments": [
                      {
                        "id": "pay-1",
                        "method": "MANUAL_QR",
                        "applied_amount_vnd": 45000,
                        "transaction_reference": "CFS-B010",
                        "void": {
                          "id": "void-1",
                          "amount_vnd": 45000,
                          "reason": "WRONG_AMOUNT"
                        }
                      }
                    ],
                    "refunds": [
                      {
                        "id": "ref-1",
                        "amount_vnd": 25000,
                        "method": "CASH",
                        "state": "COMPLETED",
                        "completion": {
                          "id": "comp-1",
                          "completed_at": "2026-12-28T10:00:00Z"
                        }
                      }
                    ]
                  }
                ],
                "preparation_units": [
                  {
                    "id": "pu-1",
                    "order_item_id": "oi-1",
                    "state": "QUEUED",
                    "item_name": "Cà phê sữa",
                    "unit_number": 1
                  }
                ]
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val first = runBlocking { client.startDineIn(listOf("tbl-1", "tbl-2"), "req-1") }
        runBlocking { client.startDineIn(emptyList(), "req-2") }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/dine-in", captured[0].path)
        assertEquals("""{"request_id":"req-1","table_ids":["tbl-1","tbl-2"]}""", captured[0].body)
        assertEquals("""{"request_id":"req-2","table_ids":[]}""", captured[1].body)

        val check = first.checks.single()
        assertEquals("ci-1", check.allocations.single().committedItemId)
        assertEquals("CFS-B010", check.payments.single().transactionReference)
        assertEquals("void-1", check.payments.single().void?.id)
        assertEquals(45_000L, check.payments.single().void?.amountVnd)
        assertEquals("WRONG_AMOUNT", check.payments.single().void?.reason)
        assertEquals("comp-1", check.refunds.single().completion?.id)
        assertEquals("2026-12-28T10:00:00Z", check.refunds.single().completion?.completedAt)
        assertEquals("disc-1", check.discounts.single().id)
        assertEquals("Giảm 10%", check.discounts.single().promotionName)
        assertEquals("ITEM", check.discounts.single().scope)
        assertEquals(5_000L, check.discounts.single().amountVnd)
        assertEquals("alloc-1", check.discounts.single().allocations.single().chargeAllocationId)
        assertEquals(5_000L, check.discounts.single().allocations.single().amountVnd)
        assertEquals("adj-1", check.chargeAdjustments.single().id)
        assertEquals("CANCELLATION", check.chargeAdjustments.single().kind)
        assertEquals("LIVE", check.chargeAdjustments.single().scope)
        assertEquals("alloc-1", check.chargeAdjustments.single().chargeAllocationId)
        assertEquals(25_000L, check.chargeAdjustments.single().amountVnd)
        assertEquals("oi-1", first.preparationUnits.single().orderItemId)
    }

    @Test
    fun setSessionTablesUsesPutAndAlwaysSerializesEmptyTableIds() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/sess-1/tables",
            200,
            """{"success":true,"data":{"id":"sess-1","service_mode":"DINE_IN","tables":[]}}""",
        )
        val client = authenticatedClient()

        runBlocking { client.setSessionTables("sess-1", listOf("tbl-3"), "req-t1") }
        runBlocking { client.setSessionTables("sess-1", emptyList(), "req-t2") }

        assertEquals(2, captured.size)
        assertEquals("PUT", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/sess-1/tables", captured[0].path)
        assertEquals("""{"request_id":"req-t1","table_ids":["tbl-3"]}""", captured[0].body)
        assertEquals("PUT", captured[1].method)
        assertEquals("""{"request_id":"req-t2","table_ids":[]}""", captured[1].body)
    }

    @Test
    fun setServiceModeUsesPutAndSendsServiceMode() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/sess-2/service-mode",
            200,
            """{"success":true,"data":{"id":"sess-2","service_mode":"TAKEAWAY"}}""",
        )
        val client = authenticatedClient()

        val updated = runBlocking { client.setServiceMode("sess-2", "TAKEAWAY", "req-sm") }

        assertEquals(1, captured.size)
        assertEquals("PUT", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/sess-2/service-mode", captured[0].path)
        assertEquals("""{"request_id":"req-sm","service_mode":"TAKEAWAY"}""", captured[0].body)
        assertEquals("TAKEAWAY", updated.serviceMode)
    }

    @Test
    fun startNewDraftPostsRequestIdToDraftEndpoint() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/sess-3/draft",
            200,
            """{"success":true,"data":{"id":"sess-3","draft":{"id":"draft-2","state":"EDITABLE"}}}""",
        )
        val client = authenticatedClient()

        val updated = runBlocking { client.startNewDraft("sess-3", "req-nd") }

        assertEquals(1, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/sess-3/draft", captured[0].path)
        assertEquals("""{"request_id":"req-nd"}""", captured[0].body)
        assertEquals("draft-2", updated.draft?.id)
    }

    @Test
    fun clearDraftPostsRequestIdToDraftClearEndpoint() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/sess-4/draft/clear",
            200,
            """{"success":true,"data":{"id":"sess-4","draft":{"id":"draft-1","items":[]}}}""",
        )
        val client = authenticatedClient()

        val updated = runBlocking { client.clearDraft("sess-4", "req-cd") }

        assertEquals(1, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/sess-4/draft/clear", captured[0].path)
        assertEquals("""{"request_id":"req-cd"}""", captured[0].body)
        assertTrue(updated.draft?.items.orEmpty().isEmpty())
    }

    @Test
    fun withdrawRoundPostsReasonAndOptionalNote() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/sess-5/withdraw-round",
            200,
            """{"success":true,"data":{"id":"sess-5"}}""",
        )
        val client = authenticatedClient()

        runBlocking { client.withdrawRound("sess-5", "OTHER", "Khách đổi ý", "req-w1") }
        runBlocking { client.withdrawRound("sess-5", "CUSTOMER_REQUEST", null, "req-w2") }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/sess-5/withdraw-round", captured[0].path)
        assertEquals(
            """{"request_id":"req-w1","reason":"OTHER","note":"Khách đổi ý"}""",
            captured[0].body,
        )
        assertEquals(
            """{"request_id":"req-w2","reason":"CUSTOMER_REQUEST"}""",
            captured[1].body,
        )
    }

    @Test
    fun mergeSessionsPostsIntoServiceSessionId() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/sess-absorbed/merge",
            200,
            """{"success":true,"data":{"id":"sess-survivor","tables":[{"id":"tbl-1","name":"Bàn 1"},{"id":"tbl-2","name":"Bàn 2"}]}}""",
        )
        val client = authenticatedClient()

        val survivor = runBlocking {
            client.mergeSessions("sess-absorbed", "sess-survivor", "req-merge")
        }

        assertEquals(1, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/sess-absorbed/merge", captured[0].path)
        assertEquals(
            """{"request_id":"req-merge","into_service_session_id":"sess-survivor"}""",
            captured[0].body,
        )
        assertEquals("sess-survivor", survivor.id)
        assertEquals(2, survivor.tables.size)
    }

    @Test
    fun payManualQrAlwaysSerializesReceiptObservedInBankAppTrue() {
        val captured = serveCapture(
            "/api/v1/sales/checks/chk-9/payments/manual-qr",
            200,
            """{"success":true,"data":{"id":"sess-9"}}""",
        )
        val client = authenticatedClient()

        val updated = runBlocking { client.payManualQr("chk-9", 65_000L, "req-qr") }

        assertEquals(1, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/checks/chk-9/payments/manual-qr", captured[0].path)
        assertEquals(
            """{"request_id":"req-qr","applied_amount_vnd":65000,"receipt_observed_in_bank_app":true}""",
            captured[0].body,
        )
        assertEquals("sess-9", updated.id)
    }

    @Test
    fun cancelPreparationUnitPostsKindCancellationAndUnitIds() {
        val captured = serveCapture(
            "/api/v1/preparation/units/cancel",
            200,
            """{"success":true,"data":{"outcomes":[]}}""",
        )
        val client = authenticatedClient()

        runBlocking {
            client.cancelPreparationUnit("pu-7", "CUSTOMER_REQUEST", null, "req-c1")
            client.cancelPreparationUnit("pu-8", "OTHER", "Hết sữa", "req-c2")
        }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/preparation/units/cancel", captured[0].path)
        assertEquals(
            """{"request_id":"req-c1","preparation_unit_ids":["pu-7"],"kind":"CANCELLATION","reason":"CUSTOMER_REQUEST"}""",
            captured[0].body,
        )
        assertEquals(
            """{"request_id":"req-c2","preparation_unit_ids":["pu-8"],"kind":"CANCELLATION","reason":"OTHER","note":"Hết sữa"}""",
            captured[1].body,
        )
    }

    @Test
    fun abandonDefaultsToCustomerRequestAndAcceptsCustomReason() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/sess-a/abandon",
            200,
            """{"success":true,"data":{"id":"sess-a","state":"ABANDONED"}}""",
        )
        val client = authenticatedClient()

        runBlocking { client.abandon("sess-a", "req-a1") }
        runBlocking { client.abandon("sess-a", "req-a2", reason = "CUSTOMER_LEFT") }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/sess-a/abandon", captured[0].path)
        assertEquals("""{"request_id":"req-a1","reason":"CUSTOMER_REQUEST"}""", captured[0].body)
        assertEquals("""{"request_id":"req-a2","reason":"CUSTOMER_LEFT"}""", captured[1].body)
    }

    @Test
    fun closeParsesCompletedSaleTableNames() {
        serveCapture(
            "/api/v1/sales/service-sessions/sess-c/close",
            201,
            """{"success":true,"data":{"id":"sale-1","service_session_id":"sess-c","service_mode":"DINE_IN","table_names":["Bàn 1","Bàn 2"]}}""",
        )
        val client = authenticatedClient()

        val sale = runBlocking { client.close("sess-c", "req-close") }

        assertEquals(listOf("Bàn 1", "Bàn 2"), sale.tableNames)
    }

    @Test
    fun currentShiftParsesClosingReconciliationSnapshot() {
        val captured = serveCapture(
            "/api/v1/shifts/current",
            200,
            """
            {
              "success": true,
              "data": {
                "id": "sh-1",
                "state": "CLOSING",
                "opened_at": "2026-12-28T07:00:00Z",
                "opener": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                "reconciliation": {
                  "id": "rec-1",
                  "starter": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                  "started_at": "2026-12-28T15:00:00Z",
                  "opening_float_vnd": 1000000,
                  "pay_in_vnd": 200000,
                  "pay_out_vnd": 100000,
                  "cash_payment_vnd": 500000,
                  "cash_payment_void_vnd": 50000,
                  "cash_refund_vnd": 50000,
                  "expected_cash_vnd": 1500000,
                  "manual_qr_payment_vnd": 350000,
                  "manual_qr_payment_void_vnd": 50000,
                  "expected_manual_qr_received_vnd": 300000,
                  "manual_qr_refund_vnd": 25000,
                  "pending_manual_qr_refund_vnd": 0,
                  "pending_refund_vnd": 0,
                  "unresolved_post_sale_adjustment_vnd": 0,
                  "cash_counts": [
                    {
                      "id": "cc-1",
                      "sequence": 1,
                      "counted_cash_vnd": 1490000,
                      "counted_by": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                      "counted_at": "2026-12-28T15:00:00Z"
                    }
                  ],
                  "qr_observations": [
                    {
                      "id": "qr-1",
                      "sequence": 1,
                      "observed_received_vnd": 300000,
                      "observed_refunded_vnd": 25000,
                      "observed_by": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                      "observed_at": "2026-12-28T15:02:00Z"
                    }
                  ],
                  "preview": {
                    "dimensions": [
                      {
                        "dimension": "CASH",
                        "expected_vnd": 1500000,
                        "observed_vnd": 1490000,
                        "difference_vnd": -10000,
                        "recheck_required": true
                      },
                      {
                        "dimension": "MANUAL_QR_RECEIVED",
                        "expected_vnd": 300000,
                        "observed_vnd": 300000,
                        "difference_vnd": 0,
                        "recheck_required": false
                      },
                      {
                        "dimension": "MANUAL_QR_REFUNDED",
                        "expected_vnd": 25000,
                        "observed_vnd": 25000,
                        "difference_vnd": 0,
                        "recheck_required": false
                      }
                    ],
                    "can_close": false
                  }
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val shift = runBlocking { client.currentShift() }

        assertEquals(1, captured.size)
        assertEquals("GET", captured[0].method)
        assertEquals("/api/v1/shifts/current", captured[0].path)
        assertEquals("sh-1", shift?.id)
        assertEquals("CLOSING", shift?.state)
        val recon = shift?.reconciliation
        assertEquals("rec-1", recon?.id)
        assertEquals(1_000_000L, recon?.openingFloatVnd)
        assertEquals(1_500_000L, recon?.expectedCashVnd)
        assertEquals(300_000L, recon?.expectedManualQrReceivedVnd)
        assertEquals(25_000L, recon?.manualQrRefundVnd)
        assertEquals(1, recon?.cashCounts?.size)
        assertEquals("cc-1", recon?.cashCounts?.single()?.id)
        assertEquals(1, recon?.cashCounts?.single()?.sequence)
        assertEquals(1_490_000L, recon?.cashCounts?.single()?.countedCashVnd)
        assertEquals(1, recon?.qrObservations?.size)
        assertEquals("qr-1", recon?.qrObservations?.single()?.id)
        assertEquals(300_000L, recon?.qrObservations?.single()?.observedReceivedVnd)
        assertEquals(25_000L, recon?.qrObservations?.single()?.observedRefundedVnd)
        assertEquals(3, recon?.preview?.dimensions?.size)
        assertEquals("CASH", recon?.preview?.dimensions?.get(0)?.dimension)
        assertEquals(-10_000L, recon?.preview?.dimensions?.get(0)?.differenceVnd)
        assertTrue(recon?.preview?.dimensions?.get(0)?.recheckRequired == true)
        assertFalse(recon?.preview?.canClose == true)
    }

    @Test
    fun openShiftPostsOpeningFloatIncludingExplicitZero() {
        val captured = serveCapture(
            "/api/v1/shifts",
            201,
            """
            {
              "success": true,
              "data": {
                "id": "sh-1",
                "state": "OPEN",
                "opened_at": "2026-12-28T07:00:00Z",
                "opener": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                "opening_float_vnd": 1000000
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val opened = runBlocking { client.openShift(1_000_000L, "req-open") }
        runBlocking { client.openShift(0L, "req-open-zero") }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/shifts", captured[0].path)
        assertEquals("""{"request_id":"req-open","opening_float_vnd":1000000}""", captured[0].body)
        assertEquals("""{"request_id":"req-open-zero","opening_float_vnd":0}""", captured[1].body)
        assertEquals("sh-1", opened.id)
        assertEquals("OPEN", opened.state)
        assertEquals(1_000_000L, opened.openingFloatVnd)
        assertEquals("Lan", opened.opener?.displayName)
    }

    @Test
    fun recordCashMovementPostsExpectedFieldsAndOptionalNote() {
        val captured = serveCapture(
            "/api/v1/shifts/sh-1/cash-movements",
            201,
            """
            {
              "success": true,
              "data": {
                "movement": {
                  "id": "cm-1",
                  "sales_shift_id": "sh-1",
                  "method": "PAY_IN",
                  "amount_vnd": 200000,
                  "reason": "OTHER",
                  "note": "Bổ sung tiền lẻ",
                  "initiator": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                  "approver": {"id": "st-2", "display_name": "Minh", "login_code": "QL01"},
                  "occurred_at": "2026-12-28T09:00:00Z"
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val result = runBlocking {
            client.recordCashMovement(
                shiftId = "sh-1",
                method = "PAY_IN",
                amountVnd = 200_000L,
                reason = "OTHER",
                note = "Bổ sung tiền lẻ",
                approverLoginCode = "QL01",
                managerPin = "1234",
                requestId = "req-cm-1",
            )
        }
        runBlocking {
            client.recordCashMovement(
                shiftId = "sh-1",
                method = "PAY_OUT",
                amountVnd = 500_000L,
                reason = "SAFE_DROP",
                note = null,
                approverLoginCode = "QL01",
                managerPin = "1234",
                requestId = "req-cm-2",
            )
        }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/shifts/sh-1/cash-movements", captured[0].path)
        assertEquals(
            """{"request_id":"req-cm-1","method":"PAY_IN","amount_vnd":200000,"reason":"OTHER","note":"Bổ sung tiền lẻ","approver_login_code":"QL01","manager_pin":"1234"}""",
            captured[0].body,
        )
        assertEquals(
            """{"request_id":"req-cm-2","method":"PAY_OUT","amount_vnd":500000,"reason":"SAFE_DROP","approver_login_code":"QL01","manager_pin":"1234"}""",
            captured[1].body,
        )
        assertEquals("cm-1", result.movement.id)
        assertEquals("sh-1", result.movement.salesShiftId)
        assertEquals("PAY_IN", result.movement.method)
        assertEquals(200_000L, result.movement.amountVnd)
        assertEquals("OTHER", result.movement.reason)
        assertEquals("Bổ sung tiền lẻ", result.movement.note)
        assertEquals("QL01", result.movement.approver?.loginCode)
    }

    @Test
    fun startReconciliationPostsCountedCashAndDecodesClosingShift() {
        val captured = serveCapture(
            "/api/v1/shifts/sh-1/reconciliation",
            201,
            """
            {
              "success": true,
              "data": {
                "id": "sh-1",
                "state": "CLOSING",
                "opened_at": "2026-12-28T07:00:00Z",
                "reconciliation": {
                  "id": "rec-1",
                  "expected_cash_vnd": 1500000,
                  "cash_counts": [
                    {"id": "cc-1", "sequence": 1, "counted_cash_vnd": 1500000}
                  ],
                  "qr_observations": [],
                  "preview": {"dimensions": [], "can_close": false}
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val closing = runBlocking { client.startReconciliation("sh-1", 1_500_000L, "req-rec") }
        runBlocking { client.startReconciliation("sh-1", 0L, "req-rec-zero") }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/shifts/sh-1/reconciliation", captured[0].path)
        assertEquals("""{"request_id":"req-rec","counted_cash_vnd":1500000}""", captured[0].body)
        assertEquals("""{"request_id":"req-rec-zero","counted_cash_vnd":0}""", captured[1].body)
        assertEquals("CLOSING", closing.state)
        assertEquals("rec-1", closing.reconciliation?.id)
        assertEquals(1_500_000L, closing.reconciliation?.expectedCashVnd)
    }

    @Test
    fun recordCashCountPostsCountedCashAndDecodesCashCountResult() {
        val captured = serveCapture(
            "/api/v1/shifts/sh-1/reconciliation/cash-counts",
            201,
            """
            {
              "success": true,
              "data": {
                "cash_count": {
                  "id": "cc-2",
                  "sequence": 2,
                  "counted_cash_vnd": 1500000,
                  "counted_at": "2026-12-28T15:05:00Z"
                },
                "preview": {
                  "dimensions": [
                    {
                      "dimension": "CASH",
                      "expected_vnd": 1500000,
                      "observed_vnd": 1500000,
                      "difference_vnd": 0,
                      "recheck_required": false
                    }
                  ],
                  "can_close": true
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val result = runBlocking { client.recordCashCount("sh-1", 1_500_000L, "req-cc") }
        runBlocking { client.recordCashCount("sh-1", 0L, "req-cc-zero") }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/shifts/sh-1/reconciliation/cash-counts", captured[0].path)
        assertEquals("""{"request_id":"req-cc","counted_cash_vnd":1500000}""", captured[0].body)
        assertEquals("""{"request_id":"req-cc-zero","counted_cash_vnd":0}""", captured[1].body)
        assertEquals("cc-2", result.cashCount.id)
        assertEquals(2, result.cashCount.sequence)
        assertEquals(1_500_000L, result.cashCount.countedCashVnd)
        assertTrue(result.preview.canClose)
    }

    @Test
    fun recordQrObservationAlwaysSerializesZeroAmountsAndDecodesResult() {
        val captured = serveCapture(
            "/api/v1/shifts/sh-1/reconciliation/qr-observations",
            201,
            """
            {
              "success": true,
              "data": {
                "qr_observation": {
                  "id": "qr-1",
                  "sequence": 1,
                  "observed_received_vnd": 300000,
                  "observed_refunded_vnd": 0,
                  "observed_at": "2026-12-28T15:06:00Z"
                },
                "preview": {
                  "dimensions": [
                    {
                      "dimension": "MANUAL_QR_RECEIVED",
                      "expected_vnd": 300000,
                      "observed_vnd": 300000,
                      "difference_vnd": 0,
                      "recheck_required": false
                    },
                    {
                      "dimension": "MANUAL_QR_REFUNDED",
                      "expected_vnd": 0,
                      "observed_vnd": 0,
                      "difference_vnd": 0,
                      "recheck_required": false
                    }
                  ],
                  "can_close": true
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val result = runBlocking { client.recordQrObservation("sh-1", 300_000L, 0L, "req-qr") }

        assertEquals(1, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/shifts/sh-1/reconciliation/qr-observations", captured[0].path)
        assertEquals(
            """{"request_id":"req-qr","observed_received_vnd":300000,"observed_refunded_vnd":0}""",
            captured[0].body,
        )
        assertEquals("qr-1", result.qrObservation.id)
        assertEquals(300_000L, result.qrObservation.observedReceivedVnd)
        assertEquals(0L, result.qrObservation.observedRefundedVnd)
        assertTrue(result.preview.canClose)
    }

    @Test
    fun closeShiftSerializesEmptyDiscrepanciesForExactCloseAndApprovalForDiscrepantClose() {
        val captured = serveCapture(
            "/api/v1/shifts/sh-1/close",
            200,
            """
            {
              "success": true,
              "data": {
                "id": "sh-1",
                "opener": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                "closer": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                "starter": {"id": "st-1", "display_name": "Lan", "login_code": "TH01"},
                "approver": {"id": "st-2", "display_name": "Minh", "login_code": "QL01"},
                "opened_at": "2026-12-28T07:00:00Z",
                "closed_at": "2026-12-28T15:10:00Z",
                "opening_float_vnd": 1000000,
                "pay_in_vnd": 200000,
                "pay_out_vnd": 100000,
                "expected_cash_vnd": 1500000,
                "observed_cash_vnd": 1490000,
                "cash_difference_vnd": -10000,
                "expected_manual_qr_received_vnd": 300000,
                "observed_manual_qr_received_vnd": 300000,
                "manual_qr_received_difference_vnd": 0,
                "expected_manual_qr_refunded_vnd": 0,
                "observed_manual_qr_refunded_vnd": 0,
                "manual_qr_refunded_difference_vnd": 0,
                "has_discrepancy": true,
                "discrepancies": [
                  {
                    "dimension": "CASH",
                    "expected_vnd": 1500000,
                    "observed_vnd": 1490000,
                    "difference_vnd": -10000,
                    "reason": "OTHER",
                    "note": "Thối nhầm",
                    "created_at": "2026-12-28T15:10:00Z"
                  }
                ]
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        runBlocking {
            client.closeShift(
                shiftId = "sh-1",
                finalCashCountId = "cc-1",
                finalQrObservationId = "qr-1",
                discrepancies = emptyList(),
                approverLoginCode = null,
                managerPin = null,
                requestId = "req-close-exact",
            )
        }
        val detail = runBlocking {
            client.closeShift(
                shiftId = "sh-1",
                finalCashCountId = "cc-2",
                finalQrObservationId = "qr-1",
                discrepancies = listOf(
                    ShiftDiscrepancyInput(dimension = "CASH", reason = "OTHER", note = "Thối nhầm"),
                ),
                approverLoginCode = "QL01",
                managerPin = "1234",
                requestId = "req-close-disc",
            )
        }

        assertEquals(2, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/shifts/sh-1/close", captured[0].path)
        assertEquals(
            """{"request_id":"req-close-exact","final_cash_count_id":"cc-1","final_qr_observation_id":"qr-1","discrepancies":[]}""",
            captured[0].body,
        )
        assertEquals(
            """{"request_id":"req-close-disc","final_cash_count_id":"cc-2","final_qr_observation_id":"qr-1","discrepancies":[{"dimension":"CASH","reason":"OTHER","note":"Thối nhầm"}],"approver_login_code":"QL01","manager_pin":"1234"}""",
            captured[1].body,
        )
        assertEquals("sh-1", detail.id)
        assertEquals(-10_000L, detail.cashDifferenceVnd)
        assertTrue(detail.hasDiscrepancy)
        assertEquals("QL01", detail.approver?.loginCode)
        assertEquals(1, detail.discrepancies.size)
        assertEquals("OTHER", detail.discrepancies.single().reason)
        assertEquals("Thối nhầm", detail.discrepancies.single().note)
    }

    @Test
    fun managerApprovalUnavailableDoesNotInvokeOnAuthFailure() {
        var authFailures = 0
        server.createContext("/api/v1/shifts/sh-1/cash-movements") { exchange ->
            val bytes = """{"success":false,"error":{"code":"MANAGER_APPROVAL_UNAVAILABLE","message":"bad pin"}}""".encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(403, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.createContext("/api/v1/shifts/sh-1/close") { exchange ->
            val bytes = """{"success":false,"error":{"code":"MANAGER_APPROVAL_UNAVAILABLE","message":"bad pin"}}""".encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(403, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.createContext("/api/v1/shifts/sh-2/cash-movements") { exchange ->
            val bytes = """{"success":false,"error":{"code":"FORBIDDEN","message":"no cap"}}""".encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(403, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.start()

        val client = PosApiClient(
            baseUrl = baseUrl(),
            token = { "tok-123" },
            onAuthFailure = { _, _ -> authFailures++ },
        )

        val cashErr = assertThrows(PosApiException::class.java) {
            runBlocking {
                client.recordCashMovement("sh-1", "PAY_IN", 100_000L, "ADD_CHANGE_FUND", null, "QL01", "0000", "req-1")
            }
        }
        assertEquals(403, cashErr.statusCode)
        assertEquals(ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE, cashErr.code)
        assertEquals(0, authFailures)

        val closeErr = assertThrows(PosApiException::class.java) {
            runBlocking {
                client.closeShift(
                    "sh-1",
                    "cc-2",
                    "qr-1",
                    listOf(ShiftDiscrepancyInput("CASH", "UNEXPLAINED")),
                    "QL01",
                    "0000",
                    "req-2",
                )
            }
        }
        assertEquals(403, closeErr.statusCode)
        assertEquals(ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE, closeErr.code)
        assertEquals(0, authFailures)

        val forbiddenErr = assertThrows(PosApiException::class.java) {
            runBlocking {
                client.recordCashMovement("sh-2", "PAY_IN", 100_000L, "ADD_CHANGE_FUND", null, "QL01", "1234", "req-3")
            }
        }
        assertEquals(403, forbiddenErr.statusCode)
        assertEquals(ServerErrorCodes.FORBIDDEN, forbiddenErr.code)
        assertEquals(1, authFailures)
    }

    @Test
    fun featuresFetchesStoreFeatureMap() {
        val captured = serveCapture(
            "/api/v1/features",
            200,
            """{"success":true,"data":{"kds":false,"blind_shift_count":true}}""",
        )

        val features = runBlocking { authenticatedClient().features() }

        assertEquals(mapOf("kds" to false, "blind_shift_count" to true), features)
        assertEquals("GET", captured.single().method)
        assertEquals("Bearer tok-123", captured.single().authHeader)
    }

    @Test
    fun fulfillPreparationUnitsPostsBodyAndParsesOutcomes() {
        val captured = serveCapture(
            "/api/v1/preparation/units/fulfill",
            200,
            """{"success":true,"data":{"outcomes":[
                {"preparation_unit_id":"u-1","status":"FULFILLED"},
                {"preparation_unit_id":"u-2","status":"FAILED","code":"INVALID_TRANSITION"}
            ]}}""",
        )

        val result = runBlocking {
            authenticatedClient().fulfillPreparationUnits(
                unitIds = listOf("u-1", "u-2"),
                requestId = "req-1",
            )
        }

        assertEquals("POST", captured.single().method)
        assertTrue(captured.single().body.contains(""""request_id":"req-1""""))
        assertTrue(captured.single().body.contains(""""preparation_unit_ids":["u-1","u-2"]"""))
        assertEquals(2, result.outcomes.size)
        assertEquals(FulfillUnitOutcome("u-1", "FULFILLED", null), result.outcomes[0])
        assertEquals(FulfillUnitOutcome("u-2", "FAILED", "INVALID_TRANSITION"), result.outcomes[1])
    }

    @Test
    fun featureDisabled403DoesNotTriggerAuthFailure() {
        serve(
            "/api/v1/features",
            403,
            """{"success":false,"error":{"code":"FEATURE_DISABLED","message":"off"}}""",
        )
        var authFailures = 0
        val client = PosApiClient(
            baseUrl = baseUrl(),
            token = { "tok-123" },
            onAuthFailure = { _, _ -> authFailures += 1 },
        )

        val error = assertThrows(PosApiException::class.java) {
            runBlocking { client.features() }
        }

        assertEquals(403, error.statusCode)
        assertEquals(ServerErrorCodes.FEATURE_DISABLED, error.code)
        assertEquals(0, authFailures)
    }

    @Test
    fun shiftDetailForbiddenDoesNotInvokeOnAuthFailureWhileRealAuthFailuresDo() {
        fun respond(exchange: HttpExchange, code: Int, body: String) {
            val bytes = body.encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(code, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.createContext("/api/v1/reports/shifts/sh-blind/detail") { exchange ->
            respond(exchange, 403, """{"success":false,"error":{"code":"FORBIDDEN","message":"blind count active"}}""")
        }
        server.createContext("/api/v1/reports/shifts/sh-expired/detail") { exchange ->
            respond(exchange, 401, """{"success":false,"error":{"code":"UNAUTHORIZED","message":"expired"}}""")
        }
        server.createContext("/api/v1/shifts/current") { exchange ->
            respond(exchange, 403, """{"success":false,"error":{"code":"FORBIDDEN","message":"no cap"}}""")
        }
        server.start()

        var authFailures = 0
        val client = PosApiClient(
            baseUrl = baseUrl(),
            token = { "tok-123" },
            onAuthFailure = { _, _ -> authFailures += 1 },
        )

        val shiftErr = assertThrows(PosApiException::class.java) {
            runBlocking { client.shiftDetail("sh-blind") }
        }
        assertEquals(403, shiftErr.statusCode)
        assertEquals(ServerErrorCodes.FORBIDDEN, shiftErr.code)
        assertEquals(0, authFailures)

        val expiredErr = assertThrows(PosApiException::class.java) {
            runBlocking { client.shiftDetail("sh-expired") }
        }
        assertEquals(401, expiredErr.statusCode)
        assertEquals(1, authFailures)

        val currentErr = assertThrows(PosApiException::class.java) {
            runBlocking { client.currentShift() }
        }
        assertEquals(403, currentErr.statusCode)
        assertEquals(2, authFailures)
    }

    @Test
    fun sessionDecodesOrderNoteAndPreparationUnitDetails() {
        serve(
            "/api/v1/sales/service-sessions/s-1",
            200,
            """{"success":true,"data":{
                "id":"s-1",
                "service_number":"105",
                "service_mode":"DINE_IN",
                "state":"ACTIVE",
                "order_note":"Khách ngồi ngoài sân",
                "checks":[{"id":"c-1","state":"OPEN","allocations":[{
                    "id":"a-1","name":"Trà đào","committed_quantity":2,"allocated_quantity":2,
                    "amount_vnd":70000,"submitted":false,"withdrawn":false,
                    "modifiers":[{"group_name":"Đá","option_name":"Ít đá"}]
                }]}],
                "preparation_units":[{
                    "id":"u-1","order_item_id":"oi-1","unit_number":1,"state":"QUEUED",
                    "item_name":"Cà phê sữa","size_name":"Lớn","priority":"REMAKE",
                    "station_name":"Quầy pha chế","preparation_note":"Ít ngọt",
                    "modifiers":[{"group_name":"Topping","option_name":"Kem muối"}]
                }]
            }}""",
        )

        val session = runBlocking { authenticatedClient().session("s-1") }

        assertEquals("Khách ngồi ngoài sân", session.orderNote)
        val alloc = session.checks.single().allocations.single()
        assertEquals(2, alloc.committedQuantity)
        assertEquals(listOf(UnitModifier("Đá", "Ít đá")), alloc.modifiers)
        val unit = session.preparationUnits.single()
        assertEquals("REMAKE", unit.priority)
        assertEquals("Quầy pha chế", unit.stationName)
        assertEquals("Ít ngọt", unit.preparationNote)
        assertEquals(listOf(UnitModifier("Topping", "Kem muối")), unit.modifiers)
    }

    @Test
    fun commitOmitsConfirmZeroWhenFalseAndSerializesTrueWhenConfirmed() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/s-1/draft/commit",
            200,
            """{"success":true,"data":{"id":"s-1"}}""",
        )
        val client = authenticatedClient()

        runBlocking { client.commit("s-1", "req-c1") }
        runBlocking { client.commit("s-1", "req-c2", confirmZero = false) }
        runBlocking { client.commit("s-1", "req-c3", confirmZero = true) }

        assertEquals(3, captured.size)
        assertEquals("POST", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/commit", captured[0].path)
        assertEquals("""{"request_id":"req-c1"}""", captured[0].body)
        assertEquals("""{"request_id":"req-c2"}""", captured[1].body)
        assertEquals("""{"request_id":"req-c3","confirm_zero":true}""", captured[2].body)
    }

    @Test
    fun setOrderNoteUsesPutAndSendsNoteIncludingEmptyString() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/s-1/note",
            200,
            """{"success":true,"data":{"id":"s-1","order_note":"Giao sau"}}""",
        )
        val client = authenticatedClient()

        val updated = runBlocking { client.setOrderNote("s-1", "Giao sau", "req-n1") }
        runBlocking { client.setOrderNote("s-1", "", "req-n2") }

        assertEquals(2, captured.size)
        assertEquals("PUT", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/note", captured[0].path)
        assertEquals("""{"request_id":"req-n1","note":"Giao sau"}""", captured[0].body)
        assertEquals("""{"request_id":"req-n2","note":""}""", captured[1].body)
        assertEquals("Giao sau", updated.orderNote)
    }

    @Test
    fun draftItemDiscountPutAndDeleteUseExactRoutesAndPayloads() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/s-1/draft/items/di-1/discount",
            200,
            """{"success":true,"data":{"id":"s-1"}}""",
        )
        val client = authenticatedClient()

        runBlocking {
            client.setDraftItemDiscount("s-1", "di-1", "PERCENT", 15L, "Khách quen", "req-di-set")
            client.removeDraftItemDiscount("s-1", "di-1", "req-di-del")
        }

        assertEquals(2, captured.size)
        assertEquals("PUT", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/items/di-1/discount", captured[0].path)
        assertEquals(
            """{"request_id":"req-di-set","kind":"PERCENT","value":15,"reason":"Khách quen"}""",
            captured[0].body,
        )
        assertEquals("DELETE", captured[1].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/items/di-1/discount", captured[1].path)
        assertEquals("request_id=req-di-del", captured[1].query)
    }

    @Test
    fun draftBillDiscountPutAndDeleteUseExactRoutesAndPayloads() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/s-1/draft/discount",
            200,
            """{"success":true,"data":{"id":"s-1"}}""",
        )
        val client = authenticatedClient()

        runBlocking {
            client.setDraftBillDiscount("s-1", "FIXED", 10_000L, "Voucher giấy", "req-db-set")
            client.removeDraftBillDiscount("s-1", "req-db-del")
        }

        assertEquals(2, captured.size)
        assertEquals("PUT", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/discount", captured[0].path)
        assertEquals(
            """{"request_id":"req-db-set","kind":"FIXED","value":10000,"reason":"Voucher giấy"}""",
            captured[0].body,
        )
        assertEquals("DELETE", captured[1].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/discount", captured[1].path)
        assertEquals("request_id=req-db-del", captured[1].query)
    }

    @Test
    fun committedItemDiscountPutAndDeleteUseExactRoutesAndOptionalConfirmZero() {
        val captured = serveCapture(
            "/api/v1/sales/service-sessions/s-1/committed-items/ci-1/discount",
            200,
            """{"success":true,"data":{"id":"s-1"}}""",
        )
        val client = authenticatedClient()

        runBlocking {
            client.setCommittedItemDiscount("s-1", "ci-1", "PERCENT", 100L, "Mời khách", "req-ci-1")
            client.setCommittedItemDiscount(
                "s-1",
                "ci-1",
                "PERCENT",
                100L,
                "Mời khách",
                "req-ci-2",
                confirmZero = true,
            )
            client.removeCommittedItemDiscount("s-1", "ci-1", "req-ci-del")
        }

        assertEquals(3, captured.size)
        assertEquals("PUT", captured[0].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/committed-items/ci-1/discount", captured[0].path)
        assertEquals(
            """{"request_id":"req-ci-1","kind":"PERCENT","value":100,"reason":"Mời khách"}""",
            captured[0].body,
        )
        assertEquals(
            """{"request_id":"req-ci-2","kind":"PERCENT","value":100,"reason":"Mời khách","confirm_zero":true}""",
            captured[1].body,
        )
        assertEquals("DELETE", captured[2].method)
        assertEquals("/api/v1/sales/service-sessions/s-1/committed-items/ci-1/discount", captured[2].path)
        assertEquals("request_id=req-ci-del", captured[2].query)
    }

    @Test
    fun checkDiscountPutAndDeleteUseExactRoutesAndOptionalConfirmZero() {
        val captured = serveCapture(
            "/api/v1/sales/checks/chk-1/discount",
            200,
            """{"success":true,"data":{"id":"s-1"}}""",
        )
        val client = authenticatedClient()

        runBlocking {
            client.setCheckDiscount("chk-1", "FIXED", 50_000L, "Khách VIP", "req-ck-1")
            client.setCheckDiscount(
                "chk-1",
                "FIXED",
                50_000L,
                "Khách VIP",
                "req-ck-2",
                confirmZero = true,
            )
            client.removeCheckDiscount("chk-1", "req-ck-del")
        }

        assertEquals(3, captured.size)
        assertEquals("PUT", captured[0].method)
        assertEquals("/api/v1/sales/checks/chk-1/discount", captured[0].path)
        assertEquals(
            """{"request_id":"req-ck-1","kind":"FIXED","value":50000,"reason":"Khách VIP"}""",
            captured[0].body,
        )
        assertEquals(
            """{"request_id":"req-ck-2","kind":"FIXED","value":50000,"reason":"Khách VIP","confirm_zero":true}""",
            captured[1].body,
        )
        assertEquals("DELETE", captured[2].method)
        assertEquals("/api/v1/sales/checks/chk-1/discount", captured[2].path)
        assertEquals("request_id=req-ck-del", captured[2].query)
    }

    @Test
    fun sessionAndCloseDecodeManualDiscountFieldsAndBackwardCompatibleDefaults() {
        server.createContext("/api/v1/sales/service-sessions/s-disc") { exchange ->
            val bytes = """
                {
                  "success": true,
                  "data": {
                    "id": "s-disc",
                    "draft": {
                      "id": "d-1",
                      "state": "EDITABLE",
                      "manual_discount": {"kind": "FIXED", "value": 10000, "reason": "Bù trễ"},
                      "items": [
                        {
                          "id": "di-1",
                          "menu_item_id": "m-1",
                          "name": "Bạc xỉu",
                          "quantity": 1,
                          "price_vnd": 35000,
                          "manual_discount": {"kind": "PERCENT", "value": 20, "reason": "Khách quen"}
                        }
                      ],
                      "estimate": {
                        "draft_subtotal_vnd": 35000,
                        "added_charge_vnd": 18000,
                        "discounts": [
                          {"amount_vnd": 7000, "promotion_name": "Khách quen", "scope": "ITEM", "source": "MANUAL"}
                        ],
                        "items": [
                          {"draft_item_id": "di-1", "discount_vnd": 0, "manual_discount_vnd": 7000, "net_vnd": 28000}
                        ]
                      }
                    },
                    "checks": [
                      {
                        "id": "chk-1",
                        "state": "OPEN",
                        "discounts_locked": true,
                        "manual_discount": {"kind": "PERCENT", "value": 10, "reason": "Tri ân"},
                        "discounts": [
                          {
                            "id": "cd-1",
                            "promotion_name": "Tri ân",
                            "scope": "BILL",
                            "source": "MANUAL",
                            "amount_vnd": 5000
                          }
                        ],
                        "allocations": [
                          {
                            "id": "a-1",
                            "name": "Trà sữa",
                            "manual_discount": {"kind": "FIXED", "value": 5000, "reason": "Đổi ý"}
                          }
                        ]
                      },
                      {
                        "id": "chk-legacy",
                        "state": "OPEN",
                        "discounts": [{"id": "cd-2", "promotion_name": "KM", "scope": "BILL", "amount_vnd": 2000}],
                        "allocations": [{"id": "a-2", "name": "Trà đá"}]
                      }
                    ]
                  }
                }
            """.trimIndent().encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(200, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.createContext("/api/v1/sales/service-sessions/s-disc/close") { exchange ->
            val bytes = """
                {
                  "success": true,
                  "data": {
                    "id": "sale-disc",
                    "service_session_id": "s-disc",
                    "order_note": "Không lấy ống hút"
                  }
                }
            """.trimIndent().encodeToByteArray()
            exchange.responseHeaders.add("Content-Type", "application/json")
            exchange.sendResponseHeaders(201, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.start()
        val client = authenticatedClient()

        val session = runBlocking { client.session("s-disc") }
        val sale = runBlocking { client.close("s-disc", "req-close-note") }

        val draft = session.draft!!
        assertEquals(ManualDiscount("FIXED", 10_000L, "Bù trễ"), draft.manualDiscount)
        assertEquals(ManualDiscount("PERCENT", 20L, "Khách quen"), draft.items.single().manualDiscount)
        assertEquals("MANUAL", draft.estimate!!.discounts.single().source)
        assertEquals(7_000L, draft.estimate.items.single().manualDiscountVnd)

        val check = session.checks[0]
        assertTrue(check.discountsLocked)
        assertEquals(ManualDiscount("PERCENT", 10L, "Tri ân"), check.manualDiscount)
        assertEquals("MANUAL", check.discounts.single().source)
        assertEquals(ManualDiscount("FIXED", 5_000L, "Đổi ý"), check.allocations.single().manualDiscount)

        val legacyCheck = session.checks[1]
        assertFalse(legacyCheck.discountsLocked)
        assertNull(legacyCheck.manualDiscount)
        assertEquals("", legacyCheck.discounts.single().source)
        assertNull(legacyCheck.allocations.single().manualDiscount)

        assertEquals("Không lấy ống hút", sale.orderNote)
    }

    @Test
    fun shiftDetailGetsReportEndpointAndParsesFullPayload() {
        val captured = serveCapture(
            "/api/v1/reports/shifts/sh-1/detail",
            200,
            """
            {
              "success": true,
              "data": {
                "shift": {
                  "id": "sh-1",
                  "state": "OPEN",
                  "opened_at": "2026-12-29T08:00:00+07:00",
                  "closed_at": null,
                  "opener": {"id": "u-1", "display_name": "Lan", "login_code": "TH01"},
                  "closer": null,
                  "approver": null
                },
                "sales_summary": {
                  "completed_sales_count": 2,
                  "units_sold": 3,
                  "gross_sales_vnd": 120000,
                  "discount_vnd": 10000,
                  "comp_vnd": 0,
                  "prior_shift_comp_vnd": 5000,
                  "cancelled_vnd": 25000,
                  "refunded_vnd": 0,
                  "net_revenue_vnd": 110000,
                  "average_order_value_vnd": 55000,
                  "cancelled_units": 1,
                  "wasted_units": 0,
                  "remake_units": 0
                },
                "drawer": {
                  "opening_float_vnd": 1000000,
                  "pay_in_vnd": 200000,
                  "pay_out_vnd": 50000,
                  "cash_payment_vnd": 70000,
                  "cash_payment_void_vnd": 0,
                  "cash_refund_vnd": 0,
                  "expected_cash_vnd": 1220000,
                  "observed_cash_vnd": null,
                  "cash_difference_vnd": null,
                  "manual_qr_payment_vnd": 40000,
                  "manual_qr_payment_void_vnd": 0,
                  "expected_manual_qr_received_vnd": 40000,
                  "observed_manual_qr_received_vnd": null,
                  "manual_qr_received_difference_vnd": null,
                  "manual_qr_refund_vnd": 0,
                  "observed_manual_qr_refunded_vnd": null,
                  "manual_qr_refunded_difference_vnd": null
                },
                "payment_methods": [
                  {"method": "CASH", "received_vnd": 70000, "received_count": 1, "refunded_vnd": 0, "refunded_count": 0, "net_collected_vnd": 70000, "share_pct": 63.6},
                  {"method": "MANUAL_QR", "received_vnd": 40000, "received_count": 1, "refunded_vnd": 0, "refunded_count": 0, "net_collected_vnd": 40000, "share_pct": 36.4}
                ],
                "service_modes": [
                  {"service_mode": "DINE_IN", "sales_count": 1, "units_sold": 2, "net_revenue_vnd": 70000, "average_order_value_vnd": 70000, "share_pct": 63.6},
                  {"service_mode": "TAKEAWAY", "sales_count": 1, "units_sold": 1, "net_revenue_vnd": 40000, "average_order_value_vnd": 40000, "share_pct": 36.4}
                ],
                "categories": [
                  {
                    "category_name": "Cà phê",
                    "units_sold": 3,
                    "gross_revenue_vnd": 120000,
                    "discount_vnd": 10000,
                    "comp_vnd": 0,
                    "net_revenue_vnd": 110000,
                    "share_pct": 100.0,
                    "items": [
                      {"item_name": "Bạc xỉu", "units_sold": 2, "gross_revenue_vnd": 80000, "discount_vnd": 10000, "comp_vnd": 0, "net_revenue_vnd": 70000}
                    ]
                  }
                ],
                "promotions": {
                  "promotions": [
                    {"promotion_id": "p-1", "promotion_name": "Giờ vàng", "bill_count": 1, "discount_vnd": 5000}
                  ],
                  "no_promotion_sales_count": 1,
                  "no_promotion_net_revenue_vnd": 40000
                },
                "manual_discounts": [
                  {"staff_identity_id": "u-1", "display_name": "Lan", "bill_count": 1, "discount_vnd": 5000}
                ],
                "cash_movements": [
                  {
                    "id": "cm-1",
                    "occurred_at": "2026-12-29T09:00:00+07:00",
                    "method": "PAY_IN",
                    "amount_vnd": 200000,
                    "reason": "ADD_CHANGE_FUND",
                    "note": "Đổi tiền lẻ",
                    "initiated_by": {"id": "u-1", "display_name": "Lan", "login_code": "TH01"},
                    "approved_by": {"id": "u-2", "display_name": "Minh", "login_code": "QL01"}
                  }
                ],
                "orders": [
                  {
                    "completed_sale_id": "sale-1",
                    "service_session_id": "sess-1",
                    "service_number": "S00012",
                    "service_mode": "DINE_IN",
                    "table_names": ["Bàn 2"],
                    "net_total_vnd": 70000,
                    "post_sale_comp_vnd": 0,
                    "payment_methods": ["CASH"],
                    "completed_at": "2026-12-29T09:15:00+07:00"
                  }
                ],
                "unpaid": {
                  "sessions_count": 1,
                  "items_count": 2,
                  "unpaid_total_vnd": 65000,
                  "sessions": [
                    {
                      "service_session_id": "sess-9",
                      "service_number": "S00015",
                      "service_mode": "DINE_IN",
                      "table_names": ["Bàn 4"],
                      "opened_at": "2026-12-29T09:20:00+07:00",
                      "unpaid_total_vnd": 65000,
                      "items_count": 2,
                      "items": [
                        {"item_name": "Trà đào", "size_name": "L", "quantity": 2, "line_total_vnd": 65000}
                      ]
                    }
                  ]
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val detail = runBlocking { client.shiftDetail("sh-1") }

        assertEquals(1, captured.size)
        assertEquals("GET", captured[0].method)
        assertEquals("/api/v1/reports/shifts/sh-1/detail", captured[0].path)
        assertEquals("OPEN", detail.shift.state)
        assertEquals(1_220_000L, detail.drawer.expectedCashVnd)
        assertEquals(55_000L, detail.salesSummary.averageOrderValueVnd)
        assertEquals(5_000L, detail.salesSummary.priorShiftCompVnd)
        assertEquals(1, detail.categories.size)
        assertEquals("Bạc xỉu", detail.categories[0].items[0].itemName)
        assertEquals(1, detail.manualDiscounts.size)
        assertEquals("Lan", detail.manualDiscounts[0].displayName)
        assertEquals(1, detail.orders.size)
        assertEquals("sale-1", detail.orders[0].completedSaleId)
        assertEquals(1, detail.unpaid.sessionsCount)
        assertEquals("Trà đào", detail.unpaid.sessions[0].items[0].itemName)
    }

    @Test
    fun shiftDetailHandlesEmptyShiftAndNullAverageOrderValue() {
        serveCapture(
            "/api/v1/reports/shifts/sh-empty/detail",
            200,
            """
            {
              "success": true,
              "data": {
                "shift": {"id": "sh-empty", "state": "OPEN", "opened_at": "2026-12-29T08:00:00+07:00", "opener": {"id": "u-1", "display_name": "Lan", "login_code": "TH01"}},
                "sales_summary": {"completed_sales_count": 0, "net_revenue_vnd": 0, "average_order_value_vnd": null},
                "drawer": {"opening_float_vnd": 500000, "expected_cash_vnd": 500000},
                "payment_methods": [],
                "service_modes": [],
                "categories": [],
                "promotions": {"promotions": [], "no_promotion_sales_count": 0, "no_promotion_net_revenue_vnd": 0},
                "manual_discounts": [],
                "cash_movements": [],
                "orders": [],
                "unpaid": {"sessions_count": 0, "items_count": 0, "unpaid_total_vnd": 0, "sessions": []}
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val detail = runBlocking { client.shiftDetail("sh-empty") }

        assertNull(detail.salesSummary.averageOrderValueVnd)
        assertTrue(detail.orders.isEmpty())
        assertTrue(detail.manualDiscounts.isEmpty())
        assertTrue(detail.unpaid.sessions.isEmpty())
    }

    @Test
    fun completedSaleGetsReadOnlyDetailEndpointAndParsesCorrections() {
        val captured = serveCapture(
            "/api/v1/sales/completed-sales/sale-1",
            200,
            """
            {
              "success": true,
              "data": {
                "id": "sale-1",
                "state": "COMPLETED",
                "service_session_id": "sess-1",
                "service_number": "S00012",
                "service_mode": "TAKEAWAY",
                "order_note": "Ít đá toàn bộ",
                "table_names": [],
                "completed_by_display_name": "Lan",
                "completed_at": "2026-12-29T09:15:00+07:00",
                "checks": [
                  {
                    "id": "chk-1",
                    "state": "SETTLED",
                    "base_charge_vnd": 50000,
                    "discount_vnd": 5000,
                    "discounts": [
                      {"id": "d-1", "promotion_name": "Giảm tay: Khách quen", "scope": "BILL", "source": "MANUAL", "amount_vnd": 5000}
                    ],
                    "charge_vnd": 45000,
                    "charge_adjustments": [
                      {"id": "adj-1", "kind": "COMP", "scope": "LIVE", "amount_vnd": 0, "reason": "BARISTA_ERROR", "note": "Làm nhầm"}
                    ],
                    "allocations": [
                      {"id": "al-1", "name": "Cà phê sữa", "allocated_quantity": 1, "amount_vnd": 50000, "size_name": "M"}
                    ],
                    "payments": [
                      {"id": "pay-1", "method": "CASH", "applied_amount_vnd": 45000, "void": {"id": "v-1", "amount_vnd": 45000, "reason": "WRONG_METHOD", "note": "Nhập nhầm"}}
                    ],
                    "refunds": [
                      {"id": "ref-1", "amount_vnd": 10000, "method": "MANUAL_QR", "state": "COMPLETED", "reason": "POST_SALE_COMP", "completion": {"id": "rc-1", "transaction_reference": "TX123"}}
                    ]
                  }
                ],
                "post_sale_corrections": [
                  {
                    "adjustment": {"id": "adj-2", "kind": "COMP", "scope": "POST_SALE", "amount_vnd": 10000},
                    "comp": {"id": "cmp-1", "amount_vnd": 10000, "reason": "CUSTOMER_COMPLAINT", "note": "Đồ nguội", "occurred_at": "2026-12-29T09:30:00+07:00"},
                    "refunds": [],
                    "outstanding_refund_vnd": 10000
                  }
                ]
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val sale = runBlocking { client.completedSale("sale-1") }

        assertEquals(1, captured.size)
        assertEquals("GET", captured[0].method)
        assertEquals("/api/v1/sales/completed-sales/sale-1", captured[0].path)
        assertEquals("Lan", sale.completedByName)
        assertEquals("Ít đá toàn bộ", sale.orderNote)
        assertEquals(1, sale.checks[0].discounts.size)
        assertEquals("Nhập nhầm", sale.checks[0].payments[0].void?.note)
        assertEquals("TX123", sale.checks[0].refunds[0].completion?.transactionReference)
        assertEquals(1, sale.postSaleCorrections.size)
        assertEquals(10_000L, sale.postSaleCorrections[0].outstandingRefundVnd)
    }
}
