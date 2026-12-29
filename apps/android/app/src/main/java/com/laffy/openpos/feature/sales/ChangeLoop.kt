package com.laffy.openpos.feature.sales

import com.laffy.openpos.core.network.ChangeSignal
import com.laffy.openpos.core.network.PosApiException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.isActive

/** All realtime change topics emitted by the Core POS server. */
val ALL_TOPICS: Set<String> = setOf(
    "sales",
    "preparation",
    "guest_orders",
    "tables",
    "shift",
    "catalog",
    "features",
)

private const val PAUSE_MS = 200L
private val RETRY_MS = longArrayOf(1_000L, 2_000L, 5_000L, 10_000L)
private const val OLD_SERVER_RETRY_MS = 60_000L
private const val HTTP_UNAUTHORIZED = 401
private const val HTTP_FORBIDDEN = 403
private const val HTTP_NOT_FOUND = 404

/**
 * Long-polls `GET /changes` until cancelled, stopped by `401`, or stopped by a
 * `403` that [onForbidden] confirms makes the session unusable (e.g., locked).
 *
 * A failed poll keeps the previous cursor so the next attempt catches up,
 * backs off (1s, 2s, 5s, 10s...), and refreshes [ALL_TOPICS] on recovery
 * even if the recovered response carries no topics.
 */
suspend fun runChangeLoop(
    fetch: suspend (String?) -> ChangeSignal,
    onTopics: suspend (Set<String>) -> Unit,
    setConnected: (Boolean) -> Unit,
    pause: suspend (Long) -> Unit,
    onForbidden: suspend (PosApiException) -> Boolean = { true },
) {
    var cursor: String? = null
    var failures = 0

    fun nextBackoff(): Long {
        val index = minOf(failures, RETRY_MS.lastIndex)
        failures += 1
        return RETRY_MS[index]
    }

    while (currentCoroutineContext().isActive) {
        val delayMs = try {
            val change = fetch(cursor)
            val recovered = failures > 0
            failures = 0
            cursor = change.cursor.ifBlank { null }
            setConnected(true)
            when {
                change.reset || recovered -> onTopics(ALL_TOPICS)
                change.topics.isNotEmpty() -> onTopics(change.topics.toSet())
            }
            PAUSE_MS
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            setConnected(false)
            if (e.statusCode == HTTP_UNAUTHORIZED) {
                return
            }
            if (e.statusCode == HTTP_FORBIDDEN) {
                if (onForbidden(e)) return
                nextBackoff()
            } else if (e.statusCode == HTTP_NOT_FOUND) {
                OLD_SERVER_RETRY_MS
            } else {
                nextBackoff()
            }
        } catch (_: Exception) {
            setConnected(false)
            nextBackoff()
        }
        pause(delayMs)
    }
}
