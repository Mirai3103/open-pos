package com.laffy.openpos.core.network

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import okio.buffer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.net.InetSocketAddress
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicReference

class PosApiTest {
    private lateinit var server: HttpServer
    private val executor = Executors.newCachedThreadPool()

    @Before
    fun startServer() {
        server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.executor = executor
    }

    @After
    fun stopServer() {
        server.stop(0)
        executor.shutdownNow()
    }

    private fun baseUrl(): String = "http://127.0.0.1:${server.address.port}"

    private fun respond(exchange: HttpExchange, code: Int, body: String) {
        val bytes = body.encodeToByteArray()
        exchange.responseHeaders.add("Content-Type", "application/json")
        exchange.sendResponseHeaders(code, bytes.size.toLong())
        exchange.responseBody.use { it.write(bytes) }
    }

    private fun readRequestBody(exchange: HttpExchange): String =
        exchange.requestBody.bufferedReader(Charsets.UTF_8).use { it.readText() }

    @Test
    fun sendsBearerTokenAndUnwrapsData() = runTest {
        val capturedAuth = AtomicReference<String?>()
        val capturedPath = AtomicReference<String?>()
        server.createContext("/api/v1/sales/service-sessions/s1") { exchange ->
            capturedAuth.set(exchange.requestHeaders.getFirst("Authorization"))
            capturedPath.set(exchange.requestURI.rawPath)
            respond(exchange, 200, """{"success":true,"data":{"id":"s1","service_number":"001"}}""")
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        val session = client.session("s1")

        assertEquals("Bearer t", capturedAuth.get())
        assertEquals("/api/v1/sales/service-sessions/s1", capturedPath.get())
        assertEquals("s1", session.id)
        assertEquals("001", session.serviceNumber)
    }

    @Test
    fun errorEnvelopeBecomesExceptionWithCode() = runTest {
        server.createContext("/api/v1/sales/checks/c1/payments/cash") { exchange ->
            respond(
                exchange,
                409,
                """{"success":false,"error":{"code":"CHECK_NOT_OPEN","message":"x"}}""",
            )
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        var caught: PosApiException? = null
        try {
            client.payCash("c1", 10000L, 10000L, "r1")
        } catch (e: PosApiException) {
            caught = e
        }

        assertNotNull(caught)
        assertEquals(409, caught!!.statusCode)
        assertEquals("CHECK_NOT_OPEN", caught.code)
        assertFalse(caught.isOutcomeUnknown)
    }

    @Test
    fun noAnswerIsNetworkErrorWithUnknownOutcome() = runTest {
        server.createContext("/api/v1/sales/service-sessions/s1") { exchange ->
            exchange.close()
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        var caught: PosApiException? = null
        try {
            client.session("s1")
        } catch (e: PosApiException) {
            caught = e
        }

        assertNotNull(caught)
        assertNull(caught!!.statusCode)
        assertEquals("NETWORK_ERROR", caught.code)
        assertTrue(caught.isOutcomeUnknown)
    }

    @Test
    fun gatewayStatusIsUnknownOutcome() = runTest {
        var statusToReturn = 503
        server.createContext("/api/v1/sales/service-sessions/s1") { exchange ->
            respond(exchange, statusToReturn, """{"success":false,"error":{"code":"ERR","message":"boom"}}""")
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        var gatewayError: PosApiException? = null
        try {
            client.session("s1")
        } catch (e: PosApiException) {
            gatewayError = e
        }
        assertNotNull(gatewayError)
        assertEquals(503, gatewayError!!.statusCode)
        assertTrue(gatewayError.isOutcomeUnknown)

        statusToReturn = 500
        var internalError: PosApiException? = null
        try {
            client.session("s1")
        } catch (e: PosApiException) {
            internalError = e
        }
        assertNotNull(internalError)
        assertEquals(500, internalError!!.statusCode)
        assertFalse(internalError.isOutcomeUnknown)
    }

    @Test
    fun nullShiftDataIsNoShift() = runTest {
        server.createContext("/api/v1/shifts/current") { exchange ->
            respond(exchange, 200, """{"success":true,"data":null}""")
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        assertNull(client.currentShift())
    }

    @Test
    fun missingAndNullListsParseAsEmpty() = runTest {
        var responseJson = """{"success":true,"data":{"id":"s1"}}"""
        server.createContext("/api/v1/sales/service-sessions/s1") { exchange ->
            respond(exchange, 200, responseJson)
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        val missing = client.session("s1")
        assertTrue(missing.checks.isEmpty())
        assertTrue(missing.orders.isEmpty())
        assertTrue(missing.preparationUnits.isEmpty())

        responseJson = """{"success":true,"data":{"id":"s1","checks":null,"orders":null,"preparation_units":null}}"""
        val nulls = client.session("s1")
        assertTrue(nulls.checks.isEmpty())
        assertTrue(nulls.orders.isEmpty())
        assertTrue(nulls.preparationUnits.isEmpty())
    }

    @Test
    fun payCashSendsExactBody() = runTest {
        val capturedBody = AtomicReference<String>()
        server.createContext("/api/v1/sales/checks/c1/payments/cash") { exchange ->
            capturedBody.set(readRequestBody(exchange))
            respond(exchange, 200, """{"success":true,"data":{"id":"s1"}}""")
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        client.payCash(checkId = "c1", appliedVnd = 166000L, tenderedVnd = 200000L, requestId = "r1")

        assertEquals(
            """{"request_id":"r1","applied_amount_vnd":166000,"cash_tendered_vnd":200000}""",
            capturedBody.get(),
        )
    }

    @Test
    fun changesSurvivesATenSecondHold() = runTest {
        val capturedQuery = AtomicReference<String?>()
        server.createContext("/api/v1/changes") { exchange ->
            capturedQuery.set(exchange.requestURI.rawQuery)
            Thread.sleep(10_500L)
            respond(exchange, 200, """{"success":true,"data":{"cursor":"c2","topics":["sales"],"reset":false}}""")
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        val signal = client.changes("c1")

        assertEquals("since=c1", capturedQuery.get())
        assertEquals("c2", signal.cursor)
        assertEquals(listOf("sales"), signal.topics)
        assertFalse(signal.reset)
    }

    @Test
    fun wrongUnlockPinDoesNotReportAuthFailure() = runTest {
        var authFailures = 0
        server.createContext("/api/v1/auth/unlock") { exchange ->
            respond(exchange, 401, """{"success":false,"error":{"code":"UNAUTHORIZED","message":"bad pin"}}""")
        }
        server.start()

        val client = PosApiClient(
            baseUrl = baseUrl(),
            token = { "t" },
            onAuthFailure = { _, _ -> authFailures++ },
        )
        var caught: PosApiException? = null
        try {
            client.unlock("1234")
        } catch (e: PosApiException) {
            caught = e
        }

        assertNotNull(caught)
        assertEquals(401, caught!!.statusCode)
        assertEquals(0, authFailures)
    }

    @Test
    fun otherAuthErrorsReportAuthFailure() = runTest {
        val reported = mutableListOf<Int?>()
        var status = 401
        server.createContext("/api/v1/shifts/current") { exchange ->
            respond(exchange, status, """{"success":false,"error":{"code":"UNAUTHORIZED","message":"denied"}}""")
        }
        server.start()

        val client = PosApiClient(
            baseUrl = baseUrl(),
            token = { "t" },
            onAuthFailure = { _, error -> reported.add(error.statusCode) },
        )

        try {
            client.currentShift()
        } catch (_: PosApiException) {
        }
        status = 403
        try {
            client.currentShift()
        } catch (_: PosApiException) {
        }

        assertEquals(listOf<Int?>(401, 403), reported)
    }

    @Test
    fun authFailureReportsTheTokenUsedByTheRequest() = runTest {
        val reported = mutableListOf<String?>()
        server.createContext("/api/v1/shifts/current") { exchange ->
            respond(exchange, 401, """{"success":false,"error":{"code":"UNAUTHORIZED","message":"denied"}}""")
        }
        server.start()

        val client = PosApiClient(
            baseUrl = baseUrl(),
            token = { "tok-used" },
            onAuthFailure = { token, _ -> reported.add(token) },
        )
        try {
            client.currentShift()
        } catch (_: PosApiException) {
        }

        assertEquals(listOf("tok-used"), reported)
    }

    @Test
    fun optionalPricesAndChangeDueRemainNullWhenMissingOrNull() = runTest {
        server.createContext("/api/v1/catalog/menu/sellable") { exchange ->
            respond(
                exchange,
                200,
                """{"success":true,"data":{"categories":[{"id":"c1","name":"Coffee","items":[{"id":"m1","name":"Latte","sizes":[{"id":"sz1","name":"M","price_vnd":35000}]}]}]}}""",
            )
        }
        server.createContext("/api/v1/sales/service-sessions/s1") { exchange ->
            respond(
                exchange,
                200,
                """{"success":true,"data":{"id":"s1","draft":{"items":[{"id":"i1","menu_item_id":"m1","name":"Latte","price_vnd":null}]},"checks":[{"id":"ck1","payments":[{"applied_amount_vnd":35000,"method":"MANUAL_QR"}]}]}}""",
            )
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        val menuItem = client.sellableMenu().single().items.single()
        val session = client.session("s1")
        val draftItem = session.draft!!.items.single()
        val payment = session.checks.single().payments.single()

        assertNull(menuItem.priceVnd)
        assertNull(draftItem.priceVnd)
        assertNull(payment.changeDueVnd)
    }

    @Test
    fun nullableReadFailsClosedWhenSuccessIsFalseWithoutError() = runTest {
        server.createContext("/api/v1/shifts/current") { exchange ->
            respond(exchange, 200, """{"success":false,"data":null}""")
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })
        var caught: PosApiException? = null
        try {
            client.currentShift()
        } catch (e: PosApiException) {
            caught = e
        }

        assertNotNull(caught)
        assertEquals("INVALID_RESPONSE", caught!!.code)
    }

    @Test
    fun postUnitFailsClosedOnNonJsonOrUnsuccessfulOkBody() = runTest {
        var unlockBody = "<html>captive portal</html>"
        server.createContext("/api/v1/auth/unlock") { exchange ->
            respond(exchange, 200, unlockBody)
        }
        server.createContext("/api/v1/auth/workspace") { exchange ->
            respond(exchange, 200, """{"foo":"bar"}""")
        }
        server.start()

        val client = PosApiClient(baseUrl = baseUrl(), token = { "t" })

        var htmlError: PosApiException? = null
        try {
            client.unlock("1234")
        } catch (e: PosApiException) {
            htmlError = e
        }
        assertNotNull(htmlError)
        assertEquals(200, htmlError!!.statusCode)
        assertEquals("INVALID_RESPONSE", htmlError.code)

        var missingSuccessError: PosApiException? = null
        try {
            client.declareCashier()
        } catch (e: PosApiException) {
            missingSuccessError = e
        }
        assertNotNull(missingSuccessError)
        assertEquals(200, missingSuccessError!!.statusCode)
        assertEquals("INVALID_RESPONSE", missingSuccessError.code)

        unlockBody = """{"success":false,"error":{"code":"UNAUTHORIZED","message":"nope"}}"""
        var explicitFailure: PosApiException? = null
        try {
            client.unlock("1234")
        } catch (e: PosApiException) {
            explicitFailure = e
        }
        assertNotNull(explicitFailure)
        assertEquals(200, explicitFailure!!.statusCode)
        assertEquals("UNAUTHORIZED", explicitFailure.code)
    }

    @Test
    fun readsAndDecodesResponseBodyOnIoDispatcher() = runTest {
        val callerExecutor = Executors.newSingleThreadExecutor { r -> Thread(r, "test-caller-thread") }
        val ioExecutor = Executors.newSingleThreadExecutor { r -> Thread(r, "test-io-thread") }
        val callerDispatcher = callerExecutor.asCoroutineDispatcher()
        val ioDispatcher = ioExecutor.asCoroutineDispatcher()
        try {
            val largePadding = "x".repeat(32 * 1024)
            server.createContext("/api/v1/catalog/menu/sellable") { exchange ->
                respond(
                    exchange,
                    200,
                    """{"success":true,"data":{"categories":[{"id":"c1","name":"$largePadding","items":[]}]}}""",
                )
            }
            server.start()

            val bodyReadThreads = mutableListOf<String>()
            val trackingClient = PosApiClient.defaultHttpClient().newBuilder()
                .addNetworkInterceptor { chain ->
                    val response = chain.proceed(chain.request())
                    val delegate = response.body
                    val wrapped = object : okhttp3.ResponseBody() {
                        override fun contentType() = delegate.contentType()
                        override fun contentLength() = delegate.contentLength()
                        override fun source(): okio.BufferedSource {
                            val src = delegate.source()
                            return object : okio.ForwardingSource(src) {
                                override fun read(sink: okio.Buffer, byteCount: Long): Long {
                                    bodyReadThreads.add(Thread.currentThread().name)
                                    return super.read(sink, byteCount)
                                }
                            }.buffer()
                        }
                    }
                    response.newBuilder().body(wrapped).build()
                }
                .build()

            val client = PosApiClient(
                baseUrl = baseUrl(),
                token = { "tok" },
                httpClient = trackingClient,
                ioDispatcher = ioDispatcher,
            )

            val categories = withContext(callerDispatcher) {
                client.sellableMenu()
            }
            assertEquals(1, categories.size)
            assertEquals(largePadding, categories.single().name)
            assertTrue("Expected response body reads to happen", bodyReadThreads.isNotEmpty())
            assertTrue(
                "Expected all body reads on test-io-thread, got $bodyReadThreads",
                bodyReadThreads.all { it == "test-io-thread" },
            )
        } finally {
            callerDispatcher.close()
            ioDispatcher.close()
            callerExecutor.shutdownNow()
            ioExecutor.shutdownNow()
        }
    }
}
