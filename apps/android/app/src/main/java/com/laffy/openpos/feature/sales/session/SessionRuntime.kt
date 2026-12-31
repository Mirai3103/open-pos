package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.command.AppCommands
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.SaleStore
import kotlinx.coroutines.CancellationException

/** Result of one gated Service Session command plus the epoch it started in. */
internal data class SessionCommandRun<T>(val value: T, val epoch: Long)

/**
 * Internal collaborator entry point: runs a whole Service Session action inside
 * [SaleStore]'s single command gate (and therefore [SaleStore]'s one busy state).
 */
internal class SessionRuntime(val store: SaleStore) {
    val commands: AppCommands get() = store.commands
    val scope get() = store.commands.scope

    /** Runs in the caller's scope (preserves SaleStore-origin cancellation semantics). */
    suspend fun <T> command(
        suppressGoneFor: String? = null,
        block: suspend SessionCommandScope.() -> T,
    ): SessionCommandRun<T>? = store.runSessionCommand(suppressGoneFor, block)

    /** Runs on the application scope so caller cancellation cannot abort the write. */
    suspend fun <T> appCommand(
        suppressGoneFor: String? = null,
        block: suspend SessionCommandScope.() -> T,
    ): SessionCommandRun<T>? = commands.run { store.runSessionCommand(suppressGoneFor, block) }
}

/**
 * Scope handed to every command block: raw API access, step-level failure capture
 * with the shared reread-after-error policy, and projection application guarded by
 * the command epoch and the optional own-close suppression.
 */
internal class SessionCommandScope(
    val store: SaleStore,
    val api: PosApi,
    val epochAtStart: Long,
    val suppressGoneFor: String?,
) {
    val commands: AppCommands get() = store.commands

    fun isEpochCurrent(): Boolean = store.isEpochCurrent(epochAtStart)

    /** True only while the active pointer, loaded projection and command epoch all still match. */
    fun isCurrentSession(sessionId: String): Boolean =
        store.currentSessionId() == sessionId &&
            store.state.value.session?.id == sessionId &&
            isEpochCurrent()

    /**
     * Runs one API step. Any non-cancellation failure becomes [Result.failure];
     * failures covered by [SaleStore.shouldRereadAfterError] trigger the shared
     * active-session reread inside [SessionCommandScope]'s command gate.
     */
    suspend fun <T> call(
        skipRereadIf: (Throwable) -> Boolean = { false },
        block: suspend (PosApi) -> T,
    ): Result<T> {
        val result = try {
            Result.success(block(api))
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            Result.failure(e)
        }
        val error = result.exceptionOrNull()
        if (
            error != null &&
            isEpochCurrent() &&
            !skipRereadIf(error) &&
            store.shouldRereadAfterError(error)
        ) {
            store.rereadActiveSessionAfterError(error, epochAtStart, suppressGoneFor)
        }
        return result
    }

    suspend fun applyActive(sessionId: String, session: ServiceSession) {
        store.applyActiveIfMatches(sessionId, session, epochAtStart, suppressGoneFor)
    }

    fun applySession(session: ServiceSession) {
        if (!isEpochCurrent()) return
        store.applySessionProjection(session, suppressGoneFor)
    }

    suspend fun reread(sessionId: String): ServiceSession? =
        store.rereadActiveSessionReturning(sessionId, epochAtStart, suppressGoneFor)
}
