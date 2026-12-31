package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes

/** Server code groups shared by the Service Session commit/submit flows. */
internal object SessionErrors {
    val COMMIT_FAILURE_CODES: Set<String> = setOf(
        ServerErrorCodes.EMPTY_DRAFT,
        ServerErrorCodes.COMMIT_MENU_ITEM_UNAVAILABLE,
        ServerErrorCodes.COMMIT_MENU_ITEM_RETIRED,
        ServerErrorCodes.COMMIT_SIZE_REQUIRED,
        ServerErrorCodes.COMMIT_SIZE_INVALID,
        ServerErrorCodes.COMMIT_SIZE_UNAVAILABLE,
        ServerErrorCodes.COMMIT_SIZE_RETIRED,
        ServerErrorCodes.COMMIT_MODIFIER_OPTION_INVALID,
        ServerErrorCodes.COMMIT_MODIFIER_OPTION_UNAVAILABLE,
        ServerErrorCodes.COMMIT_MODIFIER_OPTION_RETIRED,
        ServerErrorCodes.COMMIT_MODIFIER_GROUP_INVALID,
        ServerErrorCodes.COMMIT_MODIFIER_GROUP_RETIRED,
        ServerErrorCodes.DRAFT_DISCOUNT_CONFLICT,
    )

    val SUBMIT_ALREADY_DONE_CODES: Set<String> = setOf(ServerErrorCodes.NOTHING_TO_SUBMIT)

    fun isZeroUnconfirmed(error: Throwable, confirmZero: Boolean): Boolean =
        error is PosApiException &&
            error.code == ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED &&
            !confirmZero
}
