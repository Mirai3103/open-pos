package com.laffy.openpos.feature.auth

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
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
import com.laffy.openpos.ui.components.PosCenteredCard
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.JetBrainsMono
import kotlinx.coroutines.launch
import java.util.Locale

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
                errorRes = messageRes(error)
            }
        }
    }

    Scaffold(modifier = modifier.fillMaxSize()) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(24.dp),
            contentAlignment = Alignment.Center,
        ) {
            PosCenteredCard(maxWidth = 860.dp) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(28.dp),
                    horizontalArrangement = Arrangement.spacedBy(32.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                    ) {
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                text = stringResource(R.string.app_name),
                                style = MaterialTheme.typography.labelLarge,
                                color = MaterialTheme.colorScheme.primary,
                            )
                            Text(
                                text = stringResource(R.string.auth_sign_in_title),
                                style = MaterialTheme.typography.headlineSmall,
                            )
                        }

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
                            textStyle = MaterialTheme.typography.bodyLarge.copy(fontFamily = JetBrainsMono),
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

                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(
                                modifier = Modifier.weight(1f).padding(end = 12.dp),
                                verticalArrangement = Arrangement.spacedBy(2.dp),
                            ) {
                                Text(
                                    text = stringResource(R.string.auth_server_label),
                                    style = MaterialTheme.typography.labelMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                Text(
                                    text = serverUrl,
                                    style = MaterialTheme.typography.bodySmall.copy(fontFamily = JetBrainsMono),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            OutlinedButton(
                                onClick = onChangeServer,
                                enabled = !submitting,
                                modifier = Modifier.heightIn(min = 48.dp),
                            ) {
                                Text(stringResource(R.string.change_server))
                            }
                        }
                    }

                    PinPad(
                        length = pin.length,
                        onDigit = { digit ->
                            if (pin.length < SessionManager.MAX_PIN_LENGTH) {
                                pin += digit.toString()
                                errorRes = null
                            }
                        },
                        onBackspace = {
                            if (pin.isNotEmpty()) {
                                pin = pin.dropLast(1)
                            }
                        },
                        onClear = {
                            pin = ""
                        },
                        enabled = !submitting,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}
