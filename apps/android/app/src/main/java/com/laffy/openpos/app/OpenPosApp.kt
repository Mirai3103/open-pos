package com.laffy.openpos.app

import android.content.res.Configuration
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.feature.connect.ConnectController
import com.laffy.openpos.feature.connect.ConnectScreen
import com.laffy.openpos.ui.theme.JetBrainsMono

@Composable
fun OpenPosApp(
    container: AppContainer,
    modifier: Modifier = Modifier,
) {
    var serverUrl by remember(container) { mutableStateOf(container.prefs.serverUrl) }
    val connectController = remember(container) {
        ConnectController(
            prefs = container.prefs,
            probe = container::probeHealth,
        )
    }

    OpenPosApp(
        serverUrl = serverUrl,
        connectController = connectController,
        onConnected = { serverUrl = container.prefs.serverUrl },
        onChangeServer = { serverUrl = null },
        modifier = modifier,
    )
}

@Composable
fun OpenPosApp(
    serverUrl: String?,
    connectController: ConnectController,
    onConnected: () -> Unit,
    onChangeServer: () -> Unit,
    modifier: Modifier = Modifier,
) {
    OrientationGuard(modifier = modifier) {
        if (serverUrl == null) {
            ConnectScreen(
                controller = connectController,
                onConnected = onConnected,
            )
        } else {
            ConnectedPlaceholderScreen(
                serverUrl = serverUrl,
                onChangeServer = onChangeServer,
            )
        }
    }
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
private fun ConnectedPlaceholderScreen(
    serverUrl: String,
    onChangeServer: () -> Unit,
    modifier: Modifier = Modifier,
) {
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
                text = stringResource(R.string.connected_server_label),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = serverUrl,
                style = MaterialTheme.typography.headlineSmall.copy(fontFamily = JetBrainsMono),
                textAlign = TextAlign.Center,
            )
            OutlinedButton(
                onClick = onChangeServer,
                modifier = Modifier.heightIn(min = 48.dp),
            ) {
                Text(stringResource(R.string.change_server))
            }
        }
    }
}
