package com.laffy.openpos.feature.shift.rules

enum class GuidedCashMode { DENOMINATION, DIRECT }

data class GuidedCashCountState(
    val mode: GuidedCashMode,
    val directAmountVnd: Long = 0L,
    val counts: Map<Long, Int> = emptyMap(),
    val countsDirty: Boolean = false,
)

enum class ExpectedCashDiffTone { MATCH, OVER, SHORT }

data class ExpectedCashDiff(
    val differenceVnd: Long,
    val tone: ExpectedCashDiffTone,
)

fun clampGuidedAmount(amountVnd: Long?): Long =
    (amountVnd ?: 0L).coerceIn(0L, MAX_SHIFT_AMOUNT_VND)

fun initialGuidedCashCountState(showGuided: Boolean): GuidedCashCountState =
    GuidedCashCountState(
        mode = if (showGuided) GuidedCashMode.DIRECT else GuidedCashMode.DENOMINATION,
    )

fun effectiveCashCountTotal(state: GuidedCashCountState): Long = when (state.mode) {
    GuidedCashMode.DENOMINATION -> calculateDenominationTotal(state.counts)
    GuidedCashMode.DIRECT -> state.directAmountVnd.coerceAtLeast(0L)
}

fun updateGuidedDirectAmount(
    state: GuidedCashCountState,
    amountVnd: Long,
): GuidedCashCountState = state.copy(
    directAmountVnd = clampGuidedAmount(amountVnd),
)

fun updateGuidedDenominationCounts(
    state: GuidedCashCountState,
    counts: Map<Long, Int>,
): GuidedCashCountState = state.copy(
    counts = counts,
    countsDirty = true,
)

fun switchGuidedCashMode(
    state: GuidedCashCountState,
    nextMode: GuidedCashMode,
): GuidedCashCountState {
    if (nextMode == GuidedCashMode.DIRECT && state.mode == GuidedCashMode.DENOMINATION && state.countsDirty) {
        return state.copy(
            mode = GuidedCashMode.DIRECT,
            directAmountVnd = clampGuidedAmount(calculateDenominationTotal(state.counts)),
            countsDirty = false,
        )
    }
    return state.copy(mode = nextMode)
}

fun quickFillExpectedCash(
    state: GuidedCashCountState,
    expectedCashVnd: Long,
): GuidedCashCountState = state.copy(
    mode = GuidedCashMode.DIRECT,
    directAmountVnd = clampGuidedAmount(expectedCashVnd),
    countsDirty = false,
)

/**
 * Handles a live `showGuided` toggle while the cash-count dialog is open:
 * - `true -> false`: fails closed by clearing [GuidedCashCountState.directAmountVnd]
 *   and switching back to [GuidedCashMode.DENOMINATION] while preserving any
 *   in-progress denomination bill counts.
 * - `false -> true`: preserves the cashier's in-progress input unchanged.
 */
fun applyCashGuidedChange(
    state: GuidedCashCountState,
    nextShowGuided: Boolean,
): GuidedCashCountState {
    if (nextShowGuided) return state
    return state.copy(
        mode = GuidedCashMode.DENOMINATION,
        directAmountVnd = 0L,
        countsDirty = false,
    )
}

fun computeExpectedCashDiff(
    countedVnd: Long,
    expectedCashVnd: Long,
): ExpectedCashDiff {
    val diff = countedVnd - expectedCashVnd
    val tone = when {
        diff == 0L -> ExpectedCashDiffTone.MATCH
        diff > 0L -> ExpectedCashDiffTone.OVER
        else -> ExpectedCashDiffTone.SHORT
    }
    return ExpectedCashDiff(differenceVnd = diff, tone = tone)
}
