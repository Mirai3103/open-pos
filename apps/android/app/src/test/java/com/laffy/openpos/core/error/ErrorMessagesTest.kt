package com.laffy.openpos.core.error

import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import org.junit.Assert.assertEquals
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
}
