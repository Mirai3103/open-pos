package com.laffy.openpos.feature.tables.ui

import androidx.annotation.StringRes
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.tables.rules.FloorTable
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

/**
 * Busy/error shell shared by every [OpenTableDialog] caller. Request-id reuse, 4xx/409
 * clearing, and the post-conflict refresh stay owned by the dine-in command module.
 */
data class OpenTableRequestState(
    val submitting: Boolean = false,
    @StringRes val errorRes: Int? = null,
)

internal fun OpenTableRequestState.submitting(): OpenTableRequestState =
    copy(submitting = true, errorRes = null)

internal fun OpenTableRequestState.failed(@StringRes errorRes: Int): OpenTableRequestState =
    copy(submitting = false, errorRes = errorRes)

internal fun OpenTableRequestState.cancelled(): OpenTableRequestState =
    copy(submitting = false)

internal fun OpenTableRequestState.cleared(): OpenTableRequestState =
    OpenTableRequestState()

@Composable
internal fun OpenTableDialogHost(
    initialTableId: String,
    tables: List<FloorTable>,
    externalBusy: Boolean,
    onOpenTable: suspend (List<String>) -> Result<ServiceSession>,
    onSuccess: () -> Unit,
    onDismiss: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var request by remember(initialTableId) { mutableStateOf(OpenTableRequestState()) }

    OpenTableDialog(
        initialTableId = initialTableId,
        tables = tables,
        busy = externalBusy || request.submitting,
        errorRes = request.errorRes,
        onConfirm = { selectedIds ->
            if (request.submitting || externalBusy || selectedIds.isEmpty()) return@OpenTableDialog
            request = request.submitting()
            scope.launch {
                try {
                    val result = onOpenTable(selectedIds)
                    if (result.isSuccess) {
                        request = request.cancelled()
                        onSuccess()
                    } else {
                        request = request.failed(messageRes(result.exceptionOrNull()!!))
                    }
                } catch (e: CancellationException) {
                    request = request.cancelled()
                    throw e
                } catch (e: Throwable) {
                    request = request.cancelled()
                    throw e
                }
            }
        },
        onDismiss = {
            if (!request.submitting) {
                request = request.cleared()
                onDismiss()
            }
        },
    )
}
