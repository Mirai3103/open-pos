package com.laffy.openpos.feature.vietqr

import io.nayuki.qrcodegen.QrCode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class VietQrTest {
    private fun parseTlv(payload: String): List<Pair<String, String>> {
        val out = mutableListOf<Pair<String, String>>()
        var i = 0
        while (i < payload.length) {
            val id = payload.substring(i, i + 2)
            val len = payload.substring(i + 2, i + 4).toInt()
            out.add(id to payload.substring(i + 4, i + 4 + len))
            i += 4 + len
        }
        return out
    }

    @Test
    fun crc16CcittMatchesCheckValue() {
        assertEquals("29B1", crc16Ccitt("123456789"))
        assertEquals("FFFF", crc16Ccitt(""))
    }

    @Test
    fun buildsMbBankPayload() {
        assertEquals(
            "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079",
            buildVietQrPayload("970422", "0987654321", 45_000L, "MAY7K3QX9"),
        )
    }

    @Test
    fun buildsVietcombankPayload() {
        assertEquals(
            "00020101021238570010A00000072701270006970436011312345678901230208QRIBFTTA5303704540710000005802VN62120808QMABCDEF6304D318",
            buildVietQrPayload("970436", "1234567890123", 1_000_000L, "QMABCDEF"),
        )
    }

    @Test
    fun ordersTagsAndNestsBeneficiary() {
        val payload = buildVietQrPayload("970422", "0987654321", 12_000L, "MAYABCDEF")
        val tags = parseTlv(payload)
        assertEquals(listOf("00", "01", "38", "53", "54", "58", "62", "63"), tags.map { it.first })
        assertEquals(
            listOf(
                "00" to "A000000727",
                "01" to "000697042201100987654321",
                "02" to "QRIBFTTA",
            ),
            parseTlv(tags[2].second),
        )
        assertEquals("12000", tags[4].second)
        assertEquals(listOf("08" to "MAYABCDEF"), parseTlv(tags[6].second))
    }

    @Test
    fun endsWithCrcOverEverythingBeforeIt() {
        val payload = buildVietQrPayload("970422", "0987654321", 1L, "MAYXXXXXX")
        assertEquals(crc16Ccitt(payload.dropLast(4)), payload.takeLast(4))
    }

    @Test(expected = IllegalArgumentException::class)
    fun rejectsZeroAmount() {
        buildVietQrPayload("970422", "0987654321", 0L, "MAYXXXXXX")
    }

    @Test(expected = IllegalArgumentException::class)
    fun rejectsNegativeAmount() {
        buildVietQrPayload("970422", "0987654321", -1_000L, "MAYXXXXXX")
    }

    @Test(expected = IllegalArgumentException::class)
    fun rejectsFieldLongerThan99Characters() {
        buildVietQrPayload("970422", "0987654321", 10_000L, "A".repeat(100))
    }

    @Test
    fun nayukiEncodesPayloadIntoQrMatrix() {
        val payload = buildVietQrPayload("970422", "0987654321", 45_000L, "MAY7K3QX9")
        val qr = QrCode.encodeText(payload, QrCode.Ecc.MEDIUM)
        assertTrue(qr.size >= 21)
    }
}
