package com.laffy.openpos.feature.auth

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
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
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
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

    LaunchedEffect(notice) {
        if (notice != null) {
            errorRes = null
        }
    }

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
                errorRes = if (notice != null && error.statusCode == 403) {
                    null
                } else {
                    messageRes(error)
                }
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
            Surface(
                modifier = Modifier.widthIn(max = 860.dp).fillMaxWidth(),
                shape = MaterialTheme.shapes.large,
                tonalElevation = 1.dp,
            ) {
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

                        OutlinedTextField(
                            value = loginCode,
                            onValueChange = { value ->
                                loginCode = value.uppercase(Locale.ROOT)
                                errorRes = null
                            },
                            modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
                            enabled = !submitting,
                            singleLine = true,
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

                        val message = errorRes ?: notice
                        if (message != null) {
                            Text(
                                text = stringResource(message),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.error,
                            )
                        }

                        Button(
                            onClick = { submit() },
                            enabled = canSubmit,
                            modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                        ) {
                            if (submitting) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.Center,
                                ) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(18.dp),
                                        strokeWidth = 2.dp,
                                        color = LocalContentColor.current,
                                    )
                                    Spacer(modifier = Modifier.width(12.dp))
                                    Text(stringResource(R.string.auth_signing_in))
                                }
                            } else {
                                Text(stringResource(R.string.auth_sign_in_button))
                            }
                        }

                        HorizontalDivider()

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
