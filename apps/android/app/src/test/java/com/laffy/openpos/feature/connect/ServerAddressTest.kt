package com.laffy.openpos.feature.connect

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ServerAddressTest {
    @Test
    fun normalizes() {
        assertEquals("http://192.168.1.10:8080", normalizeServerAddress(" 192.168.1.10:8080/ "))
        assertEquals("http://192.168.1.10:8080", normalizeServerAddress("192.168.1.10"))
        assertEquals("http://192.168.1.10:8080", normalizeServerAddress("http://192.168.1.10:8080/auth/login"))
        assertEquals("http://pos.lan", normalizeServerAddress("http://pos.lan"))
        assertEquals("https://pos.quan.vn", normalizeServerAddress("https://pos.quan.vn"))
        assertNull(normalizeServerAddress(""))
        assertNull(normalizeServerAddress("ftp://x"))
        assertNull(normalizeServerAddress("bàn 1"))
    }

    @Test
    fun handlesEdgeCases() {
        assertEquals("http://192.168.1.10", normalizeServerAddress("192.168.1.10:80"))
        assertEquals("http://192.168.1.10:8080", normalizeServerAddress("192.168.1.10/health"))
        assertEquals("http://[::1]:8080", normalizeServerAddress("[::1]"))
        assertEquals("http://[::1]:9000", normalizeServerAddress("[::1]:9000/"))
        assertEquals("https://pos.quan.vn:8443", normalizeServerAddress("HTTPS://pos.quan.vn:8443///"))
        assertNull(normalizeServerAddress("   "))
        assertNull(normalizeServerAddress("http://"))
        assertNull(normalizeServerAddress("192.168.1.10:99999"))
        assertNull(normalizeServerAddress("192.168.1.10:abc"))
        assertNull(normalizeServerAddress("http://user:pass@192.168.1.10:8080"))
        assertNull(normalizeServerAddress("user:pass@192.168.1.10"))
    }
}
