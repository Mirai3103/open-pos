package com.laffy.openpos.feature.connect

import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

private const val DEFAULT_SERVER_PORT = 8080
private val SCHEME_REGEX = Regex("^[a-zA-Z][a-zA-Z0-9+.-]*://")
private val DIGITS_REGEX = Regex("^\\d+$")

/**
 * Normalizes a staff-LAN server address entered by the cashier into an origin
 * (`scheme://host[:port]`), or returns `null` if [input] cannot be a valid HTTP(S) address.
 *
 * When no scheme is typed, `http://` is assumed, and port `8080` is added if no explicit
 * port was entered. When a scheme is typed, the port is left untouched.
 */
fun normalizeServerAddress(input: String): String? {
    val trimmed = input.trim()
    if (trimmed.isEmpty() || trimmed.any { it.isWhitespace() }) return null

    val hasScheme = SCHEME_REGEX.containsMatchIn(trimmed)
    val candidate = if (hasScheme) {
        val scheme = trimmed.substringBefore("://").lowercase()
        if (scheme != "http" && scheme != "https") return null
        trimmed
    } else {
        if (trimmed.contains("://")) return null
        "http://$trimmed"
    }

    val parsed = candidate.toHttpUrlOrNull() ?: return null
    if (parsed.host.isBlank()) return null
    if (parsed.username.isNotEmpty() || parsed.password.isNotEmpty()) return null

    val hasExplicitPort = if (hasScheme) {
        true
    } else {
        val authority = trimmed.substringBefore('/').substringBefore('?').substringBefore('#')
        if (authority.startsWith('[')) {
            val afterBracket = authority.substringAfter(']', "")
            afterBracket.startsWith(':') && DIGITS_REGEX.matches(afterBracket.drop(1))
        } else {
            ':' in authority && DIGITS_REGEX.matches(authority.substringAfterLast(':'))
        }
    }

    val normalized = parsed.newBuilder()
        .encodedPath("/")
        .query(null)
        .fragment(null)
        .apply {
            if (!hasScheme && !hasExplicitPort) {
                port(DEFAULT_SERVER_PORT)
            }
        }
        .build()

    return normalized.toString().trimEnd('/')
}
