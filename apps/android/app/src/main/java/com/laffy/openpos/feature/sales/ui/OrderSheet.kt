package com.laffy.openpos.feature.sales.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing

/**
 * Full-screen order sheet shown on compact widths, with a back action and title header.
 */
@Composable
fun OrderSheet(
    onClose: () -> Unit,
    content: @Composable () -> Unit,
    modifier: Modifier = Modifier,
) {
    BackHandler(onBack = onClose)
    Surface(
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        modifier = modifier.fillMaxSize(),
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.padding(
                    start = PosSpacing.sm,
                    end = PosSpacing.lg,
                    top = PosSpacing.sm,
                    bottom = PosSpacing.sm,
                ),
            ) {
                IconButton(
                    onClick = onClose,
                    modifier = Modifier.sizeIn(
                        minWidth = PosSpacing.touchTarget,
                        minHeight = PosSpacing.touchTarget,
                    ),
                ) {
                    Icon(
                        painter = painterResource(R.drawable.ic_arrow_back),
                        contentDescription = stringResource(R.string.order_sheet_back),
                    )
                }
                Text(
                    text = stringResource(R.string.order_sheet_title),
                    style = MaterialTheme.typography.titleLarge,
                    maxLines = 1,
                    modifier = Modifier.weight(1f),
                )
            }
            HorizontalDivider()
            Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                content()
            }
        }
    }
}

@Preview(name = "Compact order sheet", showBackground = true, widthDp = 360, heightDp = 640)
@Composable
private fun OrderSheetCompactPreview() {
    OpenPosTheme {
        OrderSheet(
            onClose = {},
            content = { Box(modifier = Modifier.fillMaxSize()) },
        )
    }
}

@Preview(name = "Expanded order sheet", showBackground = true, widthDp = 960, heightDp = 640)
@Composable
private fun OrderSheetExpandedPreview() {
    OpenPosTheme {
        OrderSheet(
            onClose = {},
            content = { Box(modifier = Modifier.fillMaxSize()) },
        )
    }
}
