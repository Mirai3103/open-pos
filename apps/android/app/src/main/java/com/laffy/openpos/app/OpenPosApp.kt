package com.laffy.openpos.app

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.res.Configuration
import android.view.WindowManager
import androidx.annotation.StringRes
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.feature.auth.AuthState
import com.laffy.openpos.feature.auth.LockScreen
import com.laffy.openpos.feature.auth.SignInScreen
import com.laffy.openpos.feature.connect.ConnectController
import com.laffy.openpos.feature.connect.ConnectScreen
import com.laffy.openpos.feature.sales.runChangeLoop
import com.laffy.openpos.ui.theme.JetBrainsMono
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun OpenPosApp(
    container: AppContainer,
    modifier: Modifier = Modifier,
) {
    var serverUrl by remember(container) { mutableStateOf(container.prefs.serverUrl) }
    var connectionEpoch by remember(container) { mutableIntStateOf(0) }
    val authState by container.sessionManager.state.collectAsStateWithLifecycle()
    val refreshError by container.sessionManager.refreshError.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()
    val connectController = remember(container) {
        ConnectController(
            prefs = container.prefs,
            probe = container::probeHealth,
        )
    }

    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner, serverUrl, connectionEpoch) {
        if (serverUrl == null) {
            return@DisposableEffect onDispose {}
        }
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                scope.launch { container.sessionManager.refresh() }
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    val isActiveCashier = serverUrl != null && authState is AuthState.Active
    LaunchedEffect(lifecycleOwner, isActiveCashier, serverUrl, connectionEpoch) {
        if (!isActiveCashier) return@LaunchedEffect
        lifecycleOwner.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            launch { container.saleStore.refresh() }
            runChangeLoop(
                fetch = { cursor -> container.api().changes(cursor) },
                onTopics = { topics -> container.saleStore.refresh(topics) },
                setConnected = container.saleStore::setConnected,
                pause = { ms -> delay(ms) },
            )
        }
    }

    val isPinScreenVisible = serverUrl != null &&
        (authState is AuthState.SignedOut || authState is AuthState.Locked)
    SecureWindowEffect(enabled = isPinScreenVisible)

    OpenPosApp(
        serverUrl = serverUrl,
        connectController = connectController,
        onConnected = {
            serverUrl = container.prefs.serverUrl
            connectionEpoch += 1
        },
        onChangeServer = { serverUrl = null },
        authState = authState,
        refreshError = refreshError,
        lastLoginCode = container.prefs.lastLoginCode.orEmpty(),
        onRetryRefresh = { scope.launch { container.sessionManager.refresh() } },
        onSignIn = container.sessionManager::signIn,
        onUnlock = container.sessionManager::unlock,
        onLock = { scope.launch { container.sessionManager.lock() } },
        onSignOut = container.sessionManager::signOut,
        modifier = modifier,
    )
}

/** Overload kept for orientation and connect-only Compose tests. */
@Composable
fun OpenPosApp(
    serverUrl: String?,
    connectController: ConnectController,
    onConnected: () -> Unit,
    onChangeServer: () -> Unit,
    modifier: Modifier = Modifier,
) {
    OpenPosApp(
        serverUrl = serverUrl,
        connectController = connectController,
        onConnected = onConnected,
        onChangeServer = onChangeServer,
        authState = AuthState.SignedOut(),
        refreshError = null,
        lastLoginCode = "",
        onRetryRefresh = {},
        onSignIn = { _, _ -> null },
        onUnlock = { _ -> null },
        onLock = {},
        onSignOut = {},
        modifier = modifier,
    )
}

@Composable
private fun OpenPosApp(
    serverUrl: String?,
    connectController: ConnectController,
    onConnected: () -> Unit,
    onChangeServer: () -> Unit,
    authState: AuthState,
    @StringRes refreshError: Int?,
    lastLoginCode: String,
    onRetryRefresh: () -> Unit,
    onSignIn: suspend (code: String, pin: String) -> PosApiException?,
    onUnlock: suspend (pin: String) -> PosApiException?,
    onLock: () -> Unit,
    onSignOut: suspend () -> Unit,
    modifier: Modifier = Modifier,
) {
    var lastActive by remember(serverUrl) { mutableStateOf<AuthState.Active?>(null) }
    LaunchedEffect(authState) {
        when (authState) {
            is AuthState.Active -> lastActive = authState
            is AuthState.SignedOut -> lastActive = null
            else -> Unit
        }
    }

    OrientationGuard(modifier = modifier) {
        if (serverUrl == null) {
            ConnectScreen(
                controller = connectController,
                onConnected = onConnected,
            )
        } else {
            when (authState) {
                is AuthState.Checking -> CheckingScreen(
                    serverUrl = serverUrl,
                    errorRes = refreshError,
                    onRetry = onRetryRefresh,
                    onChangeServer = onChangeServer,
                )

                is AuthState.SignedOut -> SignInScreen(
                    serverUrl = serverUrl,
                    initialLoginCode = lastLoginCode,
                    notice = authState.notice,
                    onSignIn = onSignIn,
                    onChangeServer = onChangeServer,
                )

                is AuthState.Active, is AuthState.Locked -> {
                    val isLocked = authState is AuthState.Locked
                    val activeIdentity = (authState as? AuthState.Active) ?: lastActive
                    Box(modifier = Modifier.fillMaxSize()) {
                        if (activeIdentity != null) {
                            Box(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .then(if (isLocked) Modifier.clearAndSetSemantics {} else Modifier),
                            ) {
                                ActivePlaceholderScreen(
                                    displayName = activeIdentity.displayName,
                                    loginCode = activeIdentity.loginCode,
                                    onLock = onLock,
                                    onSignOut = onSignOut,
                                )
                            }
                        }
                        if (authState is AuthState.Locked) {
                            LockScreen(
                                displayName = authState.displayName,
                                loginCode = authState.loginCode,
                                onUnlock = onUnlock,
                                onSignOut = onSignOut,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SecureWindowEffect(enabled: Boolean) {
    val context = LocalContext.current
    DisposableEffect(context, enabled) {
        val window = context.findActivity()?.window
        if (enabled) {
            window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        } else {
            window?.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
        onDispose {
            window?.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
    }
}

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}

@Composable
fun OrientationGuard(
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val isPortrait = LocalConfiguration.current.orientation == Configuration.ORIENTATION_PORTRAIT
    Box(modifier = modifier.fillMaxSize()) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .then(if (isPortrait) Modifier.clearAndSetSemantics {} else Modifier),
        ) {
            content()
        }
        if (isPortrait) {
            PortraitCover(modifier = Modifier.fillMaxSize())
        }
    }
}

@Composable
private fun PortraitCover(modifier: Modifier = Modifier) {
    val message = stringResource(R.string.rotate_to_landscape)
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
            modifier = Modifier.fillMaxSize().padding(32.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = message,
                style = MaterialTheme.typography.headlineSmall,
                textAlign = TextAlign.Center,
            )
        }
    }
}

@Composable
private fun CheckingScreen(
    serverUrl: String,
    @StringRes errorRes: Int?,
    onRetry: () -> Unit,
    onChangeServer: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(modifier = modifier.fillMaxSize()) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(24.dp),
            contentAlignment = Alignment.Center,
        ) {
            Surface(
                modifier = Modifier.widthIn(max = 520.dp).fillMaxWidth(),
                shape = MaterialTheme.shapes.large,
                tonalElevation = 1.dp,
            ) {
                Column(
                    modifier = Modifier.padding(28.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    if (errorRes == null) {
                        CircularProgressIndicator()
                        Text(
                            text = stringResource(R.string.auth_checking),
                            style = MaterialTheme.typography.titleMedium,
                            textAlign = TextAlign.Center,
                        )
                    } else {
                        Text(
                            text = stringResource(errorRes),
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.error,
                            textAlign = TextAlign.Center,
                        )
                    }
                    Text(
                        text = serverUrl,
                        style = MaterialTheme.typography.bodySmall.copy(fontFamily = JetBrainsMono),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (errorRes != null) {
                            Button(
                                onClick = onRetry,
                                modifier = Modifier.heightIn(min = 48.dp),
                            ) {
                                Text(stringResource(R.string.auth_retry))
                            }
                        }
                        OutlinedButton(
                            onClick = onChangeServer,
                            modifier = Modifier.heightIn(min = 48.dp),
                        ) {
                            Text(stringResource(R.string.change_server))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ActivePlaceholderScreen(
    displayName: String,
    loginCode: String,
    onLock: () -> Unit,
    onSignOut: suspend () -> Unit,
    modifier: Modifier = Modifier,
) {
    val scope = rememberCoroutineScope()
    Scaffold(modifier = modifier.fillMaxSize()) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(24.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterVertically),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = stringResource(R.string.auth_active_placeholder_title),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = displayName,
                style = MaterialTheme.typography.headlineSmall,
                textAlign = TextAlign.Center,
            )
            if (loginCode.isNotBlank()) {
                Text(
                    text = loginCode,
                    style = MaterialTheme.typography.bodyLarge.copy(fontFamily = JetBrainsMono),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Row(
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Button(
                    onClick = onLock,
                    modifier = Modifier.heightIn(min = 48.dp),
                ) {
                    Text(stringResource(R.string.auth_lock_button))
                }
                OutlinedButton(
                    onClick = { scope.launch { onSignOut() } },
                    modifier = Modifier.heightIn(min = 48.dp),
                ) {
                    Text(stringResource(R.string.auth_sign_out_button))
                }
            }
        }
    }
}
