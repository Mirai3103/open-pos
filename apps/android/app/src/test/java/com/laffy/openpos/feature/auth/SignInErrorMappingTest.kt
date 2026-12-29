package com.laffy.openpos.feature.auth

import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import org.junit.Assert.assertEquals
import org.junit.Test

class SignInErrorMappingTest {
    @Test
    fun maps401AndUnauthorizedCodeToInvalidCredentialsCopy() {
        assertEquals(
            R.string.auth_invalid_credentials,
            signInErrorMessageRes(PosApiException(statusCode = 401, code = "UNAUTHORIZED", message = "bad pin")),
        )
        assertEquals(
            R.string.auth_invalid_credentials,
            signInErrorMessageRes(PosApiException(statusCode = 401, code = "UNKNOWN", message = "bad pin")),
        )
        assertEquals(
            R.string.auth_invalid_credentials,
            signInErrorMessageRes(PosApiException(statusCode = null, code = "UNAUTHORIZED", message = "bad pin")),
        )
    }

    @Test
    fun delegatesNonAuthErrorsToSharedMessageMapper() {
        assertEquals(
            R.string.error_too_many_requests,
            signInErrorMessageRes(PosApiException(statusCode = 429, code = "TOO_MANY_REQUESTS", message = "slow down")),
        )
        assertEquals(
            R.string.error_network,
            signInErrorMessageRes(PosApiException(statusCode = null, code = "NETWORK_ERROR", message = "offline")),
        )
    }
}
