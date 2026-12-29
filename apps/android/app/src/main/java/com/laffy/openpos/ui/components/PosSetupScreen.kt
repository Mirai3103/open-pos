package com.laffy.openpos.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing

/** Centered, scroll-safe card frame shared by Connect, Sign-In, Lock and Checking. */
@Composable
fun PosSetupScreen(
    modifier: Modifier = Modifier,
    maxWidth: Dp = 520.dp,
    content: @Composable () -> Unit,
) {
    Box(
        modifier = modifier
            .fillMaxSize()
            .imePadding()
            .verticalScroll(rememberScrollState())
            .padding(PosSpacing.xl),
        contentAlignment = Alignment.Center,
    ) {
        PosCenteredCard(maxWidth = maxWidth) { content() }
    }
}

/** Brand name over the flow title, used at the top of auth and setup cards. */
@Composable
fun PosBrandHeading(
    title: String,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
    ) {
        Text(
            text = stringResource(R.string.app_name),
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.primary,
        )
        Text(
            text = title,
            style = MaterialTheme.typography.headlineSmall,
        )
    }
}

@Preview(showBackground = true, widthDp = 420, heightDp = 260)
@Composable
private fun PosSetupScreenPreview() {
    OpenPosTheme {
        PosSetupScreen {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier.padding(PosSpacing.xxl),
            ) {
                PosBrandHeading(title = "Đăng nhập thu ngân")
                Text(
                    text = "Nhập mã nhân viên và PIN",
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
        }
    }
}
