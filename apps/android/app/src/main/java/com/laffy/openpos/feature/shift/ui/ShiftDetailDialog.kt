package com.laffy.openpos.feature.shift.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftUnpaidSummary
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.feature.shift.ShiftDetailState
import com.laffy.openpos.feature.shift.rules.CashMovementMethod
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoTitleMedium
import java.util.Locale


private enum class ShiftDetailView {
    OVERVIEW,
    PAY_IN,
    PAY_OUT,
    UNPAID,
}

/**
 * Live shift detail modal displayed on `OPEN` shifts when `blind_shift_count` is OFF.
 *
 * Hosts four internal views (`OVERVIEW`, `PAY_IN`, `PAY_OUT`, `UNPAID`). Only `OVERVIEW`
 * uses `verticalScroll`; drill-down views give their `LazyColumn` sections `Modifier.weight(1f)`
 * directly to avoid nested scrollable containers.
 */
@Composable
fun ShiftDetailDialog(
    shiftId: String,
    state: ShiftDetailState,
    onRefresh: () -> Unit,
    onEnterSession: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    var activeView by remember(shiftId) { mutableStateOf(ShiftDetailView.OVERVIEW) }
    val detail = state.detail
    val errorRes = state.errorRes

    PosInTreeDialog(
        onDismiss = onDismiss,
        maxWidth = 1040.dp,
        maxHeight = 820.dp,
    ) {
        BackHandler(enabled = activeView != ShiftDetailView.OVERVIEW) {
            activeView = ShiftDetailView.OVERVIEW
        }

        Column(modifier = Modifier.fillMaxWidth()) {
            ShiftDetailDialogHeader(
                shiftId = shiftId,
                detail = detail,
                loading = state.loading,
                refreshing = state.refreshing,
                onRefresh = onRefresh,
                onDismiss = onDismiss,
            )

            if (state.refreshing && detail != null) {
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
            } else {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }

            when {
                errorRes != null && detail == null -> {
                    ShiftDetailErrorState(
                        errorRes = errorRes,
                        onRetry = onRefresh,
                    )
                }
                detail == null -> {
                    ShiftDetailLoadingState()
                }
                else -> {
                    if (errorRes != null) {
                        ShiftDetailRefreshErrorStrip(
                            errorRes = errorRes,
                            onRetry = onRefresh,
                        )
                    }

                    if (activeView != ShiftDetailView.OVERVIEW) {
                        ShiftDetailDrillDownHeader(
                            activeView = activeView,
                            onBack = { activeView = ShiftDetailView.OVERVIEW },
                        )
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        when (activeView) {
                            ShiftDetailView.PAY_IN -> {
                                ShiftCashMovementsList(
                                    movements = detail.cashMovements,
                                    filterMethod = CashMovementMethod.PAY_IN.name,
                                    modifier = Modifier
                                        .weight(1f)
                                        .fillMaxWidth(),
                                )
                            }
                            ShiftDetailView.PAY_OUT -> {
                                ShiftCashMovementsList(
                                    movements = detail.cashMovements,
                                    filterMethod = CashMovementMethod.PAY_OUT.name,
                                    modifier = Modifier
                                        .weight(1f)
                                        .fillMaxWidth(),
                                )
                            }
                            ShiftDetailView.UNPAID -> {
                                ShiftUnpaidPanel(
                                    unpaid = detail.unpaid,
                                    onEnterSession = { sessionId ->
                                        onDismiss()
                                        onEnterSession(sessionId)
                                    },
                                    modifier = Modifier
                                        .weight(1f)
                                        .fillMaxWidth(),
                                )
                            }
                            ShiftDetailView.OVERVIEW -> Unit
                        }
                    } else {
                        ShiftDetailOverviewContent(
                            detail = detail,
                            onSelectPayIn = { activeView = ShiftDetailView.PAY_IN },
                            onSelectPayOut = { activeView = ShiftDetailView.PAY_OUT },
                            onSelectUnpaid = { activeView = ShiftDetailView.UNPAID },
                            modifier = Modifier
                                .weight(1f, fill = false)
                                .fillMaxWidth(),
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ShiftDetailDialogHeader(
    shiftId: String,
    detail: ShiftDetail?,
    loading: Boolean,
    refreshing: Boolean,
    onRefresh: () -> Unit,
    onDismiss: () -> Unit,
) {
    val compact = rememberCompactWidth()
    val shortId = remember(shiftId) { shiftId.take(8).uppercase(Locale.ROOT) }
    val showOpenPill = detail == null || detail.shift.state == WireStates.OPEN
    val subtitle = detail?.let {
        stringResource(
            R.string.shift_detail_subtitle,
            shiftStaffDisplayName(it.shift.opener),
            formatShiftShortTimestamp(it.shift.openedAt),
        )
    }

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier
            .fillMaxWidth()
            .padding(
                start = PosSpacing.xl,
                end = PosSpacing.md,
                top = PosSpacing.md,
                bottom = PosSpacing.md,
            ),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.weight(1f),
        ) {
            if (compact) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                ) {
                    Text(
                        text = stringResource(R.string.shift_detail_title, shortId),
                        style = MaterialTheme.typography.headlineSmall,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (showOpenPill) {
                        ShiftDetailOpenPill()
                    }
                }
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                ) {
                    Text(
                        text = stringResource(R.string.shift_detail_title, shortId),
                        style = MaterialTheme.typography.headlineSmall,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (showOpenPill) {
                        ShiftDetailOpenPill()
                    }
                }
            }

            if (!subtitle.isNullOrBlank()) {
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }

        IconButton(
            onClick = onRefresh,
            enabled = !loading && !refreshing,
            modifier = Modifier.sizeIn(
                minWidth = PosSpacing.touchTarget,
                minHeight = PosSpacing.touchTarget,
            ),
        ) {
            if (refreshing) {
                CircularProgressIndicator(
                    strokeWidth = 2.dp,
                    modifier = Modifier.size(18.dp),
                )
            } else {
                Icon(
                    painter = painterResource(R.drawable.ic_refresh),
                    contentDescription = stringResource(R.string.shift_detail_refresh),
                )
            }
        }

        IconButton(
            onClick = onDismiss,
            modifier = Modifier.sizeIn(
                minWidth = PosSpacing.touchTarget,
                minHeight = PosSpacing.touchTarget,
            ),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_close),
                contentDescription = stringResource(R.string.picker_close),
            )
        }
    }
}

@Composable
private fun ShiftDetailOpenPill() {
    Surface(
        shape = MaterialTheme.shapes.small,
        color = PosTheme.status.successContainer,
        contentColor = PosTheme.status.onSuccessContainer,
    ) {
        Text(
            text = stringResource(R.string.shift_detail_state_open),
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = 2.dp),
        )
    }
}

@Composable
private fun ShiftDetailLoadingState() {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.md, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 260.dp)
            .padding(PosSpacing.xxl),
    ) {
        CircularProgressIndicator()
        Text(
            text = stringResource(R.string.shift_detail_loading),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun ShiftDetailErrorState(
    errorRes: Int,
    onRetry: () -> Unit,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 220.dp)
            .padding(PosSpacing.xl),
    ) {
        PosNoticeBanner(
            title = stringResource(R.string.shift_activity_refresh_failed),
            body = stringResource(errorRes),
            tone = PosNoticeTone.Error,
            showWarningIcon = true,
            action = {
                OutlinedButton(
                    onClick = onRetry,
                    colors = ButtonDefaults.outlinedButtonColors(
                        contentColor = MaterialTheme.colorScheme.onErrorContainer,
                    ),
                    border = BorderStroke(
                        1.dp,
                        MaterialTheme.colorScheme.onErrorContainer.copy(alpha = 0.5f),
                    ),
                    modifier = Modifier
                        .padding(top = PosSpacing.xs)
                        .heightIn(min = PosSpacing.touchTarget),
                ) {
                    Text(
                        text = stringResource(R.string.shift_retry),
                        style = MaterialTheme.typography.labelLarge,
                        maxLines = 1,
                    )
                }
            },
        )
    }
}

@Composable
private fun ShiftDetailRefreshErrorStrip(
    errorRes: Int,
    onRetry: () -> Unit,
) {
    PosNoticeBanner(
        tone = PosNoticeTone.Error,
        fullBleed = true,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(
                    start = PosSpacing.lg,
                    end = PosSpacing.xs,
                    top = PosSpacing.xs,
                    bottom = PosSpacing.xs,
                ),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_warning),
                contentDescription = null,
                modifier = Modifier.size(20.dp),
            )
            Text(
                text = "${stringResource(R.string.shift_activity_refresh_failed)} ${stringResource(errorRes)}",
                style = MaterialTheme.typography.bodySmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            TextButton(
                onClick = onRetry,
                colors = ButtonDefaults.textButtonColors(
                    contentColor = MaterialTheme.colorScheme.onErrorContainer,
                ),
                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(R.string.shift_retry),
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun ShiftDetailDrillDownHeader(
    activeView: ShiftDetailView,
    onBack: () -> Unit,
) {
    val titleRes = when (activeView) {
        ShiftDetailView.PAY_IN -> R.string.shift_detail_drill_pay_in
        ShiftDetailView.PAY_OUT -> R.string.shift_detail_drill_pay_out
        ShiftDetailView.UNPAID -> R.string.shift_detail_drill_unpaid
        ShiftDetailView.OVERVIEW -> return
    }
    val compact = rememberCompactWidth()

    if (compact) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        ) {
            ShiftDetailBackButton(onBack = onBack)
            Text(
                text = stringResource(titleRes),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurface,
            )
        }
    } else {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        ) {
            ShiftDetailBackButton(onBack = onBack)

            Text(
                text = stringResource(titleRes),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurface,
                textAlign = TextAlign.End,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun ShiftDetailBackButton(onBack: () -> Unit) {
    OutlinedButton(
        onClick = onBack,
        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
    ) {
        Icon(
            painter = painterResource(R.drawable.ic_arrow_back),
            contentDescription = null,
            modifier = Modifier.size(18.dp),
        )
        Spacer(modifier = Modifier.width(PosSpacing.xs))
        Text(
            text = stringResource(R.string.shift_detail_back_overview),
            style = MaterialTheme.typography.labelLarge,
            maxLines = 1,
        )
    }
}

@Composable
private fun ShiftDetailOverviewContent(
    detail: ShiftDetail,
    onSelectPayIn: () -> Unit,
    onSelectPayOut: () -> Unit,
    onSelectUnpaid: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val compact = rememberCompactWidth()
    val contentModifier = modifier
        .verticalScroll(rememberScrollState())
        .padding(PosSpacing.lg)

    if (compact) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = contentModifier,
        ) {
            ShiftDetailKpiGrid(
                detail = detail,
                onSelectPayIn = onSelectPayIn,
                onSelectPayOut = onSelectPayOut,
            )

            ShiftUnpaidSummaryCard(
                unpaid = detail.unpaid,
                onClick = onSelectUnpaid,
                compact = true,
                modifier = Modifier.fillMaxWidth(),
            )
            ShiftPaymentMethodsCard(
                paymentMethods = detail.paymentMethods,
                modifier = Modifier.fillMaxWidth(),
            )
            ShiftCategoriesTable(
                categories = detail.categories,
                modifier = Modifier.fillMaxWidth(),
            )
            ShiftServiceModesCard(
                serviceModes = detail.serviceModes,
                modifier = Modifier.fillMaxWidth(),
            )
            ShiftPromotionsCard(
                promotions = detail.promotions,
                modifier = Modifier.fillMaxWidth(),
            )
            ShiftManualDiscountsCard(
                manualDiscounts = detail.manualDiscounts,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    } else {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = contentModifier,
        ) {
            ShiftDetailKpiGrid(
                detail = detail,
                onSelectPayIn = onSelectPayIn,
                onSelectPayOut = onSelectPayOut,
            )

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min),
            ) {
                ShiftUnpaidSummaryCard(
                    unpaid = detail.unpaid,
                    onClick = onSelectUnpaid,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
                ShiftPaymentMethodsCard(
                    paymentMethods = detail.paymentMethods,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
            }

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier.fillMaxWidth(),
            ) {
                ShiftCategoriesTable(
                    categories = detail.categories,
                    modifier = Modifier.weight(0.58f),
                )
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier.weight(0.42f),
                ) {
                    ShiftServiceModesCard(serviceModes = detail.serviceModes)
                    ShiftPromotionsCard(promotions = detail.promotions)
                    ShiftManualDiscountsCard(manualDiscounts = detail.manualDiscounts)
                }
            }
        }
    }
}

@Composable
private fun ShiftUnpaidSummaryCard(
    unpaid: ShiftUnpaidSummary,
    onClick: () -> Unit,
    compact: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val isEmpty = unpaid.sessionsCount == 0L && unpaid.sessions.isEmpty()
    val summaryText = if (isEmpty) {
        stringResource(R.string.shift_detail_unpaid_none)
    } else {
        stringResource(
            R.string.shift_detail_unpaid_summary,
            unpaid.itemsCount,
            formatVnd(unpaid.unpaidTotalVnd),
        )
    }

    Surface(
        onClick = onClick,
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = PosSpacing.touchTarget),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.lg),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = stringResource(R.string.shift_detail_unpaid_title),
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (compact) {
                    Text(
                        text = summaryText,
                        style = MaterialTheme.typography.monoTitleMedium,
                        color = if (isEmpty) {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        } else {
                            MaterialTheme.colorScheme.onSurface
                        },
                        maxLines = 2,
                    )
                } else {
                    Text(
                        text = summaryText,
                        style = MaterialTheme.typography.monoTitleMedium,
                        color = if (isEmpty) {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        } else {
                            MaterialTheme.colorScheme.onSurface
                        },
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            Icon(
                painter = painterResource(R.drawable.ic_chevron_right),
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.size(20.dp),
            )
        }
    }
}
