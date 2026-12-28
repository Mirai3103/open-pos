package com.laffy.openpos.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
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
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.ui.theme.JetBrainsMono
import kotlinx.coroutines.launch

/**
 * Full-screen lock overlay. Consumes all touch events behind it and swallows Back
 * so active screen state underneath survives lock and unlock untouched.
 */
@Composable
fun LockScreen(
    displayName: String,
    loginCode: String,
    onUnlock: suspend (pin: String) -> PosApiException?,
    onSignOut: suspend () -> Unit,
    modifier: Modifier = Modifier,
) {
    BackHandler(enabled = true) {}

    val scope = rememberCoroutineScope()
    var pin by remember { mutableStateOf("") }
    var submitting by remember { mutableStateOf(false) }
    var errorRes by remember { mutableStateOf<Int?>(null) }

    val canUnlock = !submitting &&
        pin.length in SessionManager.MIN_PIN_LENGTH..SessionManager.MAX_PIN_LENGTH

    fun submitUnlock() {
        if (!canUnlock) return
        val enteredPin = pin
        submitting = true
        errorRes = null
        scope.launch {
            val error = try {
                onUnlock(enteredPin)
            } finally {
                submitting = false
            }
            if (error != null) {
                pin = ""
                errorRes = if (error.statusCode == 401) R.string.auth_wrong_pin else messageRes(error)
            }
        }
    }

    fun submitSignOut() {
        if (submitting) return
        submitting = true
        scope.launch {
            try {
                onSignOut()
            } finally {
                submitting = false
            }
        }
    }

    Surface(
        modifier = modifier
            .fillMaxSize()
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = {},
            ),
        color = MaterialTheme.colorScheme.background,
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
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
                                text = stringResource(R.string.auth_lock_title),
                                style = MaterialTheme.typography.headlineSmall,
                            )
                        }

                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = displayName,
                                style = MaterialTheme.typography.titleLarge,
                            )
                            if (loginCode.isNotBlank()) {
                                Text(
                                    text = loginCode,
                                    style = MaterialTheme.typography.bodyLarge.copy(fontFamily = JetBrainsMono),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }

                        Text(
                            text = stringResource(R.string.auth_pin_hint),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )

                        if (errorRes != null) {
                            Text(
                                text = stringResource(errorRes!!),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.error,
                            )
                        }

                        Button(
                            onClick = { submitUnlock() },
                            enabled = canUnlock,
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
                                    Text(stringResource(R.string.auth_unlocking))
                                }
                            } else {
                                Text(stringResource(R.string.auth_unlock_button))
                            }
                        }

                        OutlinedButton(
                            onClick = { submitSignOut() },
                            enabled = !submitting,
                            modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                        ) {
                            Text(stringResource(R.string.auth_sign_out_button))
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
