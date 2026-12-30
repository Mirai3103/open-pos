package com.laffy.openpos.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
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
import com.laffy.openpos.ui.components.PosBrandHeading
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSetupScreen
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodyLarge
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

    val compact = rememberCompactWidth()
    val scope = rememberCoroutineScope()
    var pin by remember { mutableStateOf("") }
    var unlocking by remember { mutableStateOf(false) }
    var signingOut by remember { mutableStateOf(false) }
    var errorRes by remember { mutableStateOf<Int?>(null) }
    val busy = unlocking || signingOut

    val canUnlock = !busy &&
        pin.length in SessionManager.MIN_PIN_LENGTH..SessionManager.MAX_PIN_LENGTH

    fun submitUnlock() {
        if (!canUnlock) return
        val enteredPin = pin
        unlocking = true
        errorRes = null
        scope.launch {
            val error = try {
                onUnlock(enteredPin)
            } finally {
                unlocking = false
            }
            if (error != null) {
                pin = ""
                errorRes = if (error.statusCode == 401) R.string.auth_wrong_pin else messageRes(error)
            }
        }
    }

    fun submitSignOut() {
        if (busy) return
        signingOut = true
        scope.launch {
            try {
                onSignOut()
            } finally {
                signingOut = false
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
        color = MaterialTheme.colorScheme.surface,
    ) {
        PosSetupScreen(maxWidth = 860.dp) {
            if (compact) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(PosSpacing.xxl),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                ) {
                    PosBrandHeading(title = stringResource(R.string.auth_lock_title))

                    LockIdentity(displayName = displayName, loginCode = loginCode)

                    PinHint()

                    LockErrorBanner(errorRes)

                    PinEntryPad(
                        pin = pin,
                        onPinChange = { next ->
                            pin = next
                            errorRes = null
                        },
                        enabled = !busy,
                        keyHeight = 56.dp,
                        keySpacing = 8.dp,
                        modifier = Modifier.fillMaxWidth(),
                    )

                    LockActions(
                        canUnlock = canUnlock,
                        unlocking = unlocking,
                        busy = busy,
                        onUnlock = { submitUnlock() },
                        onSignOut = { submitSignOut() },
                    )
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
                        PosBrandHeading(title = stringResource(R.string.auth_lock_title))

                        LockIdentity(displayName = displayName, loginCode = loginCode)

                        PinHint()

                        LockErrorBanner(errorRes)

                        LockActions(
                            canUnlock = canUnlock,
                            unlocking = unlocking,
                            busy = busy,
                            onUnlock = { submitUnlock() },
                            onSignOut = { submitSignOut() },
                        )
                    }

                    PinEntryPad(
                        pin = pin,
                        onPinChange = { next ->
                            pin = next
                            errorRes = null
                        },
                        enabled = !busy,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}

@Composable
private fun LockIdentity(
    displayName: String,
    loginCode: String,
) {
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(
            text = displayName,
            style = MaterialTheme.typography.titleLarge,
        )
        if (loginCode.isNotBlank()) {
            Text(
                text = loginCode,
                style = MaterialTheme.typography.monoBodyLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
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
private fun LockErrorBanner(errorRes: Int?) {
    if (errorRes != null) {
        PosNoticeBanner(
            text = stringResource(errorRes),
            tone = PosNoticeTone.Error,
        )
    }
}

@Composable
private fun LockActions(
    canUnlock: Boolean,
    unlocking: Boolean,
    busy: Boolean,
    onUnlock: () -> Unit,
    onSignOut: () -> Unit,
) {
    PosPrimaryButton(
        text = stringResource(R.string.auth_unlock_button),
        loadingText = stringResource(R.string.auth_unlocking),
        onClick = onUnlock,
        enabled = canUnlock,
        loading = unlocking,
        minHeight = 52.dp,
        modifier = Modifier.fillMaxWidth(),
    )

    OutlinedButton(
        onClick = onSignOut,
        enabled = !busy,
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = PosSpacing.touchTarget),
    ) {
        Text(stringResource(R.string.auth_sign_out_button))
    }
}
