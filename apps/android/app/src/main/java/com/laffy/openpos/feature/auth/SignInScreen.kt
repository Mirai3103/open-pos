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
import com.laffy.openpos.ui.components.PosBrandHeading
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSetupScreen
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodyLarge
import com.laffy.openpos.ui.theme.monoBodySmall
import kotlinx.coroutines.launch
import java.util.Locale

private const val HTTP_UNAUTHORIZED = 401
private const val CODE_UNAUTHORIZED = "UNAUTHORIZED"

@StringRes
internal fun signInErrorMessageRes(error: PosApiException): Int =
    if (error.statusCode == HTTP_UNAUTHORIZED || error.code == CODE_UNAUTHORIZED) {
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

                    PosOutlinedTextField(
                        value = loginCode,
                        onValueChange = { value ->
                            loginCode = value.uppercase(Locale.ROOT)
                            errorRes = null
                        },
                        enabled = !submitting,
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

                    Text(
                        text = stringResource(R.string.auth_pin_hint),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )

                    val message = notice ?: errorRes
                    if (message != null) {
                        PosNoticeBanner(
                            text = stringResource(message),
                            tone = PosNoticeTone.Error,
                        )
                    }

                    PosPrimaryButton(
                        text = stringResource(R.string.auth_sign_in_button),
                        loadingText = stringResource(R.string.auth_signing_in),
                        onClick = { submit() },
                        enabled = canSubmit,
                        loading = submitting,
                        minHeight = 52.dp,
                        modifier = Modifier.fillMaxWidth(),
                    )

                    HorizontalDivider()

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(
                            modifier = Modifier
                                .weight(1f)
                                .padding(end = PosSpacing.md),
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
