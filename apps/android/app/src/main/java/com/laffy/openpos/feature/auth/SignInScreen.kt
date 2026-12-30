package com.laffy.openpos.feature.auth

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.ui.components.PosBrandHeading
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSetupScreen
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodyLarge
import com.laffy.openpos.ui.theme.monoBodySmall
import kotlinx.coroutines.launch
import java.util.Locale

private const val HTTP_UNAUTHORIZED = 401

@StringRes
internal fun signInErrorMessageRes(error: PosApiException): Int =
    if (error.statusCode == HTTP_UNAUTHORIZED || error.code == ServerErrorCodes.UNAUTHORIZED) {
        R.string.auth_invalid_credentials
    } else {
        messageRes(error)
    }

@Composable
fun SignInScreen(
    serverUrl: String,
    initialLoginCode: String,
    @StringRes notice: Int?,
    onSignIn: suspend (code: String, pin: String) -> PosApiException?,
    onChangeServer: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val compact = rememberCompactWidth()
    val scope = rememberCoroutineScope()
    var loginCode by remember(initialLoginCode) { mutableStateOf(initialLoginCode) }
    var pin by remember { mutableStateOf("") }
    var submitting by remember { mutableStateOf(false) }
    var errorRes by remember { mutableStateOf<Int?>(null) }

    val canSubmit = !submitting &&
        loginCode.trim().isNotEmpty() &&
        pin.length in SessionManager.MIN_PIN_LENGTH..SessionManager.MAX_PIN_LENGTH

    fun submit() {
        if (!canSubmit) return
        val enteredCode = loginCode
        val enteredPin = pin
        submitting = true
        errorRes = null
        scope.launch {
            val error = try {
                onSignIn(enteredCode, enteredPin)
            } finally {
                submitting = false
            }
            if (error != null) {
                pin = ""
                errorRes = signInErrorMessageRes(error)
            }
        }
    }

    Scaffold(modifier = modifier.fillMaxSize()) { innerPadding ->
        PosSetupScreen(
            modifier = Modifier.padding(innerPadding),
            maxWidth = 860.dp,
        ) {
            if (compact) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(PosSpacing.xxl),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                ) {
                    PosBrandHeading(title = stringResource(R.string.auth_sign_in_title))

                    LoginCodeField(
                        value = loginCode,
                        enabled = !submitting,
                        onValueChange = { value ->
                            loginCode = value.uppercase(Locale.ROOT)
                            errorRes = null
                        },
                    )

                    PinHint()

                    SignInErrorBanner(notice ?: errorRes)

                    PinEntryPad(
                        pin = pin,
                        onPinChange = { next ->
                            pin = next
                            errorRes = null
                        },
                        enabled = !submitting,
                        keyHeight = 56.dp,
                        keySpacing = 8.dp,
                        modifier = Modifier.fillMaxWidth(),
                    )

                    SignInSubmitButton(
                        canSubmit = canSubmit,
                        submitting = submitting,
                        onClick = { submit() },
                    )

                    HorizontalDivider()

                    OutlinedButton(
                        onClick = onChangeServer,
                        enabled = !submitting,
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = PosSpacing.touchTarget),
                    ) {
                        Text(stringResource(R.string.change_server))
                    }

                    ServerSummary(serverUrl)
                }
            } else {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(PosSpacing.xxl),
                    horizontalArrangement = Arrangement.spacedBy(32.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                    ) {
                        PosBrandHeading(title = stringResource(R.string.auth_sign_in_title))

                        LoginCodeField(
                            value = loginCode,
                            enabled = !submitting,
                            onValueChange = { value ->
                                loginCode = value.uppercase(Locale.ROOT)
                                errorRes = null
                            },
                        )

                        PinHint()

                        SignInErrorBanner(notice ?: errorRes)

                        SignInSubmitButton(
                            canSubmit = canSubmit,
                            submitting = submitting,
                            onClick = { submit() },
                        )

                        HorizontalDivider()

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            ServerSummary(
                                serverUrl = serverUrl,
                                modifier = Modifier
                                    .weight(1f)
                                    .padding(end = PosSpacing.md),
                            )
                            OutlinedButton(
                                onClick = onChangeServer,
                                enabled = !submitting,
                                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                            ) {
                                Text(stringResource(R.string.change_server))
                            }
                        }
                    }

                    PinEntryPad(
                        pin = pin,
                        onPinChange = { next ->
                            pin = next
                            errorRes = null
                        },
                        enabled = !submitting,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}

@Composable
private fun LoginCodeField(
    value: String,
    enabled: Boolean,
    onValueChange: (String) -> Unit,
) {
    PosOutlinedTextField(
        value = value,
        onValueChange = onValueChange,
        enabled = enabled,
        label = { Text(stringResource(R.string.auth_login_code_label)) },
        placeholder = {
            Text(
                text = stringResource(R.string.auth_login_code_placeholder),
                fontFamily = JetBrainsMono,
            )
        },
        textStyle = MaterialTheme.typography.monoBodyLarge,
        keyboardOptions = KeyboardOptions(
            capitalization = KeyboardCapitalization.Characters,
            autoCorrectEnabled = false,
            imeAction = ImeAction.Done,
        ),
    )
}

@Composable
private fun PinHint() {
    Text(
        text = stringResource(R.string.auth_pin_hint),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
private fun SignInErrorBanner(message: Int?) {
    if (message != null) {
        PosNoticeBanner(
            text = stringResource(message),
            tone = PosNoticeTone.Error,
        )
    }
}

@Composable
private fun SignInSubmitButton(
    canSubmit: Boolean,
    submitting: Boolean,
    onClick: () -> Unit,
) {
    PosPrimaryButton(
        text = stringResource(R.string.auth_sign_in_button),
        loadingText = stringResource(R.string.auth_signing_in),
        onClick = onClick,
        enabled = canSubmit,
        loading = submitting,
        minHeight = 52.dp,
        modifier = Modifier.fillMaxWidth(),
    )
}

@Composable
private fun ServerSummary(
    serverUrl: String,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        Text(
            text = stringResource(R.string.auth_server_label),
            style = MaterialTheme.typography.labelMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            text = serverUrl,
            style = MaterialTheme.typography.monoBodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
