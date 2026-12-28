package com.laffy.openpos.feature.checkout

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.sales.rules.appendTenderKey
import com.laffy.openpos.feature.sales.rules.changeDue
import com.laffy.openpos.feature.sales.rules.isTenderSufficient
import com.laffy.openpos.feature.sales.rules.suggestTenders
import com.laffy.openpos.ui.theme.JetBrainsMono

@Composable
fun PaymentDialog(
    state: CheckoutState,
    onSetTender: (Long) -> Unit,
    onConfirm: () -> Unit,
    onResubmit: () -> Unit,
    onClose: () -> Unit,
    onNextCustomer: () -> Unit,
) {
    if (state is CheckoutState.Closed) return

    val canDismiss = when (state) {
        is CheckoutState.Collecting -> !state.working && !state.outcomeUnknown
        is CheckoutState.Paid -> state.submit != SubmitStatus.SENDING
        CheckoutState.Closed -> true
    }
    val dismissOnOutsideClick = state is CheckoutState.Collecting && canDismiss

    Dialog(
        onDismissRequest = { if (canDismiss) onClose() },
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            dismissOnBackPress = canDismiss,
            dismissOnClickOutside = dismissOnOutsideClick,
        ),
    ) {
        Surface(
            shape = MaterialTheme.shapes.extraLarge,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 24.dp, vertical = 16.dp)
                .widthIn(max = if (state is CheckoutState.Collecting && state.totalVnd > 0L) 820.dp else 560.dp)
                .heightIn(max = 720.dp),
        ) {
            when (state) {
                is CheckoutState.Collecting -> CollectingContent(
                    state = state,
                    onSetTender = onSetTender,
                    onConfirm = onConfirm,
                    onClose = onClose,
                )

                is CheckoutState.Paid -> PaidContent(
                    state = state,
                    onResubmit = onResubmit,
                    onClose = onClose,
                    onNextCustomer = onNextCustomer,
                )

                CheckoutState.Closed -> Unit
            }
        }
    }
}

@Composable
private fun CollectingContent(
    state: CheckoutState.Collecting,
    onSetTender: (Long) -> Unit,
    onConfirm: () -> Unit,
    onClose: () -> Unit,
) {
    val editable = !state.working && !state.outcomeUnknown
    val isZeroBill = state.totalVnd == 0L
    val changeVnd = changeDue(state.tenderedVnd, state.totalVnd)
    val confirmEnabled = when {
        state.working -> false
        state.outcomeUnknown -> true
        isZeroBill -> true
        else -> isTenderSufficient(state.tenderedVnd, state.totalVnd)
    }

    Column(modifier = Modifier.fillMaxWidth()) {
        DialogHeader(
            title = stringResource(R.string.checkout_title),
            closeEnabled = editable,
            onClose = onClose,
        )
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

        Column(
            verticalArrangement = Arrangement.spacedBy(16.dp),
            modifier = Modifier
                .weight(1f, fill = false)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 24.dp, vertical = 16.dp),
        ) {
            if (isZeroBill) {
                Text(
                    text = stringResource(R.string.checkout_zero_bill),
                    style = MaterialTheme.typography.titleLarge,
                    color = MaterialTheme.colorScheme.onSurface,
                    textAlign = TextAlign.Center,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 24.dp),
                )
            } else {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(24.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                        modifier = Modifier.weight(1f),
                    ) {
                        AmountRow(
                            label = stringResource(R.string.checkout_total_label),
                            value = formatVnd(state.totalVnd),
                            valueStyle = MaterialTheme.typography.headlineSmall.copy(fontFamily = JetBrainsMono),
                            emphasize = false,
                        )
                        AmountRow(
                            label = stringResource(R.string.checkout_tendered_label),
                            value = formatVnd(state.tenderedVnd),
                            valueStyle = MaterialTheme.typography.headlineSmall.copy(fontFamily = JetBrainsMono),
                            emphasize = false,
                        )
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        AmountRow(
                            label = stringResource(R.string.checkout_change_label),
                            value = formatVnd(changeVnd),
                            valueStyle = MaterialTheme.typography.headlineMedium.copy(fontFamily = JetBrainsMono),
                            emphasize = true,
                        )

                        Spacer(modifier = Modifier.heightIn(min = 4.dp))
                        Text(
                            text = stringResource(R.string.checkout_quick_tenders),
                            style = MaterialTheme.typography.titleSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        QuickTenderGrid(
                            suggestions = suggestTenders(state.totalVnd),
                            selectedVnd = state.tenderedVnd,
                            enabled = editable,
                            onSelect = onSetTender,
                        )
                    }

                    CashKeypad(
                        enabled = editable,
                        onKey = { key -> onSetTender(appendTenderKey(state.tenderedVnd, key)) },
                        modifier = Modifier.weight(1f),
                    )
                }
            }

            if (state.outcomeUnknown) {
                CheckoutNoticeBanner(text = stringResource(R.string.checkout_unknown_outcome))
            } else if (state.message != null) {
                CheckoutNoticeBanner(text = stringResource(state.message))
            }
        }

        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 24.dp, vertical = 16.dp),
        ) {
            Button(
                onClick = onConfirm,
                enabled = confirmEnabled,
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 56.dp),
            ) {
                when {
                    state.working -> {
                        CircularProgressIndicator(
                            modifier = Modifier.size(20.dp),
                            strokeWidth = 2.dp,
                        )
                        Spacer(modifier = Modifier.width(12.dp))
                        Text(
                            text = stringResource(R.string.checkout_working),
                            style = MaterialTheme.typography.titleMedium,
                        )
                    }

                    state.outcomeUnknown -> {
                        Text(
                            text = stringResource(R.string.checkout_retry),
                            style = MaterialTheme.typography.titleMedium,
                        )
                    }

                    isZeroBill -> {
                        Text(
                            text = stringResource(R.string.checkout_confirm_zero),
                            style = MaterialTheme.typography.titleMedium,
                        )
                    }

                    else -> {
                        Text(
                            text = stringResource(R.string.checkout_confirm_paid, formatVnd(state.totalVnd)),
                            style = MaterialTheme.typography.titleMedium,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun PaidContent(
    state: CheckoutState.Paid,
    onResubmit: () -> Unit,
    onClose: () -> Unit,
    onNextCustomer: () -> Unit,
) {
    val isZeroBill = state.appliedVnd == 0L
    val isSending = state.submit == SubmitStatus.SENDING

    Column(modifier = Modifier.fillMaxWidth()) {
        DialogHeader(
            title = stringResource(
                if (isZeroBill) R.string.checkout_paid_zero_title else R.string.checkout_paid_title,
            ),
            closeEnabled = !isSending,
            onClose = onClose,
        )
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(12.dp),
            modifier = Modifier
                .weight(1f, fill = false)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 24.dp, vertical = 24.dp),
        ) {
            Text(
                text = stringResource(R.string.checkout_change_label),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = formatVnd(state.changeVnd),
                style = MaterialTheme.typography.displayLarge.copy(fontFamily = JetBrainsMono),
                color = MaterialTheme.colorScheme.primary,
                textAlign = TextAlign.Center,
            )
            Text(
                text = if (isZeroBill) {
                    stringResource(R.string.checkout_zero_bill)
                } else {
                    stringResource(R.string.checkout_paid_applied, formatVnd(state.appliedVnd))
                },
                style = MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            Spacer(modifier = Modifier.heightIn(min = 4.dp))

            when (state.submit) {
                SubmitStatus.SENDING -> {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(20.dp),
                            strokeWidth = 2.dp,
                        )
                        Text(
                            text = stringResource(R.string.checkout_submitting),
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }

                SubmitStatus.SENT -> {
                    Surface(
                        color = MaterialTheme.colorScheme.primaryContainer,
                        contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                        shape = MaterialTheme.shapes.medium,
                    ) {
                        Text(
                            text = stringResource(R.string.checkout_submitted),
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.padding(horizontal = 20.dp, vertical = 12.dp),
                        )
                    }
                }

                SubmitStatus.FAILED -> {
                    Surface(
                        color = MaterialTheme.colorScheme.errorContainer,
                        contentColor = MaterialTheme.colorScheme.onErrorContainer,
                        shape = MaterialTheme.shapes.medium,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier.padding(16.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Icon(
                                    painter = painterResource(R.drawable.ic_warning),
                                    contentDescription = null,
                                    modifier = Modifier.size(20.dp),
                                )
                                Text(
                                    text = stringResource(R.string.checkout_submit_failed),
                                    style = MaterialTheme.typography.titleSmall,
                                    fontWeight = FontWeight.SemiBold,
                                )
                            }
                            if (state.submitError != null) {
                                Text(
                                    text = stringResource(state.submitError),
                                    style = MaterialTheme.typography.bodyMedium,
                                    textAlign = TextAlign.Center,
                                )
                            }
                            OutlinedButton(
                                onClick = onResubmit,
                                modifier = Modifier.heightIn(min = 48.dp),
                            ) {
                                Text(stringResource(R.string.checkout_resubmit))
                            }
                        }
                    }
                }
            }
        }

        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 24.dp, vertical = 16.dp),
        ) {
            Button(
                onClick = onNextCustomer,
                enabled = !isSending,
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 56.dp),
            ) {
                Text(
                    text = stringResource(R.string.checkout_next_customer),
                    style = MaterialTheme.typography.titleMedium,
                )
            }
        }
    }
}

@Composable
private fun DialogHeader(
    title: String,
    closeEnabled: Boolean,
    onClose: () -> Unit,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 24.dp, end = 8.dp, top = 12.dp, bottom = 12.dp),
    ) {
        Text(
            text = title,
            style = MaterialTheme.typography.headlineSmall,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        IconButton(
            onClick = onClose,
            enabled = closeEnabled,
            modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_close),
                contentDescription = stringResource(R.string.picker_close),
            )
        }
    }
}

@Composable
private fun AmountRow(
    label: String,
    value: String,
    valueStyle: TextStyle,
    emphasize: Boolean,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.titleMedium,
            color = if (emphasize) {
                MaterialTheme.colorScheme.onSurface
            } else {
                MaterialTheme.colorScheme.onSurfaceVariant
            },
        )
        Text(
            text = value,
            style = valueStyle,
            color = if (emphasize) {
                MaterialTheme.colorScheme.primary
            } else {
                MaterialTheme.colorScheme.onSurface
            },
            fontWeight = FontWeight.Medium,
            maxLines = 1,
        )
    }
}

@Composable
private fun QuickTenderGrid(
    suggestions: List<Long>,
    selectedVnd: Long,
    enabled: Boolean,
    onSelect: (Long) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        suggestions.chunked(2).forEach { rowAmounts ->
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth(),
            ) {
                rowAmounts.forEach { amount ->
                    val label = formatVnd(amount)
                    val selected = selectedVnd == amount
                    if (selected) {
                        Button(
                            onClick = { onSelect(amount) },
                            enabled = enabled,
                            shape = MaterialTheme.shapes.medium,
                            modifier = Modifier
                                .weight(1f)
                                .heightIn(min = 48.dp),
                        ) {
                            Text(
                                text = label,
                                style = MaterialTheme.typography.titleSmall.copy(fontFamily = JetBrainsMono),
                                maxLines = 1,
                            )
                        }
                    } else {
                        OutlinedButton(
                            onClick = { onSelect(amount) },
                            enabled = enabled,
                            shape = MaterialTheme.shapes.medium,
                            modifier = Modifier
                                .weight(1f)
                                .heightIn(min = 48.dp),
                        ) {
                            Text(
                                text = label,
                                style = MaterialTheme.typography.titleSmall.copy(fontFamily = JetBrainsMono),
                                maxLines = 1,
                            )
                        }
                    }
                }
                if (rowAmounts.size == 1) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun CashKeypad(
    enabled: Boolean,
    onKey: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val rows = listOf(
        listOf("1", "2", "3"),
        listOf("4", "5", "6"),
        listOf("7", "8", "9"),
    )
    val backspaceDesc = stringResource(R.string.checkout_key_backspace)

    Column(
        verticalArrangement = Arrangement.spacedBy(8.dp),
        modifier = modifier,
    ) {
        rows.forEach { row ->
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth(),
            ) {
                row.forEach { key ->
                    FilledTonalButton(
                        onClick = { onKey(key) },
                        enabled = enabled,
                        shape = MaterialTheme.shapes.large,
                        modifier = Modifier
                            .weight(1f)
                            .heightIn(min = 56.dp),
                    ) {
                        Text(
                            text = key,
                            style = MaterialTheme.typography.titleLarge.copy(fontFamily = JetBrainsMono),
                            maxLines = 1,
                        )
                    }
                }
            }
        }
        Row(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            FilledTonalButton(
                onClick = { onKey("000") },
                enabled = enabled,
                shape = MaterialTheme.shapes.large,
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 56.dp),
            ) {
                Text(
                    text = "000",
                    style = MaterialTheme.typography.titleLarge.copy(fontFamily = JetBrainsMono),
                    maxLines = 1,
                )
            }
            FilledTonalButton(
                onClick = { onKey("0") },
                enabled = enabled,
                shape = MaterialTheme.shapes.large,
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 56.dp),
            ) {
                Text(
                    text = "0",
                    style = MaterialTheme.typography.titleLarge.copy(fontFamily = JetBrainsMono),
                    maxLines = 1,
                )
            }
            OutlinedButton(
                onClick = { onKey("back") },
                enabled = enabled,
                shape = MaterialTheme.shapes.large,
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 56.dp)
                    .semantics { contentDescription = backspaceDesc },
            ) {
                Icon(
                    painter = painterResource(R.drawable.ic_backspace),
                    contentDescription = null,
                    modifier = Modifier.size(24.dp),
                )
            }
        }
    }
}

@Composable
private fun CheckoutNoticeBanner(text: String) {
    Surface(
        color = MaterialTheme.colorScheme.errorContainer,
        contentColor = MaterialTheme.colorScheme.onErrorContainer,
        shape = MaterialTheme.shapes.medium,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_warning),
                contentDescription = null,
                modifier = Modifier.size(20.dp),
            )
            Text(
                text = text,
                style = MaterialTheme.typography.bodyMedium,
            )
        }
    }
}
