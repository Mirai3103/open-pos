package com.laffy.openpos.core.network

import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.net.InetSocketAddress

class PosApiClientTest {
    private lateinit var server: HttpServer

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

    private fun baseUrl(): String = "http://127.0.0.1:${server.address.port}"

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
}
