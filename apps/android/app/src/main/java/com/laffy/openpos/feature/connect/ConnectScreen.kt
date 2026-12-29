package com.laffy.openpos.feature.connect

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.laffy.openpos.R
import com.laffy.openpos.ui.components.PosBrandHeading
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSetupScreen
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodyLarge
import kotlinx.coroutines.launch

@Composable
fun ConnectScreen(
    controller: ConnectController,
    onConnected: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val state by controller.state.collectAsStateWithLifecycle()
    val needsPermission = remember { requiresLocalNetworkPermission() }
    var permissionGranted by remember { mutableStateOf(hasLocalNetworkPermission(context)) }
    val currentOnConnected by rememberUpdatedState(onConnected)

    fun refreshPermission() {
        val granted = hasLocalNetworkPermission(context)
        permissionGranted = granted
        if (granted && controller.state.value.problem == ConnectProblem.PERMISSION_DENIED) {
            controller.clearProblem()
        }
    }

    LifecycleEventEffect(Lifecycle.Event.ON_START) { refreshPermission() }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { refreshPermission() }

    val permissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
    ) { granted ->
        permissionGranted = granted
        val address = controller.state.value.address
        scope.launch {
            if (controller.connect(address, permissionGranted = granted)) {
                currentOnConnected()
            }
        }
    }

    fun submit() {
        if (controller.state.value.checking) return
        val address = controller.state.value.address
        if (needsPermission && !permissionGranted && normalizeServerAddress(address) != null) {
            permissionLauncher.launch(LOCAL_NETWORK_PERMISSION)
            return
        }
        scope.launch {
            if (controller.connect(address, permissionGranted = permissionGranted)) {
                currentOnConnected()
            }
        }
    }

    Scaffold(modifier = modifier.fillMaxSize()) { innerPadding ->
        PosSetupScreen(
            modifier = Modifier.padding(innerPadding),
            maxWidth = 520.dp,
        ) {
            Column(
                modifier = Modifier.padding(PosSpacing.xxl),
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    PosBrandHeading(title = stringResource(R.string.connect_title))
                    Text(
                        text = stringResource(R.string.connect_subtitle),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }

                if (needsPermission && !permissionGranted) {
                    Text(
                        text = stringResource(R.string.connect_permission_rationale),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }

                PosOutlinedTextField(
                    value = state.address,
                    onValueChange = controller::onAddressChange,
                    enabled = !state.checking,
                    isError = state.problem != null,
                    label = { Text(stringResource(R.string.connect_address_label)) },
                    placeholder = {
                        Text(
                            text = stringResource(R.string.connect_address_placeholder),
                            fontFamily = JetBrainsMono,
                        )
                    },
                    textStyle = MaterialTheme.typography.monoBodyLarge,
                    keyboardOptions = KeyboardOptions(
                        keyboardType = KeyboardType.Uri,
                        imeAction = ImeAction.Done,
                    ),
                    keyboardActions = KeyboardActions(onDone = { submit() }),
                )

                val problem = state.problem
                if (problem != null) {
                    Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.md)) {
                        PosNoticeBanner(
                            text = stringResource(problemMessageRes(problem)),
                            tone = PosNoticeTone.Error,
                        )
                        if (problem == ConnectProblem.PERMISSION_DENIED) {
                            OutlinedButton(
                                onClick = { openAppSettings(context) },
                                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                            ) {
                                Text(stringResource(R.string.connect_open_settings))
                            }
                        }
                    }
                }

                Spacer(modifier = Modifier.height(PosSpacing.xs))

                PosPrimaryButton(
                    text = stringResource(R.string.connect_button),
                    loadingText = stringResource(R.string.connect_checking),
                    onClick = { submit() },
                    enabled = !state.checking,
                    loading = state.checking,
                    minHeight = 52.dp,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

private fun problemMessageRes(problem: ConnectProblem): Int = when (problem) {
    ConnectProblem.INVALID_ADDRESS -> R.string.connect_problem_invalid_address
    ConnectProblem.PERMISSION_DENIED -> R.string.connect_permission_denied
    ConnectProblem.NO_ANSWER -> R.string.connect_problem_no_answer
    ConnectProblem.NOT_OPEN_POS -> R.string.connect_problem_not_open_pos
    ConnectProblem.NOT_READY -> R.string.connect_problem_not_ready
}
