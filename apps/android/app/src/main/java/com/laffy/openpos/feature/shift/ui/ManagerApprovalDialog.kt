package com.laffy.openpos.feature.shift.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.feature.auth.PinEntryPad
import com.laffy.openpos.feature.auth.SessionManager
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodyLarge
import kotlinx.coroutines.launch
import java.util.Locale

sealed interface ManagerApprovalOutcome {
    data object Approved : ManagerApprovalOutcome
    data class RetryInDialog(@StringRes val messageRes: Int) : ManagerApprovalOutcome
    data class DismissWithError(@StringRes val messageRes: Int) : ManagerApprovalOutcome
}

/**
 * In-tree manager verification dialog for sensitive shift operations (cash pay-in/pay-out
 * and closing a shift with discrepancies).
 *
 * Calls [onVisibleChanged] on entry/dispose so the host activity enables `FLAG_SECURE` while
 * visible. The entered PIN is never persisted or logged and is cleared after every submit.
 */
@Composable
fun ManagerApprovalDialog(
    title: String,
    description: String,
    confirmLabel: String,
    initialLoginCode: String,
    onSubmit: suspend (approverLoginCode: String, managerPin: String) -> ManagerApprovalOutcome,
    onDismiss: () -> Unit,
    onVisibleChanged: (Boolean) -> Unit,
) {
    val latestOnVisibleChanged by rememberUpdatedState(onVisibleChanged)
    DisposableEffect(Unit) {
        latestOnVisibleChanged(true)
        onDispose { latestOnVisibleChanged(false) }
    }

    val scope = rememberCoroutineScope()
    var loginCode by remember(initialLoginCode) {
        mutableStateOf(initialLoginCode.trim().uppercase(Locale.ROOT))
    }
    var pin by remember { mutableStateOf("") }
    var submitting by remember { mutableStateOf(false) }
    var errorRes by remember { mutableStateOf<Int?>(null) }

    val canSubmit = !submitting &&
        loginCode.trim().isNotEmpty() &&
        pin.length in SessionManager.MIN_PIN_LENGTH..SessionManager.MAX_PIN_LENGTH

    fun submit() {
        if (!canSubmit) return
        val normalizedCode = loginCode.trim().uppercase(Locale.ROOT)
        val enteredPin = pin
        submitting = true
        errorRes = null
        scope.launch {
            val outcome = try {
                onSubmit(normalizedCode, enteredPin)
            } finally {
                pin = ""
                submitting = false
            }
            when (outcome) {
                ManagerApprovalOutcome.Approved -> Unit
                is ManagerApprovalOutcome.RetryInDialog -> {
                    errorRes = outcome.messageRes
                }
                is ManagerApprovalOutcome.DismissWithError -> {
                    onDismiss()
                }
            }
        }
    }

    PosInTreeDialog(
        onDismiss = onDismiss,
        dismissEnabled = !submitting,
        maxWidth = 760.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = title,
                onClose = onDismiss,
                closeEnabled = !submitting,
            )
            HorizontalDivider()

            Column(
                modifier = Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.xl),
                    verticalAlignment = Alignment.Top,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = description,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )

                        PosOutlinedTextField(
                            value = loginCode,
                            onValueChange = { value ->
                                loginCode = value.uppercase(Locale.ROOT)
                                errorRes = null
                            },
                            enabled = !submitting,
                            label = { Text(stringResource(R.string.manager_approval_login_code_label)) },
                            placeholder = {
                                Text(
                                    text = stringResource(R.string.manager_approval_login_code_placeholder),
                                    fontFamily = JetBrainsMono,
                                )
                            },
                            textStyle = MaterialTheme.typography.monoBodyLarge,
                            keyboardOptions = KeyboardOptions(
                                capitalization = KeyboardCapitalization.Characters,
                                autoCorrectEnabled = false,
                                imeAction = ImeAction.Done,
                            ),
                            keyboardActions = KeyboardActions(
                                onDone = { submit() },
                            ),
                        )

                        Text(
                            text = stringResource(R.string.auth_pin_hint),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )

                        val currentError = errorRes
                        if (currentError != null) {
                            PosNoticeBanner(
                                text = stringResource(currentError),
                                tone = PosNoticeTone.Error,
                                showWarningIcon = true,
                            )
                        }

                        Row(
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            OutlinedButton(
                                onClick = onDismiss,
                                enabled = !submitting,
                                modifier = Modifier
                                    .widthIn(min = 96.dp)
                                    .heightIn(min = 52.dp),
                            ) {
                                Text(
                                    text = stringResource(R.string.manager_approval_cancel),
                                    style = MaterialTheme.typography.titleSmall,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }

                            PosPrimaryButton(
                                text = confirmLabel,
                                loadingText = stringResource(R.string.manager_approval_verifying),
                                onClick = ::submit,
                                enabled = canSubmit,
                                loading = submitting,
                                minHeight = 52.dp,
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }

                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = stringResource(R.string.manager_approval_pin_label),
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        PinEntryPad(
                            pin = pin,
                            onPinChange = { next ->
                                pin = next
                                errorRes = null
                            },
                            enabled = !submitting,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            }
        }
    }
}
