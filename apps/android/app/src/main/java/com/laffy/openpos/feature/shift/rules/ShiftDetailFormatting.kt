package com.laffy.openpos.feature.shift.rules

import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale

private val SHIFT_TIME_ONLY_FORMATTER: DateTimeFormatter =
    DateTimeFormatter.ofPattern("HH:mm", Locale.ROOT)

private const val PLACEHOLDER_DASH = "—"
private const val SERVICE_MODE_TAKEAWAY = "TAKEAWAY"
private const val SERVICE_MODE_DINE_IN = "DINE_IN"
private const val MOVEMENT_REASON_OTHER = "OTHER"

/**
 * Formats an order or session place label matching web `formatShiftPlaceLabel`:
 * - `TAKEAWAY` -> [takeawayLabel] ("Mang về")
 * - non-empty table names -> joined with `", "`
 * - `DINE_IN` with no tables -> [dineInLabel] ("Tại chỗ"), never `"—"`
 */
fun formatShiftPlaceLabel(
    serviceMode: String?,
    tableNames: List<String>,
    takeawayLabel: String,
    dineInLabel: String,
): String {
    if (serviceMode == SERVICE_MODE_TAKEAWAY) return takeawayLabel
    val cleaned = tableNames.map { it.trim() }.filter { it.isNotEmpty() }
    if (cleaned.isNotEmpty()) return cleaned.joinToString(", ")
    if (serviceMode == SERVICE_MODE_DINE_IN) return dineInLabel
    return PLACEHOLDER_DASH
}

fun formatOrderNumber(serviceNumber: String?): String {
    val trimmed = serviceNumber?.trim().orEmpty()
    if (trimmed.isEmpty()) return "#$PLACEHOLDER_DASH"
    return if (trimmed.startsWith("#")) trimmed else "#$trimmed"
}

fun formatMovementReasonText(
    baseLabel: String,
    reasonCode: String?,
    note: String?,
): String {
    val trimmedNote = note?.trim().orEmpty()
    if (trimmedNote.isEmpty()) return baseLabel
    return if (reasonCode == MOVEMENT_REASON_OTHER) trimmedNote else "$baseLabel ($trimmedNote)"
}

fun formatShiftTimeOnly(
    iso: String?,
    zoneId: ZoneId = ZoneId.systemDefault(),
): String {
    if (iso.isNullOrBlank()) return PLACEHOLDER_DASH
    return try {
        OffsetDateTime.parse(iso).atZoneSameInstant(zoneId).format(SHIFT_TIME_ONLY_FORMATTER)
    } catch (_: DateTimeParseException) {
        iso
    }
}
