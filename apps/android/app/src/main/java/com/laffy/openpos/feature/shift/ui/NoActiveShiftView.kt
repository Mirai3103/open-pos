package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.components.PosCenteredCard
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing

/**
 * Empty state displayed on the Shift tab when no sales shift is currently active.
 * Explains the blind-count principle and lets the cashier open a new shift.
 */
@Composable
fun NoActiveShiftView(
    connected: Boolean,
    busy: Boolean,
    onOpenShiftClick: () -> Unit,
    modifier: Modifier = Modifier,
    blindCountOn: Boolean = true,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(PosSpacing.xl),
    ) {
        PosCenteredCard(maxWidth = 560.dp) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(PosSpacing.xxl),
            ) {
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = MaterialTheme.colorScheme.surfaceContainerHighest,
                    contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                ) {
                    Text(
                        text = stringResource(R.string.shift_badge_none),
                        style = MaterialTheme.typography.labelLarge,
                        modifier = Modifier.padding(
                            horizontal = PosSpacing.md,
                            vertical = PosSpacing.xs,
                        ),
                    )
                }

                Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                    Text(
                        text = stringResource(R.string.shift_no_active_title),
                        style = MaterialTheme.typography.headlineSmall,
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                    Text(
                        text = stringResource(R.string.shift_no_active_subtitle),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }

                if (blindCountOn) {
                    PosNoticeBanner(
                        title = stringResource(R.string.shift_blind_notice_title),
                        body = stringResource(R.string.shift_blind_notice_body),
                        tone = PosNoticeTone.Info,
                        showWarningIcon = false,
                    )
                }

                PosPrimaryButton(
                    text = stringResource(R.string.shift_open_action),
                    onClick = onOpenShiftClick,
                    enabled = connected && !busy,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

@Preview(showBackground = true, widthDp = 960, heightDp = 600)
@Composable
private fun NoActiveShiftViewPreview() {
    OpenPosTheme {
        NoActiveShiftView(
            connected = true,
            busy = false,
            onOpenShiftClick = {},
        )
    }
}
