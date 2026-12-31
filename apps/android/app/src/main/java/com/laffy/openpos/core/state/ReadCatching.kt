package com.laffy.openpos.core.state

import kotlinx.coroutines.CancellationException

/** Runs a read and captures failures as [Result], always propagating [CancellationException]. */
suspend fun <T> readCatching(block: suspend () -> T): Result<T> = try {
    Result.success(block())
} catch (e: CancellationException) {
    throw e
} catch (e: Throwable) {
    Result.failure(e)
}
