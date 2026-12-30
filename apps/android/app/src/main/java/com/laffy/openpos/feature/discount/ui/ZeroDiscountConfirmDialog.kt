package com.laffy.openpos.feature.discount.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme

@Composable
fun ZeroDiscountConfirmDialog(
    discountAmountVnd: Long,
    busy: Boolean,
    @StringRes errorRes: Int?,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    val compact = rememberCompactWidth()
    PosModalDialog(
        onDismiss = { if (!busy) onDismiss() },
        maxWidth = 440.dp,
        dismissOnBackPress = !busy,
        dismissOnClickOutside = !busy,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.xl),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = PosTheme.status.warningContainer,
                    contentColor = PosTheme.status.onWarningContainer,
                ) {
                    Box(
                        contentAlignment = Alignment.Center,
                        modifier = Modifier.size(40.dp),
                    ) {
                        Icon(
                            painter = painterResource(R.drawable.ic_warning),
                            contentDescription = null,
                            modifier = Modifier.size(24.dp),
                        )
                    }
                }
                Text(
                    text = stringResource(R.string.zero_discount_title),
                    style = MaterialTheme.typography.headlineSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.weight(1f),
                )
            }

            Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
                Text(
                    text = stringResource(
                        R.string.zero_discount_body,
                        formatVnd(discountAmountVnd),
                        formatVnd(0L),
                    ),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = stringResource(R.string.zero_discount_irreversible),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                )
            }

            if (errorRes != null) {
                PosNoticeBanner(
                    text = stringResource(errorRes),
                    tone = PosNoticeTone.Error,
                )
            }

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                OutlinedButton(
                    onClick = onDismiss,
                    enabled = !busy,
                    modifier = if (compact) {
                        Modifier
                            .widthIn(min = 96.dp)
                            .heightIn(min = PosSpacing.touchTarget)
                    } else {
                        Modifier
                            .weight(1f)
                            .heightIn(min = PosSpacing.touchTarget)
                    },
                ) {
                    Text(
                        text = stringResource(R.string.zero_discount_cancel),
                        maxLines = 1,
                    )
                }
                Button(
                    onClick = onConfirm,
                    enabled = !busy,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError,
                    ),
                    modifier = Modifier
                        .weight(1f)
                        .heightIn(min = PosSpacing.touchTarget),
                ) {
                    if (busy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(18.dp),
                            strokeWidth = 2.dp,
                            color = LocalContentColor.current,
                        )
                        Spacer(modifier = Modifier.width(PosSpacing.sm))
                    }
                    Text(
                        text = stringResource(
                            if (busy) R.string.zero_discount_working else R.string.zero_discount_confirm,
                        ),
                        maxLines = 1,
                    )
                }
            }
        }
    }
}
