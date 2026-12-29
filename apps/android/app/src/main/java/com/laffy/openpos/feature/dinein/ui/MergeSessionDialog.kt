package com.laffy.openpos.feature.dinein.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.rules.mergeCandidates
import com.laffy.openpos.feature.sales.rules.toMergeCandidate
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.PosSpacing

/**
 * Dialog for merging the current dine-in session into another active dine-in session.
 * Tapping a candidate reveals the confirmation guard sentence and `Xác nhận gộp`.
 */
@Composable
fun MergeSessionDialog(
    source: ServiceSession,
    activeSessions: List<ServiceSession>,
    busy: Boolean,
    @StringRes errorRes: Int?,
    onConfirmMerge: (targetSessionId: String) -> Unit,
    onDismiss: () -> Unit,
) {
    val sourceSummary = remember(source) { toMergeCandidate(source) }
    val candidates = remember(source, activeSessions) { mergeCandidates(source, activeSessions) }
    var selectedId by remember(source.id) { mutableStateOf<String?>(null) }
    val selected = candidates.firstOrNull { it.sessionId == selectedId }

    PosModalDialog(
        onDismiss = onDismiss,
        dismissOnBackPress = !busy,
        dismissOnClickOutside = !busy,
        maxWidth = 520.dp,
        maxHeight = 640.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(R.string.merge_title, sourceSummary.tableLabel),
                onClose = onDismiss,
                closeEnabled = !busy,
            )

            HorizontalDivider()

            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
            ) {
                if (errorRes != null) {
                    PosNoticeBanner(
                        text = stringResource(errorRes),
                        tone = PosNoticeTone.Error,
                        showWarningIcon = true,
                    )
                }

                if (candidates.isEmpty()) {
                    Text(
                        text = stringResource(R.string.merge_empty),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = PosSpacing.lg),
                    )
                } else {
                    candidates.forEach { candidate ->
                        val formattedTotal = formatVnd(candidate.openTotalVnd)
                        val rawRow = stringResource(
                            R.string.merge_candidate_row,
                            candidate.tableLabel,
                            candidate.rounds,
                            formattedTotal,
                        )
                        val annotatedRow = buildAnnotatedString {
                            val idx = rawRow.lastIndexOf(formattedTotal)
                            if (idx >= 0) {
                                append(rawRow.substring(0, idx))
                                withStyle(SpanStyle(fontFamily = JetBrainsMono)) {
                                    append(formattedTotal)
                                }
                                append(rawRow.substring(idx + formattedTotal.length))
                            } else {
                                append(rawRow)
                            }
                        }
                        PosChoiceTile(
                            selected = candidate.sessionId == selectedId,
                            enabled = !busy,
                            role = Role.RadioButton,
                            minHeight = 56.dp,
                            onClick = { selectedId = candidate.sessionId },
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = annotatedRow,
                                style = MaterialTheme.typography.titleSmall,
                                textAlign = TextAlign.Start,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }

                if (selected != null) {
                    PosNoticeBanner(
                        text = stringResource(
                            R.string.merge_confirm_sentence,
                            sourceSummary.tableLabel,
                            sourceSummary.rounds,
                            formatVnd(sourceSummary.openTotalVnd),
                            selected.tableLabel,
                            selected.rounds,
                            formatVnd(selected.openTotalVnd),
                        ),
                        tone = PosNoticeTone.Warning,
                        showWarningIcon = true,
                        modifier = Modifier.padding(top = PosSpacing.xs),
                    )
                }
            }

            if (selected != null) {
                PosDialogFooter(divider = true) {
                    PosPrimaryButton(
                        text = stringResource(R.string.merge_confirm_button),
                        loading = busy,
                        enabled = !busy,
                        onClick = { onConfirmMerge(selected.sessionId) },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        }
    }
}
